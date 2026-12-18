package identity

import (
	"context"
	"time"
)

func (s *Repository) CreateSession(ctx context.Context, userID, scope string, expires time.Time, ip, userAgent string) (string, error) {
	var id string
	err := s.db.Pool(ctx).QueryRow(ctx, `
		INSERT INTO auth_sessions (user_id, scope, expires_at, ip, user_agent)
		VALUES ($1::uuid, $2, $3, $4, $5) RETURNING id::text`,
		userID, scope, expires, ip, truncateText(userAgent, 300)).Scan(&id)
	return id, err
}

func (s *Repository) SessionActive(ctx context.Context, id, userID, scope string) (bool, error) {
	var ok bool
	err := s.db.Pool(ctx).QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM auth_sessions
			WHERE id = $1::uuid AND user_id = $2::uuid AND scope = $3
			  AND revoked_at IS NULL AND expires_at > now()
		)`, id, userID, scope).Scan(&ok)
	return ok, err
}

func (s *Repository) RevokeSession(ctx context.Context, id string) error {
	_, err := s.db.Pool(ctx).Exec(ctx, `UPDATE auth_sessions SET revoked_at = now() WHERE id = $1::uuid AND revoked_at IS NULL`, id)
	return err
}

func (s *Repository) RevokeAllUserSessions(ctx context.Context, userID, scope string) error {
	_, err := s.db.Pool(ctx).Exec(ctx, `UPDATE auth_sessions SET revoked_at = now()
		WHERE user_id = $1::uuid AND scope = $2 AND revoked_at IS NULL`, userID, scope)
	return err
}

func (s *Repository) CleanupExpiredSessions(ctx context.Context) error {
	_, err := s.db.Pool(ctx).Exec(ctx, `DELETE FROM auth_sessions WHERE expires_at < now() - interval '7 days'`)
	return err
}

func truncateText(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}
