package identity

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"aster-ai-helpdesk/internal/audit"
	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/cache"
	"aster-ai-helpdesk/internal/platform/config"
	"aster-ai-helpdesk/internal/platform/database"
	"aster-ai-helpdesk/internal/platform/httpx"
)

// Handler owns both session systems: customer and admin endpoints share the
// JWT implementation but never a cookie or a scope.
type Handler struct {
	cfg   *config.Config
	repo  *Repository
	cache *cache.Cache
	audit *audit.Recorder
}

func NewHandler(cfg *config.Config, repo *Repository, c *cache.Cache) *Handler {
	return &Handler{cfg: cfg, repo: repo, cache: c}
}

func (s *Handler) SetAudit(rec *audit.Recorder) { s.audit = rec }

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
	visitorCookieName  = "aster_visitor_token"
	scopeCustomer      = "customer"
	scopeAdmin         = "admin"
	scopeVisitor       = "visitor"
	// Keep the original issuer so sessions issued before the project rename stay valid.
	tokenIssuer = "aster-support"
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

// ClientIP exposes the same proxy-aware address used by auth rate limiting.
func ClientIP(r *http.Request) string { return clientIP(r) }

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
	UserID      string `json:"sub"`
	WorkspaceID string `json:"wid,omitempty"`
	Role        string `json:"role"`
	Scope       string `json:"scope"`
	SessionID   string `json:"sid,omitempty"`
	jwt.RegisteredClaims
}

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
var workspaceSlugRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)

func (s *Handler) signToken(u User, scope, sessionID string, expires time.Time) (string, error) {
	now := time.Now()
	workspaceID := u.WorkspaceID
	if workspaceID == "" {
		workspaceID = database.DefaultWorkspaceID
	}
	claims := Claims{
		UserID:      u.ID,
		WorkspaceID: workspaceID,
		Role:        u.Role,
		Scope:       scope,
		SessionID:   sessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			Subject:   u.ID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(expires),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(s.cfg.JWTSecret))
}

// issueToken is retained for claim-only unit tests. HTTP login paths use
// issueSessionToken so the token is backed by a revocable auth_sessions row.
func (s *Handler) issueToken(u User, scope string) (string, error) {
	return s.signToken(u, scope, "", time.Now().Add(s.cfg.JWTTTL))
}

func (s *Handler) issueSessionToken(ctx context.Context, u User, scope string, r *http.Request) (string, error) {
	return s.issueSessionTokenTTL(ctx, u, scope, r, s.cfg.JWTTTL)
}

func (s *Handler) issueSessionTokenTTL(ctx context.Context, u User, scope string, r *http.Request, ttl time.Duration) (string, error) {
	expires := time.Now().Add(ttl)
	if s.repo == nil {
		return s.signToken(u, scope, "", expires)
	}
	sid, err := s.repo.CreateSession(ctx, u.ID, scope, expires, clientIP(r), r.UserAgent())
	if err != nil {
		return "", err
	}
	return s.signToken(u, scope, sid, expires)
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

func (s *Handler) resolveWorkspaceContext(ctx context.Context, slug string) (context.Context, Workspace, error) {
	slug = strings.ToLower(strings.TrimSpace(slug))
	if slug == "" {
		slug = database.DefaultWorkspaceSlug
	}
	ws, err := s.repo.GetWorkspaceBySlug(ctx, slug)
	if err != nil {
		return ctx, Workspace{}, err
	}
	return database.WithWorkspace(ctx, ws.ID), ws, nil
}

func (s *Handler) ResolveWorkspace(ctx context.Context, slug string) (Workspace, error) {
	_, ws, err := s.resolveWorkspaceContext(ctx, slug)
	return ws, err
}

func (s *Handler) userFromRequest(r *http.Request, cookieName, wantScope string) (User, error) {
	raw := s.tokenFromRequest(r, cookieName)
	claims, err := parseSessionClaims(raw, s.cfg.JWTSecret, wantScope)
	if err != nil {
		return User{}, err
	}
	if claims.SessionID == "" || !httpx.ValidUUID(claims.SessionID) {
		return User{}, errors.New("session is not registered")
	}
	workspaceID := claims.WorkspaceID
	if workspaceID == "" {
		workspaceID = database.DefaultWorkspaceID
	}
	ctx := database.WithWorkspace(r.Context(), workspaceID)
	active, err := s.repo.SessionActive(ctx, claims.SessionID, claims.UserID, wantScope)
	if err != nil {
		return User{}, err
	}
	if !active {
		return User{}, errors.New("session revoked or expired")
	}
	u, err := s.repo.GetUserByID(ctx, claims.UserID)
	if err != nil {
		return User{}, err
	}
	if u.DisabledAt != nil {
		return User{}, errors.New("account disabled")
	}
	switch wantScope {
	case scopeAdmin:
		if u.Role != "admin" || u.AdminRole == "" {
			return User{}, errors.New("not an admin account")
		}
		u.Permissions = PermissionsForRole(u.AdminRole)
	case scopeCustomer:
		if u.Role != "customer" || u.IsGuest {
			return User{}, errors.New("registered customer account required")
		}
	case scopeVisitor:
		if u.Role != "customer" || !u.IsGuest {
			return User{}, errors.New("visitor account required")
		}
	default:
		return User{}, errors.New("unknown session scope")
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
		ctx := database.WithWorkspace(r.Context(), u.WorkspaceID)
		next(w, r.WithContext(context.WithValue(ctx, userCtxKey, u)))
	}
}

// VisitorAuth authenticates the scoped guest sessions issued by the embedded
// website widget. Those sessions can never call the regular customer/admin API.
func (s *Handler) VisitorAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := s.userFromRequest(r, visitorCookieName, scopeVisitor)
		if err != nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "访客会话已失效，请重新开始咨询")
			return
		}
		ctx := database.WithWorkspace(r.Context(), u.WorkspaceID)
		next(w, r.WithContext(context.WithValue(ctx, userCtxKey, u)))
	}
}

type auditStatusWriter struct {
	http.ResponseWriter
	status int
}

func (w *auditStatusWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *auditStatusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *auditStatusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// adminAuth guards the admin console API and optionally enforces one action
// permission. Successful authenticated mutations are written to the audit log
// after the handler completes, including the final status code.
func (s *Handler) adminAuth(permission string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		u, err := s.userFromRequest(r, adminCookieName, scopeAdmin)
		if err != nil {
			httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "请先登录管理员账号")
			return
		}
		if !HasPermission(u.AdminRole, permission) {
			httpx.WriteError(w, http.StatusForbidden, "forbidden", "当前角色无权执行该操作")
			return
		}
		ctx := database.WithWorkspace(r.Context(), u.WorkspaceID)
		r = r.WithContext(context.WithValue(ctx, userCtxKey, u))
		rec := &auditStatusWriter{ResponseWriter: w, status: http.StatusOK}
		next(rec, r)
		if permission == "" || r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
			return
		}
		action := r.Pattern
		if action == "" {
			action = r.Method + " " + r.URL.Path
		}
		resourceID := ""
		segs := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(segs) > 0 && httpx.ValidUUID(segs[len(segs)-1]) {
			resourceID = segs[len(segs)-1]
		}
		_ = s.audit.Record(r.Context(), audit.Entry{
			ActorID: u.ID, ActorName: u.Name, ActorRole: u.AdminRole, Action: action,
			ResourceType: permission, ResourceID: resourceID, HTTPMethod: r.Method,
			HTTPPath: r.URL.Path, StatusCode: rec.status, IP: clientIP(r),
			Metadata: map[string]any{"permission": permission},
		})
	}
}

// AdminAuth authenticates an administrator without requiring a specific
// permission; it is used only by self-service endpoints such as /auth/me and
// logout-all. Business routes must use AdminPermission.
func (s *Handler) AdminAuth(next http.HandlerFunc) http.HandlerFunc {
	return s.adminAuth("", next)
}

func (s *Handler) AdminPermission(permission string, next http.HandlerFunc) http.HandlerFunc {
	return s.adminAuth(permission, next)
}

func CurrentUser(r *http.Request) User {
	u, _ := r.Context().Value(userCtxKey).(User)
	return u
}

type authInput struct {
	Name      string `json:"name"`
	Email     string `json:"email"`
	Password  string `json:"password"`
	Workspace string `json:"workspace,omitempty"`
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
	ctx, _, err := s.resolveWorkspaceContext(r.Context(), in.Workspace)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			httpx.WriteError(w, http.StatusBadRequest, "validation_error", "工作区不存在")
			return
		}
		httpx.WriteServiceError(w, err)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	u, err := s.repo.CreateCustomer(ctx, in.Name, in.Email, string(hash))
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	token, err := s.issueSessionToken(ctx, u, scopeCustomer, r)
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
	ctx, _, err := s.resolveWorkspaceContext(r.Context(), in.Workspace)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			httpx.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "邮箱或密码错误")
			return
		}
		httpx.WriteServiceError(w, err)
		return
	}
	found, err := s.repo.GetUserByEmail(ctx, in.Email)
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
	if found.DisabledAt != nil {
		httpx.WriteError(w, http.StatusForbidden, "account_disabled", "账号已停用，请联系管理员")
		return
	}
	token, err := s.issueSessionToken(ctx, found.User, scopeCustomer, r)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	s.setSessionCookie(w, customerCookieName, token)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": found.User})
}

func (s *Handler) HandleLogout(w http.ResponseWriter, r *http.Request) {
	s.revokeSessionFromRequest(r, customerCookieName, scopeCustomer)
	s.clearSessionCookie(w, customerCookieName)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Handler) revokeSessionFromRequest(r *http.Request, cookieName, scope string) *Claims {
	raw := s.tokenFromRequest(r, cookieName)
	claims, err := parseSessionClaims(raw, s.cfg.JWTSecret, scope)
	if err != nil || claims.SessionID == "" || s.repo == nil {
		return nil
	}
	_ = s.repo.RevokeSession(r.Context(), claims.SessionID)
	return claims
}

type deleteAccountInput struct {
	Password string `json:"password"`
	Confirm  string `json:"confirm"`
}

// HandleDeleteAccount permanently deletes a registered customer after password
// re-authentication. The users FK cascades remove sessions, conversations,
// messages, tickets and ratings. Guests and administrators cannot use it.
func (s *Handler) HandleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	u := CurrentUser(r)
	if u.Role != "customer" || u.IsGuest {
		httpx.WriteError(w, http.StatusForbidden, "forbidden", "只有已注册客户可以注销账号")
		return
	}
	var in deleteAccountInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if in.Confirm != "DELETE" {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "请输入 DELETE 确认永久注销")
		return
	}
	if strings.TrimSpace(in.Password) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "请输入当前密码")
		return
	}
	found, err := s.repo.GetUserWithHashByID(r.Context(), u.ID)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if found.PasswordHash == "" || bcrypt.CompareHashAndPassword([]byte(found.PasswordHash), []byte(in.Password)) != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "密码不正确")
		return
	}
	held, err := s.repo.HasLegalHoldConversations(r.Context(), u.ID)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if held {
		httpx.WriteError(w, http.StatusConflict, "legal_hold", "账号下存在法律保留会话，无法注销；请联系管理员")
		return
	}
	if err := s.repo.DeleteCustomerAccount(r.Context(), u.ID); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	s.clearSessionCookie(w, customerCookieName)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Handler) HandleMe(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": CurrentUser(r)})
}

type createWorkspaceInput struct {
	Slug          string `json:"slug"`
	Name          string `json:"name"`
	AdminName     string `json:"admin_name"`
	AdminEmail    string `json:"admin_email"`
	AdminPassword string `json:"admin_password"`
}

// HandleCreateWorkspace creates a new tenant and its first owner. Only an
// owner (admin:manage) in the current workspace can call it; the new owner
// logs in with {email,password,workspace:slug}.
func (s *Handler) HandleCreateWorkspace(w http.ResponseWriter, r *http.Request) {
	var in createWorkspaceInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.Name = strings.TrimSpace(in.Name)
	in.AdminName = strings.TrimSpace(in.AdminName)
	in.AdminEmail = strings.ToLower(strings.TrimSpace(in.AdminEmail))
	if !workspaceSlugRe.MatchString(in.Slug) {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "工作区 slug 需为 2–32 位小写字母、数字或连字符，且以字母开头")
		return
	}
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 80 {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "工作区名称长度需为 1–80 个字符")
		return
	}
	if n := utf8.RuneCountInString(in.AdminName); n < 2 || n > 30 {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "首个 owner 昵称长度需为 2–30 个字符")
		return
	}
	if !emailRe.MatchString(in.AdminEmail) || len(in.AdminEmail) > 120 {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "请输入有效的 owner 邮箱")
		return
	}
	if err := validatePassword(in.AdminPassword); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.AdminPassword), bcrypt.DefaultCost)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	ws, err := s.repo.CreateWorkspace(r.Context(), in.Slug, in.Name)
	if err != nil {
		if errors.Is(err, apperr.ErrConflict) {
			httpx.WriteError(w, http.StatusConflict, "conflict", "工作区 slug 已存在")
			return
		}
		httpx.WriteServiceError(w, err)
		return
	}
	wsCtx := database.WithWorkspace(r.Context(), ws.ID)
	admin, err := s.repo.CreateAdmin(wsCtx, in.AdminName, in.AdminEmail, string(hash), "owner")
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	admin.Permissions = PermissionsForRole(admin.AdminRole)
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"workspace": ws, "admin": admin})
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
	ctx, _, err := s.resolveWorkspaceContext(r.Context(), in.Workspace)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			httpx.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "邮箱或密码错误")
			return
		}
		httpx.WriteServiceError(w, err)
		return
	}
	found, err := s.repo.GetUserByEmail(ctx, in.Email)
	if err != nil {
		if errors.Is(err, apperr.ErrNotFound) {
			httpx.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "邮箱或密码错误")
			return
		}
		httpx.WriteServiceError(w, err)
		return
	}
	if found.DisabledAt != nil {
		httpx.WriteError(w, http.StatusForbidden, "account_disabled", "账号已停用，请联系管理员")
		return
	}
	if found.Role != "admin" || found.AdminRole == "" || found.PasswordHash == "" || bcrypt.CompareHashAndPassword([]byte(found.PasswordHash), []byte(in.Password)) != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "邮箱或密码错误")
		return
	}
	token, err := s.issueSessionToken(ctx, found.User, scopeAdmin, r)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	s.setSessionCookie(w, adminCookieName, token)
	if s.audit != nil {
		_ = s.audit.Record(ctx, audit.Entry{
			ActorID: found.ID, ActorName: found.Name, ActorRole: found.AdminRole,
			Action: "auth.admin.login", IP: clientIP(r), StatusCode: http.StatusOK,
			Metadata: map[string]any{"scope": scopeAdmin},
		})
	}
	found.User.Permissions = PermissionsForRole(found.AdminRole)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": found.User})
}

func (s *Handler) HandleAdminLogout(w http.ResponseWriter, r *http.Request) {
	claims := s.revokeSessionFromRequest(r, adminCookieName, scopeAdmin)
	s.clearSessionCookie(w, adminCookieName)
	if claims != nil && s.audit != nil {
		_ = s.audit.Record(r.Context(), audit.Entry{
			ActorID: claims.UserID, ActorRole: claims.Role, Action: "auth.admin.logout",
			IP: clientIP(r), StatusCode: http.StatusOK,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Handler) HandleAdminMe(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": CurrentUser(r)})
}

func (s *Handler) HandleAdminLogoutAll(w http.ResponseWriter, r *http.Request) {
	u := CurrentUser(r)
	if err := s.repo.RevokeAllUserSessions(r.Context(), u.ID, scopeAdmin); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	s.clearSessionCookie(w, adminCookieName)
	if s.audit != nil {
		_ = s.audit.Record(r.Context(), audit.Entry{
			ActorID: u.ID, ActorName: u.Name, ActorRole: u.AdminRole,
			Action: "auth.admin.logout_all", IP: clientIP(r), StatusCode: http.StatusOK,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// StartVisitorSession creates a guest account and a short-lived, revocable
// visitor-scoped token for the embedded widget. The caller enforces the widget
// key, origin policy and rate limit before invoking this method.
func (s *Handler) StartVisitorSession(ctx context.Context, r *http.Request, name string) (User, string, time.Time, error) {
	if strings.TrimSpace(name) == "" {
		name = "访客"
	}
	if n := utf8.RuneCountInString(name); n < 1 || n > 30 {
		return User{}, "", time.Time{}, &apperr.ValidationError{Msg: "访客昵称长度需为 1–30 个字符"}
	}
	u, err := s.repo.CreateGuest(r.Context(), strings.TrimSpace(name))
	if err != nil {
		return User{}, "", time.Time{}, err
	}
	ttl := s.cfg.JWTTTL
	if ttl > 24*time.Hour {
		ttl = 24 * time.Hour
	}
	token, err := s.issueSessionTokenTTL(r.Context(), u, scopeVisitor, r, ttl)
	if err != nil {
		return User{}, "", time.Time{}, err
	}
	return u, token, time.Now().Add(ttl), nil
}
