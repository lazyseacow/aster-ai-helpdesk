package knowledge

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"aster-ai-helpdesk/internal/platform/database"
)

// Outbox operations for the FAQ vector index.
const (
	FAQOutboxUpsert = "upsert"
	FAQOutboxDelete = "delete"
)

// FAQOutboxItem is one pending vector sync task.
type FAQOutboxItem struct {
	FAQID     string
	Op        string
	Revision  int64
	Attempts  int
	LastError string
}

// FAQSyncStats summarises the pending vector sync queue (for health reporting).
type FAQSyncStats struct {
	Pending       int
	Failing       int
	LastError     string
	OldestSeconds float64
}

// enqueueFAQOutboxTx upserts the pending sync task inside the caller's FAQ
// transaction, so a committed FAQ change can never lose its vector sync work.
// Coalescing keeps one row per FAQ; revision increases so a completion for an
// older revision cannot drop a newer write.
func enqueueFAQOutboxTx(ctx context.Context, tx pgx.Tx, faqID, op string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO faq_vector_outbox (faq_id, op, revision, attempts, next_retry_at, last_error, created_at, updated_at)
		VALUES ($1::uuid, $2, 1, 0, now(), '', now(), now())
		ON CONFLICT (faq_id) DO UPDATE SET
			op = EXCLUDED.op,
			revision = faq_vector_outbox.revision + 1,
			attempts = 0,
			next_retry_at = now(),
			last_error = '',
			updated_at = now()`, faqID, op)
	return err
}

// EnqueueFAQOutbox schedules a vector sync task outside an FAQ mutation
// (used by reconciliation to repair drift).
func (s *Repository) EnqueueFAQOutbox(ctx context.Context, faqID, op string) error {
	_, err := s.db.Pool(ctx).Exec(ctx, `
		INSERT INTO faq_vector_outbox (faq_id, op, revision, attempts, next_retry_at, last_error, created_at, updated_at)
		VALUES ($1::uuid, $2, 1, 0, now(), '', now(), now())
		ON CONFLICT (faq_id) DO UPDATE SET
			op = EXCLUDED.op,
			revision = faq_vector_outbox.revision + 1,
			attempts = 0,
			next_retry_at = now(),
			last_error = '',
			updated_at = now()`, faqID, op)
	return err
}

func (s *Repository) GetFAQOutboxItem(ctx context.Context, faqID string) (FAQOutboxItem, bool, error) {
	var it FAQOutboxItem
	err := s.db.Pool(ctx).QueryRow(ctx, `
		SELECT faq_id::text, op, revision, attempts, last_error
		FROM faq_vector_outbox WHERE faq_id = $1::uuid`, faqID).
		Scan(&it.FAQID, &it.Op, &it.Revision, &it.Attempts, &it.LastError)
	if err != nil {
		if database.IsNoRows(err) {
			return FAQOutboxItem{}, false, nil
		}
		return FAQOutboxItem{}, false, err
	}
	return it, true, nil
}

// ListDueFAQOutbox returns pending sync tasks whose retry time has arrived.
func (s *Repository) ListDueFAQOutbox(ctx context.Context, limit int) ([]FAQOutboxItem, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.Pool(ctx).Query(ctx, `
		SELECT faq_id::text, op, revision, attempts, last_error
		FROM faq_vector_outbox
		WHERE next_retry_at <= now()
		ORDER BY next_retry_at ASC
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]FAQOutboxItem, 0, limit)
	for rows.Next() {
		var it FAQOutboxItem
		if err := rows.Scan(&it.FAQID, &it.Op, &it.Revision, &it.Attempts, &it.LastError); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// CompleteFAQOutbox removes the task only when it is still the same revision,
// so a newer write enqueued while the task was being processed is never lost.
func (s *Repository) CompleteFAQOutbox(ctx context.Context, faqID string, revision int64) (bool, error) {
	tag, err := s.db.Pool(ctx).Exec(ctx, `DELETE FROM faq_vector_outbox WHERE faq_id = $1::uuid AND revision = $2`, faqID, revision)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// FailFAQOutbox records a failed attempt and schedules the next retry.
func (s *Repository) FailFAQOutbox(ctx context.Context, faqID string, revision int64, errMsg string, retryAfter time.Duration) error {
	if len(errMsg) > 500 {
		errMsg = errMsg[:500]
	}
	_, err := s.db.Pool(ctx).Exec(ctx, `
		UPDATE faq_vector_outbox
		SET attempts = attempts + 1, next_retry_at = $4, last_error = $3, updated_at = now()
		WHERE faq_id = $1::uuid AND revision = $2`,
		faqID, revision, errMsg, time.Now().Add(retryAfter))
	return err
}

// FAQOutboxStats summarises the sync queue: total pending tasks, tasks that
// have failed at least once, and the most recent error message.
func (s *Repository) FAQOutboxStats(ctx context.Context) (FAQSyncStats, error) {
	var st FAQSyncStats
	err := s.db.System(ctx).QueryRow(ctx, `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE attempts > 0),
		       COALESCE((SELECT last_error FROM faq_vector_outbox WHERE last_error <> '' ORDER BY updated_at DESC LIMIT 1), ''),
		       COALESCE(EXTRACT(EPOCH FROM now() - MIN(created_at)), 0)
		FROM faq_vector_outbox`).Scan(&st.Pending, &st.Failing, &st.LastError, &st.OldestSeconds)
	return st, err
}

// SnapshotFAQOutbox captures the current outbox revisions so a full reindex can
// clear only the tasks its snapshot actually covered.
func (s *Repository) SnapshotFAQOutbox(ctx context.Context) (map[string]int64, error) {
	rows, err := s.db.Pool(ctx).Query(ctx, `SELECT faq_id::text, revision FROM faq_vector_outbox`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]int64)
	for rows.Next() {
		var id string
		var rev int64
		if err := rows.Scan(&id, &rev); err != nil {
			return nil, err
		}
		out[id] = rev
	}
	return out, rows.Err()
}

// CompleteFAQOutboxSnapshot clears outbox tasks whose revision has not advanced
// since the snapshot was taken.
func (s *Repository) CompleteFAQOutboxSnapshot(ctx context.Context, snapshot map[string]int64) error {
	if len(snapshot) == 0 {
		return nil
	}
	tx, err := s.db.Pool(ctx).Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	for id, rev := range snapshot {
		if _, err := tx.Exec(ctx, `DELETE FROM faq_vector_outbox WHERE faq_id = $1::uuid AND revision = $2`, id, rev); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// GetFAQIndexFingerprint returns the stored embedding pipeline fingerprint, or
// an empty string when no index has been recorded yet.
func (s *Repository) GetFAQIndexFingerprint(ctx context.Context) (string, error) {
	var fp string
	err := s.db.Pool(ctx).QueryRow(ctx, `SELECT fingerprint FROM faq_index_state WHERE id = 1`).Scan(&fp)
	if err != nil {
		if database.IsNoRows(err) {
			return "", nil
		}
		return "", err
	}
	return fp, nil
}

func (s *Repository) SetFAQIndexFingerprint(ctx context.Context, fp string) error {
	_, err := s.db.Pool(ctx).Exec(ctx, `
		INSERT INTO faq_index_state (id, fingerprint, updated_at) VALUES (1, $1, now())
		ON CONFLICT (workspace_id, id) DO UPDATE SET fingerprint = EXCLUDED.fingerprint, updated_at = now()`, fp)
	return err
}
