package knowledge

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/database"
)

type FAQRevision struct {
	ID               string     `json:"id"`
	FAQID            string     `json:"faq_id,omitempty"`
	Version          int        `json:"version"`
	Question         string     `json:"question"`
	Answer           string     `json:"answer"`
	Category         string     `json:"category"`
	Keywords         []string   `json:"keywords"`
	SimilarQuestions []string   `json:"similar_questions"`
	IsActive         bool       `json:"is_active"`
	SourceURL        string     `json:"source_url,omitempty"`
	ValidUntil       *time.Time `json:"valid_until,omitempty"`
	Status           string     `json:"status"`
	Note             string     `json:"note"`
	CreatedBy        string     `json:"created_by,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	PublishedAt      *time.Time `json:"published_at,omitempty"`
}

const revisionCols = `r.id::text, COALESCE(r.faq_id::text, ''), r.version, r.question, r.answer,
	r.category, r.keywords, r.similar_questions, r.is_active, COALESCE(r.source_url, ''), r.valid_until, r.status, r.note,
	COALESCE(r.created_by::text, ''), r.created_at, r.published_at`

const revisionReturningCols = `id::text, COALESCE(faq_id::text, ''), version, question, answer,
	category, keywords, similar_questions, is_active, COALESCE(source_url, ''), valid_until, status, note,
	COALESCE(created_by::text, ''), created_at, published_at`

func scanRevision(row interface{ Scan(...any) error }) (FAQRevision, error) {
	var r FAQRevision
	err := row.Scan(&r.ID, &r.FAQID, &r.Version, &r.Question, &r.Answer, &r.Category, &r.Keywords,
		&r.SimilarQuestions, &r.IsActive, &r.SourceURL, &r.ValidUntil, &r.Status, &r.Note, &r.CreatedBy, &r.CreatedAt, &r.PublishedAt)
	if r.Keywords == nil {
		r.Keywords = []string{}
	}
	if r.SimilarQuestions == nil {
		r.SimilarQuestions = []string{}
	}
	return r, err
}

func insertPublishedRevisionTx(ctx context.Context, tx pgx.Tx, f FAQ, note, actorID string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO faq_revisions (faq_id, version, question, answer, category, keywords,
			similar_questions, is_active, source_url, valid_until, status, note, created_by, published_by, published_at)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'published', $11,
			NULLIF($12, '')::uuid, NULLIF($12, '')::uuid, now())`,
		f.ID, f.Version, f.Question, f.Answer, f.Category, f.Keywords, f.SimilarQuestions, f.IsActive,
		f.SourceURL, f.ValidUntil, note, actorID)
	return err
}

// CreateDraftRevision stores an editable snapshot. Existing published FAQs are
// untouched until PublishRevision runs, so retrieval always sees approved data.
func (s *Repository) CreateDraftRevision(ctx context.Context, f FAQ, actorID, note string) (FAQRevision, error) {
	version := 1
	if f.ID != "" {
		var current int
		err := s.db.Pool(ctx).QueryRow(ctx, `SELECT version FROM faqs WHERE id = $1::uuid`, f.ID).Scan(&current)
		if err != nil {
			if database.IsNoRows(err) {
				return FAQRevision{}, apperr.ErrNotFound
			}
			return FAQRevision{}, err
		}
		version = current + 1
	}
	row := s.db.Pool(ctx).QueryRow(ctx, `
		INSERT INTO faq_revisions (faq_id, version, question, answer, category, keywords,
			similar_questions, is_active, source_url, valid_until, status, note, created_by)
		VALUES (NULLIF($1, '')::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'draft', $11, NULLIF($12, '')::uuid)
		RETURNING `+revisionReturningCols,
		f.ID, version, f.Question, f.Answer, f.Category, f.Keywords, f.SimilarQuestions, f.IsActive,
		f.SourceURL, f.ValidUntil, note, actorID)
	return scanRevision(row)
}

func (s *Repository) ListRevisions(ctx context.Context, faqID, status string) ([]FAQRevision, error) {
	query := `SELECT ` + revisionCols + ` FROM faq_revisions r`
	args := []any{}
	conds := []string{}
	if faqID != "" {
		args = append(args, faqID)
		conds = append(conds, fmt.Sprintf("r.faq_id = $%d::uuid", len(args)))
	}
	if status != "" {
		args = append(args, status)
		conds = append(conds, fmt.Sprintf("r.status = $%d", len(args)))
	}
	if len(conds) > 0 {
		query += " WHERE " + strings.Join(conds, " AND ")
	}
	query += ` ORDER BY r.created_at DESC LIMIT 500`
	rows, err := s.db.Pool(ctx).Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]FAQRevision, 0)
	for rows.Next() {
		r, err := scanRevision(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PublishRevision applies a draft to the live FAQ table and enqueues its vector
// sync in the same transaction. A draft for a new FAQ creates the live row.
func (s *Repository) PublishRevision(ctx context.Context, revisionID, actorID string) (FAQRevision, FAQ, error) {
	tx, err := s.db.Pool(ctx).Begin(ctx)
	if err != nil {
		return FAQRevision{}, FAQ{}, err
	}
	defer tx.Rollback(ctx)
	rev, err := scanRevision(tx.QueryRow(ctx, `SELECT `+revisionCols+` FROM faq_revisions r WHERE r.id = $1::uuid FOR UPDATE`, revisionID))
	if err != nil {
		if database.IsNoRows(err) {
			return FAQRevision{}, FAQ{}, apperr.ErrNotFound
		}
		return FAQRevision{}, FAQ{}, err
	}
	if rev.Status != "draft" {
		return FAQRevision{}, FAQ{}, &apperr.ValidationError{Msg: "只有草稿可以发布"}
	}
	var live FAQ
	if rev.FAQID == "" {
		live, err = scanFAQ(tx.QueryRow(ctx, `
			INSERT INTO faqs (question, answer, category, keywords, similar_questions, is_active, source_url, valid_until)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8) RETURNING `+faqCols,
			rev.Question, rev.Answer, rev.Category, rev.Keywords, rev.SimilarQuestions, rev.IsActive, rev.SourceURL, rev.ValidUntil))
	} else {
		live, err = scanFAQ(tx.QueryRow(ctx, `
			UPDATE faqs SET question = $2, answer = $3, category = $4, keywords = $5,
				similar_questions = $6, is_active = $7, source_url = $8, valid_until = $9,
				version = version + 1, updated_at = now()
			WHERE id = $1::uuid RETURNING `+faqCols,
			rev.FAQID, rev.Question, rev.Answer, rev.Category, rev.Keywords, rev.SimilarQuestions, rev.IsActive, rev.SourceURL, rev.ValidUntil))
	}
	if err != nil {
		if database.IsNoRows(err) {
			return FAQRevision{}, FAQ{}, apperr.ErrNotFound
		}
		return FAQRevision{}, FAQ{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE faq_revisions SET status = 'archived' WHERE faq_id = $1::uuid AND status = 'published'`, live.ID); err != nil {
		return FAQRevision{}, FAQ{}, err
	}
	// Sync the draft row's version with the live row; drafts may be created in
	// parallel, so the live row remains the source of truth for version numbers.
	_, err = tx.Exec(ctx, `
		UPDATE faq_revisions SET faq_id = $1::uuid, version = $2, status = 'published',
			published_by = NULLIF($3, '')::uuid, published_at = now()
		WHERE id = $4::uuid`, live.ID, live.Version, actorID, revisionID)
	if err != nil {
		return FAQRevision{}, FAQ{}, err
	}
	if err := enqueueFAQOutboxTx(ctx, tx, live.ID, FAQOutboxUpsert); err != nil {
		return FAQRevision{}, FAQ{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return FAQRevision{}, FAQ{}, err
	}
	rev.FAQID, rev.Version, rev.Status = live.ID, live.Version, "published"
	return rev, live, nil
}

// RollbackSnapshot creates a new published version from an older snapshot and
// re-applies it to the live FAQ. The old version is never deleted.
func (s *Repository) RollbackSnapshot(ctx context.Context, faqID string, version int, actorID string) (FAQRevision, error) {
	tx, err := s.db.Pool(ctx).Begin(ctx)
	if err != nil {
		return FAQRevision{}, err
	}
	defer tx.Rollback(ctx)
	old, err := scanRevision(tx.QueryRow(ctx, `SELECT `+revisionCols+` FROM faq_revisions r
		WHERE r.faq_id = $1::uuid AND r.version = $2 AND r.status IN ('published', 'archived')
		ORDER BY r.created_at DESC LIMIT 1`, faqID, version))
	if err != nil {
		if database.IsNoRows(err) {
			return FAQRevision{}, apperr.ErrNotFound
		}
		return FAQRevision{}, err
	}
	live, err := scanFAQ(tx.QueryRow(ctx, `
		UPDATE faqs SET question = $2, answer = $3, category = $4, keywords = $5,
			similar_questions = $6, is_active = $7, source_url = $8, valid_until = $9,
			version = version + 1, updated_at = now()
		WHERE id = $1::uuid RETURNING `+faqCols,
		faqID, old.Question, old.Answer, old.Category, old.Keywords, old.SimilarQuestions, old.IsActive, old.SourceURL, old.ValidUntil))
	if err != nil {
		if database.IsNoRows(err) {
			return FAQRevision{}, apperr.ErrNotFound
		}
		return FAQRevision{}, err
	}
	if _, err := tx.Exec(ctx, `UPDATE faq_revisions SET status = 'archived' WHERE faq_id = $1::uuid AND status = 'published'`, faqID); err != nil {
		return FAQRevision{}, err
	}
	note := fmt.Sprintf("回滚到版本 %d", version)
	row := tx.QueryRow(ctx, `
		INSERT INTO faq_revisions (faq_id, version, question, answer, category, keywords,
			similar_questions, is_active, source_url, valid_until, status, note, created_by, published_by, published_at)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'published', $11,
			NULLIF($12, '')::uuid, NULLIF($12, '')::uuid, now())
		RETURNING `+revisionReturningCols,
		live.ID, live.Version, live.Question, live.Answer, live.Category, live.Keywords,
		live.SimilarQuestions, live.IsActive, live.SourceURL, live.ValidUntil, note, actorID)
	newRev, err := scanRevision(row)
	if err != nil {
		return FAQRevision{}, err
	}
	if err := enqueueFAQOutboxTx(ctx, tx, live.ID, FAQOutboxUpsert); err != nil {
		return FAQRevision{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return FAQRevision{}, err
	}
	return newRev, nil
}
