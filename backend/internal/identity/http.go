package identity

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"math/big"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"aster-support/internal/platform/apperr"
	"aster-support/internal/platform/cache"
	"aster-support/internal/platform/config"
	"aster-support/internal/platform/httpx"
)

// Handler owns both session systems: customer and admin endpoints share the
// JWT implementation but never a cookie or a scope.
type Handler struct {
	cfg   *config.Config
	repo  *Repository
	cache *cache.Cache
}

func NewHandler(cfg *config.Config, repo *Repository, c *cache.Cache) *Handler {
	return &Handler{cfg: cfg, repo: repo, cache: c}
}

// Two independent session systems share the same JWT secret but never the same
// cookie or scope:
//
//	customer side: cookie aster_token       + scope "customer" (guest / customer accounts)
//	admin side:    cookie aster_admin_token + scope "admin"    (role=admin accounts)
//
// A token minted for one side is rejected by the other side's middleware, and
// signing in or out on one side leaves the other side's cookie untouched.
const (
	customerCookieName = "aster_token"
	adminCookieName    = "aster_admin_token"
	scopeCustomer      = "customer"
	scopeAdmin         = "admin"
	tokenIssuer        = "aster-support"
)

// Fixed-window limits for the unauthenticated auth endpoints.
const (
	authWindow        = 5 * time.Minute
	loginIPLimit      = 40 // attempts per IP per window
	loginAccountLimit = 10 // attempts per IP+email per window
	registerIPLimit   = 10 // registrations per IP per 10 minutes
	guestIPLimit      = 60 // guest sessions per IP per 10 minutes
)

// clientIP resolves the caller address for rate limiting. When the direct peer
// is a loopback/private proxy (the bundled nginx), the X-Real-IP header set by
// that proxy is trusted; otherwise the peer address is used.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate()) {
		if real := strings.TrimSpace(r.Header.Get("X-Real-IP")); real != "" {
			return real
		}
	}
	return host
}

// allowAuthRate applies a fixed-window limit and writes a 429 response when the
// caller is over the limit. It fails open when Redis is unavailable, matching
// the rest of the cache layer.
func (s *Handler) allowAuthRate(w http.ResponseWriter, r *http.Request, key string, limit int, window time.Duration) bool {
	c := s.cache
	if c == nil {
		return true
	}
	allowed, _, retryAfter, err := c.RateLimit(r.Context(), key, limit, window)
	if err != nil {
		log.Printf("[auth] rate limit unavailable: %v", err)
		return true
	}
	if allowed {
		return true
	}
	httpx.WriteServiceError(w, &apperr.RateLimitError{RetryAfter: retryAfter})
	return false
}

type ctxKey string

const userCtxKey ctxKey = "user"

type Claims struct {
	UserID string `json:"sub"`
	Role   string `json:"role"`
	Scope  string `json:"scope"`
	jwt.RegisteredClaims
}

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

func (s *Handler) issueToken(u User, scope string) (string, error) {
	now := time.Now()
	claims := Claims{
		UserID: u.ID,
		Role:   u.Role,
		Scope:  scope,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			Subject:   u.ID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.cfg.JWTTTL)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.cfg.JWTSecret))
}

func (s *Handler) setSessionCookie(w http.ResponseWriter, name, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(s.cfg.JWTTTL.Seconds()),
	})
}

func (s *Handler) clearSessionCookie(w http.ResponseWriter, name string) {
	http.SetCookie(w, &http.Cookie{
		Name:     name,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

func (s *Handler) tokenFromRequest(r *http.Request, cookieName string) string {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	if c, err := r.Cookie(cookieName); err == nil {
		return c.Value
	}
	return ""
}

// parseSessionClaims verifies the token signature, issuer, expiry and the
// expected scope. A token without the scope claim (issued before the split) or
// one issued for the other side is rejected.
func parseSessionClaims(raw, secret, wantScope string) (*Claims, error) {
	if raw == "" {
		return nil, errors.New("no session")
	}
	claims := &Claims{}
	token, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(secret), nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer(tokenIssuer))
	if err != nil || !token.Valid || claims.UserID == "" {
		return nil, errors.New("invalid session")
	}
	if claims.Scope != wantScope {
		return nil, errors.New("session scope mismatch")
	}
	return claims, nil
}

func (s *Handler) userFromRequest(r *http.Request, cookieName, wantScope string) (User, error) {
	raw := s.tokenFromRequest(r, cookieName)
	claims, err := parseSessionClaims(raw, s.cfg.JWTSecret, wantScope)
	if err != nil {
		return User{}, err
	}
	u, err := s.repo.GetUserByID(r.Context(), claims.UserID)
	if err != nil {
		return User{}, err
	}
	// Defense in depth: the account role must agree with the session scope, so
	// even a mis-issued token cannot cross the customer/admin boundary.
	if wantScope == scopeAdmin && u.Role != "admin" {
		return User{}, errors.New("not an admin account")
	}
	// Customer-side APIs are for registered customer accounts only. Guests can
	// no longer obtain a session (see handleGuest) and any pre-existing guest
	// token/cookie is rejected here, as are admin accounts.
	if wantScope == scopeCustomer && (u.Role != "customer" || u.IsGuest) {
		return User{}, errors.New("registered customer account required")
	}
	return u, nil
}

// auth guards customer-facing endpoints: customer cookie + customer scope +
// registered (non-guest) customer account.
func (s *Handler) CustomerAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := s.userFromRequest(r, customerCookieName, scopeCustomer)
		if err != nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "请先登录或注册")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userCtxKey, u)))
	}
}

// adminAuth guards the admin console API: admin cookie + admin scope + role=admin.
// It never falls back to the customer cookie.
func (s *Handler) AdminAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := s.userFromRequest(r, adminCookieName, scopeAdmin)
		if err != nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "请先登录管理员账号")
			return
		}
		if u.Role != "admin" {
			httpx.WriteError(w, http.StatusForbidden, "forbidden", "需要管理员权限")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), userCtxKey, u)))
	}
}

func CurrentUser(r *http.Request) User {
	u, _ := r.Context().Value(userCtxKey).(User)
	return u
}

func randomDigits(n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		num, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			b.WriteByte('0')
			continue
		}
		b.WriteByte(byte('0' + num.Int64()))
	}
	return b.String()
}

func (s *Handler) HandleGuest(w http.ResponseWriter, r *http.Request) {
	// Anonymous guest sessions are disabled: asking questions requires a
	// registered account. The endpoint stays mounted only to give older clients
	// a clear answer instead of a bare 404.
	httpx.WriteError(w, http.StatusForbidden, "login_required", "请先登录或注册后再提问")
}

type authInput struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func validatePassword(pw string) error {
	if len(pw) < 8 || len(pw) > 72 {
		return &apperr.ValidationError{Msg: "密码长度需为 8–72 个字符"}
	}
	var hasLetter, hasDigit bool
	for _, r := range pw {
		if unicode.IsLetter(r) {
			hasLetter = true
		}
		if unicode.IsDigit(r) {
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return &apperr.ValidationError{Msg: "密码需同时包含字母和数字"}
	}
	return nil
}

func (s *Handler) HandleRegister(w http.ResponseWriter, r *http.Request) {
	var in authInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if !s.allowAuthRate(w, r, "aster:ratelimit:auth:register:"+clientIP(r), registerIPLimit, 10*time.Minute) {
		return
	}
	if n := utf8.RuneCountInString(in.Name); n < 2 || n > 30 {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "昵称长度需为 2–30 个字符")
		return
	}
	if !emailRe.MatchString(in.Email) || len(in.Email) > 120 {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "请输入有效的邮箱地址")
		return
	}
	if err := validatePassword(in.Password); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	u, err := s.repo.CreateCustomer(r.Context(), in.Name, in.Email, string(hash))
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	token, err := s.issueToken(u, scopeCustomer)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	s.setSessionCookie(w, customerCookieName, token)
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"user": u})
}

func (s *Handler) HandleLogin(w http.ResponseWriter, r *http.Request) {
	var in authInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if in.Email == "" || in.Password == "" {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "请输入邮箱和密码")
		return
	}
	ip := clientIP(r)
	if !s.allowAuthRate(w, r, "aster:ratelimit:auth:login:ip:"+ip, loginIPLimit, authWindow) {
		return
	}
	if !s.allowAuthRate(w, r, "aster:ratelimit:auth:login:acct:"+ip+":"+in.Email, loginAccountLimit, authWindow) {
		return
	}
	found, err := s.repo.GetUserByEmail(r.Context(), in.Email)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			httpx.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "邮箱或密码错误")
			return
		}
		httpx.WriteServiceError(w, err)
		return
	}
	if found.PasswordHash == "" || bcrypt.CompareHashAndPassword([]byte(found.PasswordHash), []byte(in.Password)) != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "邮箱或密码错误")
		return
	}
	// Admin accounts have their own sign-in endpoint and session; do not reveal
	// the account's role through the customer login.
	if found.Role != "customer" {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "邮箱或密码错误")
		return
	}
	token, err := s.issueToken(found.User, scopeCustomer)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	s.setSessionCookie(w, customerCookieName, token)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": found.User})
}

func (s *Handler) HandleLogout(w http.ResponseWriter, r *http.Request) {
	s.clearSessionCookie(w, customerCookieName)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Handler) HandleMe(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": CurrentUser(r)})
}

// handleAdminLogin authenticates an admin account on the separate admin session.
// Wrong passwords, unknown emails and non-admin emails all get the same generic
// 401 response; no guest history is merged and the customer cookie is untouched.
func (s *Handler) HandleAdminLogin(w http.ResponseWriter, r *http.Request) {
	var in authInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	if in.Email == "" || in.Password == "" {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "请输入邮箱和密码")
		return
	}
	ip := clientIP(r)
	if !s.allowAuthRate(w, r, "aster:ratelimit:admin:login:ip:"+ip, loginIPLimit, authWindow) {
		return
	}
	if !s.allowAuthRate(w, r, "aster:ratelimit:admin:login:acct:"+ip+":"+in.Email, loginAccountLimit, authWindow) {
		return
	}
	found, err := s.repo.GetUserByEmail(r.Context(), in.Email)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			httpx.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "邮箱或密码错误")
			return
		}
		httpx.WriteServiceError(w, err)
		return
	}
	if found.Role != "admin" || found.PasswordHash == "" || bcrypt.CompareHashAndPassword([]byte(found.PasswordHash), []byte(in.Password)) != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "邮箱或密码错误")
		return
	}
	token, err := s.issueToken(found.User, scopeAdmin)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	s.setSessionCookie(w, adminCookieName, token)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": found.User})
}

func (s *Handler) HandleAdminLogout(w http.ResponseWriter, r *http.Request) {
	s.clearSessionCookie(w, adminCookieName)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Handler) HandleAdminMe(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": CurrentUser(r)})
}
