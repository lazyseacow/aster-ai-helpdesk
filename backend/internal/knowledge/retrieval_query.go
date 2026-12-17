package knowledge

import "strings"

// searchVariants folds common typos/informal variants onto the vocabulary used
// by FAQ questions and keywords. It is applied to the lexical query only; the
// dense embedding receives the original text.
var searchVariants = strings.NewReplacer(
	"登陆", "登录",
	"到帐", "到账",
	"帐号", "账号",
	"优惠卷", "优惠券",
	"定单", "订单",
	"退贷", "退款",
)

// queryFillerReplacer removes conversational framing that carries no retrieval
// signal. Replacing with a space keeps token boundaries intact so common
// phrases such as "帮我" or "查一下" cannot match an unrelated FAQ.
var queryFillerReplacer = strings.NewReplacer(
	"怎么回事", " ",
	"为什么", " ",
	"怎么办", " ",
	"怎么样", " ",
	"请问", " ",
	"帮我", " ",
	"帮忙", " ",
	"麻烦", " ",
	"一下", " ",
	"你好", " ",
	"您好", " ",
	"谢谢", " ",
	"如何", " ",
	"怎样", " ",
	"怎么", " ",
	"能不能", " ",
	"可不可以", " ",
	"可以", " ",
	"能否", " ",
	"是否", " ",
	"是不是", " ",
	"有没有", " ",
	"要不要", " ",
	"我的", " ",
	"你们的", " ",
	"你们", " ",
	"我们", " ",
	"这个", " ",
	"那个", " ",
	"这些", " ",
	"那些", " ",
	"在哪里", " ",
	"在哪", " ",
	"哪里", " ",
	"我想", " ",
	"我要", " ",
	"想知道", " ",
	"想问", " ",
	"问一下", " ",
	"告诉我", " ",
	"给我", " ",
)

// lexicalStopTokens filters isolated function characters that carry no topical
// meaning. Multi-character filler phrases are handled before tokenization.
var lexicalStopTokens = map[string]bool{
	"吗": true, "呢": true, "啊": true, "呀": true, "吧": true, "的": true, "了": true,
	"是": true, "在": true, "和": true, "与": true, "或": true, "我": true, "你": true,
	"他": true, "她": true, "它": true, "们": true, "请": true, "帮": true, "要": true,
	"会": true, "能": true, "就": true, "都": true, "也": true,
}

// lexicalAliases maps colloquial wording to the canonical support vocabulary
// without changing the vector index. Only the canonical target is added as a
// low-weight query token, and never when the user already wrote it.
var lexicalAliases = []struct{ alias, target string }{
	{"退钱", "退款"}, {"退费", "退款"}, {"返款", "退款"}, {"退回来", "退款"},
	{"退回", "退款"}, {"退掉", "退款"}, {"退货", "退款"}, {"售后", "退款"},
	{"入账", "到账"}, {"收到钱", "到账"}, {"多久能退", "到账"}, {"几天能退", "到账"},
	{"快递", "物流"}, {"运单", "物流"}, {"配送", "物流"}, {"包裹", "物流"}, {"揽收", "物流"},
	{"单号", "订单"}, {"购买记录", "订单"}, {"下单", "订单"}, {"买的", "订单"},
	{"开票", "发票"}, {"票据", "发票"}, {"抬头", "发票"}, {"税号", "发票"}, {"专票", "发票"},
	{"收货地址", "地址"}, {"收件地址", "地址"}, {"改地址", "地址"}, {"修改地址", "地址"},
	{"登陆", "登录"}, {"登不上", "登录"}, {"登录不了", "登录"}, {"忘记密码", "登录"},
	{"密码错误", "登录"}, {"账号锁定", "登录"},
	{"崩溃", "闪退"}, {"卡死", "闪退"}, {"黑屏", "闪退"}, {"打不开", "闪退"},
	{"用不了", "闪退"}, {"卡顿", "闪退"}, {"卡住", "闪退"},
	{"短信", "验证码"}, {"校验码", "验证码"},
	{"付款", "支付"}, {"扣款", "支付"}, {"扣费", "支付"}, {"付不了", "支付"},
	{"扣了两次", "支付"}, {"重复扣款", "支付"}, {"多扣", "支付"}, {"扣了", "支付"},
	{"扣钱", "支付"}, {"钱扣了", "支付"},
	{"手表", "蓝牙"}, {"配对", "蓝牙"}, {"连不上", "蓝牙"}, {"连接不上", "蓝牙"}, {"智能设备", "蓝牙"},
	{"转人工", "人工客服"}, {"客服电话", "人工客服"},
	{"折扣券", "优惠券"}, {"满减", "优惠券"}, {"折扣", "优惠券"}, {"优惠", "优惠券"},
	{"会员积分", "积分"}, {"积分过期", "积分"}, {"积分抵扣", "积分"}, {"积分兑换", "积分"},
	{"出库", "发货"}, {"寄出", "发货"}, {"预售", "发货"},
	{"删号", "注销"}, {"注销账号", "注销"}, {"删除账号", "注销"}, {"账号注销", "注销"},
	{"邮费", "运费"}, {"运费险", "运费"}, {"退货运费", "运费"},
	{"只退一件", "部分退款"}, {"一件退货", "部分退款"}, {"差价", "部分退款"}, {"分摊", "部分退款"},
	{"不要了", "取消订单"}, {"退订", "取消订单"}, {"撤销", "取消订单"},
}

func normalizeSearchText(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= 0xFF01 && r <= 0xFF5E:
			b.WriteRune(r - 0xFEE0)
		case r == '\u3000':
			b.WriteByte(' ')
		default:
			b.WriteRune(r)
		}
	}
	return searchVariants.Replace(b.String())
}

func cleanLexicalQuery(query string) string {
	normalized := normalizeSearchText(queryFillerReplacer.Replace(normalizeSearchText(query)))
	return strings.Join(strings.Fields(normalized), " ")
}

func lexicalQueryTokens(query string) []string {
	tokens := tokenize(cleanLexicalQuery(query))
	out := tokens[:0]
	for _, tok := range tokens {
		if lexicalStopTokens[tok] {
			continue
		}
		out = append(out, tok)
	}
	return out
}

type bm25QueryTerm struct {
	token  string
	weight float64
}

// lexicalQueryTerms returns the cleaned query tokens plus low-weight canonical
// expansions for colloquial terms. Expansions never amplify a token already
// present in the query.
func lexicalQueryTerms(query string) []bm25QueryTerm {
	base := lexicalQueryTokens(query)
	weights := make(map[string]float64, len(base)*2)
	order := make([]string, 0, len(base)*2)
	add := func(tok string, weight float64) {
		if _, ok := weights[tok]; !ok {
			order = append(order, tok)
		}
		weights[tok] += weight
	}
	for _, tok := range base {
		add(tok, 1)
	}
	cleaned := cleanLexicalQuery(query)
	for _, item := range lexicalAliases {
		if !strings.Contains(cleaned, item.alias) {
			continue
		}
		for _, tok := range tokenize(item.target) {
			if lexicalStopTokens[tok] {
				continue
			}
			if _, exists := weights[tok]; exists {
				continue
			}
			add(tok, 0.35)
		}
	}
	out := make([]bm25QueryTerm, 0, len(order))
	for _, tok := range order {
		out = append(out, bm25QueryTerm{token: tok, weight: weights[tok]})
	}
	return out
}
