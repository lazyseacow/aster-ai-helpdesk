package knowledge

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/database"
	"aster-ai-helpdesk/internal/platform/vector"
)

const (
	faqIndexLockTTL  = 60 * time.Second
	faqIndexLockWait = 5 * time.Second
)

// ErrIndexBusy is returned when another writer holds the FAQ index lock for
// longer than the caller is willing to wait. The outbox task stays pending and
// is picked up by the background worker.
var ErrIndexBusy = errors.New("向量索引正在更新，请稍后重试")

// IndexFingerprint identifies the embedding pipeline that produced the vector
// collection. When it changes (provider / model / dimension / collection) the
// whole index must be rebuilt even if the collection dimension still matches.
func (r *Retriever) IndexFingerprint() string {
	name := "none"
	dim := 0
	if r.embedder != nil {
		name = r.embedder.Name()
		dim = r.embedder.Dim()
	}
	collection := ""
	if r.vec != nil {
		collection = r.vec.Collection()
	}
	return fmt.Sprintf("%s:%d:%s", name, dim, collection)
}

// withIndexLock serializes vector index mutations (FAQ write-through, reindex,
// reconcile) inside this process and across API replicas via a Redis lock. If
// Redis is unavailable it degrades to in-process serialization.
func (r *Retriever) withIndexLock(ctx context.Context, wait time.Duration, fn func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	r.indexMu.Lock()
	defer r.indexMu.Unlock()
	if r.cache == nil {
		return fn()
	}
	deadline := time.Now().Add(wait)
	for {
		lock, ok, err := r.cache.AcquireLock(ctx, "aster:lock:faq-index:"+workspaceOf(ctx), faqIndexLockTTL)
		if err != nil {
			// Redis unavailable: keep in-process serialization only.
			log.Printf("[faq-sync] redis index lock unavailable, using in-process lock: %v", err)
			return fn()
		}
		if ok {
			// Renew the Redis lease while fn runs so a long batch rebuild does
			// not outlive the 60s TTL and let another replica mutate the index.
			stopRenew := make(chan struct{})
			renewDone := make(chan struct{})
			go func() {
				defer close(renewDone)
				ticker := time.NewTicker(faqIndexLockTTL / 3)
				defer ticker.Stop()
				for {
					select {
					case <-stopRenew:
						return
					case <-ticker.C:
						rctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
						renewed := lock.Renew(rctx, faqIndexLockTTL)
						cancel()
						if !renewed {
							return
						}
					}
				}
			}()
			defer func() {
				close(stopRenew)
				<-renewDone
				lock.Release(context.WithoutCancel(ctx))
			}()
			return fn()
		}
		if time.Now().After(deadline) {
			return ErrIndexBusy
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// BackoffFor returns the retry delay after the given attempt count:
// 2s, 4s, 8s, 16s, 32s, then capped at 60s.
func BackoffFor(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	delay := 2 * time.Second
	for i := 1; i < attempt; i++ {
		delay *= 2
		if delay >= 60*time.Second {
			return 60 * time.Second
		}
	}
	return delay
}

// SyncFAQ applies the pending vector change for one FAQ, if any. It is
// idempotent: the write path calls it for an immediate sync, and the retry
// worker calls it again until the outbox task is completed. The returned bool
// reports whether a task was applied; errors record a failed attempt with
// exponential backoff so the task is retried later.
func (r *Retriever) SyncFAQ(ctx context.Context, faqID string) (bool, error) {
	item, ok, err := r.repo.GetFAQOutboxItem(ctx, faqID)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, nil
	}
	var applyErr error
	var applied bool
	err = r.withIndexLock(ctx, faqIndexLockWait, func() error {
		// Re-read inside the lock: the task may have been completed or superseded.
		cur, exists, gerr := r.repo.GetFAQOutboxItem(ctx, faqID)
		if gerr != nil {
			return gerr
		}
		if !exists {
			return nil
		}
		item = cur
		applyErr = r.applyOutboxItem(ctx, item)
		if applyErr == nil {
			applied = true
		}
		return nil
	})
	if err != nil {
		// Lock busy or context cancelled: leave the task pending for the worker.
		return false, err
	}
	if applyErr != nil {
		_ = r.repo.FailFAQOutbox(context.WithoutCancel(ctx), item.FAQID, item.Revision, applyErr.Error(), BackoffFor(item.Attempts+1))
		return false, applyErr
	}
	return applied, nil
}

// applyOutboxItem performs the actual Qdrant mutation for one task. Callers
// must hold the index lock.
func (r *Retriever) applyOutboxItem(ctx context.Context, item FAQOutboxItem) error {
	if item.Op == FAQOutboxDelete {
		if err := r.vec.Delete(ctx, []string{item.FAQID}); err != nil {
			return fmt.Errorf("delete vector: %w", err)
		}
	} else {
		f, err := r.repo.GetFAQ(ctx, item.FAQID)
		switch {
		case errors.Is(err, apperr.ErrNotFound):
			// FAQ was deleted after the task was enqueued: remove the vector instead.
			if err := r.vec.Delete(ctx, []string{item.FAQID}); err != nil {
				return fmt.Errorf("delete vector: %w", err)
			}
		case err != nil:
			return fmt.Errorf("load faq: %w", err)
		case !f.RetrievableAt(time.Now()):
			if err := r.vec.Delete(ctx, []string{f.ID}); err != nil {
				return fmt.Errorf("delete vector: %w", err)
			}
		default:
			vec, err := r.EmbedFAQ(ctx, f)
			if err != nil {
				return fmt.Errorf("embed faq: %w", err)
			}
			if err := r.vec.Upsert(ctx, []vector.Point{{ID: f.ID, Vector: vec, Payload: faqPayload(f, workspaceOf(ctx))}}); err != nil {
				return fmt.Errorf("upsert vector: %w", err)
			}
		}
	}
	// Only clears the task if its revision has not advanced since we read it.
	if _, err := r.repo.CompleteFAQOutbox(ctx, item.FAQID, item.Revision); err != nil {
		return fmt.Errorf("complete outbox: %w", err)
	}
	return nil
}

// ProcessOutbox drains due vector sync tasks. Failed tasks are rescheduled with
// exponential backoff by SyncFAQ and are not retried until next_retry_at.
func (r *Retriever) ProcessOutbox(ctx context.Context, limit int) (int, error) {
	items, err := r.repo.ListDueFAQOutbox(ctx, limit)
	if err != nil {
		return 0, err
	}
	processed := 0
	for _, it := range items {
		if ctx.Err() != nil {
			break
		}
		applied, err := r.SyncFAQ(ctx, it.FAQID)
		if err != nil {
			log.Printf("[faq-sync] faq=%s op=%s attempt=%d failed: %v", it.FAQID, it.Op, it.Attempts+1, err)
			continue
		}
		if applied {
			processed++
		}
	}
	return processed, nil
}

// ReconcileReport summarises one reconciliation pass.
type ReconcileReport struct {
	ActiveFAQs int `json:"active_faqs"`
	Points     int `json:"points"`
	Enqueued   int `json:"enqueued"`
	Removed    int `json:"removed"`
}

// diffIndex compares the active FAQs (source of truth) with the vector index
// entries: FAQs missing from Qdrant or whose stored version differs are
// re-synced, and points without a matching active FAQ are removed.
func diffIndex(faqs []FAQ, points []vector.PointMeta) (toSync []FAQ, toDelete []string) {
	pointVersions := make(map[string]int64, len(points))
	for _, p := range points {
		pointVersions[p.ID] = p.Version
	}
	active := make(map[string]struct{}, len(faqs))
	for _, f := range faqs {
		active[f.ID] = struct{}{}
		if v, ok := pointVersions[f.ID]; !ok || v != f.UpdatedAt.UnixMicro() {
			toSync = append(toSync, f)
		}
	}
	for _, p := range points {
		if _, ok := active[p.ID]; !ok {
			toDelete = append(toDelete, p.ID)
		}
	}
	return toSync, toDelete
}

// Reconcile compares PostgreSQL (source of truth) with the Qdrant collection
// and repairs drift: orphaned/inactive points are deleted immediately and
// missing or stale vectors are enqueued to the outbox for the worker to sync.
func (r *Retriever) Reconcile(ctx context.Context) (ReconcileReport, error) {
	var rep ReconcileReport
	err := r.withIndexLock(ctx, faqIndexLockWait, func() error {
		faqs, err := r.repo.ListActiveFAQs(ctx)
		if err != nil {
			return err
		}
		points, err := r.vec.ListPoints(ctx, workspaceOf(ctx))
		if err != nil {
			return fmt.Errorf("list qdrant points: %w", err)
		}
		toSync, toDelete := diffIndex(faqs, points)
		rep.ActiveFAQs = len(faqs)
		rep.Points = len(points)
		if len(toDelete) > 0 {
			if err := r.vec.Delete(ctx, toDelete); err != nil {
				return fmt.Errorf("delete stale vectors: %w", err)
			}
			rep.Removed = len(toDelete)
		}
		for _, f := range toSync {
			if err := r.repo.EnqueueFAQOutbox(ctx, f.ID, FAQOutboxUpsert); err != nil {
				return fmt.Errorf("enqueue reconcile task: %w", err)
			}
			rep.Enqueued++
		}
		return nil
	})
	return rep, err
}

// StartFAQWorker runs the outbox retry loop and periodic reconciliation in the
// background until ctx is cancelled.
func (r *Retriever) StartFAQWorker(ctx context.Context, syncEvery, reconcileEvery time.Duration) {
	if syncEvery <= 0 {
		syncEvery = 2 * time.Second
	}
	go func() {
		syncTicker := time.NewTicker(syncEvery)
		defer syncTicker.Stop()
		var reconcileCh <-chan time.Time
		if reconcileEvery > 0 {
			reconcileTicker := time.NewTicker(reconcileEvery)
			defer reconcileTicker.Stop()
			reconcileCh = reconcileTicker.C
		}
		runSync := func() {
			workspaces, err := r.repo.db.WorkspaceIDs(ctx)
			if err != nil {
				if ctx.Err() == nil {
					log.Printf("[faq-sync] list workspaces: %v", err)
				}
				return
			}
			for _, wsID := range workspaces {
				cctx, cancel := context.WithTimeout(database.WithWorkspace(ctx, wsID), 30*time.Second)
				n, err := r.ProcessOutbox(cctx, 20)
				cancel()
				if err != nil {
					if ctx.Err() == nil {
						log.Printf("[faq-sync] ws=%s process outbox: %v", wsID, err)
					}
					continue
				}
				if n > 0 {
					log.Printf("[faq-sync] ws=%s synced %d pending vector task(s)", wsID, n)
				}
			}
		}
		for {
			select {
			case <-ctx.Done():
				return
			case <-syncTicker.C:
				runSync()
			case <-reconcileCh:
				workspaces, err := r.repo.db.WorkspaceIDs(ctx)
				if err != nil {
					if ctx.Err() == nil {
						log.Printf("[faq-sync] list workspaces: %v", err)
					}
					continue
				}
				for _, wsID := range workspaces {
					cctx, cancel := context.WithTimeout(database.WithWorkspace(ctx, wsID), 2*time.Minute)
					rep, err := r.Reconcile(cctx)
					cancel()
					if err != nil {
						if ctx.Err() == nil {
							log.Printf("[faq-sync] ws=%s reconcile failed: %v", wsID, err)
						}
						continue
					}
					if rep.Enqueued > 0 || rep.Removed > 0 {
						log.Printf("[faq-sync] ws=%s reconcile repaired drift: active=%d points=%d enqueued=%d removed=%d",
							wsID, rep.ActiveFAQs, rep.Points, rep.Enqueued, rep.Removed)
					}
				}
				runSync()
			}
		}
	}()
}
