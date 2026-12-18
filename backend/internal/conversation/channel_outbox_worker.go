package conversation

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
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
	if item.ChannelType == "dingtalk" || item.ChannelType == "feishu" || item.ChannelType == "wecom" {
		return s.deliverIMProviderReply(ctx, item)
	}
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

// deliverIMProviderReply formats the agent reply for the official group-bot
// webhook protocols of DingTalk, Feishu and WeCom. Bot signing secrets are
// stored separately from the inbound gateway HMAC secret.
func (s *Handler) deliverIMProviderReply(ctx context.Context, item channelOutbound) error {
	target := item.ReplyURL
	var body []byte
	var err error
	switch item.ChannelType {
	case "dingtalk":
		body, err = json.Marshal(map[string]any{"msgtype": "text", "text": map[string]string{"content": item.Content}})
		if err != nil {
			return err
		}
		if item.ProviderSecret != "" {
			ts := strconv.FormatInt(time.Now().UnixMilli(), 10)
			mac := hmac.New(sha256.New, []byte(item.ProviderSecret))
			_, _ = mac.Write([]byte(ts + "\n" + item.ProviderSecret))
			sign := url.QueryEscape(base64.StdEncoding.EncodeToString(mac.Sum(nil)))
			sep := "?"
			if strings.Contains(target, "?") {
				sep = "&"
			}
			target += sep + "timestamp=" + ts + "&sign=" + sign
		}
	case "feishu":
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		payload := map[string]any{"msg_type": "text", "content": map[string]string{"text": item.Content}}
		if item.ProviderSecret != "" {
			stringToSign := ts + "\n" + item.ProviderSecret
			mac := hmac.New(sha256.New, []byte(stringToSign))
			payload["timestamp"] = ts
			payload["sign"] = base64.StdEncoding.EncodeToString(mac.Sum(nil))
		}
		body, err = json.Marshal(payload)
		if err != nil {
			return err
		}
	case "wecom":
		body, err = json.Marshal(map[string]any{"msgtype": "text", "text": map[string]string{"content": item.Content}})
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("unsupported IM provider %q", item.ChannelType)
	}
	ctx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Aster-IMReply/1.0")
	resp, err := s.channelClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s webhook returned HTTP %d", item.ChannelType, resp.StatusCode)
	}
	var result map[string]any
	_ = json.Unmarshal(raw, &result)
	badCode := func(key string) bool {
		v, ok := result[key]
		if !ok {
			return false
		}
		f, ok := v.(float64)
		return ok && f != 0
	}
	switch item.ChannelType {
	case "dingtalk", "wecom":
		if badCode("errcode") {
			return fmt.Errorf("%s webhook rejected: %v", item.ChannelType, result["errmsg"])
		}
	case "feishu":
		if badCode("code") || badCode("StatusCode") {
			return fmt.Errorf("feishu webhook rejected: %v", result["msg"])
		}
	}
	return nil
}
