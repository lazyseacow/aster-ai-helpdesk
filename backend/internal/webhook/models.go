package webhook

import "time"

var SupportedEvents = []string{"conversation.updated", "message.created", "faq.published", "sla.breached"}

func ValidEvents(events []string) bool {
	if len(events) == 0 {
		return false
	}
	known := map[string]bool{}
	for _, e := range SupportedEvents {
		known[e] = true
	}
	for _, e := range events {
		if !known[e] {
			return false
		}
	}
	return true
}

type Webhook struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	URL       string    `json:"url"`
	Secret    string    `json:"-"`
	Events    []string  `json:"events"`
	IsActive  bool      `json:"is_active"`
	CreatedBy string    `json:"created_by,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CreatedWebhook struct {
	Webhook
	SigningSecret string `json:"signing_secret"`
}

type Input struct {
	Name     string   `json:"name"`
	URL      string   `json:"url"`
	Events   []string `json:"events"`
	IsActive *bool    `json:"is_active"`
}

type Delivery struct {
	ID             string         `json:"id"`
	WebhookID      string         `json:"webhook_id"`
	EventID        string         `json:"event_id"`
	EventType      string         `json:"event_type"`
	Payload        map[string]any `json:"payload"`
	Status         string         `json:"status"`
	Attempts       int            `json:"attempts"`
	NextAttemptAt  time.Time      `json:"next_attempt_at"`
	ResponseStatus int            `json:"response_status"`
	LastError      string         `json:"last_error"`
	CreatedAt      time.Time      `json:"created_at"`
	DeliveredAt    *time.Time     `json:"delivered_at,omitempty"`
	WebhookURL     string         `json:"webhook_url,omitempty"`
	WebhookSecret  string         `json:"-"`
	IsActive       bool           `json:"webhook_active"`
}
