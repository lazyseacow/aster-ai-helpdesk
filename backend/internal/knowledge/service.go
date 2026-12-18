package knowledge

import (
	"context"
	"errors"
	"log"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/vector"
)

type Service struct {
	repo              *Repository
	retriever         *Retriever
	vec               *vector.Client
	fetchAllowPrivate bool
}

func NewService(repo *Repository, retriever *Retriever, vec *vector.Client, allowPrivateDocumentFetch ...bool) *Service {
	allowPrivate := false
	if len(allowPrivateDocumentFetch) > 0 {
		allowPrivate = allowPrivateDocumentFetch[0]
	}
	return &Service{repo: repo, retriever: retriever, vec: vec, fetchAllowPrivate: allowPrivate}
}

type FAQInput struct {
	Question         string     `json:"question"`
	Answer           string     `json:"answer"`
	Category         string     `json:"category"`
	Keywords         []string   `json:"keywords"`
	SimilarQuestions []string   `json:"similar_questions"`
	IsActive         *bool      `json:"is_active"`
	SourceURL        string     `json:"source_url,omitempty"`
	ValidUntil       *time.Time `json:"valid_until,omitempty"`
}

type FAQResult struct {
	FAQ     FAQ    `json:"faq"`
	Indexed bool   `json:"indexed"`
	Warning string `json:"warning,omitempty"`
}

var categorySlugRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

func validCategory(c string) bool { return categorySlugRe.MatchString(c) }

func normalizeList(items []string, maxItems, maxRunes int) []string {
	out := make([]string, 0, len(items))
	seen := make(map[string]bool, len(items))
	for _, it := range items {
		it = strings.TrimSpace(it)
		if it == "" {
			continue
		}
		if utf8.RuneCountInString(it) > maxRunes {
			it = string([]rune(it)[:maxRunes])
		}
		key := strings.ToLower(it)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, it)
		if len(out) >= maxItems {
			break
		}
	}
	return out
}

func normalizeFAQInput(in FAQInput) (FAQInput, error) {
	in.Question = strings.TrimSpace(in.Question)
	in.Answer = strings.TrimSpace(in.Answer)
	in.Category = strings.TrimSpace(in.Category)
	if in.Category == "" {
		in.Category = "general"
	}
	if n := utf8.RuneCountInString(in.Question); n < 3 || n > 200 {
		return in, &apperr.ValidationError{Msg: "问题长度需在 3–200 个字符之间"}
	}
	if n := utf8.RuneCountInString(in.Answer); n < 10 || n > 5000 {
		return in, &apperr.ValidationError{Msg: "答案长度需在 10–5000 个字符之间"}
	}
	if !validCategory(in.Category) {
		return in, &apperr.ValidationError{Msg: "分类 key 不合法，应为小写字母开头的 slug（可包含数字、_、-）"}
	}
	in.Keywords = normalizeList(in.Keywords, 20, 40)
	in.SimilarQuestions = normalizeList(in.SimilarQuestions, 10, 200)
	in.SourceURL = strings.TrimSpace(in.SourceURL)
	if utf8.RuneCountInString(in.SourceURL) > 500 {
		return in, &apperr.ValidationError{Msg: "知识来源 URL 不能超过 500 个字符"}
	}
	if in.SourceURL != "" {
		u, err := url.Parse(in.SourceURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return in, &apperr.ValidationError{Msg: "知识来源 URL 必须是有效的 http(s) 地址"}
		}
	}
	if in.ValidUntil != nil {
		t := in.ValidUntil.UTC()
		in.ValidUntil = &t
	}
	return in, nil
}

func (s *Service) ListFAQs(ctx context.Context) ([]FAQ, error) {
	return s.repo.ListFAQs(ctx)
}

func (s *Service) CreateFAQ(ctx context.Context, in FAQInput) (*FAQResult, error) {
	in, err := normalizeFAQInput(in)
	if err != nil {
		return nil, err
	}
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	created, err := s.repo.CreateFAQ(ctx, FAQ{
		Question: in.Question, Answer: in.Answer, Category: in.Category,
		Keywords: in.Keywords, SimilarQuestions: in.SimilarQuestions, IsActive: active,
		SourceURL: in.SourceURL, ValidUntil: in.ValidUntil,
	})
	if err != nil {
		return nil, err
	}
	s.retriever.InvalidateFAQCache(ctx)
	res := &FAQResult{FAQ: created, Indexed: true}
	// The outbox task was committed atomically with the FAQ row; try to apply it
	// immediately for read-your-writes retrieval, otherwise the worker retries.
	if _, err := s.retriever.SyncFAQ(ctx, created.ID); err != nil {
		log.Printf("[faq] sync created faq %s failed: %v", created.ID, err)
		res.Indexed = false
		res.Warning = "FAQ 已保存，向量索引暂未同步，已进入后台自动重试队列，无需手动重建。"
	}
	return res, nil
}

func (s *Service) UpdateFAQ(ctx context.Context, id string, in FAQInput) (*FAQResult, error) {
	existing, err := s.repo.GetFAQ(ctx, id)
	if err != nil {
		return nil, err
	}
	in, err = normalizeFAQInput(in)
	if err != nil {
		return nil, err
	}
	active := existing.IsActive
	if in.IsActive != nil {
		active = *in.IsActive
	}
	updated, err := s.repo.UpdateFAQ(ctx, FAQ{
		ID: id, Question: in.Question, Answer: in.Answer, Category: in.Category,
		Keywords: in.Keywords, SimilarQuestions: in.SimilarQuestions, IsActive: active,
		SourceURL: in.SourceURL, ValidUntil: in.ValidUntil,
	})
	if err != nil {
		return nil, err
	}
	s.retriever.InvalidateFAQCache(ctx)
	res := &FAQResult{FAQ: updated, Indexed: true}
	if _, err := s.retriever.SyncFAQ(ctx, updated.ID); err != nil {
		log.Printf("[faq] sync updated faq %s failed: %v", updated.ID, err)
		res.Indexed = false
		res.Warning = "FAQ 已更新，向量索引暂未同步，已进入后台自动重试队列，无需手动重建。"
	}
	return res, nil
}

func (s *Service) DeleteFAQ(ctx context.Context, id string) (*FAQResult, error) {
	existing, err := s.repo.GetFAQ(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.repo.DeleteFAQ(ctx, id); err != nil {
		return nil, err
	}
	s.retriever.InvalidateFAQCache(ctx)
	res := &FAQResult{FAQ: existing, Indexed: true}
	// The tombstone outbox task committed with the delete is applied now or retried.
	if _, err := s.retriever.SyncFAQ(ctx, id); err != nil {
		log.Printf("[faq] sync deleted faq %s failed: %v", id, err)
		res.Indexed = false
		res.Warning = "FAQ 已删除，向量库清理暂未完成，已进入后台自动重试队列，无需手动重建。"
	}
	return res, nil
}

func (s *Service) VectorPing(ctx context.Context) error {
	if s.vec == nil {
		return errors.New("vector client not configured")
	}
	return s.vec.Ping(ctx)
}

func (s *Service) ReindexFAQs(ctx context.Context) (int, error) {
	n, err := s.retriever.ReindexAll(ctx)
	if err != nil {
		return n, err
	}
	return n, nil
}

// FAQSyncStatus reports the pending vector sync queue for health checks.
func (s *Service) FAQSyncStatus(ctx context.Context) (FAQSyncStats, error) {
	return s.repo.FAQOutboxStats(ctx)
}
