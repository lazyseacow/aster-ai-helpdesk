package analytics

import (
	"net/http"
	"time"

	"aster-ai-helpdesk/internal/platform/httpx"
)

// Handler serves the read-only admin analytics endpoints.
type Handler struct {
	repo *Repository
	loc  *time.Location
}

func NewHandler(repo *Repository, loc *time.Location) *Handler {
	return &Handler{repo: repo, loc: loc}
}

func (s *Handler) HandleAdminOverview(w http.ResponseWriter, r *http.Request) {
	days := httpx.QueryInt(r, "days", 14, 1, 90)
	ov, err := s.repo.GetOverview(r.Context(), days, s.loc)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ov)
}

func (s *Handler) HandleAdminSatisfaction(w http.ResponseWriter, r *http.Request) {
	days := httpx.QueryInt(r, "days", 30, 1, 90)
	res, err := s.repo.GetSatisfaction(r.Context(), days, s.loc)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (s *Handler) HandleAdminUsage(w http.ResponseWriter, r *http.Request) {
	days := httpx.QueryInt(r, "days", 14, 1, 90)
	res, err := s.repo.GetUsage(r.Context(), days, s.loc)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}
