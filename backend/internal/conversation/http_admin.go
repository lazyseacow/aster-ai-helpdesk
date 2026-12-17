package conversation

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"aster-support/internal/identity"
	"aster-support/internal/platform/apperr"
	"aster-support/internal/platform/httpx"
	"aster-support/internal/platform/realtime"
)

func parseDateParam(raw string, loc *time.Location, endExclusive bool) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	t, err := time.ParseInLocation("2006-01-02", raw, loc)
	if err != nil {
		return nil, &validationErr{msg: "日期格式应为 YYYY-MM-DD"}
	}
	if endExclusive {
		t = t.AddDate(0, 0, 1)
	}
	return &t, nil
}

type validationErr struct{ msg string }

func (e *validationErr) Error() string { return e.msg }

func validIntentFilter(v string) bool {
	switch v {
	case "", "refund", "order_query", "tech_support", "other":
		return true
	}
	return false
}

func validStatusFilter(v string) bool {
	switch v {
	case "", "active", "handoff_pending", "human", "resolved":
		return true
	}
	return false
}

func (s *Handler) HandleAdminConversations(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f := AdminConvFilter{
		Intent:   q.Get("intent"),
		Status:   q.Get("status"),
		Rating:   q.Get("rating"),
		Query:    q.Get("q"),
		Page:     httpx.QueryInt(r, "page", 1, 1, 100000),
		PageSize: httpx.QueryInt(r, "page_size", 15, 1, 100),
	}
	if !validIntentFilter(f.Intent) || !validStatusFilter(f.Status) {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "筛选条件不合法")
		return
	}
	switch f.Rating {
	case "", "good", "bad", "rated", "unrated", "1", "2", "3", "4", "5":
	default:
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "满意度筛选条件不合法")
		return
	}
	var err error
	if f.From, err = parseDateParam(q.Get("from"), s.svc.cfg.Location, false); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	if f.To, err = parseDateParam(q.Get("to"), s.svc.cfg.Location, true); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	items, total, err := s.store.AdminListConversations(r.Context(), f)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if items == nil {
		items = []ConversationSummary{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items": items, "total": total, "page": f.Page, "page_size": f.PageSize,
	})
}

func (s *Handler) HandleAdminConversationDetail(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "会话不存在")
		return
	}
	detail, err := s.store.GetConversationDetail(r.Context(), id)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	user, err := s.users.GetUserByID(r.Context(), detail.UserID)
	if err != nil && !errors.Is(err, apperr.ErrNotFound) {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"conversation": detail, "user": user})
}

func (s *Handler) HandleAdminHandoffs(w http.ResponseWriter, r *http.Request) {
	status := r.URL.Query().Get("status")
	switch status {
	case "", "waiting", "active", "resolved":
	default:
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "工单状态不合法")
		return
	}
	items, err := s.store.ListTickets(r.Context(), status)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if items == nil {
		items = []TicketSummary{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Handler) HandleAdminClaimTicket(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "工单不存在")
		return
	}
	ticket, err := s.store.ClaimTicket(r.Context(), id, identity.CurrentUser(r).ID)
	if err != nil {
		if errors.Is(err, apperr.ErrConflict) {
			httpx.WriteError(w, http.StatusConflict, "conflict", "工单已结束，无法接入")
			return
		}
		httpx.WriteServiceError(w, err)
		return
	}
	// The customer's banner flips to "人工客服已接入" without waiting for a poll.
	s.publishConv(ticket.ConversationID, realtime.Event{Type: realtime.EventConversation})
	s.publishAdminTickets(ticket.ConversationID)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ticket": ticket})
}

type agentMessageInput struct {
	Content string `json:"content"`
}

func (s *Handler) HandleAdminSendAgentMessage(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "工单不存在")
		return
	}
	var in agentMessageInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	content := strings.TrimSpace(in.Content)
	if content == "" {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "回复内容不能为空")
		return
	}
	if utf8.RuneCountInString(content) > 2000 {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "回复内容不能超过 2000 个字符")
		return
	}
	msg, ticket, err := s.store.AddAgentMessage(r.Context(), id, identity.CurrentUser(r).ID, content)
	if err != nil {
		if errors.Is(err, apperr.ErrConflict) {
			httpx.WriteError(w, http.StatusConflict, "conflict", "工单已结束，无法继续回复")
			return
		}
		httpx.WriteServiceError(w, err)
		return
	}
	// Deliver the reply to the customer's open stream immediately.
	s.publishConv(msg.ConversationID, realtime.Event{Type: realtime.EventMessage, Role: "agent"})
	s.publishAdminTickets(msg.ConversationID)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"message": msg, "ticket": ticket})
}

func (s *Handler) HandleAdminResolveTicket(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "工单不存在")
		return
	}
	ticket, err := s.store.ResolveTicket(r.Context(), id, identity.CurrentUser(r).ID, "人工客服已结束本次会话。感谢您的咨询，欢迎为本次服务评分。")
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	s.publishConv(ticket.ConversationID, realtime.Event{Type: realtime.EventConversation})
	s.publishAdminTickets(ticket.ConversationID)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ticket": ticket})
}
