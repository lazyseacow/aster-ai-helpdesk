package conversation

import (
	"context"
	"fmt"

	"aster-support/internal/platform/apperr"
	"aster-support/internal/platform/database"
)

const ticketCols = `t.id::text, t.conversation_id::text, t.user_id::text, t.reason, t.status,
	t.assigned_to::text, COALESCE(a.name, ''), t.created_at, t.first_response_at, t.resolved_at, t.updated_at`

func scanTicket(row interface{ Scan(...any) error }) (HandoffTicket, error) {
	var t HandoffTicket
	err := row.Scan(&t.ID, &t.ConversationID, &t.UserID, &t.Reason, &t.Status,
		&t.AssignedTo, &t.AssignedName, &t.CreatedAt, &t.FirstResponseAt, &t.ResolvedAt, &t.UpdatedAt)
	return t, err
}

func (s *Repository) GetTicketByConversation(ctx context.Context, convID string) (*HandoffTicket, error) {
	row := s.db.Pool().QueryRow(ctx, `SELECT `+ticketCols+`
		FROM handoff_tickets t LEFT JOIN users a ON a.id = t.assigned_to
		WHERE t.conversation_id = $1::uuid`, convID)
	t, err := scanTicket(row)
	if err != nil {
		if database.IsNoRows(err) {
			return nil, apperr.ErrNotFound
		}
		return nil, err
	}
	return &t, nil
}

func (s *Repository) GetTicketByID(ctx context.Context, id string) (*HandoffTicket, error) {
	row := s.db.Pool().QueryRow(ctx, `SELECT `+ticketCols+`
		FROM handoff_tickets t LEFT JOIN users a ON a.id = t.assigned_to
		WHERE t.id = $1::uuid`, id)
	t, err := scanTicket(row)
	if err != nil {
		if database.IsNoRows(err) {
			return nil, apperr.ErrNotFound
		}
		return nil, err
	}
	return &t, nil
}

func (s *Repository) ListTickets(ctx context.Context, status string) ([]TicketSummary, error) {
	rows, err := s.db.Pool().Query(ctx, `
		SELECT t.id::text, t.conversation_id::text, t.user_id::text, t.reason, t.status,
		       t.assigned_to::text, COALESCE(a.name, ''), t.created_at, t.first_response_at, t.resolved_at, t.updated_at,
		       u.name, COALESCE(u.email, ''), u.is_guest, c.title, c.intent,
		       (SELECT COUNT(*) FROM messages m WHERE m.conversation_id = c.id),
		       COALESCE((SELECT m.content FROM messages m WHERE m.conversation_id = c.id ORDER BY m.seq DESC LIMIT 1), ''),
		       c.updated_at
		FROM handoff_tickets t
		JOIN conversations c ON c.id = t.conversation_id
		JOIN users u ON u.id = t.user_id
		LEFT JOIN users a ON a.id = t.assigned_to
		WHERE ($1 = '' OR t.status = $1)
		ORDER BY CASE t.status WHEN 'waiting' THEN 0 WHEN 'active' THEN 1 ELSE 2 END, t.updated_at DESC
		LIMIT 200`, status)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TicketSummary, 0, 16)
	for rows.Next() {
		var x TicketSummary
		if err := rows.Scan(&x.ID, &x.ConversationID, &x.UserID, &x.Reason, &x.Status,
			&x.AssignedTo, &x.AssignedName, &x.CreatedAt, &x.FirstResponseAt, &x.ResolvedAt, &x.UpdatedAt,
			&x.UserName, &x.UserEmail, &x.UserIsGuest, &x.ConversationTitle, &x.ConversationIntent,
			&x.MessageCount, &x.LastMessage, &x.ConversationUpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// ClaimTicket assigns a waiting/active ticket to the admin and moves the conversation into human mode.
func (s *Repository) ClaimTicket(ctx context.Context, ticketID, adminID string) (*HandoffTicket, error) {
	tx, err := s.db.Pool().Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var convID, status string
	err = tx.QueryRow(ctx, `SELECT conversation_id::text, status FROM handoff_tickets WHERE id = $1::uuid FOR UPDATE`, ticketID).Scan(&convID, &status)
	if err != nil {
		if database.IsNoRows(err) {
			return nil, apperr.ErrNotFound
		}
		return nil, err
	}
	if status == "resolved" {
		return nil, ErrConflict
	}
	if _, err := tx.Exec(ctx, `
		UPDATE handoff_tickets SET status = 'active', assigned_to = $2::uuid, updated_at = now()
		WHERE id = $1::uuid`, ticketID, adminID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE conversations SET status = 'human', resolved_at = NULL, updated_at = now()
		WHERE id = $1::uuid`, convID); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetTicketByID(ctx, ticketID)
}

// AddAgentMessage appends a human agent reply and activates the ticket if needed.
func (s *Repository) AddAgentMessage(ctx context.Context, ticketID, adminID, content string) (Message, *HandoffTicket, error) {
	tx, err := s.db.Pool().Begin(ctx)
	if err != nil {
		return Message{}, nil, err
	}
	defer tx.Rollback(ctx)

	var convID, status string
	err = tx.QueryRow(ctx, `SELECT conversation_id::text, status FROM handoff_tickets WHERE id = $1::uuid FOR UPDATE`, ticketID).Scan(&convID, &status)
	if err != nil {
		if database.IsNoRows(err) {
			return Message{}, nil, apperr.ErrNotFound
		}
		return Message{}, nil, err
	}
	if status == "resolved" {
		return Message{}, nil, ErrConflict
	}
	if _, err := tx.Exec(ctx, `
		UPDATE handoff_tickets
		SET status = 'active', assigned_to = COALESCE(assigned_to, $2::uuid),
		    first_response_at = COALESCE(first_response_at, now()), updated_at = now()
		WHERE id = $1::uuid`, ticketID, adminID); err != nil {
		return Message{}, nil, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE conversations SET status = 'human', resolved_at = NULL, updated_at = now()
		WHERE id = $1::uuid`, convID); err != nil {
		return Message{}, nil, err
	}
	msg, err := insertMessageTx(ctx, tx, NewMessage{ConversationID: convID, Role: "agent", Content: content})
	if err != nil {
		return Message{}, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Message{}, nil, err
	}
	ticket, err := s.GetTicketByID(ctx, ticketID)
	if err != nil {
		return Message{}, nil, fmt.Errorf("reload ticket: %w", err)
	}
	return msg, ticket, nil
}

// ResolveTicket closes the handoff ticket and the conversation, adding a system notice once.
func (s *Repository) ResolveTicket(ctx context.Context, ticketID, adminID, notice string) (*HandoffTicket, error) {
	tx, err := s.db.Pool().Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	var convID, status string
	err = tx.QueryRow(ctx, `SELECT conversation_id::text, status FROM handoff_tickets WHERE id = $1::uuid FOR UPDATE`, ticketID).Scan(&convID, &status)
	if err != nil {
		if database.IsNoRows(err) {
			return nil, apperr.ErrNotFound
		}
		return nil, err
	}
	if status == "resolved" {
		_ = tx.Rollback(ctx)
		return s.GetTicketByID(ctx, ticketID)
	}
	if _, err := tx.Exec(ctx, `
		UPDATE handoff_tickets
		SET status = 'resolved', assigned_to = COALESCE(assigned_to, $2::uuid), resolved_at = now(), updated_at = now()
		WHERE id = $1::uuid`, ticketID, adminID); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE conversations SET status = 'resolved', resolved_at = now(), updated_at = now()
		WHERE id = $1::uuid`, convID); err != nil {
		return nil, err
	}
	if _, err := insertMessageTx(ctx, tx, NewMessage{ConversationID: convID, Role: "system", Content: notice}); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return s.GetTicketByID(ctx, ticketID)
}
