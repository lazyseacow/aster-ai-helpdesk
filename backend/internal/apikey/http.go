package apikey

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"aster-ai-helpdesk/internal/identity"
	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/database"
	"aster-ai-helpdesk/internal/platform/httpx"
)

type ctxKey string

const principalKey ctxKey = "api_key_principal"

func PrincipalFromContext(ctx context.Context) Principal {
	p, _ := ctx.Value(principalKey).(Principal)
	return p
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
	var in CreateInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	created, err := s.svc.Create(r.Context(), identity.CurrentUser(r).ID, in)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, created)
}

func (s *Handler) HandleRevoke(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "API Key 不存在")
		return
	}
	if err := s.svc.Revoke(r.Context(), id); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func bearer(raw string) string {
	raw = strings.TrimSpace(raw)
	if h := strings.TrimSpace(raw); strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

// RequireScope authenticates a service API key and enforces one explicit scope.
func (s *Handler) RequireScope(scope string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw := strings.TrimSpace(r.Header.Get("X-API-Key"))
		if raw == "" {
			raw = bearer(r.Header.Get("Authorization"))
		}
		p, err := s.svc.Authenticate(r.Context(), raw)
		if err != nil {
			if !errors.Is(err, apperr.ErrNotFound) {
				httpx.WriteServiceError(w, err)
				return
			}
			httpx.WriteError(w, http.StatusUnauthorized, "invalid_api_key", "API Key 无效、已吊销或已过期")
			return
		}
		if !p.HasScope(scope) {
			httpx.WriteError(w, http.StatusForbidden, "insufficient_scope", "API Key 缺少所需权限")
			return
		}
		ctx := database.WithWorkspace(r.Context(), p.WorkspaceID)
		next(w, r.WithContext(context.WithValue(ctx, principalKey, p)))
	}
}
