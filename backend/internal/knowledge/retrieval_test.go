package knowledge

import (
	"slices"
	"testing"
)

func TestTokenizeHandlesChineseBigramsAndLatinWords(t *testing.T) {
	got := tokenize("退款多久到账？ App 闪退")
	for _, want := range []string{"退款", "款多", "多久", "久到", "到账", "app", "闪退"} {
		if !slices.Contains(got, want) {
			t.Errorf("tokenize(...) = %v, missing %q", got, want)
		}
	}
}

func TestBM25ScoresPreferMatchingFAQ(t *testing.T) {
	faqs := []FAQ{
		{
			ID:               "refund",
			Question:         "退款多久到账？",
			Answer:           "退款审核通过后按原支付渠道退回，微信和支付宝 1-3 个工作日到账。",
			Keywords:         []string{"退款", "到账"},
			SimilarQuestions: []string{"退款什么时候到账？"},
		},
		{
			ID:               "order",
			Question:         "如何查询我的订单？",
			Answer:           "登录后进入我的订单即可查看订单状态和物流信息。",
			Keywords:         []string{"订单查询", "物流"},
			SimilarQuestions: []string{"订单在哪里看？"},
		},
	}
	scores := bm25Scores("退款多久到账", faqs)
	if scores["refund"] <= 0 {
		t.Fatalf("refund score = %v, want > 0", scores["refund"])
	}
	if scores["refund"] <= scores["order"] {
		t.Fatalf("refund score %v should exceed unrelated order score %v", scores["refund"], scores["order"])
	}
	if got := bm25Scores("   ", faqs); len(got) != 0 {
		t.Fatalf("blank query scores = %v, want empty", got)
	}
}
