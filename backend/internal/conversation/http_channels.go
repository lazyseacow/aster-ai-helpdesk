package conversation

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"aster-ai-helpdesk/internal/identity"
	"aster-ai-helpdesk/internal/platform/database"
	"aster-ai-helpdesk/internal/platform/httpx"
	"aster-ai-helpdesk/internal/platform/observability"
	"aster-ai-helpdesk/internal/webhook"
)

type channelInput struct {
	Name           string `json:"name"`
	ChannelType    string `json:"channel_type"`
	ReplyURL       string `json:"reply_url"`
	ProviderSecret string `json:"provider_secret"`
	VerifyToken    string `json:"provider_verify_token"`
	EncryptKey     string `json:"provider_encrypt_key"`
	CorpID         string `json:"provider_corp_id"`
	ConnectionMode string `json:"connection_mode"`
	ProviderAppID  string `json:"provider_app_id"`
}

func (s *Handler) HandleAdminListChannels(w http.ResponseWriter, r *http.Request) {
	items, err := s.store.ListChannels(r.Context())
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	if items == nil {
		items = []ChannelIntegration{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (s *Handler) HandleAdminCreateChannel(w http.ResponseWriter, r *http.Request) {
	var in channelInput
	if err := httpx.DecodeJSON(r, &in); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.ChannelType = strings.ToLower(strings.TrimSpace(in.ChannelType))
	in.ReplyURL = strings.TrimSpace(in.ReplyURL)
	in.ProviderSecret = strings.TrimSpace(in.ProviderSecret)
	in.VerifyToken = strings.TrimSpace(in.VerifyToken)
	in.EncryptKey = strings.TrimSpace(in.EncryptKey)
	in.CorpID = strings.TrimSpace(in.CorpID)
	in.ConnectionMode = strings.ToLower(strings.TrimSpace(in.ConnectionMode))
	if in.ConnectionMode == "" {
		in.ConnectionMode = "http"
	}
	in.ProviderAppID = strings.TrimSpace(in.ProviderAppID)
	if n := utf8.RuneCountInString(in.Name); n < 1 || n > 80 {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "渠道名称长度需为 1–80 个字符")
		return
	}
	providerType := in.ChannelType == "dingtalk" || in.ChannelType == "feishu" || in.ChannelType == "wecom"
	if in.ChannelType != "email" && in.ChannelType != "im" && in.ChannelType != "webhook" && !providerType {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "channel_type 需为 email、im、webhook、dingtalk、feishu 或 wecom")
		return
	}
	if in.ConnectionMode != "http" && in.ConnectionMode != "stream" {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "connection_mode 需为 http 或 stream")
		return
	}
	if in.ConnectionMode == "stream" && !providerType {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "stream 长连接仅支持 dingtalk、feishu、wecom 渠道")
		return
	}
	if providerType && in.ConnectionMode == "http" && in.ReplyURL == "" {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "钉钉/飞书/企微渠道需填写机器人 Webhook URL（reply_url）")
		return
	}
	if in.ConnectionMode == "stream" && (in.ProviderAppID == "" || in.ProviderSecret == "") {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "stream 模式需填写 provider_app_id 与 provider_secret（应用/机器人凭据）")
		return
	}
	if len(in.ProviderSecret) > 500 {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "provider_secret 过长")
		return
	}
	if len(in.VerifyToken) > 500 || len(in.EncryptKey) > 500 || len(in.CorpID) > 200 {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "provider 验证/加密配置过长")
		return
	}
	if in.ReplyURL != "" {
		if err := webhook.ValidateTargetURL(in.ReplyURL, s.channelAllowPrivate); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "validation_error", "回复回调地址不安全或格式不合法（需 http(s)，默认拒绝内网/回环）")
			return
		}
	}
	channel, secret, err := s.store.CreateChannel(r.Context(), in.Name, in.ChannelType, in.ReplyURL, in.ProviderSecret, in.VerifyToken, in.EncryptKey, in.CorpID, in.ConnectionMode, in.ProviderAppID, identity.CurrentUser(r).ID)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"channel": channel, "secret": secret,
		"inbound_url": "/api/channels/inbound/" + channel.ID,
		"signing":     "HMAC-SHA256(secret, <unix_timestamp>.<raw_body>) in X-Aster-Signature; X-Aster-Timestamp is unix seconds",
	})
}

func (s *Handler) HandleAdminDeleteChannel(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "渠道不存在")
		return
	}
	if err := s.store.DeleteChannel(r.Context(), id); err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func channelSignature(secret string, ts int64, raw []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "%d.", ts)
	_, _ = mac.Write(raw)
	return hex.EncodeToString(mac.Sum(nil))
}

// HandleChannelInbound accepts a signed external email/IM gateway event. The
// channel id + timestamped HMAC authenticate the request; the channel lookup is
// the only System query, after which all writes run in the channel workspace.
func (s *Handler) HandleChannelInbound(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "渠道不存在")
		return
	}
	channel, secret, workspaceID, err := s.store.GetChannelForInbound(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "渠道不存在")
		return
	}
	if !channel.IsActive {
		httpx.WriteError(w, http.StatusForbidden, "channel_inactive", "渠道已停用")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "入站消息不能超过 1 MiB")
		return
	}
	ts, err := strconv.ParseInt(strings.TrimSpace(r.Header.Get("X-Aster-Timestamp")), 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_signature", "缺少或无效的 X-Aster-Timestamp")
		return
	}
	if delta := time.Now().Unix() - ts; delta > 300 || delta < -300 {
		httpx.WriteError(w, http.StatusUnauthorized, "timestamp_expired", "请求时间戳超出允许窗口")
		return
	}
	sig := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Aster-Signature")))
	expected := channelSignature(secret, ts, raw)
	if !hmac.Equal([]byte(sig), []byte(expected)) {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_signature", "渠道签名校验失败")
		return
	}
	var in ChannelInboundInput
	if err := json.Unmarshal(raw, &in); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "请求体需为合法 JSON")
		return
	}
	in.ExternalConversationID = strings.TrimSpace(in.ExternalConversationID)
	in.ExternalMessageID = strings.TrimSpace(in.ExternalMessageID)
	in.SenderID = strings.TrimSpace(in.SenderID)
	in.SenderName = strings.TrimSpace(in.SenderName)
	in.Content = strings.TrimSpace(in.Content)
	if in.ExternalConversationID == "" || len(in.ExternalConversationID) > 200 || in.ExternalMessageID == "" || len(in.ExternalMessageID) > 200 {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "external_conversation_id / external_message_id 必填且不超过 200 字符")
		return
	}
	if in.SenderID == "" || len(in.SenderID) > 200 {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "sender_id 必填且不超过 200 字符")
		return
	}
	if n := utf8.RuneCountInString(in.Content); n < 1 || n > 5000 {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "消息内容长度需为 1–5000 个字符")
		return
	}
	if utf8.RuneCountInString(in.SenderName) > 80 {
		in.SenderName = string([]rune(in.SenderName)[:80])
	}
	ctx := database.WithWorkspace(r.Context(), workspaceID)
	res, created, err := s.store.IngestChannelMessage(ctx, channel.ID, in)
	if err != nil {
		httpx.WriteServiceError(w, err)
		return
	}
	status := http.StatusOK
	label := "duplicate"
	if created {
		status = http.StatusCreated
		label = "created"
	}
	observability.IncEvent("channel_inbound", label)
	httpx.WriteJSON(w, status, res)
}
