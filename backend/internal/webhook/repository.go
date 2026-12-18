package webhook

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/database"
)

type Repository struct{ db *database.DB }

func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

const hookCols = `id::text, name, url, secret, events, is_active, COALESCE(created_by::text, ''), created_at, updated_at`

func scanHook(row interface{ Scan(...any) error }) (Webhook, error) {
	var w Webhook
	err := row.Scan(&w.ID, &w.Name, &w.URL, &w.Secret, &w.Events, &w.IsActive, &w.CreatedBy, &w.CreatedAt, &w.UpdatedAt)
	if w.Events == nil {
		w.Events = []string{}
	}
	return w, err
}

func (s *Repository) List(ctx context.Context) ([]Webhook, error) {
	rows, err := s.db.Pool(ctx).Query(ctx, `SELECT `+hookCols+` FROM webhooks ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Webhook, 0)
	for rows.Next() {
		w, err := scanHook(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (s *Repository) Create(ctx context.Context, w Webhook) (Webhook, error) {
	out, err := scanHook(s.db.Pool(ctx).QueryRow(ctx, `
		INSERT INTO webhooks (name, url, secret, events, is_active, created_by)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, '')::uuid) RETURNING `+hookCols,
		w.Name, w.URL, w.Secret, w.Events, w.IsActive, w.CreatedBy))
	return out, err
}

func (s *Repository) Delete(ctx context.Context, id string) error {
	tag, err := s.db.Pool(ctx).Exec(ctx, `DELETE FROM webhooks WHERE id = $1::uuid`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.ErrNotFound
	}
	return nil
}

// Enqueue creates one delivery per active subscriber. It is called after the
// business transaction commits; failures are written to the delivery row and
// retried by the worker rather than failing the user-facing request.
func (s *Repository) Enqueue(ctx context.Context, eventType string, payload map[string]any) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	rows, err := s.db.Pool(ctx).Query(ctx, `SELECT id FROM webhooks WHERE is_active = TRUE AND $1 = ANY(events)`, eventType)
	if err != nil {
		return err
	}
	ids := make([]string, 0)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	eventID := uuid.NewString()
	for _, id := range ids {
		if _, err := s.db.Pool(ctx).Exec(ctx, `
			INSERT INTO webhook_deliveries (webhook_id, event_id, event_type, payload)
			VALUES ($1::uuid, $2::uuid, $3, $4::jsonb)`, id, eventID, eventType, string(raw)); err != nil {
			return err
		}
	}
	return nil
}

// ClaimDue leases pending deliveries so multiple API replicas can run workers
// without normally delivering the same event concurrently.
func (s *Repository) ClaimDue(ctx context.Context, limit int, lease time.Duration) ([]Delivery, error) {
	if limit <= 0 {
		limit = 20
	}
	tx, err := s.db.Pool(ctx).Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `
		SELECT d.id::text, d.webhook_id::text, d.event_id::text, d.event_type, d.payload, d.status,
			d.attempts, d.next_attempt_at, d.response_status, d.last_error, d.created_at, d.delivered_at,
			w.url, w.secret, w.is_active
		FROM webhook_deliveries d JOIN webhooks w ON w.id = d.webhook_id
		WHERE d.status = 'pending' AND d.next_attempt_at <= now()
		ORDER BY d.next_attempt_at ASC LIMIT $1 FOR UPDATE OF d SKIP LOCKED`, limit)
	if err != nil {
		return nil, err
	}
	out := make([]Delivery, 0, limit)
	for rows.Next() {
		var d Delivery
		var raw []byte
		if err := rows.Scan(&d.ID, &d.WebhookID, &d.EventID, &d.EventType, &raw, &d.Status,
			&d.Attempts, &d.NextAttemptAt, &d.ResponseStatus, &d.LastError, &d.CreatedAt, &d.DeliveredAt,
			&d.WebhookURL, &d.WebhookSecret, &d.IsActive); err != nil {
			rows.Close()
			return nil, err
		}
		_ = json.Unmarshal(raw, &d.Payload)
		out = append(out, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, d := range out {
		if _, err := tx.Exec(ctx, `UPDATE webhook_deliveries SET next_attempt_at = now() + $2 * interval '1 second' WHERE id = $1::uuid`,
			d.ID, int(lease.Seconds())); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return out, nil
}

func (s *Repository) MarkDelivered(ctx context.Context, id string, attempts, status int) error {
	_, err := s.db.Pool(ctx).Exec(ctx, `
		UPDATE webhook_deliveries SET status = 'success', attempts = $2, response_status = $3,
			last_error = '', delivered_at = now() WHERE id = $1::uuid`, id, attempts, status)
	return err
}

func (s *Repository) MarkFailedAttempt(ctx context.Context, id string, attempts, status int, errMsg string, next time.Time, final bool) error {
	state := "pending"
	if final {
		state = "failed"
	}
	if len(errMsg) > 500 {
		errMsg = errMsg[:500]
	}
	_, err := s.db.Pool(ctx).Exec(ctx, `
		UPDATE webhook_deliveries SET status = $5, attempts = $2, response_status = $3,
			last_error = $4, next_attempt_at = $6 WHERE id = $1::uuid`,
		id, attempts, status, errMsg, state, next)
	return err
}

func (s *Repository) ListDeliveries(ctx context.Context, webhookID string, limit int) ([]Delivery, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.Pool(ctx).Query(ctx, `
		SELECT d.id::text, d.webhook_id::text, d.event_id::text, d.event_type, d.payload, d.status,
			d.attempts, d.next_attempt_at, d.response_status, d.last_error, d.created_at, d.delivered_at
		FROM webhook_deliveries d WHERE ($1 = '' OR d.webhook_id = $1::uuid)
		ORDER BY d.created_at DESC LIMIT $2`, webhookID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Delivery, 0)
	for rows.Next() {
		var d Delivery
		var raw []byte
		if err := rows.Scan(&d.ID, &d.WebhookID, &d.EventID, &d.EventType, &raw, &d.Status,
			&d.Attempts, &d.NextAttemptAt, &d.ResponseStatus, &d.LastError, &d.CreatedAt, &d.DeliveredAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(raw, &d.Payload)
		out = append(out, d)
	}
	return out, rows.Err()
}

type QueueStats struct {
	Pending       int
	Retrying      int
	OldestSeconds float64
}

func (s *Repository) QueueStats(ctx context.Context) (QueueStats, error) {
	var st QueueStats
	err := s.db.System(ctx).QueryRow(ctx, `
		SELECT COUNT(*), COUNT(*) FILTER (WHERE attempts > 0),
		       COALESCE(EXTRACT(EPOCH FROM now() - MIN(created_at)), 0)
		FROM webhook_deliveries WHERE status = 'pending'`).
		Scan(&st.Pending, &st.Retrying, &st.OldestSeconds)
	return st, err
}

var _ = fmt.Sprintf
