package knowledge

import (
	"context"
	"log"
	"net/http"

	"aster-ai-helpdesk/internal/identity"
	"aster-ai-helpdesk/internal/platform/httpx"
)

type Handler struct {
	svc    *Service
	events FAQEventPublisher
}

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

type FAQEventPublisher interface {
	Enqueue(ctx context.Context, eventType string, payload map[string]any) error
}

func (s *Handler) SetEventPublisher(p FAQEventPublisher) { s.events = p }

func (s *Handler) emit(ctx context.Context, faqID string, version int, action string) {
	if s.events == nil {
		return
	}
	_ = s.events.Enqueue(ctx, "faq.published", map[string]any{"faq_id": faqID, "version": version, "action": action})
}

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
	s.emit(r.Context(), res.FAQ.ID, res.FAQ.Version, "created")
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
	s.emit(r.Context(), res.FAQ.ID, res.FAQ.Version, "updated")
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
	s.emit(r.Context(), res.FAQ.ID, res.FAQ.Version, "deleted")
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

func (s *Handler) HandleAdminImportFAQs(w http.ResponseWriter, r *http.Request) {
	var in ImportInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	res, err := s.svc.ImportFAQs(r.Context(), identity.CurrentUser(r).ID, in)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (s *Handler) HandleAdminListFAQRevisions(w http.ResponseWriter, r *http.Request) {
	faqID := r.URL.Query().Get("faq_id")
	if faqID != "" && !httpx.ValidUUID(faqID) {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "faq_id 不合法")
		return
	}
	items, err := s.svc.ListRevisions(r.Context(), faqID, r.URL.Query().Get("status"))
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (s *Handler) HandleAdminPublishFAQRevision(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "修订记录不存在")
		return
	}
	res, rev, err := s.svc.PublishDraft(r.Context(), identity.CurrentUser(r).ID, id)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"faq": res.FAQ, "indexed": res.Indexed, "warning": res.Warning, "revision": rev,
	})
	s.emit(r.Context(), res.FAQ.ID, res.FAQ.Version, "published")
}

type rollbackInput struct {
	Version int `json:"version"`
}

func (s *Handler) HandleAdminRollbackFAQ(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "FAQ 不存在")
		return
	}
	var in rollbackInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	res, rev, err := s.svc.RollbackFAQ(r.Context(), identity.CurrentUser(r).ID, id, in.Version)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"faq": res.FAQ, "indexed": res.Indexed, "warning": res.Warning, "revision": rev,
	})
	s.emit(r.Context(), res.FAQ.ID, res.FAQ.Version, "rolled_back")
}

type evaluationInput struct {
	Cases      []EvaluationCase `json:"cases"`
	TopK       int              `json:"top_k"`
	MinHitRate float64          `json:"min_hit_rate"`
}

func (s *Handler) HandleAdminEvaluateRetrieval(w http.ResponseWriter, r *http.Request) {
	var in evaluationInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if len(in.Cases) > 500 {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "单次评测最多 500 条问题")
		return
	}
	if in.TopK == 0 {
		in.TopK = s.svc.retriever.TopK()
	}
	if in.MinHitRate == 0 {
		in.MinHitRate = 0.8
	}
	res, err := EvaluateRetrieval(r.Context(), s.svc.retriever, in.Cases, in.TopK, in.MinHitRate)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (s *Handler) HandleAdminListKnowledgeDocuments(w http.ResponseWriter, r *http.Request) {
	items, err := s.svc.ListDocuments(r.Context())
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if items == nil {
		items = []KnowledgeDocument{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (s *Handler) HandleAdminCreateKnowledgeDocument(w http.ResponseWriter, r *http.Request) {
	var in DocumentInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	doc, err := s.svc.CreateDocument(r.Context(), identity.CurrentUser(r).ID, in)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"document": doc})
}

func (s *Handler) HandleAdminGetKnowledgeDocument(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "来源文档不存在")
		return
	}
	doc, err := s.svc.GetDocument(r.Context(), id)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"document": doc})
}

func (s *Handler) HandleAdminUpdateKnowledgeDocument(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "来源文档不存在")
		return
	}
	var in DocumentInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	doc, err := s.svc.UpdateDocument(r.Context(), id, in)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"document": doc})
}

func (s *Handler) HandleAdminNewKnowledgeDocumentVersion(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "来源文档不存在")
		return
	}
	doc, err := s.svc.NewDocumentVersion(r.Context(), identity.CurrentUser(r).ID, id)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"document": doc})
}

func (s *Handler) HandleAdminPublishKnowledgeDocument(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "来源文档不存在")
		return
	}
	res, err := s.svc.PublishDocument(r.Context(), identity.CurrentUser(r).ID, id)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
	for _, faq := range res.FAQs {
		s.emit(r.Context(), faq.ID, faq.Version, "document_published")
	}
}

func (s *Handler) HandleAdminDeleteKnowledgeDocument(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "来源文档不存在")
		return
	}
	if err := s.svc.DeleteDocument(r.Context(), id); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}
