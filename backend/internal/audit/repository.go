package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"aster-ai-helpdesk/internal/platform/database"
)

type Repository struct{ db *database.DB }

func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

func (s *Repository) Insert(ctx context.Context, e Entry) error {
	meta, err := json.Marshal(e.Metadata)
	if err != nil || e.Metadata == nil {
		meta = []byte("{}")
	}
	_, err = s.db.Pool(ctx).Exec(ctx, `
		INSERT INTO audit_logs (actor_id, actor_name, actor_role, action, resource_type, resource_id,
			http_method, http_path, status_code, ip, request_id, metadata)
		VALUES (NULLIF($1, '')::uuid, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12::jsonb)`,
		e.ActorID, e.ActorName, e.ActorRole, e.Action, e.ResourceType, e.ResourceID,
		e.HTTPMethod, e.HTTPPath, e.StatusCode, e.IP, e.RequestID, string(meta))
	return err
}

func (s *Repository) List(ctx context.Context, action, actorID string, limit, offset int) ([]Entry, int, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	conds := []string{"TRUE"}
	args := []any{}
	if action != "" {
		args = append(args, action)
		conds = append(conds, fmt.Sprintf("action = $%d", len(args)))
	}
	if actorID != "" {
		args = append(args, actorID)
		conds = append(conds, fmt.Sprintf("actor_id = $%d::uuid", len(args)))
	}
	where := " WHERE " + strings.Join(conds, " AND ")
	var total int
	if err := s.db.Pool(ctx).QueryRow(ctx, `SELECT COUNT(*) FROM audit_logs`+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	args = append(args, limit, offset)
	rows, err := s.db.Pool(ctx).Query(ctx, `
		SELECT id::text, COALESCE(actor_id::text, ''), actor_name, actor_role, action,
			resource_type, resource_id, http_method, http_path, status_code, ip, request_id, metadata, created_at
		FROM audit_logs`+where+fmt.Sprintf(" ORDER BY created_at DESC, id DESC LIMIT $%d OFFSET $%d", len(args)-1, len(args)), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := make([]Entry, 0, limit)
	for rows.Next() {
		var e Entry
		var raw []byte
		if err := rows.Scan(&e.ID, &e.ActorID, &e.ActorName, &e.ActorRole, &e.Action,
			&e.ResourceType, &e.ResourceID, &e.HTTPMethod, &e.HTTPPath, &e.StatusCode,
			&e.IP, &e.RequestID, &raw, &e.CreatedAt); err != nil {
			return nil, 0, err
		}
		_ = json.Unmarshal(raw, &e.Metadata)
		out = append(out, e)
	}
	return out, total, rows.Err()
}
