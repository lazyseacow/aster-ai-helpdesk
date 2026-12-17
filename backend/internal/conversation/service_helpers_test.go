package conversation

import (
	"strings"
	"testing"

	"aster-support/internal/knowledge"
)

func TestWantsHuman(t *testing.T) {
	for _, text := range []string{"人工", "转人工", "人工客服在吗", "我要人工客服"} {
		if !wantsHuman(text) {
			t.Errorf("wantsHuman(%q) = false, want true", text)
		}
	}
	for _, text := range []string{"退款多久到账", "人工客服几点上班", "人工客服的服务时间是？", ""} {
		if wantsHuman(text) {
			t.Errorf("wantsHuman(%q) = true, want false", text)
		}
	}
}

func TestTitleFromText(t *testing.T) {
	if got := titleFromText(" \n\t "); got != "新对话" {
		t.Fatalf("empty title = %q, want 新对话", got)
	}
	if got := titleFromText("  退款   多久\n到账 "); got != "退款 多久 到账" {
		t.Fatalf("normalized title = %q", got)
	}
	long := strings.Repeat("长", 30)
	if got, want := titleFromText(long), strings.Repeat("长", 24)+"…"; got != want {
		t.Fatalf("long title = %q, want %q", got, want)
	}
}

func TestToAIHistoryFiltersAndKeepsLatest(t *testing.T) {
	msgs := []Message{
		{Role: "system", Content: "sys"},
		{Role: "user", Content: "u1"},
		{Role: "assistant", Content: "a1", Handoff: true},
		{Role: "assistant", Content: "a2"},
		{Role: "agent", Content: "ag"},
		{Role: "user", Content: "u2"},
	}
	got := toAIHistory(msgs, 3)
	if len(got) != 3 {
		t.Fatalf("len(toAIHistory) = %d, want 3: %+v", len(got), got)
	}
	want := []struct{ role, content string }{
		{"assistant", "a2"},
		{"agent", "ag"},
		{"user", "u2"},
	}
	for i := range want {
		if got[i].Role != want[i].role || got[i].Content != want[i].content {
			t.Fatalf("history[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
	if got := toAIHistory(msgs, 0); len(got) != 0 {
		t.Fatalf("toAIHistory(max=0) = %+v, want empty", got)
	}
}

func TestSelectCited(t *testing.T) {
	hits := []knowledge.Hit{
		{FAQ: knowledge.FAQ{ID: "f1", Question: "q1", Category: "refund"}, Score: 0.9},
		{FAQ: knowledge.FAQ{ID: "f2", Question: "q2", Category: "refund"}, Score: 0.8},
		{FAQ: knowledge.FAQ{ID: "f3", Question: "q3", Category: "order_query"}, Score: 0.7},
	}

	cited := selectCited(hits, []string{"f2"})
	if len(cited) != 1 || cited[0].FAQID != "f2" || cited[0].Score != 0.8 {
		t.Fatalf("cited = %+v, want only f2", cited)
	}

	fallback := selectCited(hits, nil)
	if len(fallback) != 2 || fallback[0].FAQID != "f1" || fallback[1].FAQID != "f2" {
		t.Fatalf("fallback = %+v, want first two hits", fallback)
	}

	unknown := selectCited(hits, []string{"missing"})
	if len(unknown) != 2 || unknown[0].FAQID != "f1" || unknown[1].FAQID != "f2" {
		t.Fatalf("unknown cited fallback = %+v, want first two hits", unknown)
	}
}

func TestValidRetrievalHitsUsesInclusiveThreshold(t *testing.T) {
	hits := []knowledge.Hit{
		{FAQ: knowledge.FAQ{ID: "low"}, Score: 0.3999},
		{FAQ: knowledge.FAQ{ID: "edge"}, Score: 0.40},
		{FAQ: knowledge.FAQ{ID: "high"}, Score: 0.75},
	}
	got := validRetrievalHits(hits, 0.40)
	if len(got) != 2 || got[0].FAQ.ID != "edge" || got[1].FAQ.ID != "high" {
		t.Fatalf("validRetrievalHits = %+v, want edge and high", got)
	}
}
