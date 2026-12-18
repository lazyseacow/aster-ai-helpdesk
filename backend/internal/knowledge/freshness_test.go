package knowledge

import (
	"strings"
	"testing"
	"time"
)

func TestFAQRetrievableAtHonorsActiveAndExpiry(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	past := now.Add(-time.Second)
	future := now.Add(time.Hour)
	cases := []struct {
		name string
		faq  FAQ
		want bool
	}{
		{"active without expiry", FAQ{IsActive: true}, true},
		{"active before expiry", FAQ{IsActive: true, ValidUntil: &future}, true},
		{"active at expiry boundary", FAQ{IsActive: true, ValidUntil: &now}, false},
		{"active after expiry", FAQ{IsActive: true, ValidUntil: &past}, false},
		{"inactive without expiry", FAQ{IsActive: false}, false},
		{"inactive before expiry", FAQ{IsActive: false, ValidUntil: &future}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.faq.RetrievableAt(now); got != tc.want {
				t.Fatalf("RetrievableAt = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestNormalizeFAQInputFreshnessFields(t *testing.T) {
	base := FAQInput{Question: "退款怎么申请", Answer: "请在服务页面提交退款申请并等待审核完成。"}

	valid := base
	valid.SourceURL = "  https://example.com/policy/refund  "
	zone := time.FixedZone("UTC+8", 8*3600)
	local := time.Date(2027, 1, 2, 3, 4, 5, 0, zone)
	valid.ValidUntil = &local
	got, err := normalizeFAQInput(valid)
	if err != nil {
		t.Fatalf("valid freshness fields rejected: %v", err)
	}
	if got.SourceURL != "https://example.com/policy/refund" || got.ValidUntil == nil || !got.ValidUntil.Equal(local) || got.ValidUntil.Location() != time.UTC {
		t.Fatalf("freshness fields not normalized: %+v", got)
	}

	for _, raw := range []string{"ftp://example.com/a", "javascript:alert(1)", "/relative/path", "https://", "not a url"} {
		bad := base
		bad.SourceURL = raw
		if _, err := normalizeFAQInput(bad); err == nil {
			t.Fatalf("invalid source URL %q accepted", raw)
		}
	}
	tooLong := base
	tooLong.SourceURL = "https://example.com/" + strings.Repeat("a", 500)
	if _, err := normalizeFAQInput(tooLong); err == nil {
		t.Fatal("source URL longer than 500 runes accepted")
	}
}
