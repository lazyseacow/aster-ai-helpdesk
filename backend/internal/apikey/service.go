package apikey

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"aster-ai-helpdesk/internal/platform/apperr"
)

type Service struct{ repo *Repository }

func NewService(repo *Repository) *Service { return &Service{repo: repo} }

type CreatedKey struct {
	APIKey
	Key string `json:"key"`
}

type CreateInput struct {
	Name      string     `json:"name"`
	Scopes    []string   `json:"scopes"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
}

func hashKey(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (s *Service) Create(ctx context.Context, actor string, in CreateInput) (*CreatedKey, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 80 {
		return nil, &apperr.ValidationError{Msg: "密钥名称长度需为 1–80 个字符"}
	}
	scopes := allowedScopes(in.Scopes)
	if len(scopes) == 0 {
		return nil, &apperr.ValidationError{Msg: "至少选择一个有效的 API 权限范围"}
	}
	if in.ExpiresAt != nil && !in.ExpiresAt.After(time.Now()) {
		return nil, &apperr.ValidationError{Msg: "过期时间必须晚于当前时间"}
	}
	var rawBytes [32]byte
	if _, err := rand.Read(rawBytes[:]); err != nil {
		return nil, err
	}
	raw := "ak_" + hex.EncodeToString(rawBytes[:])
	k, err := s.repo.Create(ctx, in.Name, raw[:12], hashKey(raw), scopes, actor, in.ExpiresAt)
	if err != nil {
		return nil, err
	}
	return &CreatedKey{APIKey: k, Key: raw}, nil
}

func (s *Service) List(ctx context.Context) ([]APIKey, error)  { return s.repo.List(ctx) }
func (s *Service) Revoke(ctx context.Context, id string) error { return s.repo.Revoke(ctx, id) }

func (s *Service) Authenticate(ctx context.Context, raw string) (Principal, error) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "ak_") || len(raw) < 20 {
		return Principal{}, apperr.ErrNotFound
	}
	k, err := s.repo.Authenticate(ctx, hashKey(raw))
	if err != nil {
		return Principal{}, err
	}
	return Principal{KeyID: k.ID, Name: k.Name, Scopes: k.Scopes, WorkspaceID: k.WorkspaceID}, nil
}
