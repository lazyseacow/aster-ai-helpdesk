package audit

import (
	"context"
	"time"
)

type PurgeResult struct {
	Eligible int `json:"eligible"`
	Deleted  int `json:"deleted"`
	Held     int `json:"held"`
}

// PurgeBefore removes at most one batch of non-held audit logs older than
// cutoff. RLS scopes the operation to the workspace in ctx.
func (s *Repository) PurgeBefore(ctx context.Context, cutoff time.Time, batch int, dryRun bool) (PurgeResult, error) {
	if batch <= 0 || batch > 5000 {
		batch = 500
	}
	var res PurgeResult
	err := s.db.Pool(ctx).QueryRow(ctx, `
		SELECT COUNT(*) FILTER (WHERE legal_hold = FALSE), COUNT(*) FILTER (WHERE legal_hold = TRUE)
		FROM audit_logs WHERE created_at < $1`, cutoff).Scan(&res.Eligible, &res.Held)
	if err != nil || dryRun {
		return res, err
	}
	err = s.db.Pool(ctx).QueryRow(ctx, `
		WITH eligible AS (
			SELECT id FROM audit_logs WHERE created_at < $1 AND legal_hold = FALSE ORDER BY id LIMIT $2
		), deleted AS (
			DELETE FROM audit_logs a USING eligible e WHERE a.id = e.id RETURNING 1
		)
		SELECT COUNT(*) FROM deleted`, cutoff, batch).Scan(&res.Deleted)
	return res, err
}
