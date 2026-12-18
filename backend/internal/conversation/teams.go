package conversation

import "time"

type Team struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Slug        string       `json:"slug"`
	Description string       `json:"description"`
	IsActive    bool         `json:"is_active"`
	Members     []TeamMember `json:"members"`
	CreatedAt   time.Time    `json:"created_at"`
	UpdatedAt   time.Time    `json:"updated_at"`
}

type TeamMember struct {
	UserID    string `json:"user_id"`
	Name      string `json:"name"`
	Email     string `json:"email,omitempty"`
	AdminRole string `json:"admin_role"`
}

type SLAUpdate struct {
	Name                 string `json:"name"`
	FirstResponseMinutes int    `json:"first_response_minutes"`
	ResolutionMinutes    int    `json:"resolution_minutes"`
}

type SLAPolicy struct {
	ID                   string    `json:"id"`
	Name                 string    `json:"name"`
	FirstResponseMinutes int       `json:"first_response_minutes"`
	ResolutionMinutes    int       `json:"resolution_minutes"`
	IsDefault            bool      `json:"is_default"`
	UpdatedAt            time.Time `json:"updated_at"`
}
