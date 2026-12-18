package conversation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	aibot "github.com/go-sphere/wecom-aibot-go-sdk/aibot"
	"github.com/larksuite/oapi-sdk-go/v3/event/dispatcher"
	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
	larkws "github.com/larksuite/oapi-sdk-go/v3/ws"
	"github.com/open-dingtalk/dingtalk-stream-sdk-go/chatbot"
	dtclient "github.com/open-dingtalk/dingtalk-stream-sdk-go/client"

	"aster-ai-helpdesk/internal/platform/database"
)

type streamWorkerState struct {
	fingerprint string
	cancel      context.CancelFunc
}

type channelStreamManager struct {
	repo    *Repository
	mu      sync.Mutex
	workers map[string]streamWorkerState
}

func newChannelStreamManager(repo *Repository) *channelStreamManager {
	return &channelStreamManager{repo: repo, workers: map[string]streamWorkerState{}}
}

func streamFingerprint(c streamChannelConfig) string {
	sum := sha256.Sum256([]byte(c.ChannelType + "\x00" + c.AppID + "\x00" + c.Secret))
	return hex.EncodeToString(sum[:])
}

// StartChannelStreamWorkers reconciles official IM SDK WebSocket/Stream clients
// for channels whose connection_mode=stream. Each enabled channel gets one
// long-lived client; removed/disabled/changed channels are cancelled and
// restarted. HTTP webhook modes remain unchanged.
func (s *Handler) StartChannelStreamWorkers(ctx context.Context, interval time.Duration) {
	if s.streamManager == nil {
		s.streamManager = newChannelStreamManager(s.store)
	}
	if interval <= 0 {
		interval = 15 * time.Second
	}
	go func() {
		s.streamManager.reconcile(ctx)
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				s.streamManager.stopAll()
				return
			case <-ticker.C:
				s.streamManager.reconcile(ctx)
			}
		}
	}()
}

func (m *channelStreamManager) stopAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, w := range m.workers {
		w.cancel()
		delete(m.workers, id)
	}
}

func (m *channelStreamManager) reconcile(ctx context.Context) {
	channels, err := m.repo.ListStreamChannels(ctx)
	if err != nil {
		log.Printf("[im-stream] list stream channels: %v", err)
		return
	}
	active := make(map[string]streamChannelConfig, len(channels))
	for _, c := range channels {
		if c.IsActive && c.AppID != "" && c.Secret != "" {
			active[c.ID] = c
		}
	}
	m.mu.Lock()
	for id, state := range m.workers {
		c, ok := active[id]
		if !ok || streamFingerprint(c) != state.fingerprint {
			state.cancel()
			delete(m.workers, id)
		}
	}
	m.mu.Unlock()
	for id, c := range active {
		fp := streamFingerprint(c)
		m.mu.Lock()
		if state, ok := m.workers[id]; ok && state.fingerprint == fp {
			m.mu.Unlock()
			continue
		}
		child, cancel := context.WithCancel(ctx)
		m.workers[id] = streamWorkerState{fingerprint: fp, cancel: cancel}
		m.mu.Unlock()
		go m.runWorker(child, c)
	}
}

func (m *channelStreamManager) runWorker(ctx context.Context, c streamChannelConfig) {
	ingest := func(in ChannelInboundInput) error {
		wctx := database.WithWorkspace(context.Background(), c.WorkspaceID)
		cctx, cancel := context.WithTimeout(wctx, 20*time.Second)
		defer cancel()
		_, _, err := m.repo.IngestChannelMessage(cctx, c.ID, in)
		return err
	}
	log.Printf("[im-stream] starting %s channel %s (%s)", c.ChannelType, c.Name, c.ID)
	var err error
	switch c.ChannelType {
	case "dingtalk":
		err = runDingTalkStream(ctx, c, ingest)
	case "feishu":
		err = runFeishuStream(ctx, c, ingest)
	case "wecom":
		err = runWecomStream(ctx, c, ingest)
	default:
		err = fmt.Errorf("unsupported stream channel_type %q", c.ChannelType)
	}
	if err != nil && ctx.Err() == nil {
		log.Printf("[im-stream] %s channel %s stopped: %v", c.ChannelType, c.ID, err)
	}
}

func validStreamText(content string) bool {
	n := utf8.RuneCountInString(strings.TrimSpace(content))
	return n > 0 && n <= 5000
}

// DingTalk Stream mode (official open-dingtalk/dingtalk-stream-sdk-go).
func runDingTalkStream(ctx context.Context, c streamChannelConfig, ingest func(ChannelInboundInput) error) error {
	cli := dtclient.NewStreamClient(
		dtclient.WithAppCredential(dtclient.NewAppCredentialConfig(c.AppID, c.Secret)),
		dtclient.WithAutoReconnect(true),
	)
	cli.RegisterChatBotCallbackRouter(func(cctx context.Context, data *chatbot.BotCallbackDataModel) ([]byte, error) {
		if data == nil || data.Msgtype != "text" {
			return []byte(""), nil
		}
		content := strings.TrimSpace(data.Text.Content)
		if !validStreamText(content) || data.ConversationId == "" || data.MsgId == "" {
			return []byte(""), nil
		}
		sender := data.SenderStaffId
		if sender == "" {
			sender = data.SenderId
		}
		if sender == "" {
			sender = "dingtalk-stream-user"
		}
		name := strings.TrimSpace(data.SenderNick)
		if name == "" {
			name = "钉钉用户"
		}
		if err := ingest(ChannelInboundInput{
			ExternalConversationID: data.ConversationId, ExternalMessageID: data.MsgId,
			SenderID: sender, SenderName: name, Content: content,
		}); err != nil {
			log.Printf("[im-stream] dingtalk ingest channel=%s msg=%s: %v", c.ID, data.MsgId, err)
		}
		return []byte(""), nil
	})
	defer cli.Close()
	return cli.Start(ctx)
}

// Feishu/Lark long connection (official larksuite/oapi-sdk-go/v3 ws client).
func runFeishuStream(ctx context.Context, c streamChannelConfig, ingest func(ChannelInboundInput) error) error {
	dispatcher := dispatcher.NewEventDispatcher("", "")
	dispatcher.OnP2MessageReceiveV1(func(cctx context.Context, event *larkim.P2MessageReceiveV1) error {
		if event == nil || event.Event == nil || event.Event.Message == nil {
			return nil
		}
		msg := event.Event.Message
		if msg.MessageType == nil || *msg.MessageType != "text" || msg.Content == nil || msg.MessageId == nil || msg.ChatId == nil {
			return nil
		}
		var content struct {
			Text string `json:"text"`
		}
		if err := json.Unmarshal([]byte(*msg.Content), &content); err != nil {
			return nil
		}
		text := strings.TrimSpace(content.Text)
		if !validStreamText(text) {
			return nil
		}
		sender := ""
		if event.Event.Sender != nil && event.Event.Sender.SenderId != nil {
			if event.Event.Sender.SenderId.OpenId != nil {
				sender = *event.Event.Sender.SenderId.OpenId
			} else if event.Event.Sender.SenderId.UserId != nil {
				sender = *event.Event.Sender.SenderId.UserId
			}
		}
		if sender == "" {
			sender = "feishu-stream-user"
		}
		conv := *msg.ChatId
		if conv == "" {
			conv = sender
		}
		if err := ingest(ChannelInboundInput{
			ExternalConversationID: conv, ExternalMessageID: *msg.MessageId,
			SenderID: sender, SenderName: "飞书用户", Content: text,
		}); err != nil {
			log.Printf("[im-stream] feishu ingest channel=%s msg=%s: %v", c.ID, *msg.MessageId, err)
		}
		return nil
	})
	cli := larkws.NewClient(c.AppID, c.Secret,
		larkws.WithEventHandler(dispatcher),
		larkws.WithAutoReconnect(true),
	)
	defer cli.Close()
	return cli.Start(ctx)
}

// WeCom AI bot long connection. Official Node SDK is wecomteam/aibot-node-sdk;
// this Go port (go-sphere/wecom-aibot-go-sdk) mirrors its WebSocket protocol.
func runWecomStream(ctx context.Context, c streamChannelConfig, ingest func(ChannelInboundInput) error) error {
	cli := aibot.NewWSClient(aibot.WSClientOptions{
		BotID: c.AppID, Secret: c.Secret,
		MaxReconnectAttempts: -1, MaxAuthFailureAttempts: -1,
	})
	cli.OnError(func(err error) { log.Printf("[im-stream] wecom channel=%s error: %v", c.ID, err) })
	cli.OnMessageText(func(frame *aibot.WsFrame) {
		var msg aibot.TextMessage
		if err := aibot.ParseMessageBody(frame, &msg); err != nil {
			log.Printf("[im-stream] wecom parse channel=%s: %v", c.ID, err)
			return
		}
		content := strings.TrimSpace(msg.Text.Content)
		if !validStreamText(content) {
			return
		}
		sender := msg.From.UserID
		if sender == "" {
			sender = "wecom-stream-user"
		}
		conv := msg.ChatID
		if conv == "" {
			conv = sender
		}
		msgID := msg.MsgID
		if msgID == "" {
			if reqID := aibot.GetReqID(frame); reqID != "" {
				msgID = reqID
			} else {
				msgID = fmt.Sprintf("wecom-stream-%d", time.Now().UnixNano())
			}
		}
		if err := ingest(ChannelInboundInput{
			ExternalConversationID: conv, ExternalMessageID: msgID,
			SenderID: sender, SenderName: "企微用户", Content: content,
		}); err != nil {
			log.Printf("[im-stream] wecom ingest channel=%s msg=%s: %v", c.ID, msgID, err)
		}
	})
	cli.Connect()
	<-ctx.Done()
	cli.Disconnect()
	return nil
}
