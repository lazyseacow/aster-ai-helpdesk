package webhook

import (
	"context"
	"net/http"
	"time"

	"aster-ai-helpdesk/internal/identity"
	"aster-ai-helpdesk/internal/platform/httpx"
)

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (s *Handler) HandleList(w http.ResponseWriter, r *http.Request) {
	items, err := s.svc.repo.List(r.Context())
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items), "events": SupportedEvents})
}

func (s *Handler) HandleCreate(w http.ResponseWriter, r *http.Request) {
	var in Input
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	created, err := s.svc.Create(r.Context(), identity.CurrentUser(r).ID, in)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, created)
}

func (s *Handler) HandleDelete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "Webhook 不存在")
		return
	}
	if err := s.svc.repo.Delete(r.Context(), id); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Handler) HandleDeliveries(w http.ResponseWriter, r *http.Request) {
	webhookID := r.URL.Query().Get("webhook_id")
	if webhookID != "" && !httpx.ValidUUID(webhookID) {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "webhook_id 不合法")
		return
	}
	items, err := s.svc.repo.ListDeliveries(r.Context(), webhookID, httpx.QueryInt(r, "limit", 50, 1, 200))
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (s *Handler) QueueStats(ctx context.Context) (QueueStats, error) {
	return s.svc.QueueStats(ctx)
}

var _ = time.Second
