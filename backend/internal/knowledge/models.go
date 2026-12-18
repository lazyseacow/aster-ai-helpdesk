package knowledge

import "time"

type FAQ struct {
	ID               string     `json:"id"`
	Question         string     `json:"question"`
	Answer           string     `json:"answer"`
	Category         string     `json:"category"`
	Keywords         []string   `json:"keywords"`
	SimilarQuestions []string   `json:"similar_questions"`
	IsActive         bool       `json:"is_active"`
	Version          int        `json:"version"`
	SourceURL        string     `json:"source_url,omitempty"`
	ValidUntil       *time.Time `json:"valid_until,omitempty"`
	IsExpired        bool       `json:"is_expired"`
	DocumentID       string     `json:"document_id,omitempty"`
	ChunkID          string     `json:"chunk_id,omitempty"`
	SourceTitle      string     `json:"source_title,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

// RetrievableAt is the single definition of whether a published FAQ may be
// used by retrieval at a given instant. Inactive and expired rows both fail.
func (f FAQ) RetrievableAt(at time.Time) bool {
	if !f.IsActive {
		return false
	}
	return f.ValidUntil == nil || f.ValidUntil.After(at)
}
