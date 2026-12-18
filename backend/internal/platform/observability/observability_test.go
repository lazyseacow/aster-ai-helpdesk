package observability

import (
	"strings"
	"testing"
	"time"
)

func TestMetricsExposeRAGStagesTokensAndEstimatedCost(t *testing.T) {
	stage := "unit_" + strings.ReplaceAll(t.Name(), "/", "_")
	Stage(stage, 125*time.Millisecond, "ok")
	LLMTokens("openai:test-model", "answer", 1000, 500, 0.0025)
	SetQueueGauge("unit_queue", "pending", 3)

	text := MetricsText()
	for _, want := range []string{
		`aster_rag_stage_duration_ms_sum{stage="` + stage + `"} 125.000`,
		`aster_rag_stage_duration_ms_count{stage="` + stage + `"} 1`,
		`aster_rag_stage_histogram_ms_bucket{stage="` + stage + `",le="100"} 0`,
		`aster_rag_stage_histogram_ms_bucket{stage="` + stage + `",le="250"} 1`,
		`aster_rag_stage_histogram_ms_bucket{stage="` + stage + `",le="+Inf"} 1`,
		`aster_rag_stage_histogram_ms_count{stage="` + stage + `"} 1`,
		`aster_rag_stage_total{stage="` + stage + `",outcome="ok"} 1`,
		`aster_llm_tokens_total{engine="test-model",operation="answer",kind="prompt"} 1000`,
		`aster_llm_tokens_total{engine="test-model",operation="answer",kind="completion"} 500`,
		`aster_llm_estimated_cost_usd_total{engine="test-model",operation="answer"} 0.00250000`,
		`aster_queue_items{queue="unit_queue",state="pending"} 3`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("metrics output missing %q:\n%s", want, text)
		}
	}
}

func TestMissingProviderUsageIsNotFabricated(t *testing.T) {
	LLMTokens("openai:test-model", "no-usage", 0, 0, 99)
	after := MetricsText()
	if strings.Contains(after, `operation="no-usage"`) {
		t.Fatalf("zero token usage must not create an estimated metric:\n%s", after)
	}
}

func TestEventCountersExposeFixedLabels(t *testing.T) {
	event := "unit_event_" + strings.ReplaceAll(t.Name(), "/", "_")
	IncEvent(event, "created")
	IncEvent(event, "created")
	text := MetricsText()
	for _, want := range []string{
		"# TYPE aster_events_total counter",
		`aster_events_total{event="` + event + `",label="created"} 2`,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("metrics output missing %q:\n%s", want, text)
		}
	}
}
