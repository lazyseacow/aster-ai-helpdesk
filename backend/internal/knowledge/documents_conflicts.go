package knowledge

import (
	"fmt"
	"strings"
	"time"
	"unicode"
)

func textFingerprint(s string) map[string]struct{} {
	runes := make([]rune, 0, len(s))
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			runes = append(runes, r)
		}
	}
	out := make(map[string]struct{}, len(runes))
	if len(runes) == 1 {
		out[string(runes)] = struct{}{}
		return out
	}
	for i := 0; i+1 < len(runes); i++ {
		out[string(runes[i:i+2])] = struct{}{}
	}
	return out
}

// textBigramSimilarity is a deterministic warning signal (Jaccard similarity
// of normalized character bigrams), not a semantic duplicate proof.
func textBigramSimilarity(a, b string) float64 {
	fa, fb := textFingerprint(a), textFingerprint(b)
	if len(fa) == 0 || len(fb) == 0 {
		return 0
	}
	inter := 0
	for gram := range fa {
		if _, ok := fb[gram]; ok {
			inter++
		}
	}
	union := len(fa) + len(fb) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func truncateRunesForCompare(s string, max int) string {
	r := []rune(s)
	if len(r) > max {
		return string(r[:max])
	}
	return s
}

func documentWarnings(doc KnowledgeDocument, chunks []KnowledgeChunk, faqs []FAQ, docs []KnowledgeDocument, now time.Time) []DocumentWarning {
	warnings := make([]DocumentWarning, 0, 8)
	if doc.ValidUntil != nil && !doc.ValidUntil.After(now) {
		warnings = append(warnings, DocumentWarning{Code: "expired", Message: "文档有效期已过，发布后不会进入检索；请延长或清空有效期"})
	}
	if doc.SourceURL != "" {
		for _, other := range docs {
			if other.ID != doc.ID && other.GroupID != doc.GroupID && other.Status == "published" && other.SourceURL == doc.SourceURL {
				msg := fmt.Sprintf("来源 URL 已被已发布文档《%s》使用，请确认不是重复或冲突来源", other.Title)
				warnings = append(warnings, DocumentWarning{Code: "duplicate_source", Message: msg})
				break
			}
		}
	}
	groups := make(map[string]string, len(docs))
	for _, d := range docs {
		groups[d.ID] = d.GroupID
	}
	activeFAQs := make([]FAQ, 0, len(faqs))
	for _, f := range faqs {
		if !f.RetrievableAt(now) || f.DocumentID == "" {
			continue
		}
		if groups[f.DocumentID] == doc.GroupID {
			continue
		}
		activeFAQs = append(activeFAQs, f)
	}
	for i := range chunks {
		ch := &chunks[i]
		if ch.CharCount < 10 {
			warnings = append(warnings, DocumentWarning{
				Code: "too_short", ChunkID: ch.ID,
				Message: fmt.Sprintf("第 %d 个分块不足 10 个字符，发布时不会生成知识条目", ch.Ordinal+1),
			})
		}
		if len(activeFAQs) == 0 {
			continue
		}
		type candidate struct {
			faq   FAQ
			score float64
		}
		top := make([]candidate, 0, 3)
		chunkText := truncateRunesForCompare(ch.Content, 2400)
		for _, f := range activeFAQs {
			score := textBigramSimilarity(chunkText, truncateRunesForCompare(f.Question+"\n"+f.Answer, 2400))
			if score < 0.55 {
				continue
			}
			top = append(top, candidate{faq: f, score: score})
		}
		for i := 0; i < len(top); i++ {
			for j := i + 1; j < len(top); j++ {
				if top[j].score > top[i].score {
					top[i], top[j] = top[j], top[i]
				}
			}
		}
		if len(top) > 3 {
			top = top[:3]
		}
		for _, c := range top {
			warnings = append(warnings, DocumentWarning{
				Code: "similar_faq", ChunkID: ch.ID, FAQID: c.faq.ID, Score: round4(c.score),
				Message: fmt.Sprintf("分块与已发布 FAQ《%s》内容相似（%.0f%%），请确认是否存在冲突或重复", c.faq.Question, c.score*100),
			})
		}
		if len(warnings) >= 30 {
			break
		}
	}
	return warnings
}
