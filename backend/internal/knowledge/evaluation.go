package knowledge

import (
	"context"
	"fmt"
	"strings"
)

type EvaluationCase struct {
	Query          string   `json:"query"`
	ExpectedFAQIDs []string `json:"expected_faq_ids"`
	ExpectedIntent string   `json:"expected_intent,omitempty"`
}

type EvaluationCaseResult struct {
	Query          string   `json:"query"`
	ExpectedFAQIDs []string `json:"expected_faq_ids"`
	RankedFAQIDs   []string `json:"ranked_faq_ids"`
	Hit            bool     `json:"hit"`
	Recall         float64  `json:"recall"`
	ReciprocalRank float64  `json:"reciprocal_rank"`
}

type EvaluationSummary struct {
	Cases      int                    `json:"cases"`
	TopK       int                    `json:"top_k"`
	HitRate    float64                `json:"hit_rate"`
	Recall     float64                `json:"recall"`
	MRR        float64                `json:"mrr"`
	MinHitRate float64                `json:"min_hit_rate"`
	Passed     bool                   `json:"passed"`
	Results    []EvaluationCaseResult `json:"results"`
}

type evaluationSearcher interface {
	Search(ctx context.Context, query, intent string, limit int) ([]Hit, error)
}

func EvaluateRetrieval(ctx context.Context, ret evaluationSearcher, cases []EvaluationCase, topK int, minHitRate float64) (*EvaluationSummary, error) {
	if len(cases) == 0 {
		return nil, fmt.Errorf("评测问题不能为空")
	}
	if topK <= 0 || topK > 20 {
		return nil, fmt.Errorf("top_k 需在 1–20 之间")
	}
	if minHitRate < 0 || minHitRate > 1 {
		return nil, fmt.Errorf("min_hit_rate 需在 0–1 之间")
	}
	out := &EvaluationSummary{Cases: len(cases), TopK: topK, MinHitRate: minHitRate, Results: make([]EvaluationCaseResult, 0, len(cases))}
	var hits, recallSum, rrSum float64
	for i, c := range cases {
		query := strings.TrimSpace(c.Query)
		if query == "" || len(c.ExpectedFAQIDs) == 0 {
			return nil, fmt.Errorf("第 %d 条评测需要 query 和 expected_faq_ids", i+1)
		}
		got, err := ret.Search(ctx, query, c.ExpectedIntent, topK)
		if err != nil {
			return nil, err
		}
		ranked := make([]string, 0, len(got))
		for _, h := range got {
			ranked = append(ranked, h.FAQ.ID)
		}
		res := scoreEvaluationCase(ranked, c.ExpectedFAQIDs)
		res.Query = query
		if res.Hit {
			hits++
		}
		recallSum += res.Recall
		rrSum += res.ReciprocalRank
		out.Results = append(out.Results, res)
	}
	out.HitRate = round4(hits / float64(len(cases)))
	out.Recall = round4(recallSum / float64(len(cases)))
	out.MRR = round4(rrSum / float64(len(cases)))
	out.Passed = out.HitRate >= minHitRate
	return out, nil
}

func scoreEvaluationCase(rankedIDs, expectedIDs []string) EvaluationCaseResult {
	expected := map[string]bool{}
	for _, id := range expectedIDs {
		expected[id] = true
	}
	res := EvaluationCaseResult{ExpectedFAQIDs: expectedIDs, RankedFAQIDs: append([]string{}, rankedIDs...)}
	rank := 0
	found := map[string]bool{}
	for j, id := range rankedIDs {
		if expected[id] && !found[id] {
			found[id] = true
			if rank == 0 {
				rank = j + 1
			}
		}
	}
	res.Hit = len(found) > 0
	if len(expected) > 0 {
		res.Recall = float64(len(found)) / float64(len(expected))
	}
	if rank > 0 {
		res.ReciprocalRank = 1 / float64(rank)
	}
	return res
}
