package knowledge

import (
	"context"
	"fmt"

	"aster-support/internal/platform/apperr"
	"aster-support/internal/platform/database"
)

type Repository struct {
	db *database.DB
}

func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

const faqCols = `id::text, question, answer, category, keywords, similar_questions, is_active, created_at, updated_at`

func scanFAQ(row interface{ Scan(...any) error }) (FAQ, error) {
	var f FAQ
	err := row.Scan(&f.ID, &f.Question, &f.Answer, &f.Category, &f.Keywords, &f.SimilarQuestions, &f.IsActive, &f.CreatedAt, &f.UpdatedAt)
	if f.Keywords == nil {
		f.Keywords = []string{}
	}
	if f.SimilarQuestions == nil {
		f.SimilarQuestions = []string{}
	}
	return f, err
}

func (s *Repository) ListFAQs(ctx context.Context) ([]FAQ, error) {
	rows, err := s.db.Pool().Query(ctx, `SELECT `+faqCols+` FROM faqs
		ORDER BY CASE category WHEN 'refund' THEN 1 WHEN 'order_query' THEN 2 WHEN 'tech_support' THEN 3 ELSE 4 END, created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]FAQ, 0, 20)
	for rows.Next() {
		f, err := scanFAQ(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Repository) ListActiveFAQs(ctx context.Context) ([]FAQ, error) {
	rows, err := s.db.Pool().Query(ctx, `SELECT `+faqCols+` FROM faqs WHERE is_active = TRUE ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]FAQ, 0, 20)
	for rows.Next() {
		f, err := scanFAQ(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Repository) GetFAQ(ctx context.Context, id string) (FAQ, error) {
	row := s.db.Pool().QueryRow(ctx, `SELECT `+faqCols+` FROM faqs WHERE id = $1::uuid`, id)
	f, err := scanFAQ(row)
	if err != nil {
		if database.IsNoRows(err) {
			return f, apperr.ErrNotFound
		}
		return f, err
	}
	return f, nil
}

// CreateFAQ inserts the FAQ and records the pending vector sync task in the
// same transaction: the database row and the outbox are always committed
// together, so a Qdrant failure can never leave an FAQ without a sync job.
func (s *Repository) CreateFAQ(ctx context.Context, f FAQ) (FAQ, error) {
	tx, err := s.db.Pool().Begin(ctx)
	if err != nil {
		return FAQ{}, err
	}
	defer tx.Rollback(ctx)
	row := tx.QueryRow(ctx, `
		INSERT INTO faqs (question, answer, category, keywords, similar_questions, is_active)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING `+faqCols,
		f.Question, f.Answer, f.Category, f.Keywords, f.SimilarQuestions, f.IsActive)
	created, err := scanFAQ(row)
	if err != nil {
		return FAQ{}, fmt.Errorf("create faq: %w", err)
	}
	if err := enqueueFAQOutboxTx(ctx, tx, created.ID, FAQOutboxUpsert); err != nil {
		return FAQ{}, fmt.Errorf("enqueue faq vector sync: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return FAQ{}, err
	}
	return created, nil
}

// UpdateFAQ updates the FAQ and records the pending vector sync task atomically.
func (s *Repository) UpdateFAQ(ctx context.Context, f FAQ) (FAQ, error) {
	tx, err := s.db.Pool().Begin(ctx)
	if err != nil {
		return FAQ{}, err
	}
	defer tx.Rollback(ctx)
	row := tx.QueryRow(ctx, `
		UPDATE faqs SET question = $2, answer = $3, category = $4, keywords = $5,
		       similar_questions = $6, is_active = $7, updated_at = now()
		WHERE id = $1::uuid
		RETURNING `+faqCols,
		f.ID, f.Question, f.Answer, f.Category, f.Keywords, f.SimilarQuestions, f.IsActive)
	updated, err := scanFAQ(row)
	if err != nil {
		if database.IsNoRows(err) {
			return FAQ{}, apperr.ErrNotFound
		}
		return FAQ{}, fmt.Errorf("update faq: %w", err)
	}
	if err := enqueueFAQOutboxTx(ctx, tx, updated.ID, FAQOutboxUpsert); err != nil {
		return FAQ{}, fmt.Errorf("enqueue faq vector sync: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return FAQ{}, err
	}
	return updated, nil
}

// DeleteFAQ deletes the FAQ and leaves a tombstone sync task so a failed
// Qdrant delete is retried until the stale vector is gone.
func (s *Repository) DeleteFAQ(ctx context.Context, id string) error {
	tx, err := s.db.Pool().Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `DELETE FROM faqs WHERE id = $1::uuid`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.ErrNotFound
	}
	if err := enqueueFAQOutboxTx(ctx, tx, id, FAQOutboxDelete); err != nil {
		return fmt.Errorf("enqueue faq vector delete: %w", err)
	}
	return tx.Commit(ctx)
}
