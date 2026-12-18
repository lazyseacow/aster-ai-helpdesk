package ai

import (
	"context"
	"testing"
)

func TestLocalEmbedderRelevance(t *testing.T) {
	e := NewLocalEmbedder(384)
	loginFaq := FAQEmbeddingText(
		"无法登录或忘记密码怎么办？",
		"在登录页选择忘记密码，通过绑定的邮箱或手机号验证后重置密码；也可以检查账号是否被暂时锁定。",
		"troubleshooting",
		[]string{"登录", "登陆", "忘记密码", "账号锁定", "收不到验证码"},
		[]string{"登录不上怎么办？", "密码错误怎么处理？"},
	)
	applyFaq := FAQEmbeddingText(
		"如何申请办理某项服务？",
		"进入服务页面填写申请信息并提交，通常会在 3 个工作日内收到处理结果。",
		"guide",
		[]string{"申请", "办理", "提交", "服务流程"},
		[]string{"怎么申请服务？", "办理需要多久？"},
	)
	queries := []string{"忘记密码登录不上", "帮我写一首关于月亮的诗", "如何申请办理服务", "今天天气怎么样"}
	vecs, _ := e.Embed(context.Background(), append(queries, loginFaq, applyFaq))
	for i, q := range queries {
		t.Logf("query=%q login=%.4f apply=%.4f", q, Cosine(vecs[i], vecs[len(queries)]), Cosine(vecs[i], vecs[len(queries)+1]))
	}
	if s := Cosine(vecs[0], vecs[len(queries)]); s < 0.32 {
		t.Errorf("expected paraphrase '忘记密码登录不上' to match login FAQ, got %.4f", s)
	}
	if s := Cosine(vecs[1], vecs[len(queries)]); s > 0.32 {
		t.Errorf("expected out-of-scope poem request to score below threshold against login FAQ, got %.4f", s)
	}
	if s := Cosine(vecs[2], vecs[len(queries)+1]); s < 0.32 {
		t.Errorf("expected '如何申请办理服务' to match application FAQ, got %.4f", s)
	}
}
