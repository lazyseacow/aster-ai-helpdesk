package identity

import (
	"context"
	"fmt"

	"aster-support/internal/platform/apperr"
	"aster-support/internal/platform/database"
)

// Repository owns the users table. Authentication, session middleware and the
// user model live in this identity module as well.
type Repository struct {
	db *database.DB
}

func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

const userCols = `id::text, name, email, role, is_guest, created_at`

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.IsGuest, &u.CreatedAt)
	return u, err
}

func (s *Repository) CreateGuest(ctx context.Context, name string) (User, error) {
	row := s.db.Pool().QueryRow(ctx, `
		INSERT INTO users (name, role, is_guest) VALUES ($1, 'customer', TRUE)
		RETURNING `+userCols, name)
	u, err := scanUser(row)
	if err != nil {
		return User{}, fmt.Errorf("create guest: %w", err)
	}
	return u, nil
}

func (s *Repository) CreateCustomer(ctx context.Context, name, email, passwordHash string) (User, error) {
	row := s.db.Pool().QueryRow(ctx, `
		INSERT INTO users (name, email, password_hash, role, is_guest)
		VALUES ($1, lower($2), $3, 'customer', FALSE)
		RETURNING `+userCols, name, email, passwordHash)
	u, err := scanUser(row)
	if err != nil {
		if database.IsUniqueViolation(err) {
			return User{}, apperr.ErrEmailTaken
		}
		return User{}, fmt.Errorf("create customer: %w", err)
	}
	return u, nil
}

func (s *Repository) CreateAdmin(ctx context.Context, name, email, passwordHash string) (User, error) {
	row := s.db.Pool().QueryRow(ctx, `
		INSERT INTO users (name, email, password_hash, role, is_guest)
		VALUES ($1, lower($2), $3, 'admin', FALSE)
		RETURNING `+userCols, name, email, passwordHash)
	u, err := scanUser(row)
	if err != nil {
		return User{}, fmt.Errorf("create admin: %w", err)
	}
	return u, nil
}

func (s *Repository) GetUserByEmail(ctx context.Context, email string) (UserWithHash, error) {
	var u UserWithHash
	err := s.db.Pool().QueryRow(ctx, `
		SELECT `+userCols+`, COALESCE(password_hash, '')
		FROM users WHERE lower(email) = lower($1)`, email).
		Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.IsGuest, &u.CreatedAt, &u.PasswordHash)
	if err != nil {
		if database.IsNoRows(err) {
			return u, apperr.ErrNotFound
		}
		return u, err
	}
	return u, nil
}

func (s *Repository) GetUserByID(ctx context.Context, id string) (User, error) {
	row := s.db.Pool().QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id = $1::uuid`, id)
	u, err := scanUser(row)
	if err != nil {
		if database.IsNoRows(err) {
			return u, apperr.ErrNotFound
		}
		return u, err
	}
	return u, nil
}

// MergeGuestInto moves conversations, tickets and ratings from a guest account
// into a permanent account after login/registration. The guest user row is kept
// (it has no credentials and can no longer be reached) so audit references stay intact.
func (s *Repository) MergeGuestInto(ctx context.Context, guestID, userID string) error {
	if guestID == "" || guestID == userID {
		return nil
	}
	tx, err := s.db.Pool().Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `UPDATE conversations SET user_id = $2::uuid, updated_at = now() WHERE user_id = $1::uuid`, guestID, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `UPDATE handoff_tickets SET user_id = $2::uuid WHERE user_id = $1::uuid`, guestID, userID); err != nil {
		return err
	}
	// A conversation already rated by the target account keeps its existing rating.
	if _, err := tx.Exec(ctx, `
		UPDATE ratings r SET user_id = $2::uuid
		WHERE r.user_id = $1::uuid
		  AND NOT EXISTS (SELECT 1 FROM ratings x WHERE x.conversation_id = r.conversation_id AND x.user_id = $2::uuid)`,
		guestID, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM ratings WHERE user_id = $1::uuid`, guestID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Repository) TouchUser(ctx context.Context, id string) error {
	_, err := s.db.Pool().Exec(ctx, `UPDATE users SET updated_at = now() WHERE id = $1::uuid`, id)
	return err
}
