package ai

import (
	"context"
	"strings"
)

const (
	IntentRefund      = "refund"
	IntentOrderQuery  = "order_query"
	IntentTechSupport = "tech_support"
	IntentOther       = "other"
)

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type IntentResult struct {
	Intent      string  `json:"intent"`
	Confidence  float64 `json:"confidence"`
	Reason      string  `json:"reason"`
	SearchQuery string  `json:"search_query"`
}

type FAQContext struct {
	ID       string `json:"id"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
	Category string `json:"category"`
}

type AnswerRequest struct {
	Question    string
	SearchQuery string
	Intent      string
	History     []Message
	FAQs        []FAQContext
	// ConfidenceThreshold mirrors the service handoff threshold so a streaming
	// implementation can withhold tokens for answers that will be handed off.
	ConfidenceThreshold float64
	// OnDelta, when non-nil, requests incremental answer text. Implementations
	// that support streaming invoke it with answer fragments in order; callers
	// still receive the final validated AnswerResult from Answer.
	OnDelta func(delta string)
}

type AnswerResult struct {
	Answer      string   `json:"answer"`
	Grounded    bool     `json:"grounded"`
	NeedHuman   bool     `json:"need_human"`
	Confidence  float64  `json:"confidence"`
	CitedFAQIDs []string `json:"cited_faq_ids"`
}

// LLM is the single interface the chat service uses for intent recognition
// and grounded answer generation. Production uses an OpenAI-compatible model;
// the deterministic demo engine implements the same contract for local runs.
type LLM interface {
	Name() string
	ClassifyIntent(ctx context.Context, history []Message, text string) (IntentResult, error)
	Answer(ctx context.Context, req AnswerRequest) (AnswerResult, error)
}

type Embedder interface {
	Name() string
	Dim() int
	Embed(ctx context.Context, texts []string) ([][]float32, error)
}

func ValidIntent(intent string) bool {
	switch intent {
	case IntentRefund, IntentOrderQuery, IntentTechSupport, IntentOther:
		return true
	}
	return false
}

// SanitizeIntent normalizes arbitrary model output to a supported label.
func SanitizeIntent(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case s == IntentRefund, s == IntentOrderQuery, s == IntentTechSupport, s == IntentOther:
		return s
	case strings.Contains(s, "refund"), strings.Contains(s, "退款"):
		return IntentRefund
	case strings.Contains(s, "order"), strings.Contains(s, "订单"), strings.Contains(s, "物流"):
		return IntentOrderQuery
	case strings.Contains(s, "tech"), strings.Contains(s, "技术"):
		return IntentTechSupport
	}
	return IntentOther
}

func Clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
