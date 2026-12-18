package conversation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/database"
	"aster-ai-helpdesk/internal/platform/observability"
)

var ErrConflict = apperr.ErrConflict

type Repository struct {
	db *database.DB
}

func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

const convCols = `c.id::text, c.user_id::text, c.title, c.intent, c.intent_confidence, c.status,
	c.handoff_reason, c.handoff_at, c.resolved_at, c.legal_hold, c.legal_hold_reason, c.legal_hold_at,
	c.created_at, c.updated_at`

func scanConversation(row interface{ Scan(...any) error }) (Conversation, error) {
	var c Conversation
	err := row.Scan(&c.ID, &c.UserID, &c.Title, &c.Intent, &c.IntentConfidence, &c.Status,
		&c.HandoffReason, &c.HandoffAt, &c.ResolvedAt, &c.LegalHold, &c.LegalHoldReason, &c.LegalHoldAt,
		&c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func (s *Repository) CreateConversation(ctx context.Context, userID string) (Conversation, error) {
	row := s.db.Pool(ctx).QueryRow(ctx, `
		INSERT INTO conversations (user_id) VALUES ($1::uuid)
		RETURNING id::text, user_id::text, title, intent, intent_confidence, status,
		          handoff_reason, handoff_at, resolved_at, legal_hold, legal_hold_reason, legal_hold_at,
		          created_at, updated_at`, userID)
	c, err := scanConversation(row)
	if err != nil {
		return Conversation{}, fmt.Errorf("create conversation: %w", err)
	}
	return c, nil
}

func (s *Repository) GetConversation(ctx context.Context, id string) (Conversation, error) {
	row := s.db.Pool(ctx).QueryRow(ctx, `SELECT `+convCols+` FROM conversations c WHERE c.id = $1::uuid`, id)
	c, err := scanConversation(row)
	if err != nil {
		if database.IsNoRows(err) {
			return c, apperr.ErrNotFound
		}
		return c, err
	}
	return c, nil
}

func (s *Repository) GetConversationDetail(ctx context.Context, id string) (ConversationDetail, error) {
	c, err := s.GetConversation(ctx, id)
	if err != nil {
		return ConversationDetail{}, err
	}
	// Messages, rating and ticket are independent: load them concurrently so a
	// detail read costs two round trips instead of four.
	var (
		wg        sync.WaitGroup
		msgs      []Message
		rating    *Rating
		ticket    *HandoffTicket
		msgsErr   error
		ratingErr error
		ticketErr error
	)
	wg.Add(3)
	go func() {
		defer wg.Done()
		msgs, msgsErr = s.ListMessages(ctx, id)
	}()
	go func() {
		defer wg.Done()
		r, err := s.GetRating(ctx, id)
		switch {
		case err == nil:
			rating = r
		case !errors.Is(err, apperr.ErrNotFound):
			ratingErr = err
		}
	}()
	go func() {
		defer wg.Done()
		t, err := s.GetTicketByConversation(ctx, id)
		switch {
		case err == nil:
			ticket = t
		case !errors.Is(err, apperr.ErrNotFound):
			ticketErr = err
		}
	}()
	wg.Wait()
	if msgsErr != nil {
		return ConversationDetail{}, msgsErr
	}
	if ratingErr != nil {
		return ConversationDetail{}, ratingErr
	}
	if ticketErr != nil {
		return ConversationDetail{}, ticketErr
	}
	detail := ConversationDetail{Conversation: c, Messages: msgs, Rating: rating}
	if ticket != nil {
		detail.Ticket = ticket
	}
	return detail, nil
}

func scanMessage(row interface{ Scan(...any) error }) (Message, error) {
	var m Message
	var raw, stageRaw []byte
	if err := row.Scan(&m.ID, &m.ConversationID, &m.Role, &m.Content, &m.Intent, &m.IntentConfidence,
		&raw, &m.Handoff, &m.LatencyMs, &m.PromptTokens, &m.CompletionTokens, &m.TotalTokens,
		&m.EstimatedCostUSD, &m.Model, &stageRaw, &m.CreatedAt); err != nil {
		return Message{}, err
	}
	m.Retrieval = []RetrievalRef{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &m.Retrieval)
	}
	if len(stageRaw) > 1 {
		var timings StageTimings
		if json.Unmarshal(stageRaw, &timings) == nil && timings != (StageTimings{}) {
			m.StageTimings = &timings
		}
	}
	return m, nil
}

func (s *Repository) ListMessages(ctx context.Context, conversationID string) ([]Message, error) {
	rows, err := s.db.Pool(ctx).Query(ctx, `
		SELECT id::text, conversation_id::text, role, content, intent, intent_confidence,
		       retrieval, handoff, latency_ms, prompt_tokens, completion_tokens, total_tokens,
		       estimated_cost_usd, model, stage_timings, created_at
		FROM messages WHERE conversation_id = $1::uuid ORDER BY seq ASC`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Message, 0, 8)
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// ListRecentAIContext loads only the messages that can appear in the model's
// conversation history: user/assistant/agent turns, excluding handoff notices,
// newest max first and then restored to chronological order. This keeps long
// conversations from loading every message just to discard most of them.
func (s *Repository) ListRecentAIContext(ctx context.Context, conversationID string, max int) ([]Message, error) {
	if max <= 0 {
		return []Message{}, nil
	}
	rows, err := s.db.Pool(ctx).Query(ctx, `
		SELECT id::text, conversation_id::text, role, content, intent, intent_confidence,
		       retrieval, handoff, latency_ms, prompt_tokens, completion_tokens, total_tokens,
		       estimated_cost_usd, model, stage_timings, created_at
		FROM messages
		WHERE conversation_id = $1::uuid
		  AND role IN ('user', 'assistant', 'agent')
		  AND handoff = FALSE
		ORDER BY seq DESC
		LIMIT $2`, conversationID, max)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Message, 0, max)
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, nil
}

// HasServiceReply reports whether a conversation has any assistant or human
// agent reply without loading the full message history.
func (s *Repository) HasServiceReply(ctx context.Context, conversationID string) (bool, error) {
	var ok bool
	err := s.db.Pool(ctx).QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM messages
			WHERE conversation_id = $1::uuid AND role IN ('assistant', 'agent')
		)`, conversationID).Scan(&ok)
	return ok, err
}

type NewMessage struct {
	ConversationID   string
	Role             string
	Content          string
	Intent           *string
	IntentConfidence *float64
	Retrieval        []RetrievalRef
	Handoff          bool
	LatencyMs        int
	Telemetry        MessageTelemetry
}

func insertMessageTx(ctx context.Context, tx pgx.Tx, in NewMessage) (Message, error) {
	retrieval := in.Retrieval
	if retrieval == nil {
		retrieval = []RetrievalRef{}
	}
	raw, err := json.Marshal(retrieval)
	if err != nil {
		return Message{}, err
	}
	telemetry := in.Telemetry
	if telemetry.TotalTokens == 0 {
		telemetry.TotalTokens = telemetry.PromptTokens + telemetry.CompletionTokens
	}
	stageRaw, err := json.Marshal(telemetry.StageTimings)
	if err != nil || telemetry.StageTimings == nil {
		stageRaw = []byte("{}")
	}
	var m Message
	var scanRaw []byte
	err = tx.QueryRow(ctx, `
		INSERT INTO messages (conversation_id, role, content, intent, intent_confidence, retrieval, handoff, latency_ms,
			prompt_tokens, completion_tokens, total_tokens, estimated_cost_usd, model, stage_timings)
		VALUES ($1::uuid, $2, $3, $4, $5, $6::jsonb, $7, $8, $9, $10, $11, $12, $13, $14::jsonb)
		RETURNING id::text, conversation_id::text, role, content, intent, intent_confidence, retrieval, handoff, latency_ms,
			prompt_tokens, completion_tokens, total_tokens, estimated_cost_usd, model, stage_timings, created_at`,
		in.ConversationID, in.Role, in.Content, in.Intent, in.IntentConfidence, raw, in.Handoff, in.LatencyMs,
		telemetry.PromptTokens, telemetry.CompletionTokens, telemetry.TotalTokens, telemetry.EstimatedCostUSD,
		telemetry.Model, string(stageRaw)).
		Scan(&m.ID, &m.ConversationID, &m.Role, &m.Content, &m.Intent, &m.IntentConfidence, &scanRaw, &m.Handoff, &m.LatencyMs,
			&m.PromptTokens, &m.CompletionTokens, &m.TotalTokens, &m.EstimatedCostUSD, &m.Model, &stageRaw, &m.CreatedAt)
	if err != nil {
		return Message{}, err
	}
	m.Retrieval = retrieval
	m.MessageTelemetry = telemetry
	return m, nil
}

// InsertMessage appends a message and bumps the conversation's updated_at in a
// single statement (one round trip instead of BEGIN/INSERT/UPDATE/COMMIT).
func (s *Repository) InsertMessage(ctx context.Context, in NewMessage) (Message, error) {
	retrieval := in.Retrieval
	if retrieval == nil {
		retrieval = []RetrievalRef{}
	}
	raw, err := json.Marshal(retrieval)
	if err != nil {
		return Message{}, err
	}
	telemetry := in.Telemetry
	if telemetry.TotalTokens == 0 {
		telemetry.TotalTokens = telemetry.PromptTokens + telemetry.CompletionTokens
	}
	stageRaw, err := json.Marshal(telemetry.StageTimings)
	if err != nil || telemetry.StageTimings == nil {
		stageRaw = []byte("{}")
	}
	var m Message
	var scanRaw []byte
	err = s.db.Pool(ctx).QueryRow(ctx, `
		WITH ins AS (
			INSERT INTO messages (conversation_id, role, content, intent, intent_confidence, retrieval, handoff, latency_ms,
				prompt_tokens, completion_tokens, total_tokens, estimated_cost_usd, model, stage_timings)
			VALUES ($1::uuid, $2, $3, $4, $5, $6::jsonb, $7, $8, $9, $10, $11, $12, $13, $14::jsonb)
			RETURNING id::text, conversation_id::text, role, content, intent, intent_confidence, retrieval, handoff, latency_ms,
				prompt_tokens, completion_tokens, total_tokens, estimated_cost_usd, model, stage_timings, created_at
		), touch AS (
			UPDATE conversations SET updated_at = now() WHERE id = $1::uuid
		)
		SELECT id, conversation_id, role, content, intent, intent_confidence, retrieval, handoff, latency_ms,
			prompt_tokens, completion_tokens, total_tokens, estimated_cost_usd, model, stage_timings, created_at FROM ins`,
		in.ConversationID, in.Role, in.Content, in.Intent, in.IntentConfidence, raw, in.Handoff, in.LatencyMs,
		telemetry.PromptTokens, telemetry.CompletionTokens, telemetry.TotalTokens, telemetry.EstimatedCostUSD,
		telemetry.Model, string(stageRaw)).
		Scan(&m.ID, &m.ConversationID, &m.Role, &m.Content, &m.Intent, &m.IntentConfidence, &scanRaw, &m.Handoff, &m.LatencyMs,
			&m.PromptTokens, &m.CompletionTokens, &m.TotalTokens, &m.EstimatedCostUSD, &m.Model, &stageRaw, &m.CreatedAt)
	if err != nil {
		return Message{}, err
	}
	m.Retrieval = retrieval
	m.MessageTelemetry = telemetry
	return m, nil
}

// ApplyMessageAnalysis persists the recognised intent on the user message,
// updates the conversation intent and derives the conversation title from the
// first user message — all in one round trip after classification completes.
func (s *Repository) ApplyMessageAnalysis(ctx context.Context, messageID, convID, intent string, confidence float64, title string) error {
	_, err := s.db.Pool(ctx).Exec(ctx, `
		WITH m AS (
			UPDATE messages SET intent = $3, intent_confidence = $4 WHERE id = $1::uuid
		)
		UPDATE conversations
		SET intent = $3, intent_confidence = $4,
		    title = CASE WHEN title = '新对话' OR title = '' THEN $5 ELSE title END,
		    updated_at = now()
		WHERE id = $2::uuid`, messageID, convID, intent, confidence, title)
	return err
}

func (s *Repository) TouchConversation(ctx context.Context, id string) error {
	_, err := s.db.Pool(ctx).Exec(ctx, `UPDATE conversations SET updated_at = now() WHERE id = $1::uuid`, id)
	return err
}

// ReopenIfResolved switches a finished conversation back to active so the AI can
// answer a new follow-up message.
func (s *Repository) ReopenIfResolved(ctx context.Context, id string) error {
	_, err := s.db.Pool(ctx).Exec(ctx, `
		UPDATE conversations
		SET status = 'active', resolved_at = NULL, handoff_at = NULL, handoff_reason = NULL, updated_at = now()
		WHERE id = $1::uuid AND status = 'resolved'`, id)
	return err
}

// DeleteConversation removes a conversation and, through the existing
// ON DELETE CASCADE constraints, its messages, tickets and ratings.
func (s *Repository) DeleteConversation(ctx context.Context, id string) error {
	tag, err := s.db.Pool(ctx).Exec(ctx, `DELETE FROM conversations WHERE id = $1::uuid`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.ErrNotFound
	}
	return nil
}

func (s *Repository) SetLegalHold(ctx context.Context, id string, held bool, reason string) (Conversation, error) {
	_, err := s.db.Pool(ctx).Exec(ctx, `
		UPDATE conversations
		SET legal_hold = $2, legal_hold_reason = CASE WHEN $2 THEN $3 ELSE '' END,
		    legal_hold_at = CASE WHEN $2 THEN now() ELSE NULL END, updated_at = now()
		WHERE id = $1::uuid`, id, held, reason)
	if err != nil {
		return Conversation{}, err
	}
	return s.GetConversation(ctx, id)
}

// InsertAssistantReply stores a grounded AI answer and keeps the conversation active.
func (s *Repository) InsertAssistantReply(ctx context.Context, in NewMessage) (Message, error) {
	return s.InsertMessage(ctx, in)
}

// MarkHandoff atomically flags the conversation as waiting for a human, creates
// or reopens the handoff ticket and appends the assistant's handoff notice.
func (s *Repository) MarkHandoff(ctx context.Context, convID, userID, reason, content string, retrieval []RetrievalRef, telemetry ...MessageTelemetry) (Message, HandoffTicket, error) {
	tx, err := s.db.Pool(ctx).Begin(ctx)
	if err != nil {
		return Message{}, HandoffTicket{}, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `
		UPDATE conversations
		SET status = 'handoff_pending', handoff_reason = $2, handoff_at = now(), resolved_at = NULL, updated_at = now()
		WHERE id = $1::uuid`, convID, reason); err != nil {
		return Message{}, HandoffTicket{}, err
	}

	var t HandoffTicket
	err = tx.QueryRow(ctx, `
		INSERT INTO handoff_tickets (conversation_id, user_id, reason, status, assigned_to, first_response_at, resolved_at, created_at, updated_at,
			team_id, priority, sla_policy_id, first_response_due_at, resolution_due_at)
		SELECT $1::uuid, $2::uuid, $3, 'waiting', NULL, NULL, NULL, now(), now(),
			NULL, 'normal',
			(SELECT id FROM sla_policies WHERE is_default = TRUE LIMIT 1),
			COALESCE(now() + (SELECT first_response_minutes * interval '1 minute' FROM sla_policies WHERE is_default = TRUE LIMIT 1), now() + interval '60 minutes'),
			COALESCE(now() + (SELECT resolution_minutes * interval '1 minute' FROM sla_policies WHERE is_default = TRUE LIMIT 1), now() + interval '240 minutes')
		ON CONFLICT (conversation_id) DO UPDATE SET
			reason = EXCLUDED.reason, status = 'waiting', assigned_to = NULL,
			first_response_at = NULL, resolved_at = NULL, updated_at = now(),
			team_id = NULL, priority = 'normal', sla_policy_id = EXCLUDED.sla_policy_id,
			first_response_due_at = EXCLUDED.first_response_due_at, resolution_due_at = EXCLUDED.resolution_due_at,
			first_response_breach_notified_at = NULL, resolution_breach_notified_at = NULL
		RETURNING id::text, conversation_id::text, user_id::text, reason, status, assigned_to::text, created_at, first_response_at, resolved_at, updated_at,
			team_id::text, priority, sla_policy_id::text, first_response_due_at, resolution_due_at`,
		convID, userID, reason).
		Scan(&t.ID, &t.ConversationID, &t.UserID, &t.Reason, &t.Status, &t.AssignedTo, &t.CreatedAt, &t.FirstResponseAt, &t.ResolvedAt, &t.UpdatedAt,
			&t.TeamID, &t.Priority, &t.SLAPolicyID, &t.FirstResponseDueAt, &t.ResolutionDueAt)
	applyTicketSLA(&t, time.Now())
	if err != nil {
		return Message{}, HandoffTicket{}, err
	}

	var tm MessageTelemetry
	if len(telemetry) > 0 {
		tm = telemetry[0]
	}
	msg, err := insertMessageTx(ctx, tx, NewMessage{
		ConversationID: convID,
		Role:           "assistant",
		Content:        content,
		Retrieval:      retrieval,
		Handoff:        true,
		Telemetry:      tm,
	})
	if err != nil {
		return Message{}, HandoffTicket{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Message{}, HandoffTicket{}, err
	}
	observability.Handoff(reason)
	return msg, t, nil
}

// ResolveConversationByUser ends an active conversation from the customer side.
func (s *Repository) ResolveConversationByUser(ctx context.Context, convID, notice string) error {
	tx, err := s.db.Pool(ctx).Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `
		UPDATE conversations SET status = 'resolved', resolved_at = now(), updated_at = now()
		WHERE id = $1::uuid AND status <> 'resolved'`, convID)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	if _, err := tx.Exec(ctx, `
		UPDATE handoff_tickets SET status = 'resolved', resolved_at = now(), updated_at = now()
		WHERE conversation_id = $1::uuid AND status <> 'resolved'`, convID); err != nil {
		return err
	}
	if _, err := insertMessageTx(ctx, tx, NewMessage{ConversationID: convID, Role: "system", Content: notice}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Repository) GetRating(ctx context.Context, convID string) (*Rating, error) {
	var r Rating
	err := s.db.Pool(ctx).QueryRow(ctx, `
		SELECT id::text, conversation_id::text, user_id::text, score, comment, created_at, updated_at
		FROM ratings WHERE conversation_id = $1::uuid`, convID).
		Scan(&r.ID, &r.ConversationID, &r.UserID, &r.Score, &r.Comment, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		if database.IsNoRows(err) {
			return nil, apperr.ErrNotFound
		}
		return nil, err
	}
	return &r, nil
}

func (s *Repository) UpsertRating(ctx context.Context, convID, userID string, score int, comment string) (Rating, error) {
	var r Rating
	err := s.db.Pool(ctx).QueryRow(ctx, `
		INSERT INTO ratings (conversation_id, user_id, score, comment)
		VALUES ($1::uuid, $2::uuid, $3, $4)
		ON CONFLICT (conversation_id) DO UPDATE SET
			score = EXCLUDED.score, comment = EXCLUDED.comment, updated_at = now()
		RETURNING id::text, conversation_id::text, user_id::text, score, comment, created_at, updated_at`,
		convID, userID, score, comment).
		Scan(&r.ID, &r.ConversationID, &r.UserID, &r.Score, &r.Comment, &r.CreatedAt, &r.UpdatedAt)
	if err != nil {
		return Rating{}, fmt.Errorf("upsert rating: %w", err)
	}
	return r, nil
}

const summaryCols = `c.id::text, c.user_id::text, c.title, c.intent, c.intent_confidence, c.status,
	c.handoff_reason, c.handoff_at, c.resolved_at, c.created_at, c.updated_at,
	COALESCE((SELECT m.content FROM messages m WHERE m.conversation_id = c.id ORDER BY m.seq DESC LIMIT 1), ''),
	(SELECT COUNT(*) FROM messages m WHERE m.conversation_id = c.id),
	COALESCE(r.score, 0), COALESCE(r.comment, ''), COALESCE(t.status, ''), COALESCE(t.id::text, ''),
	COALESCE(u.name, ''), COALESCE(u.email, ''), COALESCE(u.is_guest, FALSE)`

func scanSummary(row interface{ Scan(...any) error }) (ConversationSummary, error) {
	var x ConversationSummary
	var score int
	err := row.Scan(&x.ID, &x.UserID, &x.Title, &x.Intent, &x.IntentConfidence, &x.Status,
		&x.HandoffReason, &x.HandoffAt, &x.ResolvedAt, &x.CreatedAt, &x.UpdatedAt,
		&x.LastMessage, &x.MessageCount, &score, &x.RatingComment, &x.TicketStatus, &x.TicketID,
		&x.UserName, &x.UserEmail, &x.UserIsGuest)
	if score > 0 {
		x.RatingScore = &score
	}
	return x, err
}

const summaryFrom = `
	FROM conversations c
	JOIN users u ON u.id = c.user_id
	LEFT JOIN ratings r ON r.conversation_id = c.id
	LEFT JOIN handoff_tickets t ON t.conversation_id = c.id`

func (s *Repository) ListUserConversations(ctx context.Context, userID string, limit, offset int) ([]ConversationSummary, int, error) {
	var total int
	if err := s.db.Pool(ctx).QueryRow(ctx, `
		SELECT COUNT(*) FROM conversations c
		WHERE c.user_id = $1::uuid AND EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id = c.id)`, userID).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.db.Pool(ctx).Query(ctx, `SELECT `+summaryCols+summaryFrom+`
		WHERE c.user_id = $1::uuid AND EXISTS (SELECT 1 FROM messages m WHERE m.conversation_id = c.id)
		ORDER BY c.updated_at DESC LIMIT $2 OFFSET $3`, userID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]ConversationSummary, 0, limit)
	for rows.Next() {
		x, err := scanSummary(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, x)
	}
	return out, total, rows.Err()
}

// ListUserConversationIDs returns every conversation id owned by a user (used to invalidate caches).
func (s *Repository) UserOwnsConversation(ctx context.Context, convID, userID string) (bool, error) {
	var ok bool
	err := s.db.Pool(ctx).QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM conversations WHERE id = $1::uuid AND user_id = $2::uuid)`, convID, userID).Scan(&ok)
	return ok, err
}

var _ = time.Now
