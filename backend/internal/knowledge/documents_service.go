package knowledge

import (
	"context"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"aster-ai-helpdesk/internal/platform/apperr"
)

const (
	defaultDocumentChunkSize = 600
	defaultDocumentOverlap   = 80
	maxDocumentContentRunes  = 200000
)

func (s *Service) normalizeDocumentInput(ctx context.Context, in DocumentInput) (KnowledgeDocument, []chunkDraft, error) {
	title := strings.TrimSpace(in.Title)
	sourceType := strings.ToLower(strings.TrimSpace(in.SourceType))
	if sourceType == "" {
		sourceType = "text"
	}
	if sourceType != "text" && sourceType != "url" {
		return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: "source_type 应为 text 或 url"}
	}
	sourceURL := strings.TrimSpace(in.SourceURL)
	if sourceURL != "" {
		if _, err := safeDocumentURL(sourceURL, s.fetchAllowPrivate); err != nil {
			return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: err.Error()}
		}
	}
	if sourceType == "url" && sourceURL == "" {
		return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: "网页来源必须填写 source_url"}
	}
	category := strings.TrimSpace(in.Category)
	if category == "" {
		category = "general"
	}
	if !validCategory(category) {
		return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: "分类 key 不合法"}
	}
	chunkSize := in.ChunkSize
	if chunkSize == 0 {
		chunkSize = defaultDocumentChunkSize
	}
	if chunkSize < 100 || chunkSize > 2000 {
		return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: "chunk_size 需在 100–2000 之间"}
	}
	overlap := in.ChunkOverlap
	if overlap == 0 {
		overlap = defaultDocumentOverlap
	}
	if overlap < 0 || overlap >= chunkSize {
		return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: "chunk_overlap 需为非负且小于 chunk_size"}
	}
	note := strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(note) > 200 {
		return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: "文档备注不能超过 200 个字符"}
	}
	raw := strings.TrimSpace(in.Content)
	if sourceType == "url" && raw == "" {
		fetchedTitle, fetchedBody, err := fetchDocumentSource(ctx, sourceURL, s.fetchAllowPrivate)
		if err != nil {
			return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: err.Error()}
		}
		raw = strings.TrimSpace(fetchedBody)
		if title == "" {
			title = fetchedTitle
		}
	}
	if raw == "" {
		if sourceType == "url" {
			// fetchDocumentSource already returns an error for empty pages; this
			// branch is defensive for injected content.
			return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: "网页来源没有可用文本"}
		}
		return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: "文档内容不能为空"}
	}
	if utf8.RuneCountInString(raw) > maxDocumentContentRunes {
		return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: "文档内容不能超过 200000 个字符"}
	}
	// A directly supplied URL title is not returned by the fetcher without a
	// separate round trip; derive a readable fallback from the host.
	if title == "" && sourceType == "url" {
		title = fetchedTitleFromURL(sourceURL)
	}
	title = strings.TrimSpace(title)
	if title == "" {
		return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: "文档标题不能为空"}
	}
	if utf8.RuneCountInString(title) > 200 {
		return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: "文档标题不能超过 200 个字符"}
	}
	var validUntil *time.Time
	if in.ValidUntil != nil {
		t := in.ValidUntil.UTC()
		validUntil = &t
	}
	chunks := ChunkDocument(raw, chunkSize, overlap)
	if len(chunks) == 0 {
		return KnowledgeDocument{}, nil, &apperr.ValidationError{Msg: "文档内容没有可用分块"}
	}
	return KnowledgeDocument{
		Title: title, SourceType: sourceType, SourceURL: sourceURL, RawContent: raw,
		Category: category, ChunkSize: chunkSize, ChunkOverlap: overlap,
		ValidUntil: validUntil, Status: "draft", Note: note,
	}, chunks, nil
}

func fetchedTitleFromURL(raw string) string {
	u, err := safeDocumentURL(raw, true)
	if err != nil || u.Host == "" {
		return "网页来源"
	}
	return u.Hostname()
}

func (s *Service) loadDocumentWarnings(ctx context.Context, doc KnowledgeDocument, chunks []KnowledgeChunk) (KnowledgeDocument, error) {
	faqs, err := s.repo.ListFAQs(ctx)
	if err != nil {
		return doc, err
	}
	docs, err := s.repo.ListDocuments(ctx)
	if err != nil {
		return doc, err
	}
	doc.Warnings = documentWarnings(doc, chunks, faqs, docs, time.Now())
	return doc, nil
}

func (s *Service) CreateDocument(ctx context.Context, actor string, in DocumentInput) (KnowledgeDocument, error) {
	doc, drafts, err := s.normalizeDocumentInput(ctx, in)
	if err != nil {
		return KnowledgeDocument{}, err
	}
	doc.ID = uuid.NewString()
	doc.GroupID = uuid.NewString()
	doc.Version = 1
	doc.CreatedBy = actor
	created, chunks, err := s.repo.CreateDocument(ctx, doc, drafts)
	if err != nil {
		return KnowledgeDocument{}, err
	}
	created.Chunks = chunks
	return s.loadDocumentWarnings(ctx, created, chunks)
}

func (s *Service) UpdateDocument(ctx context.Context, id string, in DocumentInput) (KnowledgeDocument, error) {
	existing, _, err := s.repo.GetDocument(ctx, id)
	if err != nil {
		return KnowledgeDocument{}, err
	}
	if existing.Status != "draft" {
		return KnowledgeDocument{}, &apperr.ValidationError{Msg: "只有草稿文档可以编辑；已发布文档请先创建新版本"}
	}
	doc, drafts, err := s.normalizeDocumentInput(ctx, in)
	if err != nil {
		return KnowledgeDocument{}, err
	}
	doc.ID, doc.GroupID, doc.Version = existing.ID, existing.GroupID, existing.Version
	doc.CreatedBy, doc.CreatedAt = existing.CreatedBy, existing.CreatedAt
	updated, chunks, err := s.repo.UpdateDraftDocument(ctx, doc, drafts)
	if err != nil {
		return KnowledgeDocument{}, err
	}
	updated.Chunks = chunks
	return s.loadDocumentWarnings(ctx, updated, chunks)
}

func (s *Service) GetDocument(ctx context.Context, id string) (KnowledgeDocument, error) {
	doc, chunks, err := s.repo.GetDocument(ctx, id)
	if err != nil {
		return KnowledgeDocument{}, err
	}
	return s.loadDocumentWarnings(ctx, doc, chunks)
}

func (s *Service) ListDocuments(ctx context.Context) ([]KnowledgeDocument, error) {
	return s.repo.ListDocuments(ctx)
}

func (s *Service) NewDocumentVersion(ctx context.Context, actor, sourceID string) (KnowledgeDocument, error) {
	source, _, err := s.repo.GetDocument(ctx, sourceID)
	if err != nil {
		return KnowledgeDocument{}, err
	}
	version, err := s.repo.NextDocumentVersion(ctx, source.GroupID)
	if err != nil {
		return KnowledgeDocument{}, err
	}
	doc := source
	doc.ID = uuid.NewString()
	doc.Version = version
	doc.Status = "draft"
	doc.CreatedBy = actor
	doc.CreatedAt = time.Time{}
	doc.UpdatedAt = time.Time{}
	doc.PublishedAt = nil
	doc.Chunks = nil
	drafts := ChunkDocument(doc.RawContent, doc.ChunkSize, doc.ChunkOverlap)
	if len(drafts) == 0 {
		return KnowledgeDocument{}, &apperr.ValidationError{Msg: "源文档没有可用分块"}
	}
	created, chunks, err := s.repo.CreateDocument(ctx, doc, drafts)
	if err != nil {
		return KnowledgeDocument{}, err
	}
	created.Chunks = chunks
	return s.loadDocumentWarnings(ctx, created, chunks)
}

func (s *Service) PublishDocument(ctx context.Context, actor, id string) (*DocumentPublishResult, error) {
	before, err := s.GetDocument(ctx, id)
	if err != nil {
		return nil, err
	}
	doc, faqs, err := s.repo.PublishDocument(ctx, id, actor)
	if err != nil {
		return nil, err
	}
	s.retriever.InvalidateFAQCache(ctx)
	for _, faq := range faqs {
		if _, err := s.retriever.SyncFAQ(ctx, faq.ID); err != nil {
			log.Printf("[document] sync published faq %s failed: %v", faq.ID, err)
		}
	}
	return &DocumentPublishResult{Document: doc, FAQs: faqs, Warnings: before.Warnings}, nil
}

func (s *Service) DeleteDocument(ctx context.Context, id string) error {
	faqIDs, err := s.repo.DeleteDocument(ctx, id)
	if err != nil {
		return err
	}
	s.retriever.InvalidateFAQCache(ctx)
	for _, fid := range faqIDs {
		if _, err := s.retriever.SyncFAQ(ctx, fid); err != nil {
			log.Printf("[document] sync deleted faq %s failed: %v", fid, err)
		}
	}
	return nil
}
