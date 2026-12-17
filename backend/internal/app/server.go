// Package app is the HTTP composition root. It owns the route table, the
// cross-cutting middleware chain, runtime health/meta endpoints and nothing
// else: business handlers come from feature modules and are wired to their
// public interfaces here.
package app

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"aster-support/internal/analytics"
	"aster-support/internal/conversation"
	"aster-support/internal/identity"
	"aster-support/internal/knowledge"
	"aster-support/internal/platform/cache"
	"aster-support/internal/platform/config"
	"aster-support/internal/platform/database"
	"aster-support/internal/platform/httpx"
	"aster-support/internal/platform/realtime"
)

type Server struct {
	cfg       *config.Config
	db        *database.DB
	cache     *cache.Cache
	hub       *realtime.Hub
	id        *identity.Handler
	conv      *conversation.Handler
	faqSvc    *knowledge.Service
	faqs      *knowledge.Handler
	analytics *analytics.Handler
}

func New(cfg *config.Config, db *database.DB, c *cache.Cache, hub *realtime.Hub, id *identity.Handler, conv *conversation.Handler, faqSvc *knowledge.Service, faqs *knowledge.Handler, an *analytics.Handler) *Server {
	return &Server{cfg: cfg, db: db, cache: c, hub: hub, id: id, conv: conv, faqSvc: faqSvc, faqs: faqs, analytics: an}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Public
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/meta", s.conv.HandleMeta)
	mux.HandleFunc("POST /api/auth/guest", s.id.HandleGuest)
	mux.HandleFunc("POST /api/auth/register", s.id.HandleRegister)
	mux.HandleFunc("POST /api/auth/login", s.id.HandleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.id.HandleLogout)
	mux.HandleFunc("GET /api/auth/me", s.id.CustomerAuth(s.id.HandleMe))

	// Customer-facing API
	mux.HandleFunc("POST /api/conversations", s.id.CustomerAuth(s.conv.HandleCreateConversation))
	mux.HandleFunc("GET /api/conversations", s.id.CustomerAuth(s.conv.HandleListConversations))
	mux.HandleFunc("GET /api/conversations/{id}", s.id.CustomerAuth(s.conv.HandleGetConversation))
	mux.HandleFunc("POST /api/conversations/{id}/messages", s.id.CustomerAuth(s.conv.HandleSendMessage))
	mux.HandleFunc("POST /api/conversations/{id}/handoff", s.id.CustomerAuth(s.conv.HandleRequestHandoff))
	mux.HandleFunc("POST /api/conversations/{id}/resolve", s.id.CustomerAuth(s.conv.HandleResolveConversation))
	mux.HandleFunc("POST /api/conversations/{id}/rating", s.id.CustomerAuth(s.conv.HandleRateConversation))
	mux.HandleFunc("GET /api/conversations/{id}/events", s.id.CustomerAuth(s.conv.HandleConversationEvents))

	// Admin API
	// Admin console has its own session (cookie aster_admin_token, JWT scope=admin).
	mux.HandleFunc("POST /api/admin/auth/login", s.id.HandleAdminLogin)
	mux.HandleFunc("POST /api/admin/auth/logout", s.id.HandleAdminLogout)
	mux.HandleFunc("GET /api/admin/auth/me", s.id.AdminAuth(s.id.HandleAdminMe))
	mux.HandleFunc("GET /api/admin/events", s.id.AdminAuth(s.conv.HandleAdminEvents))
	mux.HandleFunc("GET /api/admin/overview", s.id.AdminAuth(s.analytics.HandleAdminOverview))
	mux.HandleFunc("GET /api/admin/conversations", s.id.AdminAuth(s.conv.HandleAdminConversations))
	mux.HandleFunc("GET /api/admin/conversations/{id}", s.id.AdminAuth(s.conv.HandleAdminConversationDetail))
	mux.HandleFunc("GET /api/admin/handoffs", s.id.AdminAuth(s.conv.HandleAdminHandoffs))
	mux.HandleFunc("POST /api/admin/handoffs/{id}/claim", s.id.AdminAuth(s.conv.HandleAdminClaimTicket))
	mux.HandleFunc("POST /api/admin/handoffs/{id}/messages", s.id.AdminAuth(s.conv.HandleAdminSendAgentMessage))
	mux.HandleFunc("POST /api/admin/handoffs/{id}/resolve", s.id.AdminAuth(s.conv.HandleAdminResolveTicket))
	mux.HandleFunc("GET /api/admin/analytics/satisfaction", s.id.AdminAuth(s.analytics.HandleAdminSatisfaction))
	mux.HandleFunc("GET /api/admin/faqs", s.id.AdminAuth(s.faqs.HandleAdminListFAQs))
	mux.HandleFunc("POST /api/admin/faqs", s.id.AdminAuth(s.faqs.HandleAdminCreateFAQ))
	mux.HandleFunc("POST /api/admin/faqs/reindex", s.id.AdminAuth(s.faqs.HandleAdminReindexFAQs))
	mux.HandleFunc("PUT /api/admin/faqs/{id}", s.id.AdminAuth(s.faqs.HandleAdminUpdateFAQ))
	mux.HandleFunc("DELETE /api/admin/faqs/{id}", s.id.AdminAuth(s.faqs.HandleAdminDeleteFAQ))

	// Anything else under /api returns JSON 404 instead of the default text response.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "接口不存在")
	})

	return s.recoverMiddleware(s.corsMiddleware(s.loggingMiddleware(mux)))
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := httpx.ContextWithTimeout(r, 3*time.Second)
	defer cancel()
	checks := map[string]string{"postgres": "ok", "redis": "ok", "qdrant": "ok"}
	status := "ok"
	code := http.StatusOK
	if err := s.db.Ping(ctx); err != nil {
		checks["postgres"] = "error"
		status = "unhealthy"
		code = http.StatusServiceUnavailable
	}
	if err := s.cache.Ping(ctx); err != nil {
		checks["redis"] = "degraded"
		if status == "ok" {
			status = "degraded"
		}
	}
	if err := s.faqSvc.VectorPing(ctx); err != nil {
		checks["qdrant"] = "degraded"
		if status == "ok" {
			status = "degraded"
		}
	}
	// Surface FAQ vector sync health: pending tasks are normal right after a
	// write, tasks that failed at least once mark the service degraded.
	if stats, err := s.faqSvc.FAQSyncStatus(ctx); err != nil {
		checks["faq_sync"] = "unknown"
	} else if stats.Failing > 0 {
		checks["faq_sync"] = fmt.Sprintf("retrying:%d", stats.Failing)
		if status == "ok" {
			status = "degraded"
		}
	} else if stats.Pending > 0 {
		checks["faq_sync"] = fmt.Sprintf("pending:%d", stats.Pending)
	} else {
		checks["faq_sync"] = "ok"
	}
	httpx.WriteJSON(w, code, map[string]any{
		"status": status,
		"checks": checks,
		"time":   time.Now().Format(time.RFC3339),
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

// Flush and Unwrap keep streaming responses (SSE) working through the
// logging wrapper: http.ResponseController needs Unwrap to reach the
// underlying writer, and handlers assert http.Flusher directly.
func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

func (s *Server) loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rec, r)
		if strings.HasPrefix(r.URL.Path, "/api/") {
			log.Printf("[http] %s %s -> %d (%s)", r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
		}
	})
}

func (s *Server) recoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				log.Printf("[panic] %s %s: %v", r.Method, r.URL.Path, rec)
				httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "服务内部错误，请稍后重试")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	allowed := make(map[string]bool, len(s.cfg.CORSOrigins))
	for _, o := range s.cfg.CORSOrigins {
		allowed[strings.TrimRight(o, "/")] = true
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := strings.TrimRight(r.Header.Get("Origin"), "/")
		if origin != "" && allowed[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Credentials", "true")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
			w.Header().Set("Access-Control-Max-Age", "600")
		}
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}
