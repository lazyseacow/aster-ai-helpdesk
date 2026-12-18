package conversation

import (
	"context"
	"time"
)

type PurgeResult struct {
	Eligible int `json:"eligible"`
	Deleted  int `json:"deleted"`
	Held     int `json:"held"`
}

// PurgeResolvedBefore deletes at most one batch of resolved conversations older
// than cutoff. Active/human sessions and legal-hold conversations are never
// touched; the webhook cleanup trigger and FK cascades handle dependent rows.
func (s *Repository) PurgeResolvedBefore(ctx context.Context, cutoff time.Time, batch int, dryRun bool) (PurgeResult, error) {
	if batch <= 0 || batch > 5000 {
		batch = 500
	}
	var res PurgeResult
	err := s.db.Pool(ctx).QueryRow(ctx, `
		SELECT COUNT(*) FILTER (WHERE legal_hold = FALSE), COUNT(*) FILTER (WHERE legal_hold = TRUE)
		FROM conversations
		WHERE status = 'resolved' AND COALESCE(resolved_at, updated_at) < $1`, cutoff).
		Scan(&res.Eligible, &res.Held)
	if err != nil || dryRun {
		return res, err
	}
	err = s.db.Pool(ctx).QueryRow(ctx, `
		WITH eligible AS (
			SELECT id FROM conversations
			WHERE status = 'resolved' AND COALESCE(resolved_at, updated_at) < $1 AND legal_hold = FALSE
			ORDER BY id LIMIT $2
		), deleted AS (
			DELETE FROM conversations c USING eligible e WHERE c.id = e.id RETURNING 1
		)
		SELECT COUNT(*) FROM deleted`, cutoff, batch).Scan(&res.Deleted)
	return res, err
}

// SetLegalHold is also used by the operator CLI; HTTP callers go through the
// admin handler and its settings:manage + audit wrapper.
func (s *Repository) SetLegalHoldByID(ctx context.Context, id string, held bool, reason string) (Conversation, error) {
	return s.SetLegalHold(ctx, id, held, reason)
}
