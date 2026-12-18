package ai

import (
	"context"
	"strings"
)

// IntentDef is one configurable intent in the active service profile. The
// platform package owns the wire shape; business configuration lives in the
// profile module and is converted by the caller.
type IntentDef struct {
	Key         string   `json:"key"`
	Label       string   `json:"label"`
	Description string   `json:"description"`
	Keywords    []string `json:"keywords,omitempty"`
}

// BusinessProfile is the per-request domain context injected into prompts and
// the deterministic demo engine. No industry is hardcoded.
type BusinessProfile struct {
	BrandName      string
	AssistantName  string
	ServiceScope   string
	SystemGuidance string
	Intents        []IntentDef
}

func DefaultBusinessProfile() BusinessProfile {
	return BusinessProfile{
		BrandName: "Aster", AssistantName: "智能助手", ServiceScope: "通用客户服务",
		Intents: []IntentDef{
			{Key: "question", Label: "信息咨询", Description: "政策、规则、流程等通用信息查询", Keywords: []string{"怎么", "如何", "是什么", "多久", "流程", "规则"}},
			{Key: "issue", Label: "问题报障", Description: "功能异常、失败或无法正常使用", Keywords: []string{"报错", "失败", "无法", "不能", "异常", "故障"}},
			{Key: "request", Label: "业务办理", Description: "申请、变更、取消、开通等操作诉求", Keywords: []string{"申请", "办理", "取消", "修改", "开通", "提交"}},
			{Key: "feedback", Label: "投诉建议", Description: "投诉、建议、评价或服务体验反馈", Keywords: []string{"投诉", "建议", "不满", "反馈"}},
			{Key: "other", Label: "其他", Description: "无法归类或信息不足"},
		},
	}
}

type profileCtxKey string

const businessProfileKey profileCtxKey = "business_profile"

func WithBusinessProfile(ctx context.Context, p BusinessProfile) context.Context {
	return context.WithValue(ctx, businessProfileKey, p)
}

func BusinessProfileFromContext(ctx context.Context) BusinessProfile {
	if p, ok := ctx.Value(businessProfileKey).(BusinessProfile); ok && len(p.Intents) > 0 {
		return p
	}
	return DefaultBusinessProfile()
}

func ResolveIntent(raw string, p BusinessProfile) string {
	raw = strings.ToLower(strings.TrimSpace(raw))
	raw = strings.Trim(raw, "`\"'")
	fallback := "other"
	for _, d := range p.Intents {
		if d.Key == "other" {
			fallback = d.Key
		}
		if raw == strings.ToLower(d.Key) || raw == strings.ToLower(strings.TrimSpace(d.Label)) {
			return d.Key
		}
	}
	// Some gateways prefix the key with prose; accept an unambiguous key mention.
	for _, d := range p.Intents {
		if d.Key != "other" && strings.Contains(raw, strings.ToLower(d.Key)) {
			return d.Key
		}
	}
	return fallback
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type IntentResult struct {
	Intent      string  `json:"intent"`
	Confidence  float64 `json:"confidence"`
	Reason      string  `json:"reason"`
	SearchQuery string  `json:"search_query"`
	// Usage is populated by model-backed clients for cost and latency
	// accounting. It is never parsed from or exposed in the answer JSON.
	Usage Usage `json:"-"`
}

// Usage is the provider-reported token accounting for one model call.
// Providers that do not report usage yield a zero value; Aster never estimates
// or synthesizes missing provider usage.
type Usage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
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
	// Profile carries the active service profile so prompts and safety rules
	// reflect the deployment's brand, scope and business guidance.
	Profile BusinessProfile
	// ConfidenceThreshold mirrors the service handoff threshold so a streaming
	// implementation can withhold tokens for answers that will be handed off.
	ConfidenceThreshold float64
	// OnDelta, when non-nil, requests incremental answer text. Implementations
	// that support streaming invoke it with answer fragments in order; callers
	// still receive the final validated AnswerResult from Answer.
	OnDelta func(delta string)
	// AllowedFAQIDs are the knowledge IDs available to this request. Streaming
	// implementations must not emit answer text until every model-cited ID is
	// in this set, so an unverifiable citation never leaks to the customer.
	AllowedFAQIDs []string
}

type AnswerResult struct {
	Answer      string   `json:"answer"`
	Grounded    bool     `json:"grounded"`
	NeedHuman   bool     `json:"need_human"`
	Confidence  float64  `json:"confidence"`
	CitedFAQIDs []string `json:"cited_faq_ids"`
	Usage       Usage    `json:"-"`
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

func Clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}
