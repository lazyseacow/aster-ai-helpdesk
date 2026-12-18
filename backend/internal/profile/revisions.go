package profile

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/database"
)

// Revision is an immutable, numbered snapshot of the active service profile.
// Every update, reset and rollback appends a new snapshot; history is never
// rewritten. Rollback therefore creates a new version instead of deleting the
// versions after it.
type Revision struct {
	ID            string    `json:"id"`
	Version       int       `json:"version"`
	Profile       Profile   `json:"profile"`
	Action        string    `json:"action"`
	Note          string    `json:"note"`
	CreatedBy     *string   `json:"created_by,omitempty"`
	CreatedByName string    `json:"created_by_name,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
}

func encodeProfile(p Profile) ([]byte, error) {
	return json.Marshal(p)
}

func lockProfileRow(ctx context.Context, tx pgx.Tx) error {
	var one int
	err := tx.QueryRow(ctx, `SELECT 1 FROM service_profile WHERE id = 1 FOR UPDATE`).Scan(&one)
	if database.IsNoRows(err) {
		return apperr.ErrNotFound
	}
	return err
}

func nextRevisionVersion(ctx context.Context, tx pgx.Tx) (int, error) {
	var version int
	err := tx.QueryRow(ctx, `
		SELECT COALESCE(MAX(version), 0) + 1 FROM service_profile_revisions`).Scan(&version)
	return version, err
}

func insertRevision(ctx context.Context, tx pgx.Tx, version int, p Profile, action, note, actorID string) (Revision, error) {
	raw, err := encodeProfile(p)
	if err != nil {
		return Revision{}, err
	}
	var createdBy any
	if actorID != "" {
		createdBy = actorID
	}
	var rev Revision
	var out []byte
	err = tx.QueryRow(ctx, `
		INSERT INTO service_profile_revisions (version, profile, action, note, created_by)
		VALUES ($1, $2::jsonb, $3, $4, $5::uuid)
		RETURNING id::text, version, profile, action, note, created_by::text, created_at`,
		version, raw, action, note, createdBy).
		Scan(&rev.ID, &rev.Version, &out, &rev.Action, &rev.Note, &rev.CreatedBy, &rev.CreatedAt)
	if err != nil {
		return Revision{}, err
	}
	if err := json.Unmarshal(out, &rev.Profile); err != nil {
		return Revision{}, err
	}
	return rev, nil
}

// SaveRevision updates the singleton profile and appends its immutable snapshot
// in the same transaction. The row lock serializes concurrent admin saves so
// revision numbers and snapshot contents always agree.
func (r *Repository) SaveRevision(ctx context.Context, p Profile, action, note, actorID string) (Profile, Revision, error) {
	tx, err := r.db.Pool(ctx).Begin(ctx)
	if err != nil {
		return Profile{}, Revision{}, err
	}
	defer tx.Rollback(ctx)

	if err := lockProfileRow(ctx, tx); err != nil {
		return Profile{}, Revision{}, err
	}
	version, err := nextRevisionVersion(ctx, tx)
	if err != nil {
		return Profile{}, Revision{}, err
	}
	qs, err := json.Marshal(p.QuickQuestions)
	if err != nil {
		return Profile{}, Revision{}, err
	}
	intents, err := json.Marshal(p.Intents)
	if err != nil {
		return Profile{}, Revision{}, err
	}
	cats, err := json.Marshal(p.Categories)
	if err != nil {
		return Profile{}, Revision{}, err
	}
	err = tx.QueryRow(ctx, `
		UPDATE service_profile SET brand_name = $1, assistant_name = $2, service_scope = $3,
			welcome_message = $4, placeholder = $5, quick_questions = $6::jsonb,
			intents = $7::jsonb, categories = $8::jsonb, system_guidance = $9, updated_at = now()
		WHERE id = 1 RETURNING updated_at`,
		p.BrandName, p.AssistantName, p.ServiceScope, p.WelcomeMessage, p.Placeholder,
		string(qs), string(intents), string(cats), p.SystemGuidance).Scan(&p.UpdatedAt)
	if err != nil {
		return Profile{}, Revision{}, err
	}
	rev, err := insertRevision(ctx, tx, version, p, action, note, actorID)
	if err != nil {
		return Profile{}, Revision{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Profile{}, Revision{}, err
	}
	return p, rev, nil
}

// Rollback copies a previous snapshot into the active profile and appends the
// copy as a new version. Historical rows remain untouched.
func (r *Repository) Rollback(ctx context.Context, targetVersion int, note, actorID string) (Profile, Revision, error) {
	tx, err := r.db.Pool(ctx).Begin(ctx)
	if err != nil {
		return Profile{}, Revision{}, err
	}
	defer tx.Rollback(ctx)

	if err := lockProfileRow(ctx, tx); err != nil {
		return Profile{}, Revision{}, err
	}
	var raw []byte
	err = tx.QueryRow(ctx, `SELECT profile FROM service_profile_revisions WHERE version = $1`, targetVersion).Scan(&raw)
	if database.IsNoRows(err) {
		return Profile{}, Revision{}, apperr.ErrNotFound
	}
	if err != nil {
		return Profile{}, Revision{}, err
	}
	var p Profile
	if err := json.Unmarshal(raw, &p); err != nil {
		return Profile{}, Revision{}, err
	}
	p, err = NormalizeAndValidate(p)
	if err != nil {
		return Profile{}, Revision{}, err
	}
	if note == "" {
		note = fmt.Sprintf("回滚到版本 %d", targetVersion)
	}
	version, err := nextRevisionVersion(ctx, tx)
	if err != nil {
		return Profile{}, Revision{}, err
	}
	qs, _ := json.Marshal(p.QuickQuestions)
	intents, _ := json.Marshal(p.Intents)
	cats, _ := json.Marshal(p.Categories)
	err = tx.QueryRow(ctx, `
		UPDATE service_profile SET brand_name = $1, assistant_name = $2, service_scope = $3,
			welcome_message = $4, placeholder = $5, quick_questions = $6::jsonb,
			intents = $7::jsonb, categories = $8::jsonb, system_guidance = $9, updated_at = now()
		WHERE id = 1 RETURNING updated_at`,
		p.BrandName, p.AssistantName, p.ServiceScope, p.WelcomeMessage, p.Placeholder,
		string(qs), string(intents), string(cats), p.SystemGuidance).Scan(&p.UpdatedAt)
	if err != nil {
		return Profile{}, Revision{}, err
	}
	rev, err := insertRevision(ctx, tx, version, p, "rolled_back", note, actorID)
	if err != nil {
		return Profile{}, Revision{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Profile{}, Revision{}, err
	}
	return p, rev, nil
}

// ListRevisions returns newest first. The full profile snapshot is included so
// an operator can inspect exactly what prompt/taxonomy was live at that time.
func (r *Repository) ListRevisions(ctx context.Context, limit, offset int) ([]Revision, int, error) {
	var total int
	if err := r.db.Pool(ctx).QueryRow(ctx, `SELECT count(*) FROM service_profile_revisions`).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.db.Pool(ctx).Query(ctx, `
		SELECT r.id::text, r.version, r.profile, r.action, r.note,
		       r.created_by::text, COALESCE(u.name, ''), r.created_at
		FROM service_profile_revisions r
		LEFT JOIN users u ON u.id = r.created_by
		ORDER BY r.version DESC
		LIMIT $1 OFFSET $2`, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	items := make([]Revision, 0, limit)
	for rows.Next() {
		var rev Revision
		var raw []byte
		if err := rows.Scan(&rev.ID, &rev.Version, &raw, &rev.Action, &rev.Note,
			&rev.CreatedBy, &rev.CreatedByName, &rev.CreatedAt); err != nil {
			return nil, 0, err
		}
		if err := json.Unmarshal(raw, &rev.Profile); err != nil {
			return nil, 0, err
		}
		items = append(items, rev)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	return items, total, nil
}
