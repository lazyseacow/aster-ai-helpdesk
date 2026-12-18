package identity

import (
	"context"

	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/database"
)

func (s *Repository) ListAdmins(ctx context.Context) ([]User, error) {
	rows, err := s.db.Pool(ctx).Query(ctx, `SELECT `+userCols+` FROM users WHERE role = 'admin' ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]User, 0)
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		u.Permissions = PermissionsForRole(u.AdminRole)
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *Repository) CountActiveOwners(ctx context.Context) (int, error) {
	var n int
	err := s.db.Pool(ctx).QueryRow(ctx, `SELECT COUNT(*) FROM users
		WHERE role = 'admin' AND admin_role = 'owner' AND disabled_at IS NULL`).Scan(&n)
	return n, err
}

func (s *Repository) UpdateAdmin(ctx context.Context, id, role string, disabled bool) (User, error) {
	row := s.db.Pool(ctx).QueryRow(ctx, `
		UPDATE users SET admin_role = $2, disabled_at = CASE WHEN $3 THEN COALESCE(disabled_at, now()) ELSE NULL END,
			updated_at = now()
		WHERE id = $1::uuid AND role = 'admin'
		RETURNING `+userCols, id, role, disabled)
	u, err := scanUser(row)
	if err != nil {
		if database.IsNoRows(err) {
			return User{}, apperr.ErrNotFound
		}
		return User{}, err
	}
	u.Permissions = PermissionsForRole(u.AdminRole)
	return u, nil
}

func (s *Repository) SetPassword(ctx context.Context, id, hash string) error {
	tag, err := s.db.Pool(ctx).Exec(ctx, `UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1::uuid`, id, hash)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.ErrNotFound
	}
	return nil
}
