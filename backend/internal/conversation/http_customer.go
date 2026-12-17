package conversation

import (
	"context"
	"net/http"

	"aster-support/internal/identity"
	"aster-support/internal/platform/httpx"
	"aster-support/internal/platform/realtime"
)

// UserReader is the public identity query the conversation handlers need for
// the admin conversation detail view.
type UserReader interface {
	GetUserByID(ctx context.Context, id string) (identity.User, error)
}

// Handler serves the conversation, rating and human-handoff endpoints for both
// the customer and admin surfaces. Route registration stays in the app layer.
type Handler struct {
	svc   *Service
	store *Repository
	hub   *realtime.Hub
	users UserReader
}

func NewHandler(svc *Service, hub *realtime.Hub, users UserReader) *Handler {
	return &Handler{svc: svc, store: svc.repo, hub: hub, users: users}
}

func (s *Handler) HandleMeta(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, s.svc.Meta())
}

func (s *Handler) HandleCreateConversation(w http.ResponseWriter, r *http.Request) {
	u := identity.CurrentUser(r)
	conv, err := s.store.CreateConversation(r.Context(), u.ID)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"conversation": conv})
}

func (s *Handler) HandleListConversations(w http.ResponseWriter, r *http.Request) {
	u := identity.CurrentUser(r)
	limit := httpx.QueryInt(r, "limit", 30, 1, 100)
	offset := httpx.QueryInt(r, "offset", 0, 0, 100000)
	items, total, err := s.store.ListUserConversations(r.Context(), u.ID, limit, offset)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if items == nil {
		items = []ConversationSummary{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (s *Handler) HandleGetConversation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "会话不存在")
		return
	}
	u := identity.CurrentUser(r)
	detail, err := s.svc.GetConversationForUser(r.Context(), u.ID, id)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"conversation": detail})
}

type sendMessageInput struct {
	Content string `json:"content"`
}

func (s *Handler) HandleSendMessage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "会话不存在")
		return
	}
	var in sendMessageInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	u := identity.CurrentUser(r)
	res, err := s.svc.Chat(r.Context(), u.ID, id, in.Content)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (s *Handler) HandleRequestHandoff(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "会话不存在")
		return
	}
	u := identity.CurrentUser(r)
	res, err := s.svc.Handoff(r.Context(), u.ID, id)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (s *Handler) HandleResolveConversation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "会话不存在")
		return
	}
	u := identity.CurrentUser(r)
	detail, err := s.svc.ResolveByUser(r.Context(), u.ID, id)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"conversation": detail})
}

type ratingInput struct {
	Score   int    `json:"score"`
	Comment string `json:"comment"`
}

func (s *Handler) HandleRateConversation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "会话不存在")
		return
	}
	var in ratingInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	u := identity.CurrentUser(r)
	detail, err := s.svc.RateConversation(r.Context(), u.ID, id, in.Score, in.Comment)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"conversation": detail})
}
