package knowledge

import (
	"strings"
	"testing"
)

func TestCleanLexicalQueryRemovesConversationalFiller(t *testing.T) {
	cleaned := cleanLexicalQuery("帮我查一下明天的天气")
	for _, filler := range []string{"帮我", "一下"} {
		if strings.Contains(cleaned, filler) {
			t.Errorf("cleanLexicalQuery(...) = %q, still contains filler %q", cleaned, filler)
		}
	}
	if cleaned != "查 明天的天气" {
		t.Errorf("cleanLexicalQuery(...) = %q", cleaned)
	}
}

func TestNormalizeSearchTextFoldsVariantsAndWidth(t *testing.T) {
	got := normalizeSearchText("登陆  优惠卷  ＡＰＰ")
	if got != "登录  优惠券  app" {
		t.Fatalf("normalizeSearchText(...) = %q", got)
	}
}

func TestLexicalQueryTermsAddsLowWeightCanonicalAlias(t *testing.T) {
	terms := lexicalQueryTerms("钱什么时候能退回来")
	found := false
	for _, term := range terms {
		if term.token == "退款" {
			found = true
			if term.weight <= 0 || term.weight >= 1 {
				t.Fatalf("synonym weight = %v, want between 0 and 1", term.weight)
			}
		}
	}
	if !found {
		t.Fatalf("expected canonical alias 退款 in terms: %+v", terms)
	}
}
