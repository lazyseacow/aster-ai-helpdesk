package ai

import (
	"context"
	"strings"
	"unicode/utf8"
)

// DemoEngine is a deterministic, rule-based engine used only when no LLM API
// key is configured (LLM_PROVIDER=auto/demo). It is intentionally domain-free:
// intent keywords come from the active service profile, not from this package.
type DemoEngine struct{}

func NewDemoEngine() *DemoEngine { return &DemoEngine{} }

func (d *DemoEngine) Name() string { return "demo" }

func intentScore(lower, intent string, p BusinessProfile) float64 {
	var score float64
	for _, d := range p.Intents {
		if d.Key != intent {
			continue
		}
		for _, kw := range d.Keywords {
			kw = strings.ToLower(strings.TrimSpace(kw))
			if kw == "" || !strings.Contains(lower, kw) {
				continue
			}
			// Longer phrases are more specific than a single generic word.
			score += 1.0 + 0.25*float64(utf8.RuneCountInString(kw)-1)
		}
	}
	return score
}

// Fast-path thresholds: a message is classified without the model only when a
// single intent has explicit keyword evidence that clearly dominates the
// runner-up and the message does not depend on prior turns.
const (
	fastPathMinScore = 1.8
	fastPathMinGap   = 0.8
)

// contextDependentPrefixes open follow-up turns that usually omit the subject
// ("那这个呢", "还有别的吗"). They need the model to rewrite the query.
var contextDependentPrefixes = []string{"那", "这", "它", "还有", "然后", "另外", "同上", "上面", "刚才"}

var followUpWords = []string{"那", "这", "它", "还有", "然后", "呢", "多久", "几天", "什么时候", "可以吗", "行吗", "怎么算", "谁负责", "怎么办", "怎么弄"}

type heuristicResult struct {
	res         IntentResult
	bestScore   float64
	secondScore float64
	useHistory  bool
}

func otherIntent(p BusinessProfile) string {
	for _, d := range p.Intents {
		if d.Key == "other" {
			return d.Key
		}
	}
	return "other"
}

// heuristic is the deterministic keyword classifier shared by ClassifyIntent
// and FastClassifyWithProfile. It reads every keyword from the configured
// service profile, so a new industry only needs new configuration.
func (d *DemoEngine) heuristic(history []Message, text string, p BusinessProfile) heuristicResult {
	fallback := otherIntent(p)
	trimmed := strings.TrimSpace(text)
	lower := strings.ToLower(trimmed)
	prevUser := ""
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == "user" {
			prevUser = strings.TrimSpace(history[i].Content)
			break
		}
	}
	followUp := prevUser != "" && (utf8.RuneCountInString(lower) <= 10 || containsAny(lower, followUpWords))

	bestIntent, bestScore, secondScore := fallback, 0.0, 0.0
	currentMax := 0.0
	for _, def := range p.Intents {
		if def.Key == fallback {
			continue
		}
		if s := intentScore(lower, def.Key, p); s > currentMax {
			currentMax = s
		}
	}
	// Only borrow evidence from the previous user turn when the current message
	// is a genuine follow-up with weak explicit intent signals.
	useHistory := prevUser != "" && followUp && currentMax < 1.2
	for _, def := range p.Intents {
		if def.Key == fallback {
			continue
		}
		s := intentScore(lower, def.Key, p)
		if useHistory {
			s += 0.45 * intentScore(strings.ToLower(prevUser), def.Key, p)
		}
		if s > bestScore {
			secondScore = bestScore
			bestIntent, bestScore = def.Key, s
		} else if s > secondScore {
			secondScore = s
		}
	}
	searchQuery := trimmed
	if useHistory {
		searchQuery = prevUser + " " + searchQuery
	}
	if bestScore < 1.0 {
		return heuristicResult{
			res:       IntentResult{Intent: fallback, Confidence: 0.55, Reason: "未命中任何已配置意图的关键词", SearchQuery: searchQuery},
			bestScore: bestScore, secondScore: secondScore, useHistory: useHistory,
		}
	}
	conf := 0.70 + (bestScore-1.0)*0.05
	if conf > 0.93 {
		conf = 0.93
	}
	return heuristicResult{
		res:       IntentResult{Intent: bestIntent, Confidence: conf, Reason: "基于服务画像关键词与上下文匹配", SearchQuery: searchQuery},
		bestScore: bestScore, secondScore: secondScore, useHistory: useHistory,
	}
}

// FastClassify is kept for callers that only have the default profile.
func (d *DemoEngine) FastClassify(history []Message, text string) (IntentResult, bool) {
	return d.FastClassifyWithProfile(history, text, DefaultBusinessProfile())
}

// FastClassifyWithProfile returns a heuristic intent result when the latest
// message has strong, self-contained keyword evidence so callers can skip a
// full LLM intent-recognition round trip.
func (d *DemoEngine) FastClassifyWithProfile(history []Message, text string, p BusinessProfile) (IntentResult, bool) {
	h := d.heuristic(history, text, p)
	if h.res.Intent == otherIntent(p) || h.useHistory {
		return IntentResult{}, false
	}
	lower := strings.ToLower(strings.TrimSpace(text))
	for _, prefix := range contextDependentPrefixes {
		if strings.HasPrefix(lower, prefix) {
			return IntentResult{}, false
		}
	}
	if h.bestScore < fastPathMinScore || h.bestScore-h.secondScore < fastPathMinGap {
		return IntentResult{}, false
	}
	return h.res, true
}

func (d *DemoEngine) ClassifyIntent(ctx context.Context, history []Message, text string) (IntentResult, error) {
	return d.heuristic(history, text, BusinessProfileFromContext(ctx)).res, nil
}

func containsAny(s string, subs []string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func (d *DemoEngine) Answer(_ context.Context, req AnswerRequest) (AnswerResult, error) {
	if len(req.FAQs) == 0 {
		return AnswerResult{
			Answer:     "抱歉，我暂时无法从知识库中确认这个问题的答案，将为您转接人工客服。",
			Grounded:   false,
			NeedHuman:  true,
			Confidence: 0.2,
		}, nil
	}
	top := req.FAQs[0]
	return AnswerResult{
		Answer:      top.Answer,
		Grounded:    true,
		NeedHuman:   false,
		Confidence:  0.86,
		CitedFAQIDs: []string{top.ID},
	}, nil
}
