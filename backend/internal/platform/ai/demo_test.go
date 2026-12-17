package ai

import (
	"context"
	"testing"
)

func TestFastClassifyStrongSignalMatchesClassifier(t *testing.T) {
	d := NewDemoEngine()
	cases := []struct {
		text   string
		intent string
	}{
		{"退款多久能到账？", IntentRefund},
		{"我昨天申请了退款，钱什么时候能到账？", IntentRefund},
		{"怎么修改收货地址", IntentOrderQuery},
		{"下单后多久发货？", IntentOrderQuery},
		{"App 打开一直闪退怎么办？", IntentTechSupport},
	}
	for _, tc := range cases {
		fast, ok := d.FastClassify(nil, tc.text)
		if !ok {
			t.Errorf("FastClassify(%q) did not take the fast path", tc.text)
			continue
		}
		full, _ := d.ClassifyIntent(context.Background(), nil, tc.text)
		if fast != full {
			t.Errorf("FastClassify(%q) = %+v, ClassifyIntent = %+v; fast path must not change results", tc.text, fast, full)
		}
		if fast.Intent != tc.intent {
			t.Errorf("FastClassify(%q).Intent = %q, want %q", tc.text, fast.Intent, tc.intent)
		}
		if fast.SearchQuery != tc.text {
			t.Errorf("FastClassify(%q).SearchQuery = %q, want original text", tc.text, fast.SearchQuery)
		}
	}
}

func TestFastClassifyDefersAmbiguousAndFollowUps(t *testing.T) {
	d := NewDemoEngine()
	history := []Message{{Role: "user", Content: "我昨天申请了退款，钱什么时候能到账？"}, {Role: "assistant", Content: "1–3 个工作日。"}}

	// Follow-up relying on context: must go to the full classifier.
	if res, ok := d.FastClassify(history, "那用银行卡呢？"); ok {
		t.Errorf("follow-up must not take fast path, got %+v", res)
	}
	// Weak single keyword below the fast-path threshold.
	if res, ok := d.FastClassify(nil, "我的包裹有点慢"); ok {
		t.Errorf("weak signal must not take fast path, got %+v", res)
	}
	// Follow-up phrasing that omits the subject even without history.
	if res, ok := d.FastClassify(nil, "那多久到账"); ok {
		t.Errorf("context-dependent phrasing must not take fast path, got %+v", res)
	}
	// Out of scope / chit-chat.
	if res, ok := d.FastClassify(nil, "帮我写一首关于月亮的诗"); ok {
		t.Errorf("out-of-scope message must not take fast path, got %+v", res)
	}
	// Mixed-intent message without a dominant intent.
	if res, ok := d.FastClassify(nil, "退款发票"); ok {
		t.Errorf("mixed-intent message must not take fast path, got %+v", res)
	}
}
