package knowledge

import (
	"context"
	"testing"
)

func TestEvaluationScoring(t *testing.T) {
	// Exercise the metric math with a deterministic rank order, independent of
	// PostgreSQL/Qdrant so CI can enforce the baseline everywhere.
	got := []EvaluationCaseResult{
		scoreEvaluationCase([]string{"a", "x"}, []string{"a"}),
		scoreEvaluationCase([]string{"x", "a"}, []string{"a"}),
		scoreEvaluationCase([]string{"x", "y"}, []string{"a"}),
	}
	if !got[0].Hit || got[0].ReciprocalRank != 1 {
		t.Fatalf("rank 1 should hit with RR 1: %+v", got[0])
	}
	if got[1].ReciprocalRank != 0.5 {
		t.Fatalf("rank 2 should have RR 0.5: %+v", got[1])
	}
	if got[2].Hit || got[2].Recall != 0 {
		t.Fatalf("missing rank should be a miss: %+v", got[2])
	}
}

func TestEvaluationRejectsEmptyInputs(t *testing.T) {
	if _, err := EvaluateRetrieval(context.Background(), nil, nil, 4, 0.8); err == nil {
		t.Fatal("empty dataset must be rejected")
	}
	if _, err := EvaluateRetrieval(context.Background(), nil, []EvaluationCase{{Query: "q", ExpectedFAQIDs: []string{"a"}}}, 0, 0.8); err == nil {
		t.Fatal("invalid top_k must be rejected")
	}
}
