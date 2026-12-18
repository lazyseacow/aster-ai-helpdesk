package knowledge

import (
	"context"
	"strconv"
	"testing"

	"aster-ai-helpdesk/internal/platform/ai"
)

type evalCase struct {
	query string
	want  string // expected FAQ ID suffix (last 2 digits) or "" for out-of-scope
}

// These cases exercise the domain-neutral starter knowledge. They are a smoke
// baseline, not a substitute for an evaluation set built from real user
// questions in a deployment's own vertical.
func retrievalQualityCases() []evalCase {
	return []evalCase{
		{"怎么转人工客服", "01"},
		{"知识库没有答案怎么办", "02"},
		{"在哪里查看历史聊天记录", "03"},
		{"我要投诉怎么提交", "04"},
		{"智能客服怎么使用", "05"},
		{"回答里的引用信息是什么", "06"},
		{"我的个人信息会怎么处理", "07"},
		{"发送消息回复失败怎么办", "08"},
		{"帮我写一首关于月亮的诗", ""},
		{"今天天气怎么样", ""},
	}
}

func formatScore(v float64) string {
	return strconv.FormatFloat(v, 'f', 4, 64)
}

func TestRetrievalQuality(t *testing.T) {
	faqs := seedFAQs
	emb := ai.NewLocalEmbedder(384)
	faqVecs := make(map[string][]float32, len(faqs))
	for _, f := range faqs {
		v, _ := emb.Embed(context.Background(), []string{ai.FAQEmbeddingText(f.Question, f.Answer, f.Category, f.Keywords, f.SimilarQuestions)})
		faqVecs[f.ID] = v[0]
	}
	const minScore = 0.40
	for _, mode := range []struct {
		name  string
		dense bool
	}{{"lexical", false}, {"hybrid-local", true}} {
		t.Run(mode.name, func(t *testing.T) {
			inScope, top1 := 0, 0
			var failures []string
			for _, tc := range retrievalQualityCases() {
				var dense map[string]float64
				if mode.dense {
					qvec, _ := emb.Embed(context.Background(), []string{tc.query})
					dense = make(map[string]float64, len(faqs))
					for _, f := range faqs {
						dense[f.ID] = ai.Cosine(qvec[0], faqVecs[f.ID])
					}
				}
				hits := rankFAQs(tc.query, faqs, dense, "", len(faqs))
				if len(hits) == 0 {
					failures = append(failures, tc.query+": no hits")
					continue
				}
				if tc.want == "" {
					if hits[0].Score >= minScore {
						failures = append(failures, tc.query+": out-of-scope top score "+formatScore(hits[0].Score)+" >= "+formatScore(minScore))
					}
					continue
				}
				inScope++
				wantID := "10000000-0000-4000-8000-0000000000" + tc.want
				if hits[0].FAQ.ID == wantID {
					top1++
				} else {
					failures = append(failures, tc.query+": want "+tc.want+" got "+hits[0].FAQ.ID[len(hits[0].FAQ.ID)-2:]+" score="+formatScore(hits[0].Score))
				}
				found := false
				for i := 0; i < len(hits) && i < 4; i++ {
					if hits[i].FAQ.ID == wantID {
						found = true
						break
					}
				}
				if !found {
					failures = append(failures, tc.query+": expected FAQ not in top 4")
				}
			}
			if top1 != inScope {
				t.Errorf("top1 = %d/%d", top1, inScope)
			}
			for _, f := range failures {
				t.Error(f)
			}
		})
	}
}

func TestRankFAQsUsesPrimaryFieldsOverAnswerNoise(t *testing.T) {
	faqs := []FAQ{
		{
			ID: "apply", Question: "如何申请办理服务？",
			Answer: "请在服务页面填写信息并提交，通常会在 3 个工作日内处理。", Keywords: []string{"申请", "办理", "提交"},
		},
		{
			ID: "privacy", Question: "个人信息如何处理？",
			Answer: "对话记录保存在部署方数据库中，具体保留期限以隐私政策为准。", Keywords: []string{"隐私", "个人信息", "数据", "保留"},
		},
	}
	for _, tc := range []struct{ query, want string }{
		{"如何申请办理服务", "apply"},
		{"我的个人信息保留多久", "privacy"},
		{"帮我写一首诗", ""},
	} {
		hits := rankFAQs(tc.query, faqs, nil, "", len(faqs))
		if len(hits) == 0 {
			t.Fatalf("rankFAQs(%q) returned no hits", tc.query)
		}
		if tc.want == "" {
			if hits[0].Score >= 0.40 {
				t.Errorf("rankFAQs(%q) top score %.4f, want below 0.40", tc.query, hits[0].Score)
			}
			continue
		}
		if hits[0].FAQ.ID != tc.want {
			t.Errorf("rankFAQs(%q) top = %s, want %s", tc.query, hits[0].FAQ.ID, tc.want)
		}
	}
}

func TestRankFAQsGenericSynonymExpansion(t *testing.T) {
	faqs := []FAQ{
		{ID: "login", Question: "无法登录怎么办？", Keywords: []string{"登录", "密码", "登陆"}, Answer: "请先重置密码或联系管理员。"},
		{ID: "apply", Question: "如何申请服务？", Keywords: []string{"申请", "办理"}, Answer: "在服务页面提交申请。"},
	}
	hits := rankFAQs("忘记密码登陆不上", faqs, nil, "", len(faqs))
	if len(hits) == 0 || hits[0].FAQ.ID != "login" {
		t.Fatalf("generic login wording should hit login FAQ, got %+v", hits)
	}
}
