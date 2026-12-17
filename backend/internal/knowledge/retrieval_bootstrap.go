package knowledge

import (
	"context"
	"log"
)

// BootstrapFAQIndex reconciles the vector collection with PostgreSQL at
// startup: a missing/changed embedding fingerprint or an empty collection
// triggers a full rebuild; otherwise the index is reconciled and the pending
// outbox tasks are drained. Logging and decision order are unchanged from the
// original startup wiring.
func (r *Retriever) BootstrapFAQIndex(ctx context.Context, recreated bool) {
	fingerprint := r.IndexFingerprint()
	storedFingerprint, fpErr := r.repo.GetFAQIndexFingerprint(ctx)
	if fpErr != nil {
		log.Printf("WARNING: read faq index fingerprint failed: %v", fpErr)
	}
	count, countErr := r.vec.Count(ctx)
	if countErr != nil {
		log.Printf("WARNING: qdrant count failed: %v", countErr)
	}
	needReindex := recreated || countErr != nil || count == 0 || storedFingerprint != fingerprint
	if needReindex {
		switch {
		case storedFingerprint != "" && storedFingerprint != fingerprint:
			log.Printf("[faq-sync] embedding fingerprint changed (%s -> %s); rebuilding index", storedFingerprint, fingerprint)
		case storedFingerprint == "" && count > 0:
			log.Printf("[faq-sync] no index fingerprint recorded; rebuilding index to establish baseline")
		}
		if n, err := r.ReindexAll(ctx); err != nil {
			log.Printf("WARNING: initial FAQ reindex failed: %v", err)
		} else {
			log.Printf("faq vector index built: %d active documents (fingerprint=%s)", n, fingerprint)
		}
	} else {
		log.Printf("faq vector index up to date: %d points (fingerprint=%s)", count, fingerprint)
		if rep, err := r.Reconcile(ctx); err != nil {
			log.Printf("WARNING: faq index reconcile failed: %v", err)
		} else {
			log.Printf("faq index reconcile: active=%d points=%d enqueued=%d removed=%d",
				rep.ActiveFAQs, rep.Points, rep.Enqueued, rep.Removed)
		}
	}
	if n, err := r.ProcessOutbox(ctx, 100); err != nil {
		log.Printf("WARNING: faq outbox drain failed: %v", err)
	} else if n > 0 {
		log.Printf("faq outbox drained: %d task(s) synced", n)
	}
}
