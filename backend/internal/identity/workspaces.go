package identity

import (
	"context"
	"strings"

	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/database"
)

func (r *Repository) GetWorkspaceBySlug(ctx context.Context, slug string) (Workspace, error) {
	var w Workspace
	err := r.db.System(ctx).QueryRow(ctx, `
		SELECT id::text, slug, name FROM workspaces WHERE slug = lower($1)`, strings.TrimSpace(slug)).
		Scan(&w.ID, &w.Slug, &w.Name)
	if err != nil {
		if database.IsNoRows(err) {
			return w, apperr.ErrNotFound
		}
		return w, err
	}
	return w, nil
}

func (r *Repository) CreateWorkspace(ctx context.Context, slug, name string) (Workspace, error) {
	var w Workspace
	err := r.db.System(ctx).QueryRow(ctx, `
		INSERT INTO workspaces (slug, name) VALUES (lower($1), $2)
		RETURNING id::text, slug, name`, strings.TrimSpace(slug), strings.TrimSpace(name)).
		Scan(&w.ID, &w.Slug, &w.Name)
	if err != nil {
		if database.IsUniqueViolation(err) {
			return w, apperr.ErrConflict
		}
		return w, err
	}
	return w, nil
}
