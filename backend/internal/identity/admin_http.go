package identity

import (
	"net/http"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"aster-ai-helpdesk/internal/platform/httpx"
)

func (s *Handler) HandleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	items, err := s.repo.ListAdmins(r.Context())
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

type createAdminInput struct {
	Name      string `json:"name"`
	Email     string `json:"email"`
	Password  string `json:"password"`
	AdminRole string `json:"admin_role"`
}

func (s *Handler) HandleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	var in createAdminInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	in.AdminRole = strings.TrimSpace(in.AdminRole)
	if n := utf8.RuneCountInString(in.Name); n < 2 || n > 30 {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "姓名长度需为 2–30 个字符")
		return
	}
	if !emailRe.MatchString(in.Email) || len(in.Email) > 120 {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "请输入有效的邮箱地址")
		return
	}
	if err := validatePassword(in.Password); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if !ValidAdminRole(in.AdminRole) {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "管理员角色应为 owner / admin / supervisor / agent / analyst")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	u, err := s.repo.CreateAdmin(r.Context(), in.Name, in.Email, string(hash), in.AdminRole)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	u.Permissions = PermissionsForRole(u.AdminRole)
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"user": u})
}

type updateAdminInput struct {
	AdminRole string `json:"admin_role"`
	Disabled  bool   `json:"disabled"`
}

func (s *Handler) HandleAdminUpdateUser(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "管理员不存在")
		return
	}
	var in updateAdminInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if !ValidAdminRole(in.AdminRole) {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "管理员角色不合法")
		return
	}
	actor := CurrentUser(r)
	if id == actor.ID {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "不能修改自己的角色或停用自己")
		return
	}
	target, err := s.repo.GetUserByID(r.Context(), id)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if target.Role != "admin" {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "管理员不存在")
		return
	}
	if target.AdminRole == "owner" && (in.AdminRole != "owner" || in.Disabled) {
		n, err := s.repo.CountActiveOwners(r.Context())
		if err != nil {
			httpx.WriteServiceError(w, err)
			return
		}
		if n <= 1 {
			httpx.WriteError(w, http.StatusBadRequest, "validation_error", "至少需要保留一名可用的 owner")
			return
		}
	}
	u, err := s.repo.UpdateAdmin(r.Context(), id, in.AdminRole, in.Disabled)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if in.Disabled {
		_ = s.repo.RevokeAllUserSessions(r.Context(), id, scopeAdmin)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": u})
}

type resetAdminPasswordInput struct {
	NewPassword string `json:"new_password"`
}

func (s *Handler) HandleAdminResetUserPassword(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "管理员不存在")
		return
	}
	var in resetAdminPasswordInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if err := validatePassword(in.NewPassword); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if id == CurrentUser(r).ID {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "请在账号安全页面修改自己的密码")
		return
	}
	target, err := s.repo.GetUserByID(r.Context(), id)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if target.Role != "admin" {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "管理员不存在")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if err := s.repo.SetPassword(r.Context(), id, string(hash)); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	_ = s.repo.RevokeAllUserSessions(r.Context(), id, scopeAdmin)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}
