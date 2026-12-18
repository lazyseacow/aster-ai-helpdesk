package knowledge

import (
	"context"
	"errors"
	"log"
	"strings"
	"unicode/utf8"

	"aster-ai-helpdesk/internal/platform/apperr"
)

type ImportInput struct {
	Items []FAQInput `json:"items"`
	Mode  string     `json:"mode"`
	Note  string     `json:"note"`
}

type ImportError struct {
	Row     int    `json:"row"`
	Message string `json:"message"`
}

type ImportResult struct {
	Drafts      int           `json:"drafts"`
	Published   int           `json:"published"`
	Updated     int           `json:"updated"`
	RevisionIDs []string      `json:"revision_ids"`
	Errors      []ImportError `json:"errors"`
}

func syncFAQResult(ctx context.Context, ret *Retriever, f FAQ) *FAQResult {
	res := &FAQResult{FAQ: f, Indexed: true}
	if _, err := ret.SyncFAQ(ctx, f.ID); err != nil {
		log.Printf("[faq] sync faq %s failed: %v", f.ID, err)
		res.Indexed = false
		res.Warning = "FAQ 已保存，向量索引暂未同步，已进入后台自动重试队列，无需手动重建。"
	}
	return res
}

// ImportFAQs validates rows independently and returns row-level errors. Valid
// rows become drafts by default; mode=publish applies them immediately.
func (s *Service) ImportFAQs(ctx context.Context, actor string, in ImportInput) (*ImportResult, error) {
	if len(in.Items) == 0 {
		return nil, &apperr.ValidationError{Msg: "导入内容不能为空"}
	}
	if len(in.Items) > 500 {
		return nil, &apperr.ValidationError{Msg: "单次最多导入 500 条 FAQ"}
	}
	in.Mode = strings.TrimSpace(in.Mode)
	if in.Mode == "" {
		in.Mode = "draft"
	}
	if in.Mode != "draft" && in.Mode != "publish" {
		return nil, &apperr.ValidationError{Msg: "导入模式应为 draft 或 publish"}
	}
	in.Note = strings.TrimSpace(in.Note)
	if utf8.RuneCountInString(in.Note) > 200 {
		return nil, &apperr.ValidationError{Msg: "导入备注不能超过 200 个字符"}
	}
	out := &ImportResult{RevisionIDs: []string{}, Errors: []ImportError{}}
	seen := map[string]int{}
	for i, raw := range in.Items {
		item, err := normalizeFAQInput(raw)
		if err != nil {
			out.Errors = append(out.Errors, ImportError{Row: i + 1, Message: err.Error()})
			continue
		}
		key := strings.ToLower(item.Question)
		if prev, ok := seen[key]; ok {
			out.Errors = append(out.Errors, ImportError{Row: i + 1, Message: "与第 " + itoa(prev) + " 行问题重复"})
			continue
		}
		seen[key] = i + 1
		active := true
		if item.IsActive != nil {
			active = *item.IsActive
		}
		faq := FAQ{Question: item.Question, Answer: item.Answer, Category: item.Category,
			Keywords: item.Keywords, SimilarQuestions: item.SimilarQuestions, IsActive: active,
			SourceURL: item.SourceURL, ValidUntil: item.ValidUntil}
		existingID, findErr := s.repo.FindFAQIDByQuestion(ctx, item.Question)
		if findErr == nil {
			faq.ID = existingID
			out.Updated++
		} else if !errors.Is(findErr, apperr.ErrNotFound) {
			return nil, findErr
		}
		rev, err := s.repo.CreateDraftRevision(ctx, faq, actor, in.Note)
		if err != nil {
			return nil, err
		}
		out.RevisionIDs = append(out.RevisionIDs, rev.ID)
		out.Drafts++
		if in.Mode == "publish" {
			_, live, err := s.repo.PublishRevision(ctx, rev.ID, actor)
			if err != nil {
				return nil, err
			}
			s.retriever.InvalidateFAQCache(ctx)
			if _, err := s.retriever.SyncFAQ(ctx, live.ID); err != nil {
				log.Printf("[faq] sync imported faq %s failed: %v", live.ID, err)
			}
			out.Published++
		}
	}
	return out, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

func (s *Service) ListRevisions(ctx context.Context, faqID, status string) ([]FAQRevision, error) {
	if status != "" && status != "draft" && status != "published" && status != "archived" {
		return nil, &apperr.ValidationError{Msg: "修订状态不合法"}
	}
	return s.repo.ListRevisions(ctx, faqID, status)
}

func (s *Service) PublishDraft(ctx context.Context, actor, revisionID string) (*FAQResult, *FAQRevision, error) {
	rev, live, err := s.repo.PublishRevision(ctx, revisionID, actor)
	if err != nil {
		return nil, nil, err
	}
	s.retriever.InvalidateFAQCache(ctx)
	return syncFAQResult(ctx, s.retriever, live), &rev, nil
}

func (s *Service) RollbackFAQ(ctx context.Context, actor, faqID string, version int) (*FAQResult, *FAQRevision, error) {
	if version <= 0 {
		return nil, nil, &apperr.ValidationError{Msg: "版本号不合法"}
	}
	rev, err := s.repo.RollbackSnapshot(ctx, faqID, version, actor)
	if err != nil {
		return nil, nil, err
	}
	live, err := s.repo.GetFAQ(ctx, faqID)
	if err != nil {
		return nil, nil, err
	}
	s.retriever.InvalidateFAQCache(ctx)
	return syncFAQResult(ctx, s.retriever, live), &rev, nil
}
