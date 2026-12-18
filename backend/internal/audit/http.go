package audit

import (
	"net/http"

	"aster-ai-helpdesk/internal/platform/httpx"
)

type Handler struct{ repo *Repository }

func NewHandler(repo *Repository) *Handler { return &Handler{repo: repo} }

func (s *Handler) HandleList(w http.ResponseWriter, r *http.Request) {
	limit := httpx.QueryInt(r, "limit", 50, 1, 200)
	offset := httpx.QueryInt(r, "offset", 0, 0, 100000)
	items, total, err := s.repo.List(r.Context(), r.URL.Query().Get("action"), r.URL.Query().Get("actor_id"), limit, offset)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "limit": limit, "offset": offset})
}
