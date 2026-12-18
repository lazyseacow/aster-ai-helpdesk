package knowledge

import (
	"slices"
	"testing"
)

func TestTokenizeHandlesChineseBigramsAndLatinWords(t *testing.T) {
	got := tokenize("系统报错了怎么办？ App 打不开")
	for _, want := range []string{"系统", "统报", "报错", "错了", "怎么", "么办", "app", "打不", "不开"} {
		if !slices.Contains(got, want) {
			t.Errorf("tokenize(...) = %v, missing %q", got, want)
		}
	}
}

func TestBM25ScoresPreferMatchingFAQ(t *testing.T) {
	faqs := []FAQ{
		{
			ID:               "login",
			Question:         "无法登录或忘记密码怎么办？",
			Answer:           "可以通过绑定的邮箱或手机号验证后重置登录密码。",
			Keywords:         []string{"登录", "密码", "忘记密码"},
			SimilarQuestions: []string{"登录不上怎么办？"},
		},
		{
			ID:               "apply",
			Question:         "如何申请办理某项服务？",
			Answer:           "进入服务页面填写并提交申请信息。",
			Keywords:         []string{"申请", "办理", "流程"},
			SimilarQuestions: []string{"怎么申请服务？"},
		},
	}
	scores := bm25Scores("忘记密码登录不上", faqs)
	if scores["login"] <= 0 {
		t.Fatalf("login score = %v, want > 0", scores["login"])
	}
	if scores["login"] <= scores["apply"] {
		t.Fatalf("login score %v should exceed unrelated apply score %v", scores["login"], scores["apply"])
	}
	if got := bm25Scores("   ", faqs); len(got) != 0 {
		t.Fatalf("blank query scores = %v, want empty", got)
	}
}
