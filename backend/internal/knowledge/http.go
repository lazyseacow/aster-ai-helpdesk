package knowledge

import (
	"aster-support/internal/platform/httpx"
	"log"
	"net/http"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (s *Handler) HandleAdminListFAQs(w http.ResponseWriter, r *http.Request) {
	items, err := s.svc.ListFAQs(r.Context())
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if items == nil {
		items = []FAQ{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (s *Handler) HandleAdminCreateFAQ(w http.ResponseWriter, r *http.Request) {
	var in FAQInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	res, err := s.svc.CreateFAQ(r.Context(), in)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, res)
}

func (s *Handler) HandleAdminUpdateFAQ(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "FAQ 不存在")
		return
	}
	var in FAQInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	res, err := s.svc.UpdateFAQ(r.Context(), id, in)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (s *Handler) HandleAdminDeleteFAQ(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "FAQ 不存在")
		return
	}
	res, err := s.svc.DeleteFAQ(r.Context(), id)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (s *Handler) HandleAdminReindexFAQs(w http.ResponseWriter, r *http.Request) {
	n, err := s.svc.ReindexFAQs(r.Context())
	if err != nil {
		log.Printf("[faq] reindex failed: %v", err)
		httpx.WriteError(w, http.StatusBadGateway, "reindex_failed", "重建向量索引失败，请稍后重试或查看服务日志")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"indexed": n, "message": "向量索引已重建"})
}
