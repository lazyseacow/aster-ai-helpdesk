package conversation

import (
	"context"

	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/database"
)

func (s *Repository) loadTeamMembers(ctx context.Context, teamID string) ([]TeamMember, error) {
	rows, err := s.db.Pool(ctx).Query(ctx, `
		SELECT u.id::text, u.name, COALESCE(u.email, ''), COALESCE(u.admin_role, '')
		FROM team_members tm JOIN users u ON u.id = tm.user_id
		WHERE tm.team_id = $1::uuid ORDER BY u.name ASC, u.id ASC`, teamID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]TeamMember, 0, 8)
	for rows.Next() {
		var m TeamMember
		if err := rows.Scan(&m.UserID, &m.Name, &m.Email, &m.AdminRole); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Repository) ListTeams(ctx context.Context) ([]Team, error) {
	rows, err := s.db.Pool(ctx).Query(ctx, `
		SELECT id::text, name, slug, description, is_active, created_at, updated_at
		FROM teams ORDER BY is_active DESC, name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	teams := make([]Team, 0, 8)
	for rows.Next() {
		var t Team
		if err := rows.Scan(&t.ID, &t.Name, &t.Slug, &t.Description, &t.IsActive, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		t.Members = []TeamMember{}
		teams = append(teams, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range teams {
		members, err := s.loadTeamMembers(ctx, teams[i].ID)
		if err != nil {
			return nil, err
		}
		teams[i].Members = members
	}
	return teams, nil
}

func (s *Repository) GetTeam(ctx context.Context, id string) (Team, error) {
	var t Team
	err := s.db.Pool(ctx).QueryRow(ctx, `
		SELECT id::text, name, slug, description, is_active, created_at, updated_at
		FROM teams WHERE id = $1::uuid`, id).
		Scan(&t.ID, &t.Name, &t.Slug, &t.Description, &t.IsActive, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		if database.IsNoRows(err) {
			return t, apperr.ErrNotFound
		}
		return t, err
	}
	members, err := s.loadTeamMembers(ctx, id)
	if err != nil {
		return t, err
	}
	t.Members = members
	return t, nil
}

func (s *Repository) CreateTeam(ctx context.Context, name, slug, description string, active bool) (Team, error) {
	var t Team
	err := s.db.Pool(ctx).QueryRow(ctx, `
		INSERT INTO teams (name, slug, description, is_active) VALUES ($1, $2, $3, $4)
		RETURNING id::text, name, slug, description, is_active, created_at, updated_at`,
		name, slug, description, active).
		Scan(&t.ID, &t.Name, &t.Slug, &t.Description, &t.IsActive, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		if database.IsUniqueViolation(err) {
			return t, apperr.ErrConflict
		}
		return t, err
	}
	t.Members = []TeamMember{}
	return t, nil
}

func (s *Repository) UpdateTeam(ctx context.Context, id, name, slug, description string, active bool) (Team, error) {
	var t Team
	err := s.db.Pool(ctx).QueryRow(ctx, `
		UPDATE teams SET name = $2, slug = $3, description = $4, is_active = $5, updated_at = now()
		WHERE id = $1::uuid
		RETURNING id::text, name, slug, description, is_active, created_at, updated_at`,
		id, name, slug, description, active).
		Scan(&t.ID, &t.Name, &t.Slug, &t.Description, &t.IsActive, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		if database.IsNoRows(err) {
			return t, apperr.ErrNotFound
		}
		if database.IsUniqueViolation(err) {
			return t, apperr.ErrConflict
		}
		return t, err
	}
	members, err := s.loadTeamMembers(ctx, id)
	if err != nil {
		return t, err
	}
	t.Members = members
	return t, nil
}

func (s *Repository) AddTeamMember(ctx context.Context, teamID, userID string) (Team, error) {
	var exists bool
	if err := s.db.Pool(ctx).QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM users WHERE id = $1::uuid AND role = 'admin' AND disabled_at IS NULL)`, userID).Scan(&exists); err != nil {
		return Team{}, err
	}
	if !exists {
		return Team{}, apperr.ErrNotFound
	}
	if _, err := s.db.Pool(ctx).Exec(ctx, `
		INSERT INTO team_members (team_id, user_id) VALUES ($1::uuid, $2::uuid) ON CONFLICT DO NOTHING`, teamID, userID); err != nil {
		return Team{}, err
	}
	return s.GetTeam(ctx, teamID)
}

func (s *Repository) RemoveTeamMember(ctx context.Context, teamID, userID string) (Team, error) {
	if _, err := s.db.Pool(ctx).Exec(ctx, `
		DELETE FROM team_members WHERE team_id = $1::uuid AND user_id = $2::uuid`, teamID, userID); err != nil {
		return Team{}, err
	}
	return s.GetTeam(ctx, teamID)
}

func (s *Repository) GetDefaultSLA(ctx context.Context) (SLAPolicy, error) {
	var p SLAPolicy
	err := s.db.Pool(ctx).QueryRow(ctx, `
		SELECT id::text, name, first_response_minutes, resolution_minutes, is_default, updated_at
		FROM sla_policies WHERE is_default = TRUE LIMIT 1`).
		Scan(&p.ID, &p.Name, &p.FirstResponseMinutes, &p.ResolutionMinutes, &p.IsDefault, &p.UpdatedAt)
	if err != nil {
		if database.IsNoRows(err) {
			return p, apperr.ErrNotFound
		}
		return p, err
	}
	return p, nil
}

func (s *Repository) UpdateDefaultSLA(ctx context.Context, in SLAUpdate) (SLAPolicy, error) {
	var p SLAPolicy
	err := s.db.Pool(ctx).QueryRow(ctx, `
		INSERT INTO sla_policies (workspace_id, name, first_response_minutes, resolution_minutes, is_default)
		VALUES (public.app_current_workspace(), $1, $2, $3, TRUE)
		ON CONFLICT (workspace_id) WHERE is_default DO UPDATE SET
			name = EXCLUDED.name, first_response_minutes = EXCLUDED.first_response_minutes,
			resolution_minutes = EXCLUDED.resolution_minutes, updated_at = now()
		RETURNING id::text, name, first_response_minutes, resolution_minutes, is_default, updated_at`,
		in.Name, in.FirstResponseMinutes, in.ResolutionMinutes).
		Scan(&p.ID, &p.Name, &p.FirstResponseMinutes, &p.ResolutionMinutes, &p.IsDefault, &p.UpdatedAt)
	return p, err
}

func (s *Repository) AssignTicket(ctx context.Context, ticketID, teamID, assigneeID string) (*HandoffTicket, error) {
	if teamID != "" {
		var exists bool
		if err := s.db.Pool(ctx).QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM teams WHERE id = $1::uuid AND is_active = TRUE)`, teamID).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			return nil, apperr.ErrNotFound
		}
	}
	if assigneeID != "" {
		var exists bool
		if err := s.db.Pool(ctx).QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id = $1::uuid AND role = 'admin' AND disabled_at IS NULL)`, assigneeID).Scan(&exists); err != nil {
			return nil, err
		}
		if !exists {
			return nil, apperr.ErrNotFound
		}
	}
	tag, err := s.db.Pool(ctx).Exec(ctx, `
		UPDATE handoff_tickets SET team_id = NULLIF($2, '')::uuid, assigned_to = NULLIF($3, '')::uuid, updated_at = now()
		WHERE id = $1::uuid`, ticketID, teamID, assigneeID)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() == 0 {
		return nil, apperr.ErrNotFound
	}
	return s.GetTicketByID(ctx, ticketID)
}
