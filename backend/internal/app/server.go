// Package app is the HTTP composition root. It owns the route table, the
// cross-cutting middleware chain, runtime health/meta endpoints and nothing
// else: business handlers come from feature modules and are wired to their
// public interfaces here.
package app

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"aster-ai-helpdesk/internal/analytics"
	"aster-ai-helpdesk/internal/apikey"
	"aster-ai-helpdesk/internal/audit"
	"aster-ai-helpdesk/internal/conversation"
	"aster-ai-helpdesk/internal/identity"
	"aster-ai-helpdesk/internal/knowledge"
	"aster-ai-helpdesk/internal/platform/buildinfo"
	"aster-ai-helpdesk/internal/platform/cache"
	"aster-ai-helpdesk/internal/platform/config"
	"aster-ai-helpdesk/internal/platform/database"
	"aster-ai-helpdesk/internal/platform/httpx"
	"aster-ai-helpdesk/internal/platform/observability"
	"aster-ai-helpdesk/internal/platform/realtime"
	"aster-ai-helpdesk/internal/profile"
	"aster-ai-helpdesk/internal/webhook"
	"aster-ai-helpdesk/internal/widget"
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
	audit     *audit.Handler
	apiKeys   *apikey.Handler
	widgets   *widget.Handler
	webhooks  *webhook.Handler
	profile   *profile.Handler
}

func New(cfg *config.Config, db *database.DB, c *cache.Cache, hub *realtime.Hub, id *identity.Handler, conv *conversation.Handler, faqSvc *knowledge.Service, faqs *knowledge.Handler, an *analytics.Handler, auditH *audit.Handler, apiKeys *apikey.Handler, widgets *widget.Handler, webhooks *webhook.Handler, profileH *profile.Handler) *Server {
	return &Server{cfg: cfg, db: db, cache: c, hub: hub, id: id, conv: conv, faqSvc: faqSvc, faqs: faqs, analytics: an,
		audit: auditH, apiKeys: apiKeys, widgets: widgets, webhooks: webhooks, profile: profileH}
}

func (s *Server) handlePublicMeta(w http.ResponseWriter, r *http.Request) {
	if slug := strings.TrimSpace(r.URL.Query().Get("workspace")); slug != "" {
		ws, err := s.id.ResolveWorkspace(r.Context(), slug)
		if err != nil {
			httpx.WriteServiceError(w, err)
			return
		}
		r = r.WithContext(database.WithWorkspace(r.Context(), ws.ID))
	}
	s.conv.HandleMeta(w, r)
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Public
	mux.HandleFunc("GET /api/health", s.handleHealth)
	mux.HandleFunc("GET /api/version", s.handleVersion)
	mux.HandleFunc("GET /api/meta", s.handlePublicMeta)
	mux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := httpx.ContextWithTimeout(r, 2*time.Second)
		defer cancel()
		if st, err := s.faqSvc.FAQSyncStatus(ctx); err == nil {
			observability.SetQueueGauge("faq_vector", "pending", float64(st.Pending))
			observability.SetQueueGauge("faq_vector", "retrying", float64(st.Failing))
			observability.SetQueueGauge("faq_vector", "oldest_pending_seconds", st.OldestSeconds)
		}
		if st, err := s.webhooks.QueueStats(ctx); err == nil {
			observability.SetQueueGauge("webhook", "pending", float64(st.Pending))
			observability.SetQueueGauge("webhook", "retrying", float64(st.Retrying))
			observability.SetQueueGauge("webhook", "oldest_pending_seconds", st.OldestSeconds)
		}
		if first, resolution, err := s.conv.SLAOverdueCounts(ctx); err == nil {
			observability.SetQueueGauge("sla_overdue", "first_response", float64(first))
			observability.SetQueueGauge("sla_overdue", "resolution", float64(resolution))
		}
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		_, _ = io.WriteString(w, observability.MetricsText())
	})
	mux.HandleFunc("POST /api/auth/register", s.id.HandleRegister)
	mux.HandleFunc("POST /api/auth/login", s.id.HandleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.id.HandleLogout)
	mux.HandleFunc("GET /api/auth/me", s.id.CustomerAuth(s.id.HandleMe))
	mux.HandleFunc("DELETE /api/auth/account", s.id.CustomerAuth(s.id.HandleDeleteAccount))
	mux.HandleFunc("GET /api/account/export", s.id.CustomerAuth(s.conv.HandleExportAccount))
	mux.HandleFunc("POST /api/account/exports", s.id.CustomerAuth(s.conv.HandleCreateExport))
	mux.HandleFunc("GET /api/account/exports", s.id.CustomerAuth(s.conv.HandleListExports))
	mux.HandleFunc("GET /api/account/exports/download", s.conv.HandleDownloadExport)
	mux.HandleFunc("GET /api/account/exports/{id}", s.id.CustomerAuth(s.conv.HandleGetExport))
	mux.HandleFunc("POST /api/account/exports/{id}/token", s.id.CustomerAuth(s.conv.HandleCreateExportToken))

	// Customer-facing API
	mux.HandleFunc("POST /api/conversations", s.id.CustomerAuth(s.conv.HandleCreateConversation))
	mux.HandleFunc("GET /api/conversations", s.id.CustomerAuth(s.conv.HandleListConversations))
	mux.HandleFunc("GET /api/conversations/{id}", s.id.CustomerAuth(s.conv.HandleGetConversation))
	mux.HandleFunc("DELETE /api/conversations/{id}", s.id.CustomerAuth(s.conv.HandleDeleteConversation))
	mux.HandleFunc("POST /api/conversations/{id}/messages", s.id.CustomerAuth(s.conv.HandleSendMessage))
	mux.HandleFunc("POST /api/conversations/{id}/handoff", s.id.CustomerAuth(s.conv.HandleRequestHandoff))
	mux.HandleFunc("POST /api/conversations/{id}/resolve", s.id.CustomerAuth(s.conv.HandleResolveConversation))
	mux.HandleFunc("POST /api/conversations/{id}/rating", s.id.CustomerAuth(s.conv.HandleRateConversation))
	mux.HandleFunc("GET /api/conversations/{id}/events", s.id.CustomerAuth(s.conv.HandleConversationEvents))

	// Embedded website widget: a scoped guest token can only use this surface.
	mux.HandleFunc("POST /api/embed/session", s.widgets.HandleSession)
	mux.HandleFunc("POST /api/channels/inbound/{id}", s.conv.HandleChannelInbound)
	mux.HandleFunc("POST /api/channels/inbound/{id}/feishu", s.conv.HandleFeishuInbound)
	mux.HandleFunc("POST /api/channels/inbound/{id}/dingtalk", s.conv.HandleDingTalkInbound)
	mux.HandleFunc("GET /api/channels/inbound/{id}/wecom", s.conv.HandleWecomVerify)
	mux.HandleFunc("POST /api/channels/inbound/{id}/wecom", s.conv.HandleWecomInbound)
	mux.HandleFunc("POST /api/embed/conversations", s.id.VisitorAuth(s.conv.HandleCreateConversation))
	mux.HandleFunc("GET /api/embed/conversations", s.id.VisitorAuth(s.conv.HandleListConversations))
	mux.HandleFunc("GET /api/embed/conversations/{id}", s.id.VisitorAuth(s.conv.HandleGetConversation))
	mux.HandleFunc("POST /api/embed/conversations/{id}/messages", s.id.VisitorAuth(s.conv.HandleSendMessage))
	mux.HandleFunc("POST /api/embed/conversations/{id}/handoff", s.id.VisitorAuth(s.conv.HandleRequestHandoff))
	mux.HandleFunc("POST /api/embed/conversations/{id}/resolve", s.id.VisitorAuth(s.conv.HandleResolveConversation))
	mux.HandleFunc("POST /api/embed/conversations/{id}/rating", s.id.VisitorAuth(s.conv.HandleRateConversation))
	mux.HandleFunc("GET /api/embed/conversations/{id}/events", s.id.VisitorAuth(s.conv.HandleConversationEvents))

	// Admin API
	// Admin console has its own session (cookie aster_admin_token, JWT scope=admin).
	mux.HandleFunc("POST /api/admin/auth/login", s.id.HandleAdminLogin)
	mux.HandleFunc("POST /api/admin/auth/logout", s.id.HandleAdminLogout)
	mux.HandleFunc("GET /api/admin/auth/me", s.id.AdminAuth(s.id.HandleAdminMe))
	mux.HandleFunc("POST /api/admin/auth/logout-all", s.id.AdminAuth(s.id.HandleAdminLogoutAll))
	mux.HandleFunc("GET /api/admin/events", s.id.AdminPermission(identity.PermConversationRead, s.conv.HandleAdminEvents))
	mux.HandleFunc("GET /api/admin/overview", s.id.AdminPermission(identity.PermAnalyticsRead, s.analytics.HandleAdminOverview))
	mux.HandleFunc("GET /api/admin/analytics/usage", s.id.AdminPermission(identity.PermAnalyticsRead, s.analytics.HandleAdminUsage))
	mux.HandleFunc("GET /api/admin/conversations", s.id.AdminPermission(identity.PermConversationRead, s.conv.HandleAdminConversations))
	mux.HandleFunc("GET /api/admin/conversations/{id}", s.id.AdminPermission(identity.PermConversationRead, s.conv.HandleAdminConversationDetail))
	mux.HandleFunc("POST /api/admin/conversations/{id}/legal-hold", s.id.AdminPermission(identity.PermSettingsManage, s.conv.HandleAdminSetLegalHold))
	mux.HandleFunc("GET /api/admin/handoffs", s.id.AdminPermission(identity.PermConversationRead, s.conv.HandleAdminHandoffs))
	mux.HandleFunc("POST /api/admin/handoffs/{id}/claim", s.id.AdminPermission(identity.PermHandoffManage, s.conv.HandleAdminClaimTicket))
	mux.HandleFunc("POST /api/admin/handoffs/{id}/messages", s.id.AdminPermission(identity.PermHandoffManage, s.conv.HandleAdminSendAgentMessage))
	mux.HandleFunc("POST /api/admin/handoffs/{id}/resolve", s.id.AdminPermission(identity.PermHandoffManage, s.conv.HandleAdminResolveTicket))
	mux.HandleFunc("POST /api/admin/handoffs/{id}/assign", s.id.AdminPermission(identity.PermHandoffManage, s.conv.HandleAdminAssignTicket))
	mux.HandleFunc("GET /api/admin/teams", s.id.AdminPermission(identity.PermHandoffManage, s.conv.HandleAdminListTeams))
	mux.HandleFunc("POST /api/admin/teams", s.id.AdminPermission(identity.PermSettingsManage, s.conv.HandleAdminCreateTeam))
	mux.HandleFunc("PUT /api/admin/teams/{id}", s.id.AdminPermission(identity.PermSettingsManage, s.conv.HandleAdminUpdateTeam))
	mux.HandleFunc("POST /api/admin/teams/{id}/members", s.id.AdminPermission(identity.PermSettingsManage, s.conv.HandleAdminAddTeamMember))
	mux.HandleFunc("DELETE /api/admin/teams/{id}/members/{userId}", s.id.AdminPermission(identity.PermSettingsManage, s.conv.HandleAdminRemoveTeamMember))
	mux.HandleFunc("GET /api/admin/sla-policy", s.id.AdminPermission(identity.PermConversationRead, s.conv.HandleAdminGetSLA))
	mux.HandleFunc("PUT /api/admin/sla-policy", s.id.AdminPermission(identity.PermSettingsManage, s.conv.HandleAdminUpdateSLA))
	mux.HandleFunc("GET /api/admin/analytics/satisfaction", s.id.AdminPermission(identity.PermAnalyticsRead, s.analytics.HandleAdminSatisfaction))
	mux.HandleFunc("GET /api/admin/faqs", s.id.AdminPermission(identity.PermFAQRead, s.faqs.HandleAdminListFAQs))
	mux.HandleFunc("POST /api/admin/faqs", s.id.AdminPermission(identity.PermFAQWrite, s.faqs.HandleAdminCreateFAQ))
	mux.HandleFunc("POST /api/admin/faqs/reindex", s.id.AdminPermission(identity.PermFAQWrite, s.faqs.HandleAdminReindexFAQs))
	mux.HandleFunc("POST /api/admin/faqs/import", s.id.AdminPermission(identity.PermFAQWrite, s.faqs.HandleAdminImportFAQs))
	mux.HandleFunc("GET /api/admin/faqs/revisions", s.id.AdminPermission(identity.PermFAQRead, s.faqs.HandleAdminListFAQRevisions))
	mux.HandleFunc("PUT /api/admin/faqs/{id}", s.id.AdminPermission(identity.PermFAQWrite, s.faqs.HandleAdminUpdateFAQ))
	mux.HandleFunc("DELETE /api/admin/faqs/{id}", s.id.AdminPermission(identity.PermFAQWrite, s.faqs.HandleAdminDeleteFAQ))
	mux.HandleFunc("POST /api/admin/faqs/{id}/rollback", s.id.AdminPermission(identity.PermFAQPublish, s.faqs.HandleAdminRollbackFAQ))
	mux.HandleFunc("POST /api/admin/faq-revisions/{id}/publish", s.id.AdminPermission(identity.PermFAQPublish, s.faqs.HandleAdminPublishFAQRevision))
	mux.HandleFunc("POST /api/admin/evaluations/retrieval", s.id.AdminPermission(identity.PermEvaluationManage, s.faqs.HandleAdminEvaluateRetrieval))
	mux.HandleFunc("GET /api/admin/knowledge-documents", s.id.AdminPermission(identity.PermFAQRead, s.faqs.HandleAdminListKnowledgeDocuments))
	mux.HandleFunc("POST /api/admin/knowledge-documents", s.id.AdminPermission(identity.PermFAQWrite, s.faqs.HandleAdminCreateKnowledgeDocument))
	mux.HandleFunc("GET /api/admin/knowledge-documents/{id}", s.id.AdminPermission(identity.PermFAQRead, s.faqs.HandleAdminGetKnowledgeDocument))
	mux.HandleFunc("PUT /api/admin/knowledge-documents/{id}", s.id.AdminPermission(identity.PermFAQWrite, s.faqs.HandleAdminUpdateKnowledgeDocument))
	mux.HandleFunc("POST /api/admin/knowledge-documents/{id}/new-version", s.id.AdminPermission(identity.PermFAQWrite, s.faqs.HandleAdminNewKnowledgeDocumentVersion))
	mux.HandleFunc("POST /api/admin/knowledge-documents/{id}/publish", s.id.AdminPermission(identity.PermFAQPublish, s.faqs.HandleAdminPublishKnowledgeDocument))
	mux.HandleFunc("DELETE /api/admin/knowledge-documents/{id}", s.id.AdminPermission(identity.PermFAQPublish, s.faqs.HandleAdminDeleteKnowledgeDocument))

	// Team, audit and integration management.
	mux.HandleFunc("GET /api/admin/users", s.id.AdminPermission(identity.PermAdminManage, s.id.HandleAdminListUsers))
	mux.HandleFunc("GET /api/admin/settings/profile", s.id.AdminPermission(identity.PermSettingsManage, s.profile.HandleGet))
	mux.HandleFunc("PUT /api/admin/settings/profile", s.id.AdminPermission(identity.PermSettingsManage, s.profile.HandleUpdate))
	mux.HandleFunc("POST /api/admin/settings/profile/reset", s.id.AdminPermission(identity.PermSettingsManage, s.profile.HandleReset))
	mux.HandleFunc("GET /api/admin/settings/profile/revisions", s.id.AdminPermission(identity.PermSettingsManage, s.profile.HandleListRevisions))
	mux.HandleFunc("POST /api/admin/settings/profile/rollback", s.id.AdminPermission(identity.PermSettingsManage, s.profile.HandleRollback))
	mux.HandleFunc("POST /api/admin/users", s.id.AdminPermission(identity.PermAdminManage, s.id.HandleAdminCreateUser))
	mux.HandleFunc("POST /api/admin/workspaces", s.id.AdminPermission(identity.PermAdminManage, s.id.HandleCreateWorkspace))
	mux.HandleFunc("PUT /api/admin/users/{id}", s.id.AdminPermission(identity.PermAdminManage, s.id.HandleAdminUpdateUser))
	mux.HandleFunc("POST /api/admin/users/{id}/password", s.id.AdminPermission(identity.PermAdminManage, s.id.HandleAdminResetUserPassword))
	mux.HandleFunc("GET /api/admin/audit-logs", s.id.AdminPermission(identity.PermAuditRead, s.audit.HandleList))
	mux.HandleFunc("GET /api/admin/api-keys", s.id.AdminPermission(identity.PermIntegrationManage, s.apiKeys.HandleList))
	mux.HandleFunc("POST /api/admin/api-keys", s.id.AdminPermission(identity.PermIntegrationManage, s.apiKeys.HandleCreate))
	mux.HandleFunc("DELETE /api/admin/api-keys/{id}", s.id.AdminPermission(identity.PermIntegrationManage, s.apiKeys.HandleRevoke))
	mux.HandleFunc("GET /api/admin/webhooks", s.id.AdminPermission(identity.PermIntegrationManage, s.webhooks.HandleList))
	mux.HandleFunc("POST /api/admin/webhooks", s.id.AdminPermission(identity.PermIntegrationManage, s.webhooks.HandleCreate))
	mux.HandleFunc("DELETE /api/admin/webhooks/{id}", s.id.AdminPermission(identity.PermIntegrationManage, s.webhooks.HandleDelete))
	mux.HandleFunc("GET /api/admin/channels", s.id.AdminPermission(identity.PermIntegrationManage, s.conv.HandleAdminListChannels))
	mux.HandleFunc("POST /api/admin/channels", s.id.AdminPermission(identity.PermIntegrationManage, s.conv.HandleAdminCreateChannel))
	mux.HandleFunc("DELETE /api/admin/channels/{id}", s.id.AdminPermission(identity.PermIntegrationManage, s.conv.HandleAdminDeleteChannel))
	mux.HandleFunc("GET /api/admin/webhook-deliveries", s.id.AdminPermission(identity.PermIntegrationManage, s.webhooks.HandleDeliveries))
	mux.HandleFunc("GET /api/admin/widgets", s.id.AdminPermission(identity.PermIntegrationManage, s.widgets.HandleList))
	mux.HandleFunc("POST /api/admin/widgets", s.id.AdminPermission(identity.PermIntegrationManage, s.widgets.HandleCreate))
	mux.HandleFunc("PUT /api/admin/widgets/{id}", s.id.AdminPermission(identity.PermIntegrationManage, s.widgets.HandleUpdate))
	mux.HandleFunc("DELETE /api/admin/widgets/{id}", s.id.AdminPermission(identity.PermIntegrationManage, s.widgets.HandleDelete))

	// Read-only service API authenticated by a scoped API key.
	mux.HandleFunc("GET /api/v1/faqs", s.apiKeys.RequireScope(apikey.ScopeKnowledgeRead, s.faqs.HandleAdminListFAQs))
	mux.HandleFunc("GET /api/v1/conversations", s.apiKeys.RequireScope(apikey.ScopeConversationsRead, s.conv.HandleAdminConversations))
	mux.HandleFunc("GET /api/v1/analytics/overview", s.apiKeys.RequireScope(apikey.ScopeAnalyticsRead, s.analytics.HandleAdminOverview))
	mux.HandleFunc("GET /api/v1/analytics/usage", s.apiKeys.RequireScope(apikey.ScopeAnalyticsRead, s.analytics.HandleAdminUsage))

	// Anything else under /api returns JSON 404 instead of the default text response.
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "接口不存在")
	})

	return observability.Middleware(s.recoverMiddleware(s.corsMiddleware(s.loggingMiddleware(mux))))
}

func (s *Server) handleVersion(w http.ResponseWriter, _ *http.Request) {
	httpx.WriteJSON(w, http.StatusOK, buildinfo.Get())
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
			log.Printf("[http] request_id=%s %s %s -> %d (%s)", observability.RequestID(r.Context()), r.Method, r.URL.Path, rec.status, time.Since(start).Round(time.Millisecond))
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
