package conversation

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"aster-ai-helpdesk/internal/platform/database"
	"aster-ai-helpdesk/internal/platform/observability"
	"aster-ai-helpdesk/internal/webhook"
)

// ConfigureChannelReplies sets the outbound callback client and whether
// private targets are allowed. Default (false) blocks loopback/private replies.
func (s *Handler) ConfigureChannelReplies(allowPrivate bool) {
	s.channelAllowPrivate = allowPrivate
	s.channelClient = webhook.NewSafeHTTPClient(allowPrivate, 10*time.Second)
}

func (s *Handler) StartChannelOutboxWorker(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 2 * time.Second
	}
	if s.channelClient == nil {
		s.ConfigureChannelReplies(false)
	}
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.ProcessChannelOutbox(ctx)
			}
		}
	}()
}

func (s *Handler) ProcessChannelOutbox(ctx context.Context) {
	workspaces, err := s.store.db.WorkspaceIDs(ctx)
	if err != nil {
		log.Printf("[channel-outbox] list workspaces: %v", err)
		return
	}
	for _, wsID := range workspaces {
		wsCtx := database.WithWorkspace(ctx, wsID)
		for pass := 0; pass < 5; pass++ {
			items, err := s.store.ClaimChannelOutbox(wsCtx, 20)
			if err != nil {
				log.Printf("[channel-outbox] ws=%s claim: %v", wsID, err)
				break
			}
			if len(items) == 0 {
				break
			}
			for _, item := range items {
				if err := s.deliverChannelReply(wsCtx, item); err != nil {
					attempts := item.Attempts + 1
					retryAt := time.Now().Add(time.Duration(attempts*10) * time.Second)
					log.Printf("[channel-outbox] ws=%s id=%s attempt=%d: %v", wsID, item.ID, attempts, err)
					if markErr := s.store.MarkChannelOutboxFailed(wsCtx, item.ID, attempts, err.Error(), retryAt); markErr != nil {
						log.Printf("[channel-outbox] mark failed id=%s: %v", item.ID, markErr)
					}
					observability.IncEvent("channel_reply", "failed")
					continue
				}
				if err := s.store.MarkChannelOutboxSent(wsCtx, item.ID); err != nil {
					log.Printf("[channel-outbox] mark sent id=%s: %v", item.ID, err)
				}
				observability.IncEvent("channel_reply", "sent")
			}
			if len(items) < 20 {
				break
			}
		}
	}
}

func (s *Handler) deliverChannelReply(ctx context.Context, item channelOutbound) error {
	body := map[string]any{
		"event": "channel.reply", "channel_id": item.ChannelID,
		"conversation_id": item.ConversationID, "message_id": item.MessageID,
		"external_conversation_id": item.ExternalConversationID, "external_user_id": item.ExternalUserID,
		"content": item.Content, "sent_at": time.Now().UTC().Format(time.RFC3339),
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, item.ReplyURL, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	ts := time.Now().Unix()
	mac := hmac.New(sha256.New, []byte(item.Secret))
	_, _ = fmt.Fprintf(mac, "%d.", ts)
	_, _ = mac.Write(raw)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Aster-ChannelReply/1.0")
	req.Header.Set("X-Aster-Event", "channel.reply")
	req.Header.Set("X-Aster-Timestamp", strconv.FormatInt(ts, 10))
	req.Header.Set("X-Aster-Signature", hex.EncodeToString(mac.Sum(nil)))
	resp, err := s.channelClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("reply callback returned HTTP %d", resp.StatusCode)
	}
	return nil
}
