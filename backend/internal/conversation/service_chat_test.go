package conversation

import (
	"context"
	"testing"

	"aster-ai-helpdesk/internal/platform/ai"
	"aster-ai-helpdesk/internal/platform/config"
)

type countingLLM struct{ classifyCalls int }

func (c *countingLLM) Name() string { return "openai:test" }

func (c *countingLLM) ClassifyIntent(_ context.Context, _ []ai.Message, text string) (ai.IntentResult, error) {
	c.classifyCalls++
	return ai.IntentResult{Intent: "question", Confidence: 0.8, Reason: "llm", SearchQuery: text}, nil
}

func (c *countingLLM) Answer(_ context.Context, _ ai.AnswerRequest) (ai.AnswerResult, error) {
	return ai.AnswerResult{Answer: "ok", Grounded: true, Confidence: 0.9}, nil
}

func newTestService(fast bool) (*Service, *countingLLM) {
	llm := &countingLLM{}
	return &Service{cfg: &config.Config{IntentFastPath: fast}, llm: llm, demo: ai.NewDemoEngine()}, llm
}

func TestClassifyFastPathSkipsLLMForStrongSignal(t *testing.T) {
	svc, llm := newTestService(true)
	res, fast, err := svc.classify(context.Background(), nil, "系统一直报错，无法使用")
	if err != nil {
		t.Fatal(err)
	}
	if !fast {
		t.Fatal("strong-signal message should take the fast path")
	}
	if res.Intent != "issue" || res.SearchQuery != "系统一直报错，无法使用" {
		t.Fatalf("unexpected fast-path result: %+v", res)
	}
	if llm.classifyCalls != 0 {
		t.Fatalf("LLM classify called %d times, want 0", llm.classifyCalls)
	}
}

func TestClassifyFollowUpStillUsesLLM(t *testing.T) {
	svc, llm := newTestService(true)
	history := []ai.Message{{Role: "user", Content: "系统一直报错，无法使用"}}
	res, fast, err := svc.classify(context.Background(), history, "那用别的办法呢？")
	if err != nil {
		t.Fatal(err)
	}
	if fast {
		t.Fatal("context-dependent follow-up must not use the fast path")
	}
	if llm.classifyCalls != 1 {
		t.Fatalf("LLM classify called %d times, want 1", llm.classifyCalls)
	}
	if res.Reason != "llm" {
		t.Fatalf("expected result from LLM, got %+v", res)
	}
}

func TestClassifyFastPathCanBeDisabled(t *testing.T) {
	svc, llm := newTestService(false)
	_, fast, err := svc.classify(context.Background(), nil, "系统一直报错，无法使用")
	if err != nil {
		t.Fatal(err)
	}
	if fast || llm.classifyCalls != 1 {
		t.Fatalf("fast=%v llmCalls=%d, want fast=false and 1 LLM call", fast, llm.classifyCalls)
	}
}
