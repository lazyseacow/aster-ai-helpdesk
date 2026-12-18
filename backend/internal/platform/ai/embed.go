package ai

import (
	"context"
	"hash/fnv"
	"math"
	"strings"
	"unicode"
)

// LocalEmbedder is a deterministic, dependency-free feature-hashing embedder
// for Chinese + English support text. It hashes character n-grams, words and
// domain synonym expansions into a fixed-size L2-normalized vector, giving a
// usable semantic signal offline while OpenAI-compatible embeddings are optional.
type LocalEmbedder struct {
	dim int
}

func NewLocalEmbedder(dim int) *LocalEmbedder {
	if dim <= 0 {
		dim = 384
	}
	return &LocalEmbedder{dim: dim}
}

func (e *LocalEmbedder) Name() string { return "local-hash" }
func (e *LocalEmbedder) Dim() int     { return e.dim }

// synonymGroups contains only cross-industry wording variants. Business
// vocabulary belongs in each FAQ's keywords/similar questions and is embedded
// directly, so the local embedder stays domain-neutral.
var synonymGroups = [][]string{
	{"账号", "帐号", "账户", "用户"},
	{"登录", "登陆", "登不上", "登录不了", "忘记密码", "密码错误", "账号锁定"},
	{"验证码", "校验码", "短信验证码"},
	{"密码", "口令", "登录密码"},
	{"人工", "人工客服", "转人工", "客服", "客服电话"},
	{"故障", "报错", "错误", "异常", "有问题", "不能使用", "用不了", "没反应"},
	{"注销", "注销账号", "删号", "删除账号", "账号注销"},
	{"申请", "提交", "办理", "发起"},
	{"取消", "撤销", "终止", "关闭"},
}

type feature struct {
	token  string
	weight float64
}

func (e *LocalEmbedder) Embed(_ context.Context, texts []string) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i, t := range texts {
		out[i] = e.embedOne(t)
	}
	return out, nil
}

func (e *LocalEmbedder) embedOne(text string) []float32 {
	vec := make([]float32, e.dim)
	lower := strings.ToLower(text)
	features := extractFeatures(lower)
	for _, f := range features {
		h := fnv.New64a()
		_, _ = h.Write([]byte(f.token))
		sum := h.Sum64()
		idx := int(sum % uint64(e.dim))
		sign := float32(1)
		if (sum>>63)&1 == 1 {
			sign = -1
		}
		vec[idx] += sign * float32(f.weight)
	}
	var norm float64
	for _, v := range vec {
		norm += float64(v) * float64(v)
	}
	if norm > 0 {
		inv := float32(1 / math.Sqrt(norm))
		for i := range vec {
			vec[i] *= inv
		}
	}
	return vec
}

func extractFeatures(lower string) []feature {
	feats := make([]feature, 0, 128)
	seen := make(map[string]float64, 128)
	add := func(tok string, w float64) {
		if tok == "" {
			return
		}
		if old, ok := seen[tok]; !ok || w > old {
			seen[tok] = w
		}
	}

	// Cross-industry wording expansion: when any phrase in a group appears, add
	// all related terms with a stronger weight.
	for _, group := range synonymGroups {
		hit := false
		for _, term := range group {
			if strings.Contains(lower, term) {
				hit = true
				add("kw:"+term, 2.2)
			}
		}
		if hit {
			for _, term := range group {
				add("kw:"+term, 1.6)
			}
		}
	}

	// Character n-grams for Chinese runs and word tokens for Latin/digits.
	var hanRun []rune
	flushHan := func() {
		n := len(hanRun)
		if n == 0 {
			return
		}
		for i, r := range hanRun {
			add("u:"+string(r), 0.25)
			if i+1 < n {
				add("b:"+string(hanRun[i:i+2]), 1.0)
			}
			if i+2 < n {
				add("t:"+string(hanRun[i:i+3]), 1.15)
			}
		}
		hanRun = hanRun[:0]
	}
	var word []rune
	flushWord := func() {
		if len(word) >= 2 {
			add("w:"+string(word), 1.3)
		}
		word = word[:0]
	}
	for _, r := range lower {
		switch {
		case unicode.Is(unicode.Han, r):
			flushWord()
			hanRun = append(hanRun, r)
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

	for tok, w := range seen {
		feats = append(feats, feature{token: tok, weight: w})
	}
	return feats
}

// FAQEmbeddingText combines the fields of an FAQ with field weights so that
// question / keyword similarity dominates the answer body.
func FAQEmbeddingText(question, answer, category string, keywords, similar []string) string {
	var b strings.Builder
	for i := 0; i < 3; i++ {
		b.WriteString(question)
		b.WriteByte(' ')
		for _, s := range similar {
			b.WriteString(s)
			b.WriteByte(' ')
		}
		for _, k := range keywords {
			b.WriteString(k)
			b.WriteByte(' ')
		}
	}
	b.WriteString(category)
	b.WriteByte(' ')
	b.WriteString(answer)
	return b.String()
}
