package identity

import (
	"context"
	"errors"
	"fmt"

	"golang.org/x/crypto/bcrypt"

	"aster-ai-helpdesk/internal/platform/apperr"
)

func (s *Repository) SeedAdmin(ctx context.Context, name, email, password string) (User, error) {
	existing, err := s.GetUserByEmail(ctx, email)
	if err == nil {
		if existing.Role != "admin" {
			// Only promote passwordless guest placeholder rows. A registered
			// customer account that happens to match ADMIN_EMAIL must never be
			// escalated silently.
			if !existing.IsGuest && existing.PasswordHash != "" {
				return User{}, fmt.Errorf("ADMIN_EMAIL %s already belongs to a registered customer account; refusing to promote it to admin", email)
			}
			if _, err := s.db.Pool(ctx).Exec(ctx, `UPDATE users SET role = 'admin', is_guest = FALSE, updated_at = now() WHERE id = $1::uuid`, existing.ID); err != nil {
				return User{}, err
			}
			existing.Role = "admin"
			existing.IsGuest = false
		}
		if existing.AdminRole == "" {
			if _, err := s.db.Pool(ctx).Exec(ctx, `UPDATE users SET admin_role = 'owner', updated_at = now() WHERE id = $1::uuid AND role = 'admin' AND admin_role IS NULL`, existing.ID); err != nil {
				return User{}, err
			}
			existing.AdminRole = "owner"
		}
		return existing.User, nil
	}
	if !errors.Is(err, apperr.ErrNotFound) {
		return User{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, err
	}
	return s.CreateAdmin(ctx, name, email, string(hash))
}
