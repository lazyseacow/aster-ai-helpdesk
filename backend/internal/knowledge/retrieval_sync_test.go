package knowledge

import (
	"testing"
	"time"

	"aster-ai-helpdesk/internal/platform/ai"
	"aster-ai-helpdesk/internal/platform/vector"
)

func TestDiffIndex(t *testing.T) {
	t1 := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	t2 := t1.Add(time.Second)

	faqs := []FAQ{
		{ID: "up-to-date", UpdatedAt: t1}, // matches vector version
		{ID: "stale", UpdatedAt: t2},      // vector holds an older version
		{ID: "missing", UpdatedAt: t1},    // no vector at all
	}
	points := []vector.PointMeta{
		{ID: "up-to-date", Version: t1.UnixMicro()},
		{ID: "stale", Version: t1.UnixMicro()},
		{ID: "orphan", Version: t1.UnixMicro()}, // FAQ deleted/inactive in PG
	}
	toSync, toDelete := diffIndex(faqs, points)

	if len(toSync) != 2 || toSync[0].ID != "stale" || toSync[1].ID != "missing" {
		t.Fatalf("toSync = %+v, want [stale missing]", toSync)
	}
	if len(toDelete) != 1 || toDelete[0] != "orphan" {
		t.Fatalf("toDelete = %v, want [orphan]", toDelete)
	}
}

func TestDiffIndexInSync(t *testing.T) {
	t1 := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	faqs := []FAQ{{ID: "a", UpdatedAt: t1}}
	points := []vector.PointMeta{{ID: "a", Version: t1.UnixMicro()}}
	toSync, toDelete := diffIndex(faqs, points)
	if len(toSync) != 0 || len(toDelete) != 0 {
		t.Fatalf("expected no drift, got toSync=%v toDelete=%v", toSync, toDelete)
	}
	// Empty index and empty source are consistent.
	if s, d := diffIndex(nil, nil); len(s) != 0 || len(d) != 0 {
		t.Fatalf("empty diff should be empty")
	}
}

func TestBackoffFor(t *testing.T) {
	want := []time.Duration{
		2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second,
		32 * time.Second, 60 * time.Second, 60 * time.Second, 60 * time.Second,
	}
	for i, w := range want {
		if got := BackoffFor(i + 1); got != w {
			t.Errorf("BackoffFor(%d) = %v, want %v", i+1, got, w)
		}
	}
	if got := BackoffFor(0); got != 2*time.Second {
		t.Errorf("BackoffFor(0) = %v, want 2s", got)
	}
}

func TestIndexFingerprint(t *testing.T) {
	r := NewRetriever(nil, vector.New("http://localhost:6333", "", "aster_faq"), ai.NewLocalEmbedder(384), nil, 4, 0.4)
	if got, want := r.IndexFingerprint(), "local-hash:384:aster_faq"; got != want {
		t.Fatalf("fingerprint = %q, want %q", got, want)
	}
	r2 := NewRetriever(nil, vector.New("http://localhost:6333", "", "aster_faq"), ai.NewLocalEmbedder(1536), nil, 4, 0.4)
	if r.IndexFingerprint() == r2.IndexFingerprint() {
		t.Fatal("different dimensions must produce different fingerprints")
	}
	r3 := NewRetriever(nil, vector.New("http://localhost:6333", "", "other"), ai.NewLocalEmbedder(384), nil, 4, 0.4)
	if r.IndexFingerprint() == r3.IndexFingerprint() {
		t.Fatal("different collections must produce different fingerprints")
	}
}
