package knowledge

import (
	"context"
	"strconv"
	"testing"

	"aster-support/internal/platform/ai"
)

type evalCase struct {
	query string
	want  string // expected FAQ ID suffix (last 2 digits) or "" for out-of-scope
}

func retrievalQualityCases() []evalCase {
	return []evalCase{
		{"怎么申请退款", "01"},
		{"钱什么时候退回来", "02"},
		{"退款审核通过后几天到账", "02"},
		{"退款到哪一步了", "03"},
		{"用了优惠券只退一件怎么算", "04"},
		{"商家拒绝退款怎么申诉", "05"},
		{"退货运费谁出", "06"},
		{"怎么查订单状态", "07"},
		{"快递三天没更新了", "08"},
		{"刚下单地址填错了能改吗", "09"},
		{"下单后多久能发货", "10"},
		{"电子发票怎么开", "11"},
		{"密码忘了登不上", "12"},
		{"App打开就闪退", "13"},
		{"付款扣了两次钱怎么办", "14"},
		{"一直收不到短信验证码", "15"},
		{"蓝牙连不上手表", "16"},
		{"怎么注销账号", "17"},
		{"人工客服几点上班", "18"},
		{"满减券为什么用不了", "19"},
		{"积分会过期吗", "20"},
		{"退款多久到账", "02"},
		{"优惠券退款怎么算", "04"},
		{"账号登录不上", "12"},
		{"怎么修改收货地址", "09"},
		{"什么时候能收到退款", "02"},
		{"快递到哪了", "08"},
		{"为什么扣了两次款", "14"},
		{"退款申请被驳回", "05"},
		{"联系人工客服", "18"},
		{"帮我写一首关于月亮的诗", ""},
		{"今天天气怎么样", ""},
		{"如何做红烧肉", ""},
		{"我不想要了怎么退", "01"},
		{"买了东西后悔了能退吗", "01"},
		{"退钱要等多久才能到", "02"},
		{"退款审核要多久", "03"},
		{"退款到账时间是多久", "02"},
		{"退款进度怎么查", "03"},
		{"用券买的只退一件差价怎么算", "04"},
		{"退款申请审核没通过怎么办", "05"},
		{"退货的邮费谁给", "06"},
		{"运费险怎么理赔", "06"},
		{"在哪里看我的订单", "07"},
		{"物流信息一直不更新", "08"},
		{"快递丢件了怎么办", "08"},
		{"下错单了怎么取消", "09"},
		{"订单地址填错了", "09"},
		{"为什么还没发货", "10"},
		{"预售什么时候发货", "10"},
		{"怎么开发票", "11"},
		{"发票抬头写错了怎么办", "11"},
		{"忘记密码登录不了", "12"},
		{"账号被锁定了", "12"},
		{"软件一打开就黑屏", "13"},
		{"app很卡怎么办", "13"},
		{"付不了款", "14"},
		{"钱扣了订单没生成", "14"},
		{"短信验证码来不了", "15"},
		{"手机收不到短信", "15"},
		{"手表连不上手机蓝牙", "16"},
		{"设备配对失败", "16"},
		{"不想用了怎么删号", "17"},
		{"注销以后数据还有吗", "17"},
		{"客服电话是多少", "18"},
		{"人工客服工作时间", "18"},
		{"满减券怎么用", "19"},
		{"优惠券用不了", "19"},
		{"积分怎么兑换", "20"},
		{"会员积分怎么获得", "20"},
		{"退款怎么还没到账", "02"},
		{"钱什么时候能退回来", "02"},
		{"我的退款到哪一步了", "03"},
		{"商家不同意退款", "05"},
		{"能不能退运费", "06"},
		{"订单在哪里看", "07"},
		{"物流异常", "08"},
		{"怎么改收货地址", "09"},
		{"下单多久发货", "10"},
		{"开电子发票", "11"},
		{"登录不上", "12"},
		{"App闪退", "13"},
		{"重复扣款", "14"},
		{"收不到验证码", "15"},
		{"蓝牙连接不上", "16"},
		{"注销账号", "17"},
		{"优惠券规则", "19"},
		{"积分过期", "20"},
		{"帮我查一下上个月的订单", "07"},
		{"我昨天申请了退款，钱什么时候能到账", "02"},
		{"刚刚下单发现地址填错了", "09"},
		{"用了优惠券退款怎么算", "04"},
		{"退款审核通过后多久能收到钱", "02"},
		{"登录的时候一直收不到短信验证码", "15"},
		{"支付的时候卡了一下结果扣了两次款", "14"},
		{"App 今天更新完打开就闪退，重启也没用", "13"},
		{"智能手表一直连不上手机蓝牙", "16"},
		{"买了优惠券退款怎么算", "04"},
		{"帮我查一下明天的天气", ""},
		{"帮我订一张去上海的机票", ""},
		{"帮我看看这只股票怎么样", ""},
		{"你能陪我聊聊天吗", ""},
		{"给我讲个笑话", ""},
		{"我要投诉你们公司", ""},
		{"今天股票涨了吗", ""},
	}
}

func localDenseScores(query string, faqs []FAQ, faqVecs map[string][]float32) map[string]float64 {
	emb := ai.NewLocalEmbedder(384)
	qv, _ := emb.Embed(context.Background(), []string{query})
	dense := make(map[string]float64, len(faqs))
	for _, f := range faqs {
		dense[f.ID] = clamp01(ai.Cosine(qv[0], faqVecs[f.ID]))
	}
	return dense
}

// TestRetrievalQuality locks in the offline hit-rate baseline on the seeded
// knowledge base. Both the lexical fallback and the local-hybrid path must
// rank the expected FAQ first for every in-scope paraphrase and reject every
// out-of-scope query below the default 0.40 threshold.
func TestRetrievalQuality(t *testing.T) {
	faqs := seedFAQs
	emb := ai.NewLocalEmbedder(384)
	faqVecs := make(map[string][]float32, len(faqs))
	for _, f := range faqs {
		v, _ := emb.Embed(context.Background(), []string{ai.FAQEmbeddingText(f.Question, f.Answer, f.Category, f.Keywords, f.SimilarQuestions)})
		faqVecs[f.ID] = v[0]
	}

	const minScore = 0.40
	for _, mode := range []struct {
		name  string
		dense bool
	}{{"lexical", false}, {"hybrid-local", true}} {
		t.Run(mode.name, func(t *testing.T) {
			inScope, top1 := 0, 0
			var failures []string
			for _, tc := range retrievalQualityCases() {
				var dense map[string]float64
				if mode.dense {
					dense = localDenseScores(tc.query, faqs, faqVecs)
				}
				hits := rankFAQs(tc.query, faqs, dense, "", len(faqs))
				if len(hits) == 0 {
					failures = append(failures, tc.query+": no hits")
					continue
				}
				if tc.want == "" {
					if hits[0].Score >= minScore {
						failures = append(failures, tc.query+": out-of-scope top score "+formatScore(hits[0].Score)+" >= "+formatScore(minScore))
					}
					continue
				}
				inScope++
				wantID := "10000000-0000-4000-8000-0000000000" + tc.want
				if hits[0].FAQ.ID == wantID {
					top1++
				} else {
					failures = append(failures, tc.query+": want "+tc.want+" got "+hits[0].FAQ.ID[len(hits[0].FAQ.ID)-2:]+" score="+formatScore(hits[0].Score))
				}
				found := false
				for i := 0; i < len(hits) && i < 4; i++ {
					if hits[i].FAQ.ID == wantID {
						found = true
						break
					}
				}
				if !found {
					failures = append(failures, tc.query+": expected FAQ not in top 4")
				}
			}
			if top1 != inScope {
				t.Errorf("top1 = %d/%d", top1, inScope)
			}
			for _, f := range failures {
				t.Error(f)
			}
		})
	}
}

func formatScore(v float64) string {
	return strconv.FormatFloat(v, 'f', 4, 64)
}

func TestRankFAQsUsesPrimaryFieldsOverAnswerNoise(t *testing.T) {
	faqs := seedFAQs
	// "一张"/"个月"/"公司" occur only in unrelated answers; they must not beat
	// a FAQ whose question/keywords match the actual request.
	for _, tc := range []struct{ query, wantSuffix string }{
		{"帮我查一下上个月的订单", "07"},
		{"帮我订一张去上海的机票", ""},
		{"我要投诉你们公司", ""},
	} {
		hits := rankFAQs(tc.query, faqs, nil, "", len(faqs))
		if len(hits) == 0 {
			t.Fatalf("rankFAQs(%q) returned no hits", tc.query)
		}
		if tc.wantSuffix == "" {
			if hits[0].Score >= 0.40 {
				t.Errorf("rankFAQs(%q) top score %.4f, want below 0.40", tc.query, hits[0].Score)
			}
			continue
		}
		if got := hits[0].FAQ.ID[len(hits[0].FAQ.ID)-2:]; got != tc.wantSuffix {
			t.Errorf("rankFAQs(%q) top = %s, want %s", tc.query, got, tc.wantSuffix)
		}
	}
}

func TestRankFAQsSynonymExpansionOnSparseFAQ(t *testing.T) {
	faqs := []FAQ{
		{ID: "refund-time", Question: "退款到账时间", Keywords: []string{"退款到账"}, Answer: "审核通过后原路退回。"},
		{ID: "order", Question: "如何查询订单？", Keywords: []string{"订单查询"}, Answer: "登录后查看我的订单。"},
	}
	hits := rankFAQs("钱什么时候能退回来", faqs, nil, "", len(faqs))
	if len(hits) == 0 || hits[0].FAQ.ID != "refund-time" {
		t.Fatalf("colloquial refund query should hit refund-time, got %+v", hits)
	}
}
