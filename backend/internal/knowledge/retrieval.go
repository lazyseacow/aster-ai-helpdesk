package knowledge

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"aster-ai-helpdesk/internal/platform/ai"
	"aster-ai-helpdesk/internal/platform/cache"
	"aster-ai-helpdesk/internal/platform/database"
	"aster-ai-helpdesk/internal/platform/vector"
)

func workspaceOf(ctx context.Context) string {
	ws := database.WorkspaceID(ctx)
	if ws == "" {
		ws = database.DefaultWorkspaceID
	}
	return ws
}

func faqCacheKey(ctx context.Context) string {
	return "aster:faqs:active:v4:" + workspaceOf(ctx)
}

type Hit struct {
	FAQ     FAQ
	Score   float64
	Dense   float64
	Lexical float64
}

// Retriever performs hybrid semantic retrieval: dense vector similarity from
// Qdrant fused with an in-process BM25 lexical score. The fusion makes exact
// product terms robust while still supporting paraphrased questions.
type Retriever struct {
	repo     *Repository
	vec      *vector.Client
	embedder ai.Embedder
	cache    *cache.Cache
	topK     int
	minScore float64

	// indexMu serializes vector index mutations inside this process; the Redis
	// lock in sync.go extends the same guarantee across API replicas.
	indexMu sync.Mutex
}

func NewRetriever(st *Repository, vec *vector.Client, embedder ai.Embedder, c *cache.Cache, topK int, minScore float64) *Retriever {
	if topK <= 0 {
		topK = 4
	}
	return &Retriever{repo: st, vec: vec, embedder: embedder, cache: c, topK: topK, minScore: minScore}
}

func (r *Retriever) MinScore() float64 { return r.minScore }
func (r *Retriever) TopK() int         { return r.topK }
func (r *Retriever) EmbedderName() string {
	if r.embedder == nil {
		return "none"
	}
	return r.embedder.Name()
}

func (r *Retriever) InvalidateFAQCache(ctx context.Context) {
	if r.cache != nil {
		_ = r.cache.Del(ctx, faqCacheKey(ctx))
	}
}

func (r *Retriever) ActiveFAQs(ctx context.Context) ([]FAQ, error) {
	now := time.Now()
	filterRetrievable := func(in []FAQ) []FAQ {
		out := make([]FAQ, 0, len(in))
		for _, f := range in {
			if f.RetrievableAt(now) {
				out = append(out, f)
			}
		}
		return out
	}
	if r.cache != nil {
		var cached []FAQ
		if ok, err := r.cache.GetJSON(ctx, faqCacheKey(ctx), &cached); err == nil && ok && len(cached) > 0 {
			return filterRetrievable(cached), nil
		}
	}
	faqs, err := r.repo.ListActiveFAQs(ctx)
	if err != nil {
		return nil, err
	}
	faqs = filterRetrievable(faqs)
	if r.cache != nil && len(faqs) > 0 {
		_ = r.cache.SetJSON(ctx, faqCacheKey(ctx), faqs, 5*time.Minute)
	}
	return faqs, nil
}

func (r *Retriever) EmbedFAQ(ctx context.Context, f FAQ) ([]float32, error) {
	text := ai.FAQEmbeddingText(f.Question, f.Answer, f.Category, f.Keywords, f.SimilarQuestions)
	vecs, err := r.embedder.Embed(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	if len(vecs) != 1 {
		return nil, fmt.Errorf("unexpected embedding count %d", len(vecs))
	}
	return vecs[0], nil
}

// faqPayload is the Qdrant payload stored with each FAQ vector. version is the
// FAQ's updated_at in Unix microseconds so reconciliation can detect a stale
// vector without comparing embeddings.
func faqPayload(f FAQ, workspaceID string) map[string]any {
	return map[string]any{
		"faq_id":       f.ID,
		"question":     f.Question,
		"category":     f.Category,
		"is_active":    true,
		"version":      f.UpdatedAt.UnixMicro(),
		"workspace_id": workspaceID,
	}
}

// ReindexAll rebuilds vectors for every active FAQ. Inactive and orphaned
// points are removed from the collection so they can never surface in
// retrieval. It runs under the index lock, embeds active FAQs in one batch,
// and clears only the outbox tasks covered by its snapshot so concurrent FAQ
// writes keep their pending sync task.
func (r *Retriever) ReindexAll(ctx context.Context) (int, error) {
	var indexed int
	err := r.withIndexLock(ctx, faqIndexLockWait, func() error {
		wsID := workspaceOf(ctx)
		snapshot, err := r.repo.SnapshotFAQOutbox(ctx)
		if err != nil {
			return fmt.Errorf("snapshot outbox: %w", err)
		}
		faqs, err := r.repo.ListFAQs(ctx)
		if err != nil {
			return err
		}
		active := make([]FAQ, 0, len(faqs))
		activeIDs := make(map[string]struct{}, len(faqs))
		now := time.Now()
		for _, f := range faqs {
			if f.RetrievableAt(now) {
				active = append(active, f)
				activeIDs[f.ID] = struct{}{}
			}
		}
		// Remove vectors of inactive FAQs and orphaned points left behind by
		// deleted FAQs or failed deletes.
		existing, err := r.vec.ListPoints(ctx, wsID)
		if err != nil {
			return fmt.Errorf("list qdrant points: %w", err)
		}
		stale := make([]string, 0)
		for _, p := range existing {
			if _, ok := activeIDs[p.ID]; !ok {
				stale = append(stale, p.ID)
			}
		}
		if len(stale) > 0 {
			if err := r.vec.Delete(ctx, stale); err != nil {
				return fmt.Errorf("delete stale vectors: %w", err)
			}
		}
		points := make([]vector.Point, 0, len(active))
		if len(active) > 0 {
			texts := make([]string, len(active))
			for i, f := range active {
				texts[i] = ai.FAQEmbeddingText(f.Question, f.Answer, f.Category, f.Keywords, f.SimilarQuestions)
			}
			vecs, err := r.embedder.Embed(ctx, texts)
			if err != nil {
				return fmt.Errorf("embed faqs: %w", err)
			}
			if len(vecs) != len(active) {
				return fmt.Errorf("unexpected embedding count %d (want %d)", len(vecs), len(active))
			}
			for i, f := range active {
				points = append(points, vector.Point{ID: f.ID, Vector: vecs[i], Payload: faqPayload(f, wsID)})
			}
		}
		if err := r.vec.Upsert(ctx, points); err != nil {
			return err
		}
		if err := r.repo.CompleteFAQOutboxSnapshot(ctx, snapshot); err != nil {
			return fmt.Errorf("clear outbox snapshot: %w", err)
		}
		r.InvalidateFAQCache(ctx)
		indexed = len(points)
		return nil
	})
	if err != nil {
		return 0, err
	}
	// A full rebuild defines the baseline for the current embedding pipeline.
	if err := r.repo.SetFAQIndexFingerprint(ctx, r.IndexFingerprint()); err != nil {
		return indexed, fmt.Errorf("save index fingerprint: %w", err)
	}
	return indexed, nil
}

func (r *Retriever) Search(ctx context.Context, query, intent string, limit int) ([]Hit, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	if limit <= 0 {
		limit = r.topK
	}
	faqs, err := r.ActiveFAQs(ctx)
	if err != nil {
		return nil, err
	}
	if len(faqs) == 0 {
		return nil, nil
	}
	byID := make(map[string]FAQ, len(faqs))
	for _, f := range faqs {
		byID[f.ID] = f
	}

	// 1) Dense candidates from Qdrant. Failure degrades gracefully to lexical-only.
	dense := make(map[string]float64)
	if r.embedder != nil && r.vec != nil {
		vecs, embErr := r.embedder.Embed(ctx, []string{query})
		if embErr == nil && len(vecs) == 1 {
			hits, searchErr := r.vec.Search(ctx, vecs[0], maxInt(12, limit*3), workspaceOf(ctx))
			if searchErr == nil {
				for _, h := range hits {
					if _, ok := byID[h.FAQID]; ok {
						dense[h.FAQID] = clamp01(h.Score)
					}
				}
			}
		}
	}

	return rankFAQs(query, faqs, dense, intent, limit), nil
}

// rankFAQs fuses lexical and dense scores into the final ranked hit list. It
// is pure so retrieval quality can be evaluated without a database or Qdrant.
//
// Lexical BM25 raw scores are saturated with l = raw / (raw + 3) instead of
// being normalized by the batch maximum, so a single incidental bigram match
// cannot masquerade as a full match. Dense weight is 0.6, lexical 0.4. Intent
// keys and knowledge categories are independent taxonomies, so ranking must
// not assume they share values.
func rankFAQs(query string, faqs []FAQ, dense map[string]float64, intent string, limit int) []Hit {
	lexicalRaw := bm25Scores(query, faqs)
	denseAvailable := len(dense) > 0
	out := make([]Hit, 0, len(faqs))
	for _, f := range faqs {
		d := dense[f.ID]
		l := 0.0
		if raw := lexicalRaw[f.ID]; raw > 0 {
			l = raw / (raw + 3.0)
		}
		var score float64
		if denseAvailable {
			score = 0.6*d + 0.4*l
		} else {
			score = l
		}
		if score > 1 {
			score = 1
		}
		out = append(out, Hit{FAQ: f, Score: round4(score), Dense: round4(d), Lexical: round4(l)})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		if out[i].Lexical != out[j].Lexical {
			return out[i].Lexical > out[j].Lexical
		}
		return out[i].FAQ.ID < out[j].FAQ.ID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

type bm25Doc struct {
	id     string
	tf     map[string]float64
	length float64
}

func buildBM25Docs(faqs []FAQ, addFields func(f FAQ, add func(text string, weight float64))) []bm25Doc {
	docs := make([]bm25Doc, 0, len(faqs))
	for _, f := range faqs {
		tf := make(map[string]float64)
		add := func(text string, weight float64) {
			for _, tok := range tokenize(text) {
				tf[tok] += weight
			}
		}
		addFields(f, add)
		length := 0.0
		for _, v := range tf {
			length += v
		}
		docs = append(docs, bm25Doc{id: f.ID, tf: tf, length: length})
	}
	return docs
}

// scoreBM25 computes raw BM25 for a set of pre-tokenized documents. Token
// weights let synonym expansions contribute less than the user's own wording.
func scoreBM25(qTerms []bm25QueryTerm, docs []bm25Doc) map[string]float64 {
	scores := make(map[string]float64, len(docs))
	if len(qTerms) == 0 || len(docs) == 0 {
		return scores
	}
	df := make(map[string]int)
	totalLen := 0.0
	for _, d := range docs {
		for tok := range d.tf {
			df[tok]++
		}
		totalLen += d.length
	}
	n := float64(len(docs))
	avgdl := totalLen / n
	if avgdl == 0 {
		avgdl = 1
	}
	const k1, b = 1.4, 0.55
	for _, d := range docs {
		var score float64
		for _, q := range qTerms {
			freq := d.tf[q.token]
			if freq == 0 {
				continue
			}
			idf := math.Log(1 + (n-float64(df[q.token])+0.5)/(float64(df[q.token])+0.5))
			score += q.weight * idf * (freq * (k1 + 1)) / (freq + k1*(1-b+b*d.length/avgdl))
		}
		scores[d.id] = score
	}
	return scores
}

// bm25Scores computes BM25 relevance for each FAQ. Question, keywords and
// similar questions form a primary index; the answer body is a separate,
// lower-weight index. A rare word that happens to occur only in an answer
// (e.g. "一张" or "个月") therefore cannot outweigh a match on the curated
// question/keyword fields.
func bm25Scores(query string, faqs []FAQ) map[string]float64 {
	qTerms := lexicalQueryTerms(query)
	if len(qTerms) == 0 {
		return map[string]float64{}
	}
	primaryDocs := buildBM25Docs(faqs, func(f FAQ, add func(string, float64)) {
		add(f.Question, 3)
		for _, s := range f.SimilarQuestions {
			add(s, 2)
		}
		for _, k := range f.Keywords {
			add(k, 3)
		}
	})
	answerDocs := buildBM25Docs(faqs, func(f FAQ, add func(string, float64)) {
		add(f.Answer, 1)
	})
	primary := scoreBM25(qTerms, primaryDocs)
	answers := scoreBM25(qTerms, answerDocs)
	scores := make(map[string]float64, len(faqs))
	for _, f := range faqs {
		scores[f.ID] = primary[f.ID] + 0.35*answers[f.ID]
	}
	return scores
}

func tokenize(s string) []string {
	lower := strings.ToLower(s)
	tokens := make([]string, 0, 32)
	var han []rune
	flushHan := func() {
		if len(han) == 0 {
			return
		}
		if len(han) == 1 {
			tokens = append(tokens, string(han))
		}
		for i := 0; i+1 < len(han); i++ {
			tokens = append(tokens, string(han[i:i+2]))
		}
		han = han[:0]
	}
	var word []rune
	flushWord := func() {
		if len(word) >= 2 {
			tokens = append(tokens, string(word))
		}
		word = word[:0]
	}
	for _, r := range lower {
		switch {
		case unicode.Is(unicode.Han, r):
			flushWord()
			han = append(han, r)
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			flushHan()
			word = append(word, r)
		default:
			flushHan()
			flushWord()
		}
	}
	flushHan()
	flushWord()
	return tokens
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
