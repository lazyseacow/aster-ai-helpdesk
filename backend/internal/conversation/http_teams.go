package conversation

import (
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"

	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/httpx"
)

var teamSlugRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)

type teamInput struct {
	Name        string `json:"name"`
	Slug        string `json:"slug"`
	Description string `json:"description"`
	IsActive    *bool  `json:"is_active"`
}

func validateTeamInput(in *teamInput) error {
	in.Name = strings.TrimSpace(in.Name)
	in.Slug = strings.ToLower(strings.TrimSpace(in.Slug))
	in.Description = strings.TrimSpace(in.Description)
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 80 {
		return &apperr.ValidationError{Msg: "团队名称长度需为 1–80 个字符"}
	}
	if !teamSlugRe.MatchString(in.Slug) {
		return &apperr.ValidationError{Msg: "团队 slug 需为 2–32 位小写字母、数字或连字符，且以字母开头"}
	}
	if utf8.RuneCountInString(in.Description) > 500 {
		return &apperr.ValidationError{Msg: "团队描述不能超过 500 个字符"}
	}
	return nil
}

func teamActive(in teamInput) bool {
	if in.IsActive == nil {
		return true
	}
	return *in.IsActive
}

func (s *Handler) HandleAdminListTeams(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListTeams(r.Context())
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if items == nil {
		items = []Team{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (s *Handler) HandleAdminCreateTeam(w http.ResponseWriter, r *http.Request) {
	var in teamInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if err := validateTeamInput(&in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	team, err := s.store.CreateTeam(r.Context(), in.Name, in.Slug, in.Description, teamActive(in))
	if err != nil {
		if errorsIsConflict(err) {
			httpx.WriteError(w, http.StatusConflict, "conflict", "团队 slug 已存在")
			return
		}
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"team": team})
}

func errorsIsConflict(err error) bool {
	return err == apperr.ErrConflict
}

func (s *Handler) HandleAdminUpdateTeam(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "团队不存在")
		return
	}
	var in teamInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if err := validateTeamInput(&in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	team, err := s.store.UpdateTeam(r.Context(), id, in.Name, in.Slug, in.Description, teamActive(in))
	if err != nil {
		if errorsIsConflict(err) {
			httpx.WriteError(w, http.StatusConflict, "conflict", "团队 slug 已存在")
			return
		}
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"team": team})
}

func (s *Handler) HandleAdminAddTeamMember(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "团队不存在")
		return
	}
	var in struct {
		UserID string `json:"user_id"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if !httpx.ValidUUID(in.UserID) {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "user_id 不合法")
		return
	}
	team, err := s.store.AddTeamMember(r.Context(), id, in.UserID)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"team": team})
}

func (s *Handler) HandleAdminRemoveTeamMember(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	userID := r.PathValue("userId")
	if !httpx.ValidUUID(id) || !httpx.ValidUUID(userID) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "团队或成员不存在")
		return
	}
	team, err := s.store.RemoveTeamMember(r.Context(), id, userID)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"team": team})
}

func (s *Handler) HandleAdminGetSLA(w http.ResponseWriter, r *http.Request) {
	policy, err := s.store.GetDefaultSLA(r.Context())
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"sla": policy})
}

func (s *Handler) HandleAdminUpdateSLA(w http.ResponseWriter, r *http.Request) {
	var in SLAUpdate
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		in.Name = "默认 SLA"
	}
	if utf8.RuneCountInString(in.Name) > 80 {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "SLA 名称不能超过 80 个字符")
		return
	}
	if in.FirstResponseMinutes < 1 || in.FirstResponseMinutes > 10080 || in.ResolutionMinutes < 1 || in.ResolutionMinutes > 43200 || in.ResolutionMinutes < in.FirstResponseMinutes {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "首响/解决时限需为正整数（首响≤7 天、解决≤30 天，且解决时限不小于首响）")
		return
	}
	policy, err := s.store.UpdateDefaultSLA(r.Context(), in)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"sla": policy})
}

func (s *Handler) HandleAdminAssignTicket(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "工单不存在")
		return
	}
	var in struct {
		TeamID     string `json:"team_id"`
		AssignedTo string `json:"assigned_to"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	in.TeamID = strings.TrimSpace(in.TeamID)
	in.AssignedTo = strings.TrimSpace(in.AssignedTo)
	if (in.TeamID != "" && !httpx.ValidUUID(in.TeamID)) || (in.AssignedTo != "" && !httpx.ValidUUID(in.AssignedTo)) {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "team_id 或 assigned_to 不合法")
		return
	}
	ticket, err := s.store.AssignTicket(r.Context(), id, in.TeamID, in.AssignedTo)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ticket": ticket})
}
