package webhook

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"testing"
)

func TestSignIsDeterministicAndVerifyable(t *testing.T) {
	body := []byte(`{"event":"conversation.updated"}`)
	ts := int64(1700000000)
	got := Sign("whsec_test", ts, body)
	mac := hmac.New(sha256.New, []byte("whsec_test"))
	_, _ = mac.Write([]byte(strconv.FormatInt(ts, 10) + "."))
	_, _ = mac.Write(body)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if got != want {
		t.Fatalf("signature = %s, want %s", got, want)
	}
	if Sign("whsec_other", ts, body) == got {
		t.Fatal("different secrets must produce different signatures")
	}
}

func TestValidateURLRejectsUnsafeTargets(t *testing.T) {
	for _, raw := range []string{"http://127.0.0.1/hook", "http://localhost/hook", "http://10.0.0.2/hook", "file:///etc/passwd", "http://user:pass@example.com/hook"} {
		if err := validateURL(raw, false); err == nil {
			t.Fatalf("unsafe target %q must be rejected", raw)
		}
	}
	if err := validateURL("https://hooks.example.com/aster", false); err != nil {
		t.Fatalf("public https target should be accepted: %v", err)
	}
	if err := validateURL("http://127.0.0.1:8080/hook", true); err != nil {
		t.Fatalf("private targets are allowed only when explicitly enabled: %v", err)
	}
}
