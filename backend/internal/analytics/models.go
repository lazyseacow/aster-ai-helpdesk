package analytics

import (
	"time"

	"aster-ai-helpdesk/internal/conversation"
)

type TrendPoint struct {
	Date          string  `json:"date"`
	Conversations int     `json:"conversations"`
	Handoffs      int     `json:"handoffs"`
	Ratings       int     `json:"ratings"`
	AvgRating     float64 `json:"avg_rating"`
	GoodRatings   int     `json:"good_ratings"`
}

type IntentStat struct {
	Intent           string  `json:"intent"`
	Count            int     `json:"count"`
	AvgRating        float64 `json:"avg_rating"`
	Ratings          int     `json:"ratings"`
	GoodRatings      int     `json:"good_ratings"`
	SatisfactionRate float64 `json:"satisfaction_rate"`
	Handoffs         int     `json:"handoffs"`
}

type CountStat struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

type Totals struct {
	Conversations     int     `json:"conversations"`
	Messages          int     `json:"messages"`
	Customers         int     `json:"customers"`
	FAQs              int     `json:"faqs"`
	TodayConvs        int     `json:"today_conversations"`
	HandoffCount      int     `json:"handoff_count"`
	AutoResolvedCount int     `json:"auto_resolved_count"`
	AutoResolveRate   float64 `json:"auto_resolution_rate"`
	HandoffRate       float64 `json:"handoff_rate"`
	AvgRating         float64 `json:"avg_rating"`
	RatingCount       int     `json:"rating_count"`
	GoodRatingCount   int     `json:"good_rating_count"`
	SatisfactionRate  float64 `json:"satisfaction_rate"`
	PendingHandoffs   int     `json:"pending_handoffs"`
	ActiveHandoffs    int     `json:"active_handoffs"`
}

type Overview struct {
	RangeDays           int                                `json:"range_days"`
	Totals              Totals                             `json:"totals"`
	Trend               []TrendPoint                       `json:"trend"`
	IntentDistribution  []IntentStat                       `json:"intent_distribution"`
	RatingDistribution  []CountStat                        `json:"rating_distribution"`
	StatusDistribution  []CountStat                        `json:"status_distribution"`
	RecentConversations []conversation.ConversationSummary `json:"recent_conversations"`
}

type UsageDay struct {
	Date             string  `json:"date"`
	ModelMessages    int     `json:"model_messages"`
	PromptTokens     int64   `json:"prompt_tokens"`
	CompletionTokens int64   `json:"completion_tokens"`
	TotalTokens      int64   `json:"total_tokens"`
	EstimatedCostUSD float64 `json:"estimated_cost_usd"`
}

type ModelUsage struct {
	Model            string  `json:"model"`
	ModelMessages    int     `json:"model_messages"`
	PromptTokens     int64   `json:"prompt_tokens"`
	CompletionTokens int64   `json:"completion_tokens"`
	TotalTokens      int64   `json:"total_tokens"`
	EstimatedCostUSD float64 `json:"estimated_cost_usd"`
}

type UsageOverview struct {
	RangeDays        int          `json:"range_days"`
	ModelMessages    int          `json:"model_messages"`
	PromptTokens     int64        `json:"prompt_tokens"`
	CompletionTokens int64        `json:"completion_tokens"`
	TotalTokens      int64        `json:"total_tokens"`
	EstimatedCostUSD float64      `json:"estimated_cost_usd"`
	AvgFirstTokenMs  float64      `json:"avg_first_token_ms"`
	AvgAnswerMs      float64      `json:"avg_answer_ms"`
	Daily            []UsageDay   `json:"daily"`
	Models           []ModelUsage `json:"models"`
}

type SatisfactionOverview struct {
	RangeDays          int             `json:"range_days"`
	AvgRating          float64         `json:"avg_rating"`
	RatingCount        int             `json:"rating_count"`
	GoodRatingCount    int             `json:"good_rating_count"`
	BadRatingCount     int             `json:"bad_rating_count"`
	SatisfactionRate   float64         `json:"satisfaction_rate"`
	CoverageRate       float64         `json:"coverage_rate"`
	RatedConversations int             `json:"rated_conversations"`
	TotalConversations int             `json:"total_conversations"`
	Trend              []TrendPoint    `json:"trend"`
	Distribution       []CountStat     `json:"distribution"`
	ByIntent           []IntentStat    `json:"by_intent"`
	RecentComments     []RatingComment `json:"recent_comments"`
}

type RatingComment struct {
	ID                string    `json:"id"`
	ConversationID    string    `json:"conversation_id"`
	ConversationTitle string    `json:"conversation_title"`
	Intent            string    `json:"intent"`
	UserName          string    `json:"user_name"`
	Score             int       `json:"score"`
	Comment           string    `json:"comment"`
	CreatedAt         time.Time `json:"created_at"`
}
