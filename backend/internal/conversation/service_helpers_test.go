package conversation

import (
	"strings"
	"testing"

	"aster-ai-helpdesk/internal/knowledge"
	"aster-ai-helpdesk/internal/platform/ai"
)

func TestWantsHuman(t *testing.T) {
	for _, text := range []string{"人工", "转人工", "人工客服在吗", "我要人工客服"} {
		if !wantsHuman(text) {
			t.Errorf("wantsHuman(%q) = false, want true", text)
		}
	}
	for _, text := range []string{"如何办理业务", "人工客服几点上班", "人工客服的服务时间是？", ""} {
		if wantsHuman(text) {
			t.Errorf("wantsHuman(%q) = true, want false", text)
		}
	}
}

func TestTitleFromText(t *testing.T) {
	if got := titleFromText(" \n\t "); got != "新对话" {
		t.Fatalf("empty title = %q, want 新对话", got)
	}
	if got := titleFromText("  系统   报错\n怎么办 "); got != "系统 报错 怎么办" {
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
		{FAQ: knowledge.FAQ{ID: "f1", Question: "q1", Category: "guide"}, Score: 0.9},
		{FAQ: knowledge.FAQ{ID: "f2", Question: "q2", Category: "guide"}, Score: 0.8},
		{FAQ: knowledge.FAQ{ID: "f3", Question: "q3", Category: "policy"}, Score: 0.7},
	}

	cited := selectCited(hits, []string{"f2"})
	if len(cited) != 1 || cited[0].FAQID != "f2" || cited[0].Score != 0.8 {
		t.Fatalf("cited = %+v, want only f2", cited)
	}

	none := selectCited(hits, nil)
	if len(none) != 0 {
		t.Fatalf("citations without model attribution = %+v, want none", none)
	}

	unknown := selectCited(hits, []string{"missing"})
	if len(unknown) != 0 {
		t.Fatalf("unknown cited IDs = %+v, want none", unknown)
	}
}

func TestVerifyGroundedAnswerRequiresValidCitations(t *testing.T) {
	hits := []knowledge.Hit{
		{FAQ: knowledge.FAQ{ID: "f1", Question: "q1", Answer: "a1", Category: "guide"}, Score: 0.9},
		{FAQ: knowledge.FAQ{ID: "f2", Question: "q2", Answer: "a2", Category: "guide"}, Score: 0.8},
	}
	base := ai.AnswerResult{Grounded: true, NeedHuman: false, Confidence: 0.9, Answer: "基于知识的回答", CitedFAQIDs: []string{"f1"}}

	ok, reason, cited := verifyGroundedAnswer(base, hits, 0.55)
	if !ok || reason != "" || len(cited) != 1 || cited[0].FAQID != "f1" {
		t.Fatalf("valid answer rejected: ok=%v reason=%q cited=%+v", ok, reason, cited)
	}

	missing := base
	missing.CitedFAQIDs = nil
	if ok, reason, _ := verifyGroundedAnswer(missing, hits, 0.55); ok || reason != handoffCitation {
		t.Fatalf("missing citations: ok=%v reason=%q, want citation_invalid", ok, reason)
	}

	invalid := base
	invalid.CitedFAQIDs = []string{"f1", "fabricated"}
	if ok, reason, _ := verifyGroundedAnswer(invalid, hits, 0.55); ok || reason != handoffCitation {
		t.Fatalf("fabricated mixed citation: ok=%v reason=%q, want citation_invalid", ok, reason)
	}

	low := base
	low.Confidence = 0.4
	if ok, reason, _ := verifyGroundedAnswer(low, hits, 0.55); ok || reason != handoffLowConf {
		t.Fatalf("low confidence: ok=%v reason=%q, want low_confidence", ok, reason)
	}

	handoff := base
	handoff.NeedHuman = true
	if ok, reason, _ := verifyGroundedAnswer(handoff, hits, 0.55); ok || reason != handoffInsufficient {
		t.Fatalf("model handoff: ok=%v reason=%q, want llm_insufficient", ok, reason)
	}

	ungrounded := base
	ungrounded.Grounded = false
	if ok, reason, _ := verifyGroundedAnswer(ungrounded, hits, 0.55); ok || reason != handoffInsufficient {
		t.Fatalf("ungrounded answer: ok=%v reason=%q, want llm_insufficient", ok, reason)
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

func TestFaqHitToRefCarriesDocumentChunkCitation(t *testing.T) {
	hit := knowledge.Hit{FAQ: knowledge.FAQ{
		ID: "f1", Question: "退款政策 · 申请时限", Answer: "7 个工作日内提交", Category: "policy", Version: 3,
		DocumentID: "doc1", ChunkID: "chunk1", SourceTitle: "退款政策", SourceURL: "https://example.com/policy",
	}}
	ref := faqHitToRef(hit)
	if ref.DocumentID != "doc1" || ref.ChunkID != "chunk1" || ref.SourceTitle != "退款政策" ||
		ref.SourceURL != "https://example.com/policy" || ref.Version != 3 {
		t.Fatalf("chunk citation metadata lost: %+v", ref)
	}
}
