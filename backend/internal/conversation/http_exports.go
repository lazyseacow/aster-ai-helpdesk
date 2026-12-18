package conversation

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"net/http"
	"time"

	"aster-ai-helpdesk/internal/identity"
	"aster-ai-helpdesk/internal/platform/database"
	"aster-ai-helpdesk/internal/platform/httpx"
)

func (s *Handler) HandleCreateExport(w http.ResponseWriter, r *http.Request) {
	u := identity.CurrentUser(r)
	job, err := s.store.CreateExport(r.Context(), u.ID)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, map[string]any{"export": job})
}

func (s *Handler) HandleListExports(w http.ResponseWriter, r *http.Request) {
	u := identity.CurrentUser(r)
	limit := httpx.QueryInt(r, "limit", 20, 1, 50)
	items, err := s.store.ListExports(r.Context(), u.ID, limit)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if items == nil {
		items = []ExportJob{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (s *Handler) HandleGetExport(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "导出任务不存在")
		return
	}
	u := identity.CurrentUser(r)
	job, err := s.store.GetExport(r.Context(), id, u.ID)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"export": job})
}

func hashExportToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newExportToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "exp_" + hex.EncodeToString(b[:]), nil
}

func (s *Handler) HandleCreateExportToken(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "导出任务不存在")
		return
	}
	u := identity.CurrentUser(r)
	raw, err := newExportToken()
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	expires := time.Now().Add(10 * time.Minute)
	job, err := s.store.SetExportToken(r.Context(), id, u.ID, hashExportToken(raw), expires)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"token": raw, "expires_at": expires.UTC(), "export": job,
		"download_url": "/api/account/exports/download?token=" + raw,
	})
}

// HandleDownloadExport is public: the short-lived unguessable token is the
// capability, scoped to the user/workspace that created the export.
func (s *Handler) HandleDownloadExport(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	if token == "" {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "缺少下载令牌")
		return
	}
	payload, err := s.store.DownloadByToken(r.Context(), hashExportToken(token))
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "download_expired", "下载链接无效或已过期，请重新生成下载链接")
		return
	}
	filename := "aster-account-export-" + time.Now().UTC().Format("2006-01-02") + ".json"
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(payload)
}

// StartExportWorker processes pending customer exports in each workspace and
// expires completed artifacts after 24 hours.
func (s *Handler) StartExportWorker(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 2 * time.Second
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.ProcessExports(ctx)
			}
		}
	}()
}

func (s *Handler) ProcessExports(ctx context.Context) {
	workspaces, err := s.store.db.WorkspaceIDs(ctx)
	if err != nil {
		log.Printf("[export] list workspaces: %v", err)
		return
	}
	for _, wsID := range workspaces {
		wctx := database.WithWorkspace(ctx, wsID)
		if err := s.store.ExpireExports(wctx); err != nil {
			log.Printf("[export] ws=%s expire: %v", wsID, err)
		}
		for i := 0; i < 10; i++ {
			job, ok, err := s.store.ClaimPendingExport(wctx)
			if err != nil {
				log.Printf("[export] ws=%s claim: %v", wsID, err)
				break
			}
			if !ok {
				break
			}
			user, err := s.users.GetUserByID(wctx, job.UserID)
			if err != nil {
				_ = s.store.FailExport(wctx, job.ID, "account unavailable: "+err.Error())
				continue
			}
			export, err := s.buildAccountExport(wctx, user)
			if err != nil {
				_ = s.store.FailExport(wctx, job.ID, err.Error())
				continue
			}
			payload, err := json.Marshal(export)
			if err != nil {
				_ = s.store.FailExport(wctx, job.ID, err.Error())
				continue
			}
			if err := s.store.CompleteExport(wctx, job.ID, payload); err != nil {
				log.Printf("[export] ws=%s complete job=%s: %v", wsID, job.ID, err)
			}
		}
	}
}
