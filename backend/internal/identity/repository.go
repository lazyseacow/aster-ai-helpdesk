package identity

import (
	"context"
	"fmt"

	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/database"
)

// Repository owns the users table. Authentication, session middleware and the
// user model live in this identity module as well.
type Repository struct {
	db *database.DB
}

func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

const userCols = `id::text, name, email, role, COALESCE(admin_role, ''), is_guest, disabled_at, created_at,
	COALESCE(workspace_id::text, '')`

func scanUser(row interface{ Scan(...any) error }) (User, error) {
	var u User
	err := row.Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.AdminRole, &u.IsGuest, &u.DisabledAt, &u.CreatedAt, &u.WorkspaceID)
	return u, err
}

func (s *Repository) CreateGuest(ctx context.Context, name string) (User, error) {
	row := s.db.Pool(ctx).QueryRow(ctx, `
		INSERT INTO users (name, role, is_guest) VALUES ($1, 'customer', TRUE)
		RETURNING `+userCols, name)
	u, err := scanUser(row)
	if err != nil {
		return User{}, fmt.Errorf("create guest: %w", err)
	}
	return u, nil
}

func (s *Repository) CreateCustomer(ctx context.Context, name, email, passwordHash string) (User, error) {
	row := s.db.Pool(ctx).QueryRow(ctx, `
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

func (s *Repository) CreateAdmin(ctx context.Context, name, email, passwordHash string, adminRoles ...string) (User, error) {
	adminRole := "owner"
	if len(adminRoles) > 0 && adminRoles[0] != "" {
		adminRole = adminRoles[0]
	}
	row := s.db.Pool(ctx).QueryRow(ctx, `
		INSERT INTO users (name, email, password_hash, role, admin_role, is_guest)
		VALUES ($1, lower($2), $3, 'admin', $4, FALSE)
		RETURNING `+userCols, name, email, passwordHash, adminRole)
	u, err := scanUser(row)
	if err != nil {
		if database.IsUniqueViolation(err) {
			return User{}, apperr.ErrEmailTaken
		}
		return User{}, fmt.Errorf("create admin: %w", err)
	}
	return u, nil
}

func (s *Repository) GetUserByEmail(ctx context.Context, email string) (UserWithHash, error) {
	var u UserWithHash
	err := s.db.Pool(ctx).QueryRow(ctx, `
		SELECT `+userCols+`, COALESCE(password_hash, '')
		FROM users WHERE lower(email) = lower($1)`, email).
		Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.AdminRole, &u.IsGuest, &u.DisabledAt, &u.CreatedAt, &u.WorkspaceID, &u.PasswordHash)
	if err != nil {
		if database.IsNoRows(err) {
			return u, apperr.ErrNotFound
		}
		return u, err
	}
	return u, nil
}

func (s *Repository) GetUserByID(ctx context.Context, id string) (User, error) {
	row := s.db.Pool(ctx).QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id = $1::uuid`, id)
	u, err := scanUser(row)
	if err != nil {
		if database.IsNoRows(err) {
			return u, apperr.ErrNotFound
		}
		return u, err
	}
	return u, nil
}

func (s *Repository) GetUserWithHashByID(ctx context.Context, id string) (UserWithHash, error) {
	var u UserWithHash
	err := s.db.Pool(ctx).QueryRow(ctx, `
		SELECT `+userCols+`, COALESCE(password_hash, '')
		FROM users WHERE id = $1::uuid`, id).
		Scan(&u.ID, &u.Name, &u.Email, &u.Role, &u.AdminRole, &u.IsGuest, &u.DisabledAt, &u.CreatedAt, &u.WorkspaceID, &u.PasswordHash)
	if err != nil {
		if database.IsNoRows(err) {
			return u, apperr.ErrNotFound
		}
		return u, err
	}
	return u, nil
}

// DeleteCustomerAccount permanently removes a registered customer. The existing
// FK cascades delete their sessions, conversations, messages, tickets and
// ratings in the same statement. Guests and admins cannot be deleted here.
func (s *Repository) DeleteCustomerAccount(ctx context.Context, id string) error {
	tag, err := s.db.Pool(ctx).Exec(ctx,
		`DELETE FROM users WHERE id = $1::uuid AND role = 'customer' AND is_guest = FALSE`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.ErrNotFound
	}
	return nil
}

func (s *Repository) HasLegalHoldConversations(ctx context.Context, userID string) (bool, error) {
	var held bool
	err := s.db.Pool(ctx).QueryRow(ctx, `
		SELECT EXISTS(SELECT 1 FROM conversations WHERE user_id = $1::uuid AND legal_hold = TRUE)`, userID).Scan(&held)
	return held, err
}

// MergeGuestInto moves conversations, tickets and ratings from a guest account
// into a permanent account after login/registration. The guest user row is kept
// (it has no credentials and can no longer be reached) so audit references stay intact.
func (s *Repository) MergeGuestInto(ctx context.Context, guestID, userID string) error {
	if guestID == "" || guestID == userID {
		return nil
	}
	tx, err := s.db.Pool(ctx).Begin(ctx)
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
	_, err := s.db.Pool(ctx).Exec(ctx, `UPDATE users SET updated_at = now() WHERE id = $1::uuid`, id)
	return err
}
