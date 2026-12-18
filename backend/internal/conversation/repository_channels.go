package conversation

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"unicode/utf8"

	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/database"
)

const channelCols = `id::text, name, channel_type, COALESCE(reply_url, ''), COALESCE(connection_mode, 'http'), COALESCE(provider_app_id, ''), is_active, created_at, updated_at`

func scanChannel(row interface{ Scan(...any) error }) (ChannelIntegration, error) {
	var c ChannelIntegration
	err := row.Scan(&c.ID, &c.Name, &c.ChannelType, &c.ReplyURL, &c.ConnectionMode, &c.ProviderAppID, &c.IsActive, &c.CreatedAt, &c.UpdatedAt)
	return c, err
}

func (s *Repository) ListChannels(ctx context.Context) ([]ChannelIntegration, error) {
	rows, err := s.db.Pool(ctx).Query(ctx, `SELECT `+channelCols+` FROM channel_integrations ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]ChannelIntegration, 0, 4)
	for rows.Next() {
		c, err := scanChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func newChannelSecret() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return "chsec_" + hex.EncodeToString(b[:]), nil
}

func (s *Repository) CreateChannel(ctx context.Context, name, channelType, replyURL, providerSecret, verifyToken, encryptKey, corpID, connectionMode, providerAppID, createdBy string) (ChannelIntegration, string, error) {
	secret, err := newChannelSecret()
	if err != nil {
		return ChannelIntegration{}, "", err
	}
	c, err := scanChannel(s.db.Pool(ctx).QueryRow(ctx, `
		INSERT INTO channel_integrations (name, channel_type, reply_url, provider_secret, provider_verify_token, provider_encrypt_key, provider_corp_id, connection_mode, provider_app_id, secret, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11, '')::uuid)
		RETURNING `+channelCols, name, channelType, replyURL, providerSecret, verifyToken, encryptKey, corpID, connectionMode, providerAppID, secret, createdBy))
	if err != nil {
		return ChannelIntegration{}, "", err
	}
	return c, secret, nil
}

func (s *Repository) DeleteChannel(ctx context.Context, id string) error {
	tag, err := s.db.Pool(ctx).Exec(ctx, `DELETE FROM channel_integrations WHERE id = $1::uuid`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return apperr.ErrNotFound
	}
	return nil
}

// GetChannelForInbound is an explicit cross-workspace bootstrap lookup: the
// inbound route has no session, the channel id + HMAC signature authenticate it.
func (s *Repository) GetChannelForInbound(ctx context.Context, id string) (ChannelIntegration, string, string, error) {
	var c ChannelIntegration
	var secret, workspaceID string
	err := s.db.System(ctx).QueryRow(ctx, `
		SELECT id::text, name, channel_type, COALESCE(reply_url, ''), COALESCE(connection_mode, 'http'), COALESCE(provider_app_id, ''), is_active, created_at, updated_at, secret, workspace_id::text
		FROM channel_integrations WHERE id = $1::uuid`, id).
		Scan(&c.ID, &c.Name, &c.ChannelType, &c.ReplyURL, &c.ConnectionMode, &c.ProviderAppID, &c.IsActive, &c.CreatedAt, &c.UpdatedAt, &secret, &workspaceID)
	if err != nil {
		if database.IsNoRows(err) {
			return c, "", "", apperr.ErrNotFound
		}
		return c, "", "", err
	}
	return c, secret, workspaceID, nil
}

func (s *Repository) GetChannelInboundConfig(ctx context.Context, id string) (ChannelInboundConfig, error) {
	var cfg ChannelInboundConfig
	err := s.db.System(ctx).QueryRow(ctx, `
		SELECT id::text, name, channel_type, COALESCE(reply_url, ''), COALESCE(connection_mode, 'http'), COALESCE(provider_app_id, ''), is_active, created_at, updated_at,
		       secret, provider_secret, provider_verify_token, provider_encrypt_key, provider_corp_id, workspace_id::text
		FROM channel_integrations WHERE id = $1::uuid`, id).
		Scan(&cfg.Channel.ID, &cfg.Channel.Name, &cfg.Channel.ChannelType, &cfg.Channel.ReplyURL, &cfg.Channel.ConnectionMode, &cfg.Channel.ProviderAppID,
			&cfg.Channel.IsActive, &cfg.Channel.CreatedAt, &cfg.Channel.UpdatedAt,
			&cfg.Secret, &cfg.ProviderSecret, &cfg.VerifyToken, &cfg.EncryptKey, &cfg.CorpID, &cfg.WorkspaceID)
	if err != nil {
		if database.IsNoRows(err) {
			return cfg, apperr.ErrNotFound
		}
		return cfg, err
	}
	return cfg, nil
}

type streamChannelConfig struct {
	ID          string
	WorkspaceID string
	Name        string
	ChannelType string
	AppID       string
	Secret      string
	IsActive    bool
}

// ListStreamChannels is used only by the long-connection manager to reconcile
// SDK clients across all workspaces. Credentials stay in-process.
func (s *Repository) ListStreamChannels(ctx context.Context) ([]streamChannelConfig, error) {
	rows, err := s.db.System(ctx).Query(ctx, `
		SELECT id::text, workspace_id::text, name, channel_type, provider_app_id, provider_secret, is_active
		FROM channel_integrations WHERE connection_mode = 'stream' ORDER BY created_at ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]streamChannelConfig, 0, 4)
	for rows.Next() {
		var c streamChannelConfig
		if err := rows.Scan(&c.ID, &c.WorkspaceID, &c.Name, &c.ChannelType, &c.AppID, &c.Secret, &c.IsActive); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// IngestChannelMessage maps an external thread/sender to a workspace guest and
// conversation, stores the message once and opens/reopens a human ticket using
// the default SLA. The channel row lock serializes duplicate checks per channel.
func (s *Repository) IngestChannelMessage(ctx context.Context, channelID string, in ChannelInboundInput) (ChannelInboundResult, bool, error) {
	tx, err := s.db.Pool(ctx).Begin(ctx)
	if err != nil {
		return ChannelInboundResult{}, false, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT id FROM channel_integrations WHERE id = $1::uuid FOR UPDATE`, channelID); err != nil {
		return ChannelInboundResult{}, false, err
	}

	var existing ChannelInboundResult
	var existingMsgID string
	err = tx.QueryRow(ctx, `
		SELECT COALESCE(message_id::text, ''), conversation_id::text
		FROM channel_messages WHERE channel_id = $1::uuid AND external_message_id = $2`, channelID, in.ExternalMessageID).
		Scan(&existingMsgID, &existing.ConversationID)
	if err == nil {
		existing.Duplicate = true
		existing.MessageID = existingMsgID
		_ = tx.QueryRow(ctx, `SELECT COALESCE(id::text, '') FROM handoff_tickets WHERE conversation_id = $1::uuid`, existing.ConversationID).Scan(&existing.TicketID)
		// Still commit to release the row lock; no data changed.
		if err := tx.Commit(ctx); err != nil {
			return ChannelInboundResult{}, false, err
		}
		return existing, false, nil
	}
	if !database.IsNoRows(err) {
		return ChannelInboundResult{}, false, err
	}

	var userID string
	err = tx.QueryRow(ctx, `
		SELECT user_id::text FROM channel_identities
		WHERE channel_id = $1::uuid AND external_user_id = $2 FOR UPDATE`, channelID, in.SenderID).Scan(&userID)
	if database.IsNoRows(err) {
		name := in.SenderName
		if name == "" {
			name = "外部访客"
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO users (name, role, is_guest) VALUES ($1, 'customer', TRUE) RETURNING id::text`, name).Scan(&userID); err != nil {
			return ChannelInboundResult{}, false, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO channel_identities (channel_id, external_user_id, user_id) VALUES ($1::uuid, $2, $3::uuid)`,
			channelID, in.SenderID, userID); err != nil {
			return ChannelInboundResult{}, false, err
		}
	} else if err != nil {
		return ChannelInboundResult{}, false, err
	}

	var convID string
	err = tx.QueryRow(ctx, `
		SELECT conversation_id::text FROM channel_threads
		WHERE channel_id = $1::uuid AND external_conversation_id = $2 FOR UPDATE`, channelID, in.ExternalConversationID).Scan(&convID)
	if database.IsNoRows(err) {
		title := in.Content
		if utf8.RuneCountInString(title) > 40 {
			title = string([]rune(title)[:40])
		}
		if err := tx.QueryRow(ctx, `INSERT INTO conversations (user_id, title) VALUES ($1::uuid, $2) RETURNING id::text`, userID, title).Scan(&convID); err != nil {
			return ChannelInboundResult{}, false, err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO channel_threads (channel_id, external_conversation_id, conversation_id) VALUES ($1::uuid, $2, $3::uuid)`,
			channelID, in.ExternalConversationID, convID); err != nil {
			return ChannelInboundResult{}, false, err
		}
	} else if err != nil {
		return ChannelInboundResult{}, false, err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE conversations SET status = 'handoff_pending', handoff_reason = 'external_channel',
			handoff_at = COALESCE(handoff_at, now()), resolved_at = NULL, updated_at = now()
		WHERE id = $1::uuid`, convID); err != nil {
		return ChannelInboundResult{}, false, err
	}
	msg, err := insertMessageTx(ctx, tx, NewMessage{ConversationID: convID, Role: "user", Content: in.Content})
	if err != nil {
		return ChannelInboundResult{}, false, err
	}
	var ticketID string
	err = tx.QueryRow(ctx, `
		INSERT INTO handoff_tickets (conversation_id, user_id, reason, status, assigned_to, first_response_at, resolved_at, created_at, updated_at,
			team_id, priority, sla_policy_id, first_response_due_at, resolution_due_at)
		SELECT $1::uuid, $2::uuid, 'external_channel', 'waiting', NULL, NULL, NULL, now(), now(),
			NULL, 'normal',
			(SELECT id FROM sla_policies WHERE is_default = TRUE LIMIT 1),
			COALESCE(now() + (SELECT first_response_minutes * interval '1 minute' FROM sla_policies WHERE is_default = TRUE LIMIT 1), now() + interval '60 minutes'),
			COALESCE(now() + (SELECT resolution_minutes * interval '1 minute' FROM sla_policies WHERE is_default = TRUE LIMIT 1), now() + interval '240 minutes')
		ON CONFLICT (conversation_id) DO UPDATE SET
			reason = EXCLUDED.reason, status = 'waiting', assigned_to = NULL, first_response_at = NULL, resolved_at = NULL, updated_at = now(),
			team_id = NULL, priority = 'normal', sla_policy_id = EXCLUDED.sla_policy_id,
			first_response_due_at = EXCLUDED.first_response_due_at, resolution_due_at = EXCLUDED.resolution_due_at,
			first_response_breach_notified_at = NULL, resolution_breach_notified_at = NULL
		RETURNING id::text`, convID, userID).Scan(&ticketID)
	if err != nil {
		return ChannelInboundResult{}, false, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO channel_messages (channel_id, external_message_id, message_id, conversation_id)
		VALUES ($1::uuid, $2, $3::uuid, $4::uuid)`, channelID, in.ExternalMessageID, msg.ID, convID); err != nil {
		return ChannelInboundResult{}, false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ChannelInboundResult{}, false, err
	}
	return ChannelInboundResult{ConversationID: convID, MessageID: msg.ID, TicketID: ticketID}, true, nil
}
