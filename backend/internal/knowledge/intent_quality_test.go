package knowledge

import (
	"context"
	"strings"
	"testing"

	"aster-support/internal/platform/ai"
)

// TestDemoIntentMatchesKnowledgeCategories keeps the deterministic fallback
// classifier aligned with the knowledge-base evaluation questions. General
// FAQ entries (coupons, points, human-service hours) map to intent "other".
func TestDemoIntentMatchesKnowledgeCategories(t *testing.T) {
	d := ai.NewDemoEngine()
	checked := 0
	for _, tc := range retrievalQualityCases() {
		if tc.want == "" {
			continue
		}
		want := ""
		for _, f := range seedFAQs {
			if strings.HasSuffix(f.ID, tc.want) {
				want = f.Category
				break
			}
		}
		if want == "" {
			t.Fatalf("evaluation query %q refers to an unknown FAQ suffix %q", tc.query, tc.want)
		}
		if want == "general" {
			want = ai.IntentOther
		}
		got, err := d.ClassifyIntent(context.Background(), nil, tc.query)
		if err != nil {
			t.Fatalf("ClassifyIntent(%q) error: %v", tc.query, err)
		}
		if got.Intent != want {
			t.Errorf("ClassifyIntent(%q).Intent = %q, want %q", tc.query, got.Intent, want)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("no evaluation queries were checked")
	}
}
