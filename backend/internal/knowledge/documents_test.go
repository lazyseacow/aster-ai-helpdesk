package knowledge

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestChunkDocumentHeadingsAndOverlap(t *testing.T) {
	content := "# 退款政策\n\n请在签收后 7 个工作日内提交退款申请。\n\n审核通过后 3–5 个工作日退回。\n\n## 长章节\n\n" + strings.Repeat("这是一段需要切分的说明文字。", 28)
	chunks := ChunkDocument(content, 200, 20)
	if len(chunks) < 3 {
		t.Fatalf("expected paragraph and long-section chunks, got %d: %+v", len(chunks), chunks)
	}
	if chunks[0].Heading != "退款政策" || !strings.Contains(chunks[0].Content, "7 个工作日") {
		t.Fatalf("first chunk did not preserve heading/body: %+v", chunks[0])
	}
	longCount := 0
	for _, ch := range chunks {
		if ch.CharCount != utf8.RuneCountInString(ch.Content) {
			t.Fatalf("char count mismatch: %+v", ch)
		}
		if ch.Heading == "长章节" {
			longCount++
			if ch.CharCount > 200 {
				t.Fatalf("chunk with heading exceeded max runes: %d", ch.CharCount)
			}
		}
	}
	if longCount < 2 {
		t.Fatalf("long section should be split into multiple chunks, got %d", longCount)
	}
	empty := ChunkDocument(" \n\n# 只有标题\n", 200, 20)
	if len(empty) != 0 {
		t.Fatalf("heading-only document should yield no chunks, got %+v", empty)
	}
}

func TestExtractHTMLTextAndSafeFetch(t *testing.T) {
	html := `<html><head><title>退款 &amp; 售后</title><script>alert(1)</script></head><body><h1>退款</h1><p>请在 7 个工作日 内提交。</p></body></html>`
	text := extractHTMLText(html)
	if strings.Contains(text, "alert") || !strings.Contains(text, "7 个工作日") {
		t.Fatalf("unexpected extracted HTML text: %q", text)
	}
	if _, err := safeDocumentURL("http://127.0.0.1/private", false); err == nil {
		t.Fatal("private/loopback URL must be rejected by default")
	}
	if _, err := safeDocumentURL("ftp://example.com/a", true); err == nil {
		t.Fatal("non-http URL must be rejected")
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/final", http.StatusFound)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><head><title>测试页面</title></head><body><p>网页知识来源正文内容</p></body></html>`))
	}))
	defer srv.Close()
	title, text, err := fetchDocumentSource(context.Background(), srv.URL+"/page", true)
	if err != nil {
		t.Fatalf("safe fetch with explicit test opt-in failed: %v", err)
	}
	if title != "测试页面" || !strings.Contains(text, "网页知识来源正文内容") {
		t.Fatalf("unexpected fetched page: title=%q text=%q", title, text)
	}
	if _, _, err := fetchDocumentSource(context.Background(), srv.URL+"/redirect", true); err == nil {
		t.Fatal("redirects must not be followed")
	}
}

func TestDocumentWarningsAndSimilarity(t *testing.T) {
	now := time.Date(2026, 12, 17, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Hour)
	doc := KnowledgeDocument{
		ID: "doc-new", GroupID: "group-new", Title: "新政策", SourceURL: "https://example.com/policy", ValidUntil: &past,
	}
	chunks := []KnowledgeChunk{{ID: "c1", Ordinal: 0, CharCount: 20, Content: "退款申请需要在签收后7个工作日内提交，审核通过后3-5个工作日退回。"}}
	faqs := []FAQ{{
		ID: "f1", DocumentID: "old-doc", IsActive: true, Question: "退款怎么申请？",
		Answer: "退款申请需要在签收后7个工作日内提交，审核通过后3-5个工作日退回。", ValidUntil: nil,
	}}
	docs := []KnowledgeDocument{
		doc,
		{ID: "old-doc", GroupID: "old-group", Title: "旧文档", SourceURL: "https://example.com/policy", Status: "published"},
	}
	warnings := documentWarnings(doc, chunks, faqs, docs, now)
	codes := map[string]bool{}
	for _, w := range warnings {
		codes[w.Code] = true
	}
	for _, want := range []string{"expired", "duplicate_source", "similar_faq"} {
		if !codes[want] {
			t.Fatalf("missing warning code %q; got %+v", want, warnings)
		}
	}
	if got := textBigramSimilarity("你好，世界", "你好世界"); got != 1 {
		t.Fatalf("punctuation-insensitive similarity = %v, want 1", got)
	}
}

func TestDocumentChunkQuestionTruncatesToFAQConstraint(t *testing.T) {
	longTitle := strings.Repeat("标", 199)
	q := documentChunkQuestion(longTitle, "很长的章节标题", 0)
	if n := utf8.RuneCountInString(q); n != 200 {
		t.Fatalf("question length = %d, want 200", n)
	}
	q2 := documentChunkQuestion("标题", "", 2)
	if q2 != "标题 · 第 3 段" {
		t.Fatalf("fallback question = %q", q2)
	}
}
