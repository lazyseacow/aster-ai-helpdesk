package widget

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"aster-ai-helpdesk/internal/identity"
	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/cache"
	"aster-ai-helpdesk/internal/platform/database"
	"aster-ai-helpdesk/internal/platform/httpx"
)

type Widget struct {
	ID             string    `json:"id"`
	WorkspaceID    string    `json:"-"`
	Name           string    `json:"name"`
	PublicKey      string    `json:"public_key"`
	AllowedOrigins []string  `json:"allowed_origins"`
	Greeting       string    `json:"greeting"`
	IsActive       bool      `json:"is_active"`
	CreatedBy      string    `json:"created_by,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Input struct {
	Name           string   `json:"name"`
	AllowedOrigins []string `json:"allowed_origins"`
	Greeting       string   `json:"greeting"`
	IsActive       *bool    `json:"is_active"`
}

type Repository struct{ db *database.DB }

func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

const cols = `id::text, name, public_key, allowed_origins, greeting, is_active,
	COALESCE(created_by::text, ''), created_at, updated_at, COALESCE(workspace_id::text, '')`

func scan(row interface{ Scan(...any) error }) (Widget, error) {
	var w Widget
	err := row.Scan(&w.ID, &w.Name, &w.PublicKey, &w.AllowedOrigins, &w.Greeting, &w.IsActive, &w.CreatedBy, &w.CreatedAt, &w.UpdatedAt, &w.WorkspaceID)
	if w.AllowedOrigins == nil {
		w.AllowedOrigins = []string{}
	}
	return w, err
}

func (r *Repository) List(ctx context.Context) ([]Widget, error) {
	rows, err := r.db.Pool(ctx).Query(ctx, `SELECT `+cols+` FROM widgets ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Widget, 0)
	for rows.Next() {
		w, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

func (r *Repository) Get(ctx context.Context, id string) (Widget, error) {
	w, err := scan(r.db.Pool(ctx).QueryRow(ctx, `SELECT `+cols+` FROM widgets WHERE id = $1::uuid`, id))
	if err != nil {
		if database.IsNoRows(err) {
			return w, apperr.ErrNotFound
		}
		return w, err
	}
	return w, nil
}

func (r *Repository) GetByPublicKey(ctx context.Context, key string) (Widget, error) {
	w, err := scan(r.db.System(ctx).QueryRow(ctx, `SELECT `+cols+` FROM widgets WHERE public_key = $1 AND is_active = TRUE`, key))
	if err != nil {
		if database.IsNoRows(err) {
			return w, apperr.ErrNotFound
		}
		return w, err
	}
	return w, nil
}

func (r *Repository) Create(ctx context.Context, w Widget) (Widget, error) {
	out, err := scan(r.db.Pool(ctx).QueryRow(ctx, `
		INSERT INTO widgets (name, public_key, allowed_origins, greeting, is_active, created_by)
		VALUES ($1, $2, $3, $4, $5, NULLIF($6, '')::uuid) RETURNING `+cols,
		w.Name, w.PublicKey, w.AllowedOrigins, w.Greeting, w.IsActive, w.CreatedBy))
	return out, err
}

func (r *Repository) Update(ctx context.Context, w Widget) (Widget, error) {
	out, err := scan(r.db.Pool(ctx).QueryRow(ctx, `
		UPDATE widgets SET name = $2, allowed_origins = $3, greeting = $4, is_active = $5, updated_at = now()
		WHERE id = $1::uuid RETURNING `+cols, w.ID, w.Name, w.AllowedOrigins, w.Greeting, w.IsActive))
	if err != nil {
		if database.IsNoRows(err) {
			return out, apperr.ErrNotFound
		}
		return out, err
	}
	return out, nil
}

func (r *Repository) Delete(ctx context.Context, id string) error {
	tag, err := r.db.Pool(ctx).Exec(ctx, `DELETE FROM widgets WHERE id = $1::uuid`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.ErrNotFound
	}
	return nil
}

func normalizeInput(in Input) (Input, error) {
	in.Name = strings.TrimSpace(in.Name)
	if n := len([]rune(in.Name)); n < 1 || n > 80 {
		return in, &apperr.ValidationError{Msg: "组件名称长度需为 1–80 个字符"}
	}
	in.Greeting = strings.TrimSpace(in.Greeting)
	if in.Greeting == "" {
		in.Greeting = "您好，请问有什么可以帮您？"
	}
	if len([]rune(in.Greeting)) > 300 {
		return in, &apperr.ValidationError{Msg: "欢迎语不能超过 300 个字符"}
	}
	if len(in.AllowedOrigins) == 0 {
		return in, &apperr.ValidationError{Msg: "至少配置一个允许嵌入的来源域名，或使用 *"}
	}
	seen := map[string]bool{}
	origins := make([]string, 0, len(in.AllowedOrigins))
	for _, o := range in.AllowedOrigins {
		o = strings.TrimRight(strings.TrimSpace(o), "/")
		if o == "" || seen[o] {
			continue
		}
		if o != "*" {
			u, err := url.Parse(o)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") {
				return in, &apperr.ValidationError{Msg: fmt.Sprintf("来源 %q 不合法，应为完整的 http(s) 来源", o)}
			}
		}
		seen[o] = true
		origins = append(origins, o)
	}
	if len(origins) == 0 {
		return in, &apperr.ValidationError{Msg: "至少配置一个有效的来源域名"}
	}
	if len(origins) > 20 {
		return in, &apperr.ValidationError{Msg: "最多配置 20 个来源域名"}
	}
	in.AllowedOrigins = origins
	return in, nil
}

type Service struct {
	repo  *Repository
	id    *identity.Handler
	cache *cache.Cache
}

func NewService(repo *Repository, id *identity.Handler, c *cache.Cache) *Service {
	return &Service{repo: repo, id: id, cache: c}
}

func (s *Service) List(ctx context.Context) ([]Widget, error) { return s.repo.List(ctx) }

func (s *Service) Create(ctx context.Context, actor string, in Input) (Widget, error) {
	in, err := normalizeInput(in)
	if err != nil {
		return Widget{}, err
	}
	var raw [18]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return Widget{}, err
	}
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	return s.repo.Create(ctx, Widget{Name: in.Name, PublicKey: "wk_" + hex.EncodeToString(raw[:]),
		AllowedOrigins: in.AllowedOrigins, Greeting: in.Greeting, IsActive: active, CreatedBy: actor})
}

func (s *Service) Update(ctx context.Context, id string, in Input) (Widget, error) {
	existing, err := s.repo.Get(ctx, id)
	if err != nil {
		return Widget{}, err
	}
	in, err = normalizeInput(in)
	if err != nil {
		return Widget{}, err
	}
	active := existing.IsActive
	if in.IsActive != nil {
		active = *in.IsActive
	}
	existing.Name, existing.AllowedOrigins, existing.Greeting, existing.IsActive = in.Name, in.AllowedOrigins, in.Greeting, active
	return s.repo.Update(ctx, existing)
}

func (s *Service) Delete(ctx context.Context, id string) error { return s.repo.Delete(ctx, id) }

func originAllowed(origins []string, origin string) bool {
	origin = strings.TrimRight(strings.TrimSpace(origin), "/")
	for _, o := range origins {
		if o == "*" || (origin != "" && strings.EqualFold(o, origin)) {
			return true
		}
	}
	return false
}

type sessionInput struct {
	Key         string `json:"key"`
	VisitorName string `json:"visitor_name"`
	Origin      string `json:"origin"`
}

func (s *Handler) HandleSession(w http.ResponseWriter, r *http.Request) {
	s.svc.handleSession(w, r)
}

func (s *Service) handleSession(w http.ResponseWriter, r *http.Request) {
	var in sessionInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	in.Key = strings.TrimSpace(in.Key)
	widget, err := s.repo.GetByPublicKey(r.Context(), in.Key)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "widget_not_found", "嵌入组件不存在或已停用")
		return
	}
	ctx := database.WithWorkspace(r.Context(), widget.WorkspaceID)
	if !originAllowed(widget.AllowedOrigins, in.Origin) {
		httpx.WriteError(w, http.StatusForbidden, "origin_not_allowed", "当前来源不在该组件的允许列表中")
		return
	}
	ip := identity.ClientIP(r)
	if s.cache != nil {
		allowed, _, retryAfter, err := s.cache.RateLimit(r.Context(), "aster:ratelimit:widget:session:"+in.Key+":"+ip, 60, 10*time.Minute)
		if err == nil && !allowed {
			httpx.WriteServiceError(w, &apperr.RateLimitError{RetryAfter: retryAfter})
			return
		}
	}
	user, token, expires, err := s.id.StartVisitorSession(ctx, r, in.VisitorName)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"token": token, "expires_at": expires, "user": user, "greeting": widget.Greeting,
		"widget_name": widget.Name,
	})
}

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (s *Handler) HandleList(w http.ResponseWriter, r *http.Request) {
	items, err := s.svc.List(r.Context())
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (s *Handler) HandleCreate(w http.ResponseWriter, r *http.Request) {
	var in Input
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	item, err := s.svc.Create(r.Context(), identity.CurrentUser(r).ID, in)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, item)
}

func (s *Handler) HandleUpdate(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "嵌入组件不存在")
		return
	}
	var in Input
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	item, err := s.svc.Update(r.Context(), id, in)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, item)
}

func (s *Handler) HandleDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "嵌入组件不存在")
		return
	}
	if err := s.svc.Delete(r.Context(), id); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}
