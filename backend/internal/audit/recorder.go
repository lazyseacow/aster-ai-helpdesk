package audit

import (
	"context"
	"log"

	"aster-ai-helpdesk/internal/platform/observability"
)

// Recorder writes audit entries without ever making a business request fail
// because the audit sink is unavailable. The write is still logged loudly.
type Recorder struct{ repo *Repository }

func NewRecorder(repo *Repository) *Recorder { return &Recorder{repo: repo} }

func (r *Recorder) Record(ctx context.Context, e Entry) error {
	if r == nil || r.repo == nil {
		return nil
	}
	if e.RequestID == "" {
		e.RequestID = observability.RequestID(ctx)
	}
	if e.CreatedAt.IsZero() {
		e.CreatedAt = nowUTC()
	}
	if err := r.repo.Insert(ctx, e); err != nil {
		log.Printf("[audit] write failed action=%s: %v", e.Action, err)
		return err
	}
	return nil
}
