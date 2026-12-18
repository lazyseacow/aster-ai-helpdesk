package apikey

import "time"

const (
	ScopeKnowledgeRead     = "knowledge:read"
	ScopeAnalyticsRead     = "analytics:read"
	ScopeConversationsRead = "conversations:read"
)

var AllScopes = []string{ScopeKnowledgeRead, ScopeAnalyticsRead, ScopeConversationsRead}

func ValidScope(scope string) bool {
	for _, s := range AllScopes {
		if s == scope {
			return true
		}
	}
	return false
}

type APIKey struct {
	ID          string     `json:"id"`
	WorkspaceID string     `json:"-"`
	Name        string     `json:"name"`
	Prefix      string     `json:"prefix"`
	Scopes      []string   `json:"scopes"`
	CreatedBy   string     `json:"created_by,omitempty"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	LastUsedAt  *time.Time `json:"last_used_at,omitempty"`
	RevokedAt   *time.Time `json:"revoked_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type Principal struct {
	KeyID       string
	Name        string
	Scopes      []string
	WorkspaceID string
}

func (p Principal) HasScope(scope string) bool {
	for _, s := range p.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}
