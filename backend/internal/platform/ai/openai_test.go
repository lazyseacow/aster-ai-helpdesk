package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestOpenAIClassifyAndAnswer(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Errorf("missing bearer token")
		}
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		msgs := req["messages"].([]any)
		first := msgs[0].(map[string]any)
		if first["role"] != "system" || first["content"] == "" {
			t.Errorf("first message must be an application-owned system message")
		}
		calls++
		var content string
		if calls == 1 {
			content = "```json\n{\"intent\":\"question\",\"confidence\":0.93,\"reason\":\"用户咨询办理流程\",\"search_query\":\"服务办理流程\"}\n```"
		} else {
			content = `{"answer":"您可以在服务页面提交申请，通常 3 个工作日内处理。","grounded":true,"need_human":false,"confidence":0.88,"cited_faq_ids":["faq-2"]}`
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"role": "assistant", "content": content}}},
		})
	}))
	defer srv.Close()

	client := NewOpenAIClient(srv.URL, "test-key", "test-model", 0.2, 500, 5*time.Second)
	res, err := client.ClassifyIntent(context.Background(), []Message{{Role: "user", Content: "如何申请服务"}}, "那需要多久？")
	if err != nil {
		t.Fatalf("classify: %v", err)
	}
	if res.Intent != "question" || res.Confidence != 0.93 || res.SearchQuery != "服务办理流程" {
		t.Fatalf("unexpected intent result: %+v", res)
	}

	ans, err := client.Answer(context.Background(), AnswerRequest{
		Question: "需要准备哪些材料？",
		Intent:   "question",
		History:  []Message{{Role: "user", Content: "如何申请服务"}},
		FAQs:     []FAQContext{{ID: "faq-2", Question: "服务办理流程是什么？", Answer: "在服务页面提交申请，通常 3 个工作日内处理。", Category: "guide"}},
	})
	if err != nil {
		t.Fatalf("answer: %v", err)
	}
	if !ans.Grounded || ans.NeedHuman || ans.Answer == "" || len(ans.CitedFAQIDs) != 1 || ans.CitedFAQIDs[0] != "faq-2" {
		t.Fatalf("unexpected answer result: %+v", ans)
	}
}

func TestOpenAIFallsBackWithoutResponseFormat(t *testing.T) {
	var attempts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		if _, ok := req["response_format"]; ok {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"response_format is not supported by this model"}}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": `{"intent":"issue","confidence":0.8,"reason":"反馈系统故障","search_query":"系统报错无法使用"}`}}},
		})
	}))
	defer srv.Close()
	client := NewOpenAIClient(srv.URL, "k", "m", 0.2, 300, 5*time.Second)
	res, err := client.ClassifyIntent(context.Background(), nil, "系统一直报错无法使用")
	if err != nil {
		t.Fatalf("expected fallback to succeed, got %v", err)
	}
	if attempts != 2 || res.Intent != "issue" {
		t.Fatalf("expected 2 attempts and issue, got attempts=%d res=%+v", attempts, res)
	}
}

func TestOpenAIUpstreamErrorIsReported(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":{"message":"rate limit"}}`))
	}))
	defer srv.Close()
	client := NewOpenAIClient(srv.URL, "k", "m", 0.2, 300, 5*time.Second)
	_, err := client.Answer(context.Background(), AnswerRequest{Question: "q", FAQs: []FAQContext{{ID: "1"}}})
	if err == nil || !strings.Contains(err.Error(), "429") {
		t.Fatalf("expected upstream status error, got %v", err)
	}
}

func TestOpenAIEmbedder(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embeddings" {
			http.NotFound(w, r)
			return
		}
		var req struct {
			Input []string `json:"input"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		data := make([]map[string]any, 0, len(req.Input))
		for i := range req.Input {
			data = append(data, map[string]any{"index": i, "embedding": []float32{3, 4, 0, 0}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer srv.Close()

	emb := NewOpenAIEmbedder(srv.URL, "k", "text-embedding-test", 4)
	vecs, err := emb.Embed(context.Background(), []string{"a", "b"})
	if err != nil {
		t.Fatalf("embed: %v", err)
	}
	if len(vecs) != 2 || len(vecs[0]) != 4 {
		t.Fatalf("unexpected vectors: %+v", vecs)
	}
	if v := vecs[0][0]; v < 0.59 || v > 0.61 {
		t.Fatalf("expected L2-normalized vector, got %v", v)
	}

	bad := NewOpenAIEmbedder(srv.URL, "k", "text-embedding-test", 8)
	if _, err := bad.Embed(context.Background(), []string{"a"}); err == nil || !strings.Contains(err.Error(), "EMBEDDING_DIM") {
		t.Fatalf("expected dimension mismatch error, got %v", err)
	}
}

func TestOpenAIAnswerStreamsDeltas(t *testing.T) {
	answerJSON := `{"grounded":true,"need_human":false,"confidence":0.91,"cited_faq_ids":["faq-2"],"answer":"您可以在服务页面提交申请，\n通常 3 个工作日内处理。"}`
	var sawStream bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req map[string]any
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if stream, _ := req["stream"].(bool); !stream {
			t.Errorf("expected stream=true for streaming answer request")
		} else {
			sawStream = true
		}
		w.Header().Set("Content-Type", "text/event-stream")
		flusher := w.(http.Flusher)
		// Split the JSON into small fragments (on rune boundaries, like real
		// token streams) so tokens land mid-key, mid-escape and mid-answer.
		runes := []rune(answerJSON)
		const step = 5
		for i := 0; i < len(runes); i += step {
			end := i + step
			if end > len(runes) {
				end = len(runes)
			}
			chunk, _ := json.Marshal(map[string]any{
				"choices": []map[string]any{{"delta": map[string]any{"content": string(runes[i:end])}}},
			})
			_, _ = w.Write([]byte("data: " + string(chunk) + "\n\n"))
			flusher.Flush()
		}
		_, _ = w.Write([]byte("data: {\"choices\":[],\"usage\":{\"prompt_tokens\":120,\"completion_tokens\":35,\"total_tokens\":155}}\n\n"))
		_, _ = w.Write([]byte("data: [DONE]\n\n"))
		flusher.Flush()
	}))
	defer srv.Close()

	client := NewOpenAIClient(srv.URL, "k", "m", 0.2, 500, 5*time.Second)
	var streamed strings.Builder
	res, err := client.Answer(context.Background(), AnswerRequest{
		Question:            "办理需要多久？",
		FAQs:                []FAQContext{{ID: "faq-2", Question: "服务办理流程是什么？", Answer: "在服务页面提交申请，通常 3 个工作日内处理。", Category: "guide"}},
		ConfidenceThreshold: 0.55,
		AllowedFAQIDs:       []string{"faq-2"},
		OnDelta:             func(d string) { streamed.WriteString(d) },
	})
	if err != nil {
		t.Fatalf("streaming answer: %v", err)
	}
	if !sawStream {
		t.Fatal("expected a streaming upstream request")
	}
	if !res.Grounded || res.NeedHuman || res.Confidence != 0.91 || len(res.CitedFAQIDs) != 1 || res.CitedFAQIDs[0] != "faq-2" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if streamed.String() != res.Answer {
		t.Fatalf("streamed text = %q, want %q", streamed.String(), res.Answer)
	}
	if !strings.Contains(streamed.String(), "3 个工作日") || !strings.Contains(streamed.String(), "\n通常") {
		t.Fatalf("streamed text missing decoded content: %q", streamed.String())
	}
	if res.Usage.PromptTokens != 120 || res.Usage.CompletionTokens != 35 || res.Usage.TotalTokens != 155 {
		t.Fatalf("provider usage not preserved: %+v", res.Usage)
	}
}

func TestOpenAIAnswerStreamWithholdsUnknownCitation(t *testing.T) {
	answerJSON := `{"grounded":true,"need_human":false,"confidence":0.91,"cited_faq_ids":["faq-fabricated"],"answer":"不应展示的回答"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		chunk, _ := json.Marshal(map[string]any{
			"choices": []map[string]any{{"delta": map[string]any{"content": answerJSON}}},
		})
		_, _ = w.Write([]byte("data: " + string(chunk) + "\n\ndata: [DONE]\n\n"))
	}))
	defer srv.Close()

	client := NewOpenAIClient(srv.URL, "k", "m", 0.2, 500, 5*time.Second)
	var deltas []string
	res, err := client.Answer(context.Background(), AnswerRequest{
		Question:            "需要准备什么材料？",
		FAQs:                []FAQContext{{ID: "faq-1"}},
		AllowedFAQIDs:       []string{"faq-1"},
		ConfidenceThreshold: 0.55,
		OnDelta:             func(d string) { deltas = append(deltas, d) },
	})
	if err != nil {
		t.Fatalf("answer: %v", err)
	}
	if len(deltas) != 0 {
		t.Fatalf("unknown-citation answers must not stream text, got %q", deltas)
	}
	if len(res.CitedFAQIDs) != 1 || res.CitedFAQIDs[0] != "faq-fabricated" {
		t.Fatalf("final validation needs the raw citation for the service gate: %+v", res)
	}
}

func TestOpenAIAnswerStreamFallsBackWithoutStreamOptions(t *testing.T) {
	var calls int
	answerJSON := `{"grounded":true,"need_human":false,"confidence":0.91,"cited_faq_ids":["faq-1"],"answer":"兼容回答"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		if _, ok := req["stream_options"]; ok {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":{"message":"stream_options is not supported"}}`))
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		chunk, _ := json.Marshal(map[string]any{
			"choices": []map[string]any{{"delta": map[string]any{"content": answerJSON}}},
		})
		_, _ = w.Write([]byte("data: " + string(chunk) + "\n\ndata: [DONE]\n\n"))
	}))
	defer srv.Close()

	client := NewOpenAIClient(srv.URL, "k", "m", 0.2, 500, 5*time.Second)
	var streamed strings.Builder
	res, err := client.Answer(context.Background(), AnswerRequest{
		Question:            "多久能办完？",
		FAQs:                []FAQContext{{ID: "faq-1"}},
		AllowedFAQIDs:       []string{"faq-1"},
		ConfidenceThreshold: 0.55,
		OnDelta:             func(d string) { streamed.WriteString(d) },
	})
	if err != nil {
		t.Fatalf("expected stream_options fallback to succeed, got %v", err)
	}
	if calls != 2 || res.Answer != "兼容回答" || streamed.String() != "兼容回答" {
		t.Fatalf("calls=%d result=%+v streamed=%q", calls, res, streamed.String())
	}
}

func TestOpenAIReportsNonStreamUsage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": `{"intent":"question","confidence":0.9,"reason":"咨询","search_query":"办理"}`}}},
			"usage":   map[string]any{"prompt_tokens": 30, "completion_tokens": 12, "total_tokens": 42},
		})
	}))
	defer srv.Close()

	client := NewOpenAIClient(srv.URL, "k", "m", 0.2, 300, 5*time.Second)
	res, err := client.ClassifyIntent(context.Background(), nil, "如何办理？")
	if err != nil {
		t.Fatalf("classify: %v", err)
	}
	if res.Usage.PromptTokens != 30 || res.Usage.CompletionTokens != 12 || res.Usage.TotalTokens != 42 {
		t.Fatalf("provider usage not preserved: %+v", res.Usage)
	}
}

func TestOpenAIAnswerStreamWithheldWhenHandoff(t *testing.T) {
	answerJSON := `{"grounded":false,"need_human":true,"confidence":0.3,"cited_faq_ids":[],"answer":"抱歉，需要转人工客服处理。"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		chunk, _ := json.Marshal(map[string]any{
			"choices": []map[string]any{{"delta": map[string]any{"content": answerJSON}}},
		})
		_, _ = w.Write([]byte("data: " + string(chunk) + "\n\ndata: [DONE]\n\n"))
	}))
	defer srv.Close()

	client := NewOpenAIClient(srv.URL, "k", "m", 0.2, 500, 5*time.Second)
	var deltas []string
	res, err := client.Answer(context.Background(), AnswerRequest{
		Question:            "帮我核实一下我的具体办理进度",
		FAQs:                []FAQContext{{ID: "faq-1"}},
		ConfidenceThreshold: 0.55,
		OnDelta:             func(d string) { deltas = append(deltas, d) },
	})
	if err != nil {
		t.Fatalf("answer: %v", err)
	}
	if len(deltas) != 0 {
		t.Fatalf("handoff answers must not stream text, got %q", deltas)
	}
	if res.Grounded || !res.NeedHuman {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestOpenAIAnswerStreamFallsBackToBuffered(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		var req map[string]any
		_ = json.NewDecoder(r.Body).Decode(&req)
		if stream, _ := req["stream"].(bool); stream {
			// Gateway ignores stream=true and answers with a plain JSON body.
			_ = json.NewEncoder(w).Encode(map[string]any{
				"choices": []map[string]any{{"message": map[string]any{"content": `{"grounded":true}`}}},
			})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": `{"grounded":true,"need_human":false,"confidence":0.9,"cited_faq_ids":["faq-1"],"answer":"缓冲模式回答"}`}}},
		})
	}))
	defer srv.Close()

	client := NewOpenAIClient(srv.URL, "k", "m", 0.2, 500, 5*time.Second)
	var deltas []string
	res, err := client.Answer(context.Background(), AnswerRequest{
		Question:            "办理需要多久？",
		FAQs:                []FAQContext{{ID: "faq-1"}},
		ConfidenceThreshold: 0.55,
		OnDelta:             func(d string) { deltas = append(deltas, d) },
	})
	if err != nil {
		t.Fatalf("expected buffered fallback to succeed, got %v", err)
	}
	if calls < 2 {
		t.Fatalf("expected a buffered retry, got %d calls", calls)
	}
	if res.Answer != "缓冲模式回答" || len(deltas) != 0 {
		t.Fatalf("unexpected result=%+v deltas=%q", res, deltas)
	}
}

func TestDemoEngineFollowUpAndOutOfScope(t *testing.T) {
	d := NewDemoEngine()
	p := testProfile()
	ctx := WithBusinessProfile(context.Background(), p)
	hist := []Message{{Role: "user", Content: "厨房漏水，设施坏了要报修"}, {Role: "assistant", Content: "..."}}
	res, _ := d.ClassifyIntent(ctx, hist, "那多久能修好？")
	if res.Intent != "repair" {
		t.Fatalf("expected follow-up to stay repair, got %+v", res)
	}
	if !strings.Contains(res.SearchQuery, "漏水") || !strings.Contains(res.SearchQuery, "多久") {
		t.Fatalf("expected rewritten search query to include context, got %q", res.SearchQuery)
	}
	res2, _ := d.ClassifyIntent(ctx, hist, "具体流程怎么走")
	if res2.Intent != "question" {
		t.Fatalf("explicit new intent must override old context, got %+v", res2)
	}
	ans, _ := d.Answer(ctx, AnswerRequest{})
	if !ans.NeedHuman || ans.Grounded {
		t.Fatalf("empty knowledge must hand off, got %+v", ans)
	}
}
