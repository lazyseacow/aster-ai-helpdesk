package knowledge

import (
	"context"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"

	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/database"
)

const documentCols = `id::text, group_id::text, version, title, source_type, source_url, raw_content,
	category, chunk_size, chunk_overlap, valid_until, status, note, COALESCE(created_by::text, ''),
	created_at, updated_at, published_at`

const chunkCols = `id::text, document_id::text, ordinal, heading, content, char_count,
	COALESCE(faq_id::text, ''), created_at`

type rowsQuerier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

func scanDocument(row interface{ Scan(...any) error }) (KnowledgeDocument, error) {
	var d KnowledgeDocument
	err := row.Scan(&d.ID, &d.GroupID, &d.Version, &d.Title, &d.SourceType, &d.SourceURL, &d.RawContent,
		&d.Category, &d.ChunkSize, &d.ChunkOverlap, &d.ValidUntil, &d.Status, &d.Note, &d.CreatedBy,
		&d.CreatedAt, &d.UpdatedAt, &d.PublishedAt)
	return d, err
}

func scanChunk(row interface{ Scan(...any) error }) (KnowledgeChunk, error) {
	var c KnowledgeChunk
	err := row.Scan(&c.ID, &c.DocumentID, &c.Ordinal, &c.Heading, &c.Content, &c.CharCount, &c.FAQID, &c.CreatedAt)
	return c, err
}

func loadDocumentChunks(ctx context.Context, q rowsQuerier, documentID string) ([]KnowledgeChunk, error) {
	rows, err := q.Query(ctx, `SELECT `+chunkCols+` FROM knowledge_chunks
		WHERE document_id = $1::uuid ORDER BY ordinal ASC`, documentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]KnowledgeChunk, 0, 8)
	for rows.Next() {
		c, err := scanChunk(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func insertDocumentChunks(ctx context.Context, tx pgx.Tx, documentID string, drafts []chunkDraft) ([]KnowledgeChunk, error) {
	out := make([]KnowledgeChunk, 0, len(drafts))
	for i, draft := range drafts {
		c, err := scanChunk(tx.QueryRow(ctx, `
			INSERT INTO knowledge_chunks (document_id, ordinal, heading, content, char_count)
			VALUES ($1::uuid, $2, $3, $4, $5)
			RETURNING `+chunkCols,
			documentID, i, draft.Heading, draft.Content, draft.CharCount))
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, nil
}

func (r *Repository) CreateDocument(ctx context.Context, d KnowledgeDocument, drafts []chunkDraft) (KnowledgeDocument, []KnowledgeChunk, error) {
	tx, err := r.db.Pool(ctx).Begin(ctx)
	if err != nil {
		return KnowledgeDocument{}, nil, err
	}
	defer tx.Rollback(ctx)
	var actor any
	if d.CreatedBy != "" {
		actor = d.CreatedBy
	}
	err = tx.QueryRow(ctx, `
		INSERT INTO knowledge_documents (id, group_id, version, title, source_type, source_url,
			raw_content, category, chunk_size, chunk_overlap, valid_until, status, note, created_by)
		VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7, $8, $9, $10, $11, 'draft', $12, $13::uuid)
		RETURNING created_at, updated_at`,
		d.ID, d.GroupID, d.Version, d.Title, d.SourceType, d.SourceURL, d.RawContent, d.Category,
		d.ChunkSize, d.ChunkOverlap, d.ValidUntil, d.Note, actor).Scan(&d.CreatedAt, &d.UpdatedAt)
	if err != nil {
		if database.IsUniqueViolation(err) {
			return KnowledgeDocument{}, nil, apperr.ErrConflict
		}
		return KnowledgeDocument{}, nil, err
	}
	d.Status = "draft"
	chunks, err := insertDocumentChunks(ctx, tx, d.ID, drafts)
	if err != nil {
		return KnowledgeDocument{}, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return KnowledgeDocument{}, nil, err
	}
	d.Chunks = chunks
	return d, chunks, nil
}

func (r *Repository) UpdateDraftDocument(ctx context.Context, d KnowledgeDocument, drafts []chunkDraft) (KnowledgeDocument, []KnowledgeChunk, error) {
	tx, err := r.db.Pool(ctx).Begin(ctx)
	if err != nil {
		return KnowledgeDocument{}, nil, err
	}
	defer tx.Rollback(ctx)
	var status string
	err = tx.QueryRow(ctx, `SELECT status FROM knowledge_documents WHERE id = $1::uuid FOR UPDATE`, d.ID).Scan(&status)
	if err != nil {
		if database.IsNoRows(err) {
			return KnowledgeDocument{}, nil, apperr.ErrNotFound
		}
		return KnowledgeDocument{}, nil, err
	}
	if status != "draft" {
		return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: "只有草稿文档可以编辑；已发布文档请先创建新版本"}
	}
	err = tx.QueryRow(ctx, `
		UPDATE knowledge_documents SET title = $2, source_type = $3, source_url = $4, raw_content = $5,
			category = $6, chunk_size = $7, chunk_overlap = $8, valid_until = $9, note = $10, updated_at = now()
		WHERE id = $1::uuid RETURNING updated_at`,
		d.ID, d.Title, d.SourceType, d.SourceURL, d.RawContent, d.Category, d.ChunkSize,
		d.ChunkOverlap, d.ValidUntil, d.Note).Scan(&d.UpdatedAt)
	if err != nil {
		return KnowledgeDocument{}, nil, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM knowledge_chunks WHERE document_id = $1::uuid`, d.ID); err != nil {
		return KnowledgeDocument{}, nil, err
	}
	chunks, err := insertDocumentChunks(ctx, tx, d.ID, drafts)
	if err != nil {
		return KnowledgeDocument{}, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return KnowledgeDocument{}, nil, err
	}
	d.Status = "draft"
	d.Chunks = chunks
	return d, chunks, nil
}

func (r *Repository) GetDocument(ctx context.Context, id string) (KnowledgeDocument, []KnowledgeChunk, error) {
	d, err := scanDocument(r.db.Pool(ctx).QueryRow(ctx, `SELECT `+documentCols+` FROM knowledge_documents WHERE id = $1::uuid`, id))
	if err != nil {
		if database.IsNoRows(err) {
			return d, nil, apperr.ErrNotFound
		}
		return d, nil, err
	}
	chunks, err := loadDocumentChunks(ctx, r.db.Pool(ctx), id)
	if err != nil {
		return d, nil, err
	}
	d.Chunks = chunks
	return d, chunks, nil
}

func (r *Repository) ListDocuments(ctx context.Context) ([]KnowledgeDocument, error) {
	rows, err := r.db.Pool(ctx).Query(ctx, `SELECT `+documentCols+` FROM knowledge_documents ORDER BY updated_at DESC, version DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]KnowledgeDocument, 0, 16)
	for rows.Next() {
		d, err := scanDocument(rows)
		if err != nil {
			return nil, err
		}
		// Lists do not return potentially large raw source text.
		d.RawContent = ""
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *Repository) NextDocumentVersion(ctx context.Context, groupID string) (int, error) {
	var version int
	err := r.db.Pool(ctx).QueryRow(ctx, `
		SELECT COALESCE(MAX(version), 0) + 1 FROM knowledge_documents WHERE group_id = $1::uuid`, groupID).Scan(&version)
	return version, err
}

func documentChunkQuestion(title, heading string, ordinal int) string {
	q := title
	if heading != "" {
		q += " · " + heading
	} else {
		q += fmt.Sprintf(" · 第 %d 段", ordinal+1)
	}
	r := []rune(q)
	if len(r) > 200 {
		return string(r[:200])
	}
	return q
}

// PublishDocument atomically archives older published versions in the same
// source group, disables their FAQs, creates FAQ-backed retrieval units for
// the draft chunks, and marks the new document version live.
func (r *Repository) PublishDocument(ctx context.Context, id, actorID string) (KnowledgeDocument, []FAQ, error) {
	tx, err := r.db.Pool(ctx).Begin(ctx)
	if err != nil {
		return KnowledgeDocument{}, nil, err
	}
	defer tx.Rollback(ctx)
	d, err := scanDocument(tx.QueryRow(ctx, `SELECT `+documentCols+` FROM knowledge_documents WHERE id = $1::uuid FOR UPDATE`, id))
	if err != nil {
		if database.IsNoRows(err) {
			return KnowledgeDocument{}, nil, apperr.ErrNotFound
		}
		return KnowledgeDocument{}, nil, err
	}
	if d.Status != "draft" {
		return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: "只有草稿文档可以发布"}
	}
	if d.ValidUntil != nil && !d.ValidUntil.After(time.Now()) {
		return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: "文档有效期已过，不能发布；请延长或清空有效期"}
	}
	chunks, err := loadDocumentChunks(ctx, tx, id)
	if err != nil {
		return KnowledgeDocument{}, nil, err
	}
	if len(chunks) == 0 {
		return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: "文档没有可发布的分块"}
	}

	oldFAQRows, err := tx.Query(ctx, `
		SELECT f.id::text FROM faqs f
		JOIN knowledge_documents oldd ON oldd.id = f.document_id
		WHERE oldd.group_id = $1::uuid AND oldd.id <> $2::uuid
		  AND oldd.status = 'published' AND f.is_active = TRUE
		FOR UPDATE OF f`, d.GroupID, d.ID)
	if err != nil {
		return KnowledgeDocument{}, nil, err
	}
	oldFAQIDs := make([]string, 0, 8)
	for oldFAQRows.Next() {
		var oldID string
		if err := oldFAQRows.Scan(&oldID); err != nil {
			oldFAQRows.Close()
			return KnowledgeDocument{}, nil, err
		}
		oldFAQIDs = append(oldFAQIDs, oldID)
	}
	oldFAQRows.Close()
	if err := oldFAQRows.Err(); err != nil {
		return KnowledgeDocument{}, nil, err
	}
	for _, oldID := range oldFAQIDs {
		if _, err := tx.Exec(ctx, `UPDATE faqs SET is_active = FALSE, version = version + 1, updated_at = now() WHERE id = $1::uuid`, oldID); err != nil {
			return KnowledgeDocument{}, nil, err
		}
		if err := enqueueFAQOutboxTx(ctx, tx, oldID, FAQOutboxUpsert); err != nil {
			return KnowledgeDocument{}, nil, err
		}
	}
	if _, err := tx.Exec(ctx, `
		UPDATE knowledge_documents SET status = 'archived', updated_at = now()
		WHERE group_id = $1::uuid AND id <> $2::uuid AND status = 'published'`, d.GroupID, d.ID); err != nil {
		return KnowledgeDocument{}, nil, err
	}

	faqs := make([]FAQ, 0, len(chunks))
	for i := range chunks {
		ch := &chunks[i]
		if utf8.RuneCountInString(ch.Content) < 10 {
			continue
		}
		q := documentChunkQuestion(d.Title, ch.Heading, ch.Ordinal)
		f, err := scanFAQ(tx.QueryRow(ctx, `
			INSERT INTO faqs (question, answer, category, keywords, similar_questions, is_active,
				source_url, valid_until, document_id, chunk_id, source_title)
			VALUES ($1, $2, $3, '{}'::text[], '{}'::text[], TRUE, $4, $5, $6::uuid, $7::uuid, $8)
			RETURNING `+faqCols,
			q, ch.Content, d.Category, d.SourceURL, d.ValidUntil, d.ID, ch.ID, d.Title))
		if err != nil {
			return KnowledgeDocument{}, nil, fmt.Errorf("create document chunk faq: %w", err)
		}
		if err := insertPublishedRevisionTx(ctx, tx, f, "文档发布", actorID); err != nil {
			return KnowledgeDocument{}, nil, err
		}
		if err := enqueueFAQOutboxTx(ctx, tx, f.ID, FAQOutboxUpsert); err != nil {
			return KnowledgeDocument{}, nil, err
		}
		if _, err := tx.Exec(ctx, `UPDATE knowledge_chunks SET faq_id = $1::uuid WHERE id = $2::uuid`, f.ID, ch.ID); err != nil {
			return KnowledgeDocument{}, nil, err
		}
		ch.FAQID = f.ID
		faqs = append(faqs, f)
	}
	if len(faqs) == 0 {
		return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: "没有长度至少 10 个字符的分块，无法发布"}
	}
	if err := tx.QueryRow(ctx, `
		UPDATE knowledge_documents SET status = 'published', published_at = now(), updated_at = now()
		WHERE id = $1::uuid RETURNING updated_at, published_at`, d.ID).Scan(&d.UpdatedAt, &d.PublishedAt); err != nil {
		return KnowledgeDocument{}, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return KnowledgeDocument{}, nil, err
	}
	d.Status = "published"
	d.Chunks = chunks
	return d, faqs, nil
}

// DeleteDocument removes a source document and its generated FAQ retrieval
// units (their historical revisions keep content snapshots). Each removed FAQ
// gets a vector delete outbox task so stale Qdrant points cannot survive.
func (r *Repository) DeleteDocument(ctx context.Context, id string) ([]string, error) {
	tx, err := r.db.Pool(ctx).Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT TRUE FROM knowledge_documents WHERE id = $1::uuid FOR UPDATE`, id).Scan(&exists); err != nil {
		if database.IsNoRows(err) {
			return nil, apperr.ErrNotFound
		}
		return nil, err
	}
	rows, err := tx.Query(ctx, `SELECT id::text FROM faqs WHERE document_id = $1::uuid FOR UPDATE`, id)
	if err != nil {
		return nil, err
	}
	faqIDs := make([]string, 0, 8)
	for rows.Next() {
		var fid string
		if err := rows.Scan(&fid); err != nil {
			rows.Close()
			return nil, err
		}
		faqIDs = append(faqIDs, fid)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for _, fid := range faqIDs {
		if _, err := tx.Exec(ctx, `DELETE FROM faqs WHERE id = $1::uuid`, fid); err != nil {
			return nil, err
		}
		if err := enqueueFAQOutboxTx(ctx, tx, fid, FAQOutboxDelete); err != nil {
			return nil, err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM knowledge_documents WHERE id = $1::uuid`, id); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return faqIDs, nil
}
