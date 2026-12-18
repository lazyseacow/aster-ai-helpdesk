package conversation

import "time"

type Conversation struct {
	ID               string     `json:"id"`
	UserID           string     `json:"user_id"`
	Title            string     `json:"title"`
	Intent           string     `json:"intent"`
	IntentConfidence float64    `json:"intent_confidence"`
	Status           string     `json:"status"`
	HandoffReason    *string    `json:"handoff_reason,omitempty"`
	HandoffAt        *time.Time `json:"handoff_at,omitempty"`
	ResolvedAt       *time.Time `json:"resolved_at,omitempty"`
	LegalHold        bool       `json:"legal_hold"`
	LegalHoldReason  string     `json:"legal_hold_reason,omitempty"`
	LegalHoldAt      *time.Time `json:"legal_hold_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

type RetrievalRef struct {
	FAQID         string  `json:"faq_id"`
	Question      string  `json:"question"`
	Score         float64 `json:"score"`
	Category      string  `json:"category,omitempty"`
	Version       int     `json:"version,omitempty"`
	AnswerExcerpt string  `json:"answer_excerpt,omitempty"`
	DocumentID    string  `json:"document_id,omitempty"`
	ChunkID       string  `json:"chunk_id,omitempty"`
	SourceTitle   string  `json:"source_title,omitempty"`
	SourceURL     string  `json:"source_url,omitempty"`
}

type StageTimings struct {
	ClassifyMs   int64 `json:"classify_ms,omitempty"`
	RetrievalMs  int64 `json:"retrieval_ms,omitempty"`
	AnswerMs     int64 `json:"answer_ms,omitempty"`
	FirstTokenMs int64 `json:"first_token_ms,omitempty"`
}

type MessageTelemetry struct {
	PromptTokens     int           `json:"prompt_tokens,omitempty"`
	CompletionTokens int           `json:"completion_tokens,omitempty"`
	TotalTokens      int           `json:"total_tokens,omitempty"`
	EstimatedCostUSD float64       `json:"estimated_cost_usd,omitempty"`
	Model            string        `json:"model,omitempty"`
	StageTimings     *StageTimings `json:"stage_timings,omitempty"`
}

type Message struct {
	ID               string         `json:"id"`
	ConversationID   string         `json:"conversation_id"`
	Role             string         `json:"role"`
	Content          string         `json:"content"`
	Intent           *string        `json:"intent,omitempty"`
	IntentConfidence *float64       `json:"intent_confidence,omitempty"`
	Retrieval        []RetrievalRef `json:"retrieval"`
	Handoff          bool           `json:"handoff"`
	LatencyMs        int            `json:"latency_ms"`
	CreatedAt        time.Time      `json:"created_at"`
	MessageTelemetry
}

type Rating struct {
	ID             string    `json:"id"`
	ConversationID string    `json:"conversation_id"`
	UserID         string    `json:"user_id"`
	Score          int       `json:"score"`
	Comment        string    `json:"comment"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type HandoffTicket struct {
	ID                    string     `json:"id"`
	ConversationID        string     `json:"conversation_id"`
	UserID                string     `json:"user_id"`
	Reason                string     `json:"reason"`
	Status                string     `json:"status"`
	AssignedTo            *string    `json:"assigned_to,omitempty"`
	AssignedName          string     `json:"assigned_name,omitempty"`
	CreatedAt             time.Time  `json:"created_at"`
	FirstResponseAt       *time.Time `json:"first_response_at,omitempty"`
	ResolvedAt            *time.Time `json:"resolved_at,omitempty"`
	UpdatedAt             time.Time  `json:"updated_at"`
	TeamID                *string    `json:"team_id,omitempty"`
	TeamName              string     `json:"team_name,omitempty"`
	Priority              string     `json:"priority,omitempty"`
	SLAPolicyID           *string    `json:"sla_policy_id,omitempty"`
	FirstResponseDueAt    *time.Time `json:"first_response_due_at,omitempty"`
	ResolutionDueAt       *time.Time `json:"resolution_due_at,omitempty"`
	FirstResponseBreached bool       `json:"first_response_breached"`
	ResolutionBreached    bool       `json:"resolution_breached"`
}

type ConversationDetail struct {
	Conversation
	Messages []Message      `json:"messages"`
	Rating   *Rating        `json:"rating"`
	Ticket   *HandoffTicket `json:"ticket"`
}

type ConversationSummary struct {
	Conversation
	LastMessage   string `json:"last_message"`
	MessageCount  int    `json:"message_count"`
	RatingScore   *int   `json:"rating_score"`
	RatingComment string `json:"rating_comment"`
	TicketStatus  string `json:"ticket_status"`
	TicketID      string `json:"ticket_id,omitempty"`
	UserName      string `json:"user_name,omitempty"`
	UserEmail     string `json:"user_email,omitempty"`
	UserIsGuest   bool   `json:"user_is_guest,omitempty"`
}

type TicketSummary struct {
	HandoffTicket
	UserName              string    `json:"user_name"`
	UserEmail             string    `json:"user_email,omitempty"`
	UserIsGuest           bool      `json:"user_is_guest"`
	ConversationTitle     string    `json:"conversation_title"`
	ConversationIntent    string    `json:"conversation_intent"`
	MessageCount          int       `json:"message_count"`
	LastMessage           string    `json:"last_message"`
	ConversationUpdatedAt time.Time `json:"conversation_updated_at"`
}
