package ai

import (
	"context"
	"strings"
	"unicode/utf8"
)

// DemoEngine is a deterministic, rule-based engine used only when no LLM API
// key is configured (LLM_PROVIDER=auto/demo). It exists so the product can be
// evaluated end-to-end offline; production deployments should set LLM_PROVIDER=openai.
type DemoEngine struct{}

func NewDemoEngine() *DemoEngine { return &DemoEngine{} }

func (d *DemoEngine) Name() string { return "demo" }

type keywordScore struct {
	term   string
	weight float64
}

var intentKeywords = map[string][]keywordScore{
	IntentRefund: {
		{"退款", 3}, {"退钱", 3}, {"退费", 3}, {"返款", 3}, {"退货", 2.5}, {"退回来", 2.5},
		{"到账", 2.5}, {"到帐", 2.5}, {"售后", 2}, {"退货运费", 3}, {"运费险", 2}, {"运费", 1.5}, {"邮费", 1.5},
		{"部分退款", 3}, {"差价", 1.5}, {"被拒", 1.5}, {"驳回", 1.5}, {"申诉", 1.2}, {"原路退回", 3},
		{"多久能退", 3}, {"什么时候退", 2.5}, {"不想要了", 2}, {"退掉", 2.5}, {"到哪一步", 2},
		{"什么时候能到", 1.5}, {"优惠券怎么算", 1.5}, {"钱什么时候", 2.5}, {"退款进度", 3}, {"退款申请", 3},
		{"只退一件", 3}, {"只退其中一件", 3}, {"能退", 2}, {"可以退", 2.5}, {"怎么退", 2.5}, {"退吗", 1.5},
	},
	IntentOrderQuery: {
		{"订单", 2}, {"查单", 2.5}, {"物流", 3}, {"快递", 2.5}, {"发货", 2.5}, {"运单", 3},
		{"包裹", 2}, {"签收", 2}, {"配送", 2}, {"到哪了", 2.5}, {"取消订单", 3}, {"改地址", 3},
		{"修改地址", 3}, {"收货地址", 2.5}, {"发票", 3}, {"开票", 3}, {"抬头", 1.5}, {"税号", 1.5},
		{"订单号", 3}, {"我的订单", 3}, {"发货时间", 3}, {"多久发货", 3}, {"什么时候发货", 3}, {"物流信息", 3},
		{"地址", 1.2}, {"下单", 1.5}, {"地址填错", 3}, {"填错", 1.5}, {"下错单", 3}, {"下错", 1.5}, {"取消", 1.8},
	},
	IntentTechSupport: {
		{"登录", 2.5}, {"登陆", 2.5}, {"密码", 2.5}, {"闪退", 3}, {"卡顿", 2.5}, {"打不开", 2.5},
		{"崩溃", 3}, {"黑屏", 2.5}, {"卡死", 2.5}, {"验证码", 3}, {"短信", 2}, {"收不到", 1.2},
		{"支付失败", 3}, {"扣款", 2.5}, {"重复扣", 3}, {"扣了两次", 3}, {"付不了", 2.5}, {"付款失败", 3},
		{"蓝牙", 3}, {"配对", 2.5}, {"连接失败", 3}, {"连不上", 2.5}, {"连接不上", 2.5}, {"设备", 1.5},
		{"注销", 3}, {"删号", 3}, {"账号", 1.2}, {"app", 2}, {"软件", 2}, {"智能手表", 2},
		{"坏了", 2}, {"用不了", 1}, {"登录不了", 3}, {"忘记密码", 3}, {"收不到验证码", 3}, {"支付不了", 2.5},
		{"锁定", 2.5}, {"被锁定", 3}, {"钱扣了", 3}, {"扣了", 1.5}, {"没生成", 1.5}, {"订单没生成", 2.5},
	},
	IntentOther: {
		{"优惠券", 2.2}, {"满减", 1.5}, {"折扣券", 2.2}, {"会员积分", 2.5}, {"积分", 2}, {"人工客服", 2.2},
		{"客服电话", 2.5}, {"转人工", 2.5}, {"工作时间", 1.5}, {"几点上班", 2}, {"服务时间", 2}, {"会员", 1.2},
	},
}

func scoreText(lower string, intent string) float64 {
	var score float64
	for _, kw := range intentKeywords[intent] {
		if strings.Contains(lower, kw.term) {
			score += kw.weight
		}
	}
	return score
}

// Fast-path thresholds: a message is classified without the model only when a
// single intent has explicit keyword evidence that clearly dominates the
// runner-up and the message does not depend on prior turns.
const (
	fastPathMinScore = 2.5
	fastPathMinGap   = 1.0
)

// contextDependentPrefixes open follow-up turns that usually omit the subject
// ("那用银行卡呢", "这个怎么取消"). They need the model to rewrite the query.
var contextDependentPrefixes = []string{"那", "这", "它", "还有", "然后", "另外", "同上", "上面", "刚才"}

var followUpWords = []string{"那", "这", "它", "还有", "然后", "呢", "多久", "几天", "什么时候", "可以吗", "行吗", "怎么算", "谁出", "怎么办", "怎么弄"}

type heuristicResult struct {
	res         IntentResult
	bestScore   float64
	secondScore float64
	useHistory  bool
}

// heuristic is the deterministic keyword classifier shared by ClassifyIntent
// and FastClassify.
func (d *DemoEngine) heuristic(history []Message, text string) heuristicResult {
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

	intents := []string{IntentRefund, IntentOrderQuery, IntentTechSupport, IntentOther}
	bestIntent, bestScore, secondScore := IntentOther, 0.0, 0.0
	currentMax := 0.0
	for _, in := range intents {
		if s := scoreText(lower, in); s > currentMax {
			currentMax = s
		}
	}
	// Only borrow evidence from the previous user turn when the current message
	// is a genuine follow-up with weak explicit intent signals. A message that
	// clearly mentions another domain ("我的快递…") must not inherit the old intent.
	useHistory := prevUser != "" && followUp && currentMax < 2.0
	for _, in := range intents {
		s := scoreText(lower, in)
		if useHistory {
			s += 0.45 * scoreText(strings.ToLower(prevUser), in)
		}
		if s > bestScore {
			secondScore = bestScore
			bestIntent, bestScore = in, s
		} else if s > secondScore {
			secondScore = s
		}
	}
	searchQuery := trimmed
	if useHistory {
		searchQuery = prevUser + " " + searchQuery
	}
	if bestScore < 1.5 {
		return heuristicResult{
			res:         IntentResult{Intent: IntentOther, Confidence: 0.55, Reason: "未命中三类业务意图关键词", SearchQuery: searchQuery},
			bestScore:   bestScore,
			secondScore: secondScore,
			useHistory:  useHistory,
		}
	}
	conf := 0.70 + (bestScore-1.5)*0.05
	if conf > 0.93 {
		conf = 0.93
	}
	return heuristicResult{
		res:         IntentResult{Intent: bestIntent, Confidence: conf, Reason: "基于关键词与上下文匹配", SearchQuery: searchQuery},
		bestScore:   bestScore,
		secondScore: secondScore,
		useHistory:  useHistory,
	}
}

// FastClassify returns a heuristic intent result when the latest message has
// strong, self-contained keyword evidence so callers can skip a full LLM
// intent-recognition round trip. ok is false for ambiguous, mixed-intent or
// context-dependent follow-up messages that need the model to understand them.
func (d *DemoEngine) FastClassify(history []Message, text string) (IntentResult, bool) {
	h := d.heuristic(history, text)
	if h.res.Intent == IntentOther || h.useHistory {
		return IntentResult{}, false
	}
	lower := strings.ToLower(strings.TrimSpace(text))
	for _, p := range contextDependentPrefixes {
		if strings.HasPrefix(lower, p) {
			return IntentResult{}, false
		}
	}
	if h.bestScore < fastPathMinScore || h.bestScore-h.secondScore < fastPathMinGap {
		return IntentResult{}, false
	}
	return h.res, true
}

func (d *DemoEngine) ClassifyIntent(_ context.Context, history []Message, text string) (IntentResult, error) {
	return d.heuristic(history, text).res, nil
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
			Answer:     "抱歉，我暂时无法从知识库中确认这个问题的答案。",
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
