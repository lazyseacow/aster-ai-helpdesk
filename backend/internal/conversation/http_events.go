package conversation

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"aster-ai-helpdesk/internal/identity"
	"aster-ai-helpdesk/internal/platform/database"
	"aster-ai-helpdesk/internal/platform/httpx"
	"aster-ai-helpdesk/internal/platform/realtime"
)

const sseHeartbeatInterval = 15 * time.Second

// handleConversationEvents streams realtime updates for a single conversation
// the authenticated customer owns (new agent/AI messages, handoff status
// changes, AI pipeline stage). Clients keep it open with EventSource.
func (s *Handler) HandleConversationEvents(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "会话不存在")
		return
	}
	u := identity.CurrentUser(r)
	conv, err := s.store.GetConversation(r.Context(), id)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if conv.UserID != u.ID {
		httpx.WriteError(w, http.StatusForbidden, "forbidden", "无权访问该会话")
		return
	}
	s.serveEventStream(w, r, realtime.ConversationTopic(id))
}

// handleAdminEvents streams queue updates to the admin console so new handoffs
// and customer messages appear without waiting for the next poll tick.
func (s *Handler) HandleAdminEvents(w http.ResponseWriter, r *http.Request) {
	s.serveEventStream(w, r, realtime.AdminTopic(database.WorkspaceID(r.Context())))
}

func (s *Handler) serveEventStream(w http.ResponseWriter, r *http.Request, topics ...string) {
	if s.hub == nil {
		httpx.WriteError(w, http.StatusServiceUnavailable, "realtime_unavailable", "实时通道不可用")
		return
	}
	// SSE streams are long-lived and must outlive the server-wide WriteTimeout.
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{})

	h := w.Header()
	h.Set("Content-Type", "text/event-stream; charset=utf-8")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no") // nginx: do not buffer this response

	sub := s.hub.Subscribe(topics...)
	defer sub.Close()

	w.WriteHeader(http.StatusOK)
	if err := writeSSE(w, realtime.Event{Type: realtime.EventReady}); err != nil {
		return
	}
	if err := rc.Flush(); err != nil {
		return
	}

	heartbeat := time.NewTicker(sseHeartbeatInterval)
	defer heartbeat.Stop()
	ctx := r.Context()
	for {
		select {
		case ev, ok := <-sub.Events():
			if !ok {
				return
			}
			if err := writeSSE(w, ev); err != nil {
				return
			}
			if err := rc.Flush(); err != nil {
				return
			}
		case <-heartbeat.C:
			// Comment frame keeps proxies from timing out idle streams.
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			if err := rc.Flush(); err != nil {
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

func writeSSE(w http.ResponseWriter, ev realtime.Event) error {
	payload, err := json.Marshal(ev)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, "data: %s\n\n", payload)
	return err
}

// publishConv pushes an event to everyone watching a single conversation.
func (s *Handler) publishConv(convID string, ev realtime.Event) {
	if s.hub == nil {
		return
	}
	if ev.ConversationID == "" {
		ev.ConversationID = convID
	}
	s.hub.Publish(realtime.ConversationTopic(convID), ev)
}

// publishAdminTickets tells the admin console that the handoff queue changed.
func (s *Handler) publishAdminTickets(ctx context.Context, convID string) {
	if s.hub == nil {
		return
	}
	s.hub.Publish(realtime.AdminTopic(database.WorkspaceID(ctx)), realtime.Event{Type: realtime.EventTickets, ConversationID: convID})
}
