package conversation

import (
	"context"
	"time"
)

type channelOutbound struct {
	ID                     string
	ChannelID              string
	ChannelType            string
	ReplyURL               string
	Secret                 string
	ProviderSecret         string
	ConversationID         string
	MessageID              string
	ExternalConversationID string
	ExternalUserID         string
	Content                string
	Attempts               int
}

func (s *Repository) ClaimChannelOutbox(ctx context.Context, limit int) ([]channelOutbound, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	rows, err := s.db.Pool(ctx).Query(ctx, `
		WITH candidate AS (
			SELECT o.id FROM channel_outbox o
			JOIN channel_integrations ci ON ci.id = o.channel_id AND ci.is_active = TRUE AND ci.reply_url <> ''
			WHERE (o.status = 'pending' AND o.next_attempt_at <= now())
			   OR (o.status = 'processing' AND o.updated_at < now() - interval '5 minutes')
			ORDER BY o.created_at ASC LIMIT $1 FOR UPDATE OF o SKIP LOCKED
		)
		UPDATE channel_outbox o SET status = 'processing', updated_at = now()
		FROM candidate c, channel_integrations ci
		WHERE o.id = c.id AND ci.id = o.channel_id
		RETURNING o.id::text, o.channel_id::text, ci.channel_type, ci.reply_url, ci.secret, ci.provider_secret, o.conversation_id::text,
		          COALESCE(o.message_id::text, ''), o.external_conversation_id, o.external_user_id, o.content, o.attempts`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]channelOutbound, 0, limit)
	for rows.Next() {
		var o channelOutbound
		if err := rows.Scan(&o.ID, &o.ChannelID, &o.ChannelType, &o.ReplyURL, &o.Secret, &o.ProviderSecret, &o.ConversationID, &o.MessageID,
			&o.ExternalConversationID, &o.ExternalUserID, &o.Content, &o.Attempts); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (s *Repository) MarkChannelOutboxSent(ctx context.Context, id string) error {
	_, err := s.db.Pool(ctx).Exec(ctx, `
		UPDATE channel_outbox SET status = 'sent', sent_at = now(), updated_at = now(), last_error = ''
		WHERE id = $1::uuid`, id)
	return err
}

func (s *Repository) MarkChannelOutboxFailed(ctx context.Context, id string, attempts int, message string, retryAt time.Time) error {
	if len(message) > 500 {
		message = message[:500]
	}
	if attempts >= 5 {
		_, err := s.db.Pool(ctx).Exec(ctx, `
			UPDATE channel_outbox SET status = 'failed', attempts = $2, last_error = $3, updated_at = now()
			WHERE id = $1::uuid`, id, attempts, message)
		return err
	}
	_, err := s.db.Pool(ctx).Exec(ctx, `
		UPDATE channel_outbox SET status = 'pending', attempts = $2, last_error = $3, next_attempt_at = $4, updated_at = now()
		WHERE id = $1::uuid`, id, attempts, message, retryAt)
	return err
}
