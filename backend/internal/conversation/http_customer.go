package conversation

import (
	"context"
	"log"
	"net/http"
	"time"

	"aster-ai-helpdesk/internal/identity"
	"aster-ai-helpdesk/internal/platform/httpx"
	"aster-ai-helpdesk/internal/platform/realtime"
)

// UserReader is the public identity query the conversation handlers need for
// the admin conversation detail view.
type UserReader interface {
	GetUserByID(ctx context.Context, id string) (identity.User, error)
}

// Handler serves the conversation, rating and human-handoff endpoints for both
// the customer and admin surfaces. Route registration stays in the app layer.
type Handler struct {
	svc                 *Service
	store               *Repository
	hub                 *realtime.Hub
	users               UserReader
	events              EventEmitter
	channelAllowPrivate bool
	channelClient       *http.Client
	streamManager       *channelStreamManager
}

// EventEmitter is implemented by the webhook module. Emission is best-effort:
// a webhook outage must never break a customer conversation.
type EventEmitter interface {
	Enqueue(ctx context.Context, eventType string, payload map[string]any) error
}

func NewHandler(svc *Service, hub *realtime.Hub, users UserReader, emitters ...EventEmitter) *Handler {
	h := &Handler{svc: svc, store: svc.repo, hub: hub, users: users}
	if len(emitters) > 0 {
		h.events = emitters[0]
	}
	return h
}

func (s *Handler) emit(ctx context.Context, eventType string, payload map[string]any) {
	if s.events == nil {
		return
	}
	if err := s.events.Enqueue(ctx, eventType, payload); err != nil {
		log.Printf("[webhook] enqueue %s failed: %v", eventType, err)
	}
}

func (s *Handler) HandleMeta(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, s.svc.Meta(r.Context()))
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

type accountExport struct {
	ExportedAt    time.Time            `json:"exported_at"`
	User          identity.User        `json:"user"`
	Conversations []ConversationDetail `json:"conversations"`
}

// HandleExportAccount returns the authenticated customer's own data. Password
// hashes, tokens and internal sessions are never part of this payload.
func (s *Handler) HandleExportAccount(w http.ResponseWriter, r *http.Request) {
	u := identity.CurrentUser(r)
	export, err := s.buildAccountExport(r.Context(), u)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	filename := "aster-account-export-" + time.Now().UTC().Format("2006-01-02") + ".json"
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	httpx.WriteJSON(w, http.StatusOK, export)
}

func (s *Handler) buildAccountExport(ctx context.Context, u identity.User) (accountExport, error) {
	export := accountExport{
		ExportedAt:    time.Now().UTC(),
		User:          u,
		Conversations: []ConversationDetail{},
	}
	const pageSize = 100
	for offset := 0; ; {
		items, total, err := s.store.ListUserConversations(ctx, u.ID, pageSize, offset)
		if err != nil {
			return export, err
		}
		for _, item := range items {
			detail, err := s.store.GetConversationDetail(ctx, item.ID)
			if err != nil {
				return export, err
			}
			export.Conversations = append(export.Conversations, detail)
		}
		offset += len(items)
		if len(items) == 0 || offset >= total {
			break
		}
	}
	return export, nil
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
	s.emit(r.Context(), "conversation.updated", map[string]any{
		"conversation_id": id, "status": res.Conversation.Status, "handoff": res.Handoff, "engine": res.Engine,
	})
	s.emit(r.Context(), "message.created", map[string]any{"conversation_id": id, "handoff": res.Handoff})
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
	s.emit(r.Context(), "conversation.updated", map[string]any{
		"conversation_id": id, "status": res.Conversation.Status, "handoff": true, "handoff_reason": res.HandoffReason,
	})
	httpx.WriteJSON(w, http.StatusOK, res)
}

func (s *Handler) HandleDeleteConversation(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "会话不存在")
		return
	}
	u := identity.CurrentUser(r)
	if err := s.svc.DeleteConversationForUser(r.Context(), u.ID, id); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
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
	s.emit(r.Context(), "conversation.updated", map[string]any{"conversation_id": id, "status": detail.Status})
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
	s.emit(r.Context(), "conversation.updated", map[string]any{"conversation_id": id, "status": detail.Status, "rating_score": in.Score})
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"conversation": detail})
}
