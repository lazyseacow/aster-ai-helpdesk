package conversation

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"aster-ai-helpdesk/internal/platform/apperr"
	"aster-ai-helpdesk/internal/platform/database"
	"aster-ai-helpdesk/internal/platform/httpx"
)

func (s *Handler) providerChannel(ctx context.Context, id string) (ChannelInboundConfig, context.Context, error) {
	cfg, err := s.store.GetChannelInboundConfig(ctx, id)
	if err != nil {
		return cfg, ctx, err
	}
	if !cfg.Channel.IsActive {
		return cfg, ctx, apperr.ErrNotFound
	}
	return cfg, database.WithWorkspace(ctx, cfg.WorkspaceID), nil
}

func (s *Handler) ingestNativeMessage(ctx context.Context, channelID string, in ChannelInboundInput) (bool, error) {
	_, created, err := s.store.IngestChannelMessage(ctx, channelID, in)
	return created, err
}

// ===== Feishu / Lark event callback =====

type feishuEnvelope struct {
	Encrypt   string `json:"encrypt"`
	Type      string `json:"type"`
	Challenge string `json:"challenge"`
	Token     string `json:"token"`
	Header    struct {
		EventID   string `json:"event_id"`
		EventType string `json:"event_type"`
		Token     string `json:"token"`
	} `json:"header"`
	Event struct {
		Sender struct {
			SenderID struct {
				OpenID string `json:"open_id"`
				UserID string `json:"user_id"`
			} `json:"sender_id"`
			SenderType string `json:"sender_type"`
		} `json:"sender"`
		Message struct {
			MessageID   string `json:"message_id"`
			ChatID      string `json:"chat_id"`
			ChatType    string `json:"chat_type"`
			MessageType string `json:"message_type"`
			Content     string `json:"content"`
		} `json:"message"`
	} `json:"event"`
}

func decryptAESBase64(keyMaterial, ciphertextB64 string) ([]byte, error) {
	sum := sha256.Sum256([]byte(keyMaterial))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	raw, err := base64.StdEncoding.DecodeString(ciphertextB64)
	if err != nil || len(raw) < aes.BlockSize*2 || len(raw)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("invalid encrypted payload")
	}
	iv, ct := raw[:aes.BlockSize], raw[aes.BlockSize:]
	out := make([]byte, len(ct))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, ct)
	pad := int(out[len(out)-1])
	if pad < 1 || pad > aes.BlockSize || pad > len(out) {
		return nil, fmt.Errorf("invalid padding")
	}
	return out[:len(out)-pad], nil
}

func feishuSignature(timestamp, nonce, encryptKey, body string) string {
	sum := sha256.Sum256([]byte(timestamp + nonce + encryptKey + body))
	return hex.EncodeToString(sum[:])
}

func (s *Handler) HandleFeishuInbound(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "渠道不存在")
		return
	}
	cfg, wsCtx, err := s.providerChannel(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "渠道不存在或已停用")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "事件不能超过 1 MiB")
		return
	}
	var env feishuEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "事件体需为合法 JSON")
		return
	}
	body := raw
	if env.Encrypt != "" {
		if cfg.EncryptKey == "" {
			httpx.WriteError(w, http.StatusBadRequest, "channel_not_configured", "飞书渠道未配置 Encrypt Key")
			return
		}
		ts := r.Header.Get("X-Lark-Request-Timestamp")
		nonce := r.Header.Get("X-Lark-Request-Nonce")
		sig := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Lark-Signature")))
		if sig == "" || !hmac.Equal([]byte(sig), []byte(feishuSignature(ts, nonce, cfg.EncryptKey, string(raw)))) {
			httpx.WriteError(w, http.StatusUnauthorized, "invalid_signature", "飞书事件签名校验失败")
			return
		}
		plain, err := decryptAESBase64(cfg.EncryptKey, env.Encrypt)
		if err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "decrypt_failed", "飞书事件解密失败")
			return
		}
		body = plain
		if err := json.Unmarshal(body, &env); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "validation_error", "飞书事件明文非法")
			return
		}
	}
	if cfg.VerifyToken != "" {
		token := env.Token
		if env.Header.Token != "" {
			token = env.Header.Token
		}
		if token != cfg.VerifyToken {
			httpx.WriteError(w, http.StatusUnauthorized, "invalid_token", "飞书 Verification Token 不匹配")
			return
		}
	}
	if env.Type == "url_verification" {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"challenge": env.Challenge})
		return
	}
	if env.Header.EventType != "im.message.receive_v1" || env.Event.Message.MessageID == "" {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "ignored"})
		return
	}
	msg := env.Event.Message
	if msg.MessageType != "text" {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "unsupported message type"})
		return
	}
	var content struct {
		Text string `json:"text"`
	}
	if err := json.Unmarshal([]byte(msg.Content), &content); err != nil {
		content.Text = msg.Content
	}
	content.Text = strings.TrimSpace(content.Text)
	if content.Text == "" || utf8.RuneCountInString(content.Text) > 5000 {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "empty or too long"})
		return
	}
	senderID := env.Event.Sender.SenderID.OpenID
	if senderID == "" {
		senderID = env.Event.Sender.SenderID.UserID
	}
	if senderID == "" {
		senderID = "feishu-unknown"
	}
	if _, err := s.ingestNativeMessage(wsCtx, cfg.Channel.ID, ChannelInboundInput{
		ExternalConversationID: msg.ChatID, ExternalMessageID: msg.MessageID,
		SenderID: senderID, SenderName: "飞书用户", Content: content.Text,
	}); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "ingest_failed", "入站处理失败")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"code": 0, "msg": "success"})
}

// ===== DingTalk outgoing robot callback =====

type dingTalkInbound struct {
	MsgID          string `json:"msgId"`
	ConversationID string `json:"conversationId"`
	SenderID       string `json:"senderId"`
	SenderStaffID  string `json:"senderStaffId"`
	SenderNick     string `json:"senderNick"`
	MsgType        string `json:"msgtype"`
	Text           struct {
		Content string `json:"content"`
	} `json:"text"`
}

func (s *Handler) HandleDingTalkInbound(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "渠道不存在")
		return
	}
	cfg, wsCtx, err := s.providerChannel(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "渠道不存在或已停用")
		return
	}
	if cfg.ProviderSecret == "" {
		httpx.WriteError(w, http.StatusBadRequest, "channel_not_configured", "钉钉渠道未配置机器人签名 Secret")
		return
	}
	ts := strings.TrimSpace(r.Header.Get("timestamp"))
	sig := strings.TrimSpace(r.Header.Get("sign"))
	if ts == "" || sig == "" {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_signature", "缺少钉钉 timestamp/sign 请求头")
		return
	}
	tsInt, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_signature", "钉钉 timestamp 不合法")
		return
	}
	if delta := time.Now().UnixMilli() - tsInt; delta > 3600000 || delta < -3600000 {
		httpx.WriteError(w, http.StatusUnauthorized, "timestamp_expired", "钉钉请求时间戳超出允许窗口")
		return
	}
	mac := hmac.New(sha256.New, []byte(cfg.ProviderSecret))
	_, _ = mac.Write([]byte(ts + "\n" + cfg.ProviderSecret))
	expected := base64.StdEncoding.EncodeToString(mac.Sum(nil))
	decodedSig, _ := url.QueryUnescape(sig)
	if !hmac.Equal([]byte(sig), []byte(expected)) && !hmac.Equal([]byte(decodedSig), []byte(expected)) {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_signature", "钉钉 outgoing 签名校验失败")
		return
	}
	var in dingTalkInbound
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "事件体需为合法 JSON")
		return
	}
	content := strings.TrimSpace(in.Text.Content)
	if in.MsgType != "text" || content == "" || in.MsgID == "" || in.ConversationID == "" {
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"msg": "ignored"})
		return
	}
	senderID := in.SenderStaffID
	if senderID == "" {
		senderID = in.SenderID
	}
	if senderID == "" {
		senderID = "dingtalk-unknown"
	}
	name := strings.TrimSpace(in.SenderNick)
	if name == "" {
		name = "钉钉用户"
	}
	if _, err := s.ingestNativeMessage(wsCtx, cfg.Channel.ID, ChannelInboundInput{
		ExternalConversationID: in.ConversationID, ExternalMessageID: in.MsgID,
		SenderID: senderID, SenderName: name, Content: content,
	}); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "ingest_failed", "入站处理失败")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"msg": "ok"})
}

// ===== WeCom (WeChat Work) app callback: AES-CBC + SHA1 + XML =====

type wecomEnvelope struct {
	XMLName    xml.Name `xml:"xml"`
	ToUserName string   `xml:"ToUserName"`
	Encrypt    string   `xml:"Encrypt"`
	AgentID    string   `xml:"AgentID"`
}

type wecomMessage struct {
	XMLName      xml.Name `xml:"xml"`
	ToUserName   string   `xml:"ToUserName"`
	FromUserName string   `xml:"FromUserName"`
	CreateTime   string   `xml:"CreateTime"`
	MsgType      string   `xml:"MsgType"`
	Content      string   `xml:"Content"`
	MsgID        string   `xml:"MsgId"`
	AgentID      string   `xml:"AgentID"`
}

func wecomSignature(token, timestamp, nonce, encrypt string) string {
	arr := []string{token, timestamp, nonce, encrypt}
	sort.Strings(arr)
	sum := sha1.Sum([]byte(strings.Join(arr, "")))
	return hex.EncodeToString(sum[:])
}

func wecomKey(encodingAESKey string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(encodingAESKey + "=")
	if err != nil || len(raw) != 32 {
		return nil, fmt.Errorf("invalid EncodingAESKey")
	}
	return raw, nil
}

func wecomDecrypt(encodingAESKey, ciphertext string) ([]byte, string, error) {
	key, err := wecomKey(encodingAESKey)
	if err != nil {
		return nil, "", err
	}
	raw, err := base64.StdEncoding.DecodeString(ciphertext)
	if err != nil || len(raw) < aes.BlockSize*2 || len(raw)%aes.BlockSize != 0 {
		return nil, "", fmt.Errorf("invalid encrypted payload")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, "", err
	}
	out := make([]byte, len(raw))
	cipher.NewCBCDecrypter(block, key[:aes.BlockSize]).CryptBlocks(out, raw)
	pad := int(out[len(out)-1])
	if pad < 1 || pad > 32 || pad > len(out) {
		return nil, "", fmt.Errorf("invalid padding")
	}
	out = out[:len(out)-pad]
	if len(out) < 20 {
		return nil, "", fmt.Errorf("plaintext too short")
	}
	msgLen := int(binary.BigEndian.Uint32(out[16:20]))
	if msgLen < 0 || 20+msgLen > len(out) {
		return nil, "", fmt.Errorf("invalid message length")
	}
	return out[20 : 20+msgLen], string(out[20+msgLen:]), nil
}

func (s *Handler) HandleWecomVerify(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "渠道不存在")
		return
	}
	cfg, _, err := s.providerChannel(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "渠道不存在或已停用")
		return
	}
	if cfg.VerifyToken == "" || cfg.EncryptKey == "" {
		httpx.WriteError(w, http.StatusBadRequest, "channel_not_configured", "企微渠道未配置 Token/EncodingAESKey")
		return
	}
	q := r.URL.Query()
	sig, ts, nonce, echostr := q.Get("msg_signature"), q.Get("timestamp"), q.Get("nonce"), q.Get("echostr")
	if !hmac.Equal([]byte(sig), []byte(wecomSignature(cfg.VerifyToken, ts, nonce, echostr))) {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_signature", "企微回调签名校验失败")
		return
	}
	plain, receiveID, err := wecomDecrypt(cfg.EncryptKey, echostr)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "decrypt_failed", "企微 echostr 解密失败")
		return
	}
	if cfg.CorpID != "" && receiveID != cfg.CorpID {
		httpx.WriteError(w, http.StatusBadRequest, "corp_mismatch", "企微 CorpID 不匹配")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write(plain)
}

func (s *Handler) HandleWecomInbound(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !httpx.ValidUUID(id) {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "渠道不存在")
		return
	}
	cfg, wsCtx, err := s.providerChannel(r.Context(), id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not_found", "渠道不存在或已停用")
		return
	}
	if cfg.VerifyToken == "" || cfg.EncryptKey == "" {
		httpx.WriteError(w, http.StatusBadRequest, "channel_not_configured", "企微渠道未配置 Token/EncodingAESKey")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "payload_too_large", "事件不能超过 1 MiB")
		return
	}
	var env wecomEnvelope
	if err := xml.Unmarshal(raw, &env); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "企微事件 XML 非法")
		return
	}
	q := r.URL.Query()
	sig, ts, nonce := q.Get("msg_signature"), q.Get("timestamp"), q.Get("nonce")
	if sig == "" || ts == "" || nonce == "" {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "缺少企微回调签名参数")
		return
	}
	if !hmac.Equal([]byte(sig), []byte(wecomSignature(cfg.VerifyToken, ts, nonce, env.Encrypt))) {
		httpx.WriteError(w, http.StatusUnauthorized, "invalid_signature", "企微回调签名校验失败")
		return
	}
	plain, receiveID, err := wecomDecrypt(cfg.EncryptKey, env.Encrypt)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "decrypt_failed", "企微事件解密失败")
		return
	}
	if cfg.CorpID != "" && receiveID != cfg.CorpID {
		httpx.WriteError(w, http.StatusBadRequest, "corp_mismatch", "企微 CorpID 不匹配")
		return
	}
	var msg wecomMessage
	if err := xml.Unmarshal(plain, &msg); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", "企微明文 XML 非法")
		return
	}
	if msg.MsgType != "text" {
		_, _ = io.WriteString(w, "success")
		return
	}
	content := strings.TrimSpace(msg.Content)
	if content == "" || msg.FromUserName == "" {
		_, _ = io.WriteString(w, "success")
		return
	}
	msgID := msg.MsgID
	if msgID == "" {
		sum := sha1.Sum([]byte(msg.FromUserName + "|" + msg.CreateTime + "|" + content))
		msgID = "wecom-" + hex.EncodeToString(sum[:])
	}
	if _, err := s.ingestNativeMessage(wsCtx, cfg.Channel.ID, ChannelInboundInput{
		ExternalConversationID: msg.FromUserName, ExternalMessageID: msgID,
		SenderID: msg.FromUserName, SenderName: "企微用户", Content: content,
	}); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "ingest_failed", "入站处理失败")
		return
	}
	_, _ = io.WriteString(w, "success")
}
