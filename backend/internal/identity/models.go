package identity

import "time"

type User struct {
	ID          string     `json:"id"`
	WorkspaceID string     `json:"workspace_id,omitempty"`
	Name        string     `json:"name"`
	Email       *string    `json:"email,omitempty"`
	Role        string     `json:"role"`
	AdminRole   string     `json:"admin_role,omitempty"`
	IsGuest     bool       `json:"is_guest"`
	DisabledAt  *time.Time `json:"disabled_at,omitempty"`
	Permissions []string   `json:"permissions,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type Workspace struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type UserWithHash struct {
	User
	PasswordHash string
}
