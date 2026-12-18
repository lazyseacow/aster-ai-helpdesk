package profile

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"

	"aster-ai-helpdesk/internal/identity"
	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/database"
	"aster-ai-helpdesk/internal/platform/httpx"
)

type Repository struct{ db *database.DB }

func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

// EnsureDefaults inserts the generic default profile on a fresh installation.
// Existing profile content is never overwritten.
func (r *Repository) EnsureDefaults(ctx context.Context) error {
	tx, err := r.db.Pool(ctx).Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	p := Default()
	qs, _ := json.Marshal(p.QuickQuestions)
	intents, _ := json.Marshal(p.Intents)
	cats, _ := json.Marshal(p.Categories)
	_, err = tx.Exec(ctx, `
		INSERT INTO service_profile (id, brand_name, assistant_name, service_scope, welcome_message,
			placeholder, quick_questions, intents, categories, system_guidance)
		VALUES (1, $1, $2, $3, $4, $5, $6::jsonb, $7::jsonb, $8::jsonb, $9)
		ON CONFLICT DO NOTHING`,
		p.BrandName, p.AssistantName, p.ServiceScope, p.WelcomeMessage, p.Placeholder,
		string(qs), string(intents), string(cats), p.SystemGuidance)
	if err != nil {
		return err
	}
	var hasRevision bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM service_profile_revisions)`).Scan(&hasRevision); err != nil {
		return err
	}
	if !hasRevision {
		current, err := scanProfile(tx.QueryRow(ctx, `
			SELECT brand_name, assistant_name, service_scope, welcome_message, placeholder,
				quick_questions, intents, categories, system_guidance, updated_at
			FROM service_profile WHERE id = 1`))
		if err != nil {
			return err
		}
		if _, err := insertRevision(ctx, tx, 1, current, "initial", "初始化默认服务画像", ""); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func scanProfile(row interface{ Scan(...any) error }) (Profile, error) {
	var p Profile
	var qs, intents, cats []byte
	err := row.Scan(&p.BrandName, &p.AssistantName, &p.ServiceScope, &p.WelcomeMessage, &p.Placeholder,
		&qs, &intents, &cats, &p.SystemGuidance, &p.UpdatedAt)
	if err != nil {
		if database.IsNoRows(err) {
			return p, apperr.ErrNotFound
		}
		return p, err
	}
	if err := json.Unmarshal(qs, &p.QuickQuestions); err != nil {
		return p, err
	}
	if err := json.Unmarshal(intents, &p.Intents); err != nil {
		return p, err
	}
	if err := json.Unmarshal(cats, &p.Categories); err != nil {
		return p, err
	}
	if p.QuickQuestions == nil {
		p.QuickQuestions = []string{}
	}
	if p.Intents == nil {
		p.Intents = []IntentDef{}
	}
	if p.Categories == nil {
		p.Categories = []CategoryDef{}
	}
	return p, nil
}

func (r *Repository) Get(ctx context.Context) (Profile, error) {
	return scanProfile(r.db.Pool(ctx).QueryRow(ctx, `
		SELECT brand_name, assistant_name, service_scope, welcome_message, placeholder,
			quick_questions, intents, categories, system_guidance, updated_at
		FROM service_profile WHERE id = 1`))
}

type Service struct{ repo *Repository }

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

func (s *Service) EnsureDefaults(ctx context.Context) error { return s.repo.EnsureDefaults(ctx) }

func (s *Service) Get(ctx context.Context) (Profile, error) {
	p, err := s.repo.Get(ctx)
	if err == apperr.ErrNotFound {
		if e := s.repo.EnsureDefaults(ctx); e != nil {
			return p, e
		}
		return s.repo.Get(ctx)
	}
	return p, err
}

func (s *Service) Update(ctx context.Context, in Profile) (Profile, error) {
	p, _, err := s.UpdateWithActor(ctx, in, "", "")
	return p, err
}

func (s *Service) UpdateWithActor(ctx context.Context, in Profile, actorID, note string) (Profile, Revision, error) {
	p, err := NormalizeAndValidate(in)
	if err != nil {
		return p, Revision{}, err
	}
	note, err = normalizeRevisionNote(note)
	if err != nil {
		return p, Revision{}, err
	}
	if err := s.ensureProfile(ctx); err != nil {
		return p, Revision{}, err
	}
	return s.repo.SaveRevision(ctx, p, "updated", note, actorID)
}

func (s *Service) Reset(ctx context.Context) (Profile, error) {
	p, _, err := s.ResetWithActor(ctx, "", "")
	return p, err
}

func (s *Service) ResetWithActor(ctx context.Context, actorID, note string) (Profile, Revision, error) {
	note, err := normalizeRevisionNote(note)
	if err != nil {
		return Profile{}, Revision{}, err
	}
	if note == "" {
		note = "恢复通用默认服务画像"
	}
	if err := s.ensureProfile(ctx); err != nil {
		return Profile{}, Revision{}, err
	}
	p, err := NormalizeAndValidate(Default())
	if err != nil {
		return Profile{}, Revision{}, err
	}
	return s.repo.SaveRevision(ctx, p, "reset", note, actorID)
}

func (s *Service) Rollback(ctx context.Context, version int, actorID, note string) (Profile, Revision, error) {
	if version <= 0 {
		return Profile{}, Revision{}, &apperr.ValidationError{Msg: "版本号必须大于 0"}
	}
	note, err := normalizeRevisionNote(note)
	if err != nil {
		return Profile{}, Revision{}, err
	}
	if err := s.ensureProfile(ctx); err != nil {
		return Profile{}, Revision{}, err
	}
	return s.repo.Rollback(ctx, version, note, actorID)
}

func (s *Service) ListRevisions(ctx context.Context, limit, offset int) ([]Revision, int, error) {
	return s.repo.ListRevisions(ctx, limit, offset)
}

func (s *Service) ensureProfile(ctx context.Context) error {
	if _, err := s.repo.Get(ctx); err == nil {
		return nil
	} else if err != apperr.ErrNotFound {
		return err
	}
	return s.repo.EnsureDefaults(ctx)
}

func normalizeRevisionNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > 200 {
		return "", &apperr.ValidationError{Msg: "变更说明不能超过 200 个字符"}
	}
	return note, nil
}

type Handler struct{ svc *Service }

func NewHandler(svc *Service) *Handler { return &Handler{svc: svc} }

func (s *Handler) HandleGet(w http.ResponseWriter, r *http.Request) {
	p, err := s.svc.Get(r.Context())
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"profile": p})
}

func (s *Handler) HandleUpdate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Profile
		Note string `json:"note,omitempty"`
	}
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	u := identity.CurrentUser(r)
	p, rev, err := s.svc.UpdateWithActor(r.Context(), in.Profile, u.ID, in.Note)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"profile": p, "revision": rev})
}

func (s *Handler) HandleReset(w http.ResponseWriter, r *http.Request) {
	u := identity.CurrentUser(r)
	p, rev, err := s.svc.ResetWithActor(r.Context(), u.ID, "")
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"profile": p, "revision": rev})
}

func (s *Handler) HandleListRevisions(w http.ResponseWriter, r *http.Request) {
	limit := httpx.QueryInt(r, "limit", 20, 1, 100)
	offset := httpx.QueryInt(r, "offset", 0, 0, 100000)
	items, total, err := s.svc.ListRevisions(r.Context(), limit, offset)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if items == nil {
		items = []Revision{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

type rollbackInput struct {
	Version int    `json:"version"`
	Note    string `json:"note,omitempty"`
}

func (s *Handler) HandleRollback(w http.ResponseWriter, r *http.Request) {
	var in rollbackInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	u := identity.CurrentUser(r)
	p, rev, err := s.svc.Rollback(r.Context(), in.Version, u.ID, in.Note)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"profile": p, "revision": rev})
}
