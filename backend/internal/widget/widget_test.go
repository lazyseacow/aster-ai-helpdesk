package widget

import "testing"

func TestOriginAllowed(t *testing.T) {
	if !originAllowed([]string{"https://help.example.com"}, "https://help.example.com/") {
		t.Fatal("configured origin with trailing slash should match")
	}
	if originAllowed([]string{"https://help.example.com"}, "https://evil.example.com") {
		t.Fatal("unknown origin must be rejected")
	}
	if !originAllowed([]string{"*"}, "https://any.example.com") {
		t.Fatal("explicit wildcard should allow any origin")
	}
}

func TestNormalizeWidgetInput(t *testing.T) {
	in, err := normalizeInput(Input{Name: " 官网客服 ", AllowedOrigins: []string{"https://help.example.com/"}})
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	if in.Name != "官网客服" || in.AllowedOrigins[0] != "https://help.example.com" || in.Greeting == "" {
		t.Fatalf("unexpected normalized widget: %+v", in)
	}
	if _, err := normalizeInput(Input{Name: "x", AllowedOrigins: []string{"javascript:alert(1)"}}); err == nil {
		t.Fatal("non-http origin must be rejected")
	}
}
