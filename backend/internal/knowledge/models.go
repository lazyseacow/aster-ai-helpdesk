package knowledge

import "time"

type FAQ struct {
	ID               string    `json:"id"`
	Question         string    `json:"question"`
	Answer           string    `json:"answer"`
	Category         string    `json:"category"`
	Keywords         []string  `json:"keywords"`
	SimilarQuestions []string  `json:"similar_questions"`
	IsActive         bool      `json:"is_active"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}
