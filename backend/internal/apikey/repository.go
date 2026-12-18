package apikey

import (
	"context"
	"fmt"
	"strings"
	"time"

	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/database"
)

type Repository struct{ db *database.DB }

func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

const keyCols = `id::text, name, key_prefix, scopes, COALESCE(created_by::text, ''), expires_at, last_used_at, revoked_at, created_at,
	COALESCE(workspace_id::text, '')`

func scanKey(row interface{ Scan(...any) error }) (APIKey, error) {
	var k APIKey
	err := row.Scan(&k.ID, &k.Name, &k.Prefix, &k.Scopes, &k.CreatedBy, &k.ExpiresAt, &k.LastUsedAt, &k.RevokedAt, &k.CreatedAt, &k.WorkspaceID)
	if k.Scopes == nil {
		k.Scopes = []string{}
	}
	return k, err
}

func (s *Repository) Create(ctx context.Context, name, prefix, hash string, scopes []string, createdBy string, expiresAt *time.Time) (APIKey, error) {
	row := s.db.Pool(ctx).QueryRow(ctx, `
		INSERT INTO api_keys (name, key_prefix, key_hash, scopes, created_by, expires_at)
		VALUES ($1, $2, $3, $4, NULLIF($5, '')::uuid, $6) RETURNING `+keyCols,
		name, prefix, hash, scopes, createdBy, expiresAt)
	return scanKey(row)
}

func (s *Repository) List(ctx context.Context) ([]APIKey, error) {
	rows, err := s.db.Pool(ctx).Query(ctx, `SELECT `+keyCols+` FROM api_keys ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]APIKey, 0)
	for rows.Next() {
		k, err := scanKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *Repository) Revoke(ctx context.Context, id string) error {
	tag, err := s.db.Pool(ctx).Exec(ctx, `UPDATE api_keys SET revoked_at = now() WHERE id = $1::uuid AND revoked_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.ErrNotFound
	}
	return nil
}

// Authenticate returns an active key and updates last_used_at atomically.
func (s *Repository) Authenticate(ctx context.Context, hash string) (APIKey, error) {
	row := s.db.System(ctx).QueryRow(ctx, `
		UPDATE api_keys SET last_used_at = now()
		WHERE key_hash = $1 AND revoked_at IS NULL AND (expires_at IS NULL OR expires_at > now())
		RETURNING `+keyCols, hash)
	k, err := scanKey(row)
	if err != nil {
		if database.IsNoRows(err) {
			return APIKey{}, apperr.ErrNotFound
		}
		return APIKey{}, fmt.Errorf("authenticate api key: %w", err)
	}
	return k, nil
}

func allowedScopes(scopes []string) []string {
	out := make([]string, 0, len(scopes))
	seen := map[string]bool{}
	for _, s := range scopes {
		s = strings.TrimSpace(s)
		if ValidScope(s) && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
