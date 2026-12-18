package conversation

import (
	"context"
	"time"

	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/database"
)

const exportJobCols = `id::text, status, error_message, created_at, started_at, completed_at, expires_at`

func scanExportJob(row interface{ Scan(...any) error }) (ExportJob, error) {
	var j ExportJob
	err := row.Scan(&j.ID, &j.Status, &j.Error, &j.CreatedAt, &j.StartedAt, &j.CompletedAt, &j.ExpiresAt)
	return j, err
}

func (s *Repository) CreateExport(ctx context.Context, userID string) (ExportJob, error) {
	var active int
	if err := s.db.Pool(ctx).QueryRow(ctx, `
		SELECT COUNT(*) FROM data_exports
		WHERE user_id = $1::uuid AND status IN ('pending', 'processing')`, userID).Scan(&active); err != nil {
		return ExportJob{}, err
	}
	if active >= 3 {
		return ExportJob{}, &apperr.ValidationError{Msg: "已有导出任务进行中，请稍后完成后再申请"}
	}
	return scanExportJob(s.db.Pool(ctx).QueryRow(ctx, `
		INSERT INTO data_exports (user_id) VALUES ($1::uuid) RETURNING `+exportJobCols, userID))
}

func (s *Repository) ListExports(ctx context.Context, userID string, limit int) ([]ExportJob, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := s.db.Pool(ctx).Query(ctx, `
		SELECT `+exportJobCols+` FROM data_exports WHERE user_id = $1::uuid
		ORDER BY created_at DESC LIMIT $2`, userID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ExportJob, 0, limit)
	for rows.Next() {
		j, err := scanExportJob(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

func (s *Repository) GetExport(ctx context.Context, id, userID string) (ExportJob, error) {
	j, err := scanExportJob(s.db.Pool(ctx).QueryRow(ctx, `
		SELECT `+exportJobCols+` FROM data_exports WHERE id = $1::uuid AND user_id = $2::uuid`, id, userID))
	if err != nil {
		if database.IsNoRows(err) {
			return j, apperr.ErrNotFound
		}
		return j, err
	}
	return j, nil
}

type pendingExport struct {
	ID     string
	UserID string
}

func (s *Repository) ClaimPendingExport(ctx context.Context) (pendingExport, bool, error) {
	var p pendingExport
	err := s.db.Pool(ctx).QueryRow(ctx, `
		UPDATE data_exports SET status = 'processing', started_at = now()
		WHERE id = (
			SELECT id FROM data_exports WHERE status = 'pending'
			ORDER BY created_at ASC LIMIT 1 FOR UPDATE SKIP LOCKED
		) RETURNING id::text, user_id::text`).Scan(&p.ID, &p.UserID)
	if err != nil {
		if database.IsNoRows(err) {
			return p, false, nil
		}
		return p, false, err
	}
	return p, true, nil
}

func (s *Repository) CompleteExport(ctx context.Context, id string, payload []byte) error {
	_, err := s.db.Pool(ctx).Exec(ctx, `
		UPDATE data_exports SET status = 'completed', payload = $2::jsonb, error_message = '',
			completed_at = now(), started_at = COALESCE(started_at, now()),
			expires_at = now() + interval '24 hours', download_token_hash = '', download_token_expires_at = NULL
		WHERE id = $1::uuid`, id, string(payload))
	return err
}

func (s *Repository) FailExport(ctx context.Context, id, message string) error {
	if len(message) > 500 {
		message = message[:500]
	}
	_, err := s.db.Pool(ctx).Exec(ctx, `
		UPDATE data_exports SET status = 'failed', error_message = $2, completed_at = now()
		WHERE id = $1::uuid`, id, message)
	return err
}

func (s *Repository) ExpireExports(ctx context.Context) error {
	_, err := s.db.Pool(ctx).Exec(ctx, `
		UPDATE data_exports SET status = 'expired', payload = NULL, download_token_hash = '',
			download_token_expires_at = NULL
		WHERE status = 'completed' AND expires_at IS NOT NULL AND expires_at <= now()`)
	return err
}

func (s *Repository) SetExportToken(ctx context.Context, id, userID, tokenHash string, expires time.Time) (ExportJob, error) {
	j, err := scanExportJob(s.db.Pool(ctx).QueryRow(ctx, `
		UPDATE data_exports SET download_token_hash = $3, download_token_expires_at = $4
		WHERE id = $1::uuid AND user_id = $2::uuid AND status = 'completed'
		  AND expires_at IS NOT NULL AND expires_at > now()
		RETURNING `+exportJobCols, id, userID, tokenHash, expires))
	if err != nil {
		if database.IsNoRows(err) {
			return j, apperr.ErrNotFound
		}
		return j, err
	}
	return j, nil
}

// DownloadByToken deliberately uses the bypass pool because the download URL
// is opened without a session cookie. The unguessable, short-lived token is
// the capability; only completed, unexpired exports match.
func (s *Repository) DownloadByToken(ctx context.Context, tokenHash string) ([]byte, error) {
	var raw []byte
	err := s.db.System(ctx).QueryRow(ctx, `
		SELECT payload FROM data_exports
		WHERE download_token_hash = $1 AND download_token_expires_at > now()
		  AND expires_at IS NOT NULL AND expires_at > now() AND status = 'completed'`, tokenHash).Scan(&raw)
	if err != nil {
		if database.IsNoRows(err) {
			return nil, apperr.ErrNotFound
		}
		return nil, err
	}
	return raw, nil
}
