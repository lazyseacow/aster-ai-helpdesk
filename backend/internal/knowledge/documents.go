package knowledge

import "time"

type KnowledgeDocument struct {
	ID           string            `json:"id"`
	GroupID      string            `json:"group_id"`
	Version      int               `json:"version"`
	Title        string            `json:"title"`
	SourceType   string            `json:"source_type"`
	SourceURL    string            `json:"source_url,omitempty"`
	RawContent   string            `json:"raw_content,omitempty"`
	Category     string            `json:"category"`
	ChunkSize    int               `json:"chunk_size"`
	ChunkOverlap int               `json:"chunk_overlap"`
	ValidUntil   *time.Time        `json:"valid_until,omitempty"`
	Status       string            `json:"status"`
	Note         string            `json:"note"`
	CreatedBy    string            `json:"created_by,omitempty"`
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
	PublishedAt  *time.Time        `json:"published_at,omitempty"`
	ChunkCount   int               `json:"chunk_count,omitempty"`
	Chunks       []KnowledgeChunk  `json:"chunks,omitempty"`
	Warnings     []DocumentWarning `json:"warnings,omitempty"`
}

type KnowledgeChunk struct {
	ID         string    `json:"id"`
	DocumentID string    `json:"document_id"`
	Ordinal    int       `json:"ordinal"`
	Heading    string    `json:"heading"`
	Content    string    `json:"content"`
	CharCount  int       `json:"char_count"`
	FAQID      string    `json:"faq_id,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

type DocumentWarning struct {
	Code    string  `json:"code"`
	Message string  `json:"message"`
	ChunkID string  `json:"chunk_id,omitempty"`
	FAQID   string  `json:"faq_id,omitempty"`
	Score   float64 `json:"score,omitempty"`
}

type DocumentInput struct {
	Title        string     `json:"title"`
	SourceType   string     `json:"source_type"`
	SourceURL    string     `json:"source_url,omitempty"`
	Content      string     `json:"content,omitempty"`
	Category     string     `json:"category,omitempty"`
	ChunkSize    int        `json:"chunk_size,omitempty"`
	ChunkOverlap int        `json:"chunk_overlap,omitempty"`
	ValidUntil   *time.Time `json:"valid_until,omitempty"`
	Note         string     `json:"note,omitempty"`
}

type DocumentPublishResult struct {
	Document KnowledgeDocument `json:"document"`
	FAQs     []FAQ             `json:"faqs"`
	Warnings []DocumentWarning `json:"warnings,omitempty"`
}
