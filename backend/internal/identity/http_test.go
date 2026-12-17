package identity

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"aster-support/internal/platform/config"
)

const testJWTSecret = "unit-test-secret-at-least-16-chars"

func testHandler() *Handler {
	return &Handler{cfg: &config.Config{JWTSecret: testJWTSecret, JWTTTL: time.Hour}}
}

func TestSessionScopeIsolation(t *testing.T) {
	s := testHandler()
	guest := User{ID: "user-1", Role: "customer", IsGuest: true}
	admin := User{ID: "admin-1", Role: "admin"}

	customerToken, err := s.issueToken(guest, scopeCustomer)
	if err != nil {
		t.Fatalf("issue customer token: %v", err)
	}
	adminToken, err := s.issueToken(admin, scopeAdmin)
	if err != nil {
		t.Fatalf("issue admin token: %v", err)
	}

	// Customer token: accepted as customer, rejected as admin.
	claims, err := parseSessionClaims(customerToken, testJWTSecret, scopeCustomer)
	if err != nil || claims.UserID != guest.ID || claims.Scope != scopeCustomer {
		t.Fatalf("customer token should pass customer scope: claims=%+v err=%v", claims, err)
	}
	if _, err := parseSessionClaims(customerToken, testJWTSecret, scopeAdmin); err == nil {
		t.Fatal("customer token must be rejected for admin scope")
	}

	// Admin token: accepted as admin, rejected as customer.
	claims, err = parseSessionClaims(adminToken, testJWTSecret, scopeAdmin)
	if err != nil || claims.UserID != admin.ID || claims.Scope != scopeAdmin {
		t.Fatalf("admin token should pass admin scope: claims=%+v err=%v", claims, err)
	}
	if _, err := parseSessionClaims(adminToken, testJWTSecret, scopeCustomer); err == nil {
		t.Fatal("admin token must be rejected for customer scope")
	}
}

func TestLegacyTokenWithoutScopeIsRejected(t *testing.T) {
	// Tokens minted before the customer/admin split have no scope claim.
	legacy, err := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		UserID: "user-1",
		Role:   "customer",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			Subject:   "user-1",
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}).SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatalf("sign legacy token: %v", err)
	}
	for _, scope := range []string{scopeCustomer, scopeAdmin} {
		if _, err := parseSessionClaims(legacy, testJWTSecret, scope); err == nil {
			t.Fatalf("legacy token without scope must be rejected for scope %q", scope)
		}
	}
}

func TestSessionClaimsRejectBadSignatureAndWrongIssuer(t *testing.T) {
	s := testHandler()
	token, err := s.issueToken(User{ID: "user-1", Role: "customer"}, scopeCustomer)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	if _, err := parseSessionClaims(token, "another-secret-at-least-16-chars", scopeCustomer); err == nil {
		t.Fatal("token signed with another secret must be rejected")
	}

	otherIssuer, err := jwt.NewWithClaims(jwt.SigningMethodHS256, Claims{
		UserID: "user-1",
		Role:   "customer",
		Scope:  scopeCustomer,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "someone-else",
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
		},
	}).SignedString([]byte(testJWTSecret))
	if err != nil {
		t.Fatalf("sign wrong-issuer token: %v", err)
	}
	if _, err := parseSessionClaims(otherIssuer, testJWTSecret, scopeCustomer); err == nil {
		t.Fatal("token with a foreign issuer must be rejected")
	}
}

func TestExpiredTokenIsRejected(t *testing.T) {
	s := testHandler()
	token, err := s.issueToken(User{ID: "user-1", Role: "customer"}, scopeCustomer)
	if err != nil {
		t.Fatalf("issue token: %v", err)
	}
	// Parse the same token with a validator that treats it as already expired by
	// moving the clock forward beyond its TTL.
	claims := &Claims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(t *jwt.Token) (any, error) {
		return []byte(testJWTSecret), nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(tokenIssuer), jwt.WithTimeFunc(func() time.Time {
		return time.Now().Add(2 * time.Hour)
	}))
	if err == nil || parsed.Valid {
		t.Fatal("token must be invalid once its expiry has passed")
	}
}

func TestGuestSessionEndpointIsDisabled(t *testing.T) {
	s := testHandler()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/auth/guest", nil)
	s.HandleGuest(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("guest endpoint must be disabled: status=%d body=%s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "login_required") {
		t.Fatalf("guest endpoint should explain login is required: %s", rec.Body.String())
	}
	if got := rec.Result().Cookies(); len(got) != 0 {
		t.Fatalf("disabled guest endpoint must not issue a session cookie, got %d", len(got))
	}
}
