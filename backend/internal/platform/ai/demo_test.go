package ai

import (
	"context"
	"testing"
)

func testProfile() BusinessProfile {
	return BusinessProfile{
		BrandName: "Acme", AssistantName: "Service Bot", ServiceScope: "物业报修与咨询",
		Intents: []IntentDef{
			{Key: "repair", Label: "报修", Description: "设施故障或维修", Keywords: []string{"报修", "维修", "坏了", "漏水", "停水"}},
			{Key: "question", Label: "咨询", Description: "规则与流程查询", Keywords: []string{"怎么", "如何", "流程"}},
			{Key: "other", Label: "其他", Description: "兜底"},
		},
	}
}

func TestFastClassifyStrongSignalMatchesClassifier(t *testing.T) {
	d := NewDemoEngine()
	p := testProfile()
	cases := []struct {
		text   string
		intent string
	}{
		{"厨房漏水，设施坏了要报修", "repair"},
		{"我要维修，水管坏了", "repair"},
	}
	for _, tc := range cases {
		fast, ok := d.FastClassifyWithProfile(nil, tc.text, p)
		if !ok {
			t.Errorf("FastClassifyWithProfile(%q) did not take the fast path", tc.text)
			continue
		}
		full, _ := d.ClassifyIntent(WithBusinessProfile(context.Background(), p), nil, tc.text)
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
	p := testProfile()
	history := []Message{{Role: "user", Content: "厨房漏水，设施坏了要报修"}, {Role: "assistant", Content: "已记录。"}}

	if res, ok := d.FastClassifyWithProfile(history, "那多久能修好？", p); ok {
		t.Errorf("follow-up must not take fast path, got %+v", res)
	}
	if res, ok := d.FastClassifyWithProfile(nil, "这个怎么弄", p); ok {
		t.Errorf("weak signal must not take fast path, got %+v", res)
	}
	if res, ok := d.FastClassifyWithProfile(nil, "那怎么处理", p); ok {
		t.Errorf("context-dependent phrasing must not take fast path, got %+v", res)
	}
	if res, ok := d.FastClassifyWithProfile(nil, "帮我写一首关于月亮的诗", p); ok {
		t.Errorf("out-of-scope message must not take fast path, got %+v", res)
	}
	if res, ok := d.FastClassifyWithProfile(nil, "怎么报修", p); ok {
		t.Errorf("mixed-intent message must not take fast path, got %+v", res)
	}
}

func TestResolveIntentUsesConfiguredKeys(t *testing.T) {
	p := testProfile()
	if got := ResolveIntent("repair", p); got != "repair" {
		t.Fatalf("key should resolve, got %q", got)
	}
	if got := ResolveIntent("报修", p); got != "repair" {
		t.Fatalf("label should resolve, got %q", got)
	}
	if got := ResolveIntent("unknown-key", p); got != "other" {
		t.Fatalf("unknown key should fall back to other, got %q", got)
	}
}
