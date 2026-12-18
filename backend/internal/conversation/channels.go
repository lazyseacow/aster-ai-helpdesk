package conversation

import "time"

type ChannelIntegration struct {
	ID             string    `json:"id"`
	Name           string    `json:"name"`
	ChannelType    string    `json:"channel_type"`
	ReplyURL       string    `json:"reply_url,omitempty"`
	ConnectionMode string    `json:"connection_mode,omitempty"`
	ProviderAppID  string    `json:"provider_app_id,omitempty"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type ChannelInboundInput struct {
	ExternalConversationID string `json:"external_conversation_id"`
	ExternalMessageID      string `json:"external_message_id"`
	SenderID               string `json:"sender_id"`
	SenderName             string `json:"sender_name"`
	Content                string `json:"content"`
}

type ChannelInboundResult struct {
	Duplicate      bool   `json:"duplicate"`
	ConversationID string `json:"conversation_id"`
	MessageID      string `json:"message_id"`
	TicketID       string `json:"ticket_id,omitempty"`
}

type ChannelInboundConfig struct {
	Channel        ChannelIntegration
	Secret         string
	ProviderSecret string
	VerifyToken    string
	EncryptKey     string
	CorpID         string
	WorkspaceID    string
}
