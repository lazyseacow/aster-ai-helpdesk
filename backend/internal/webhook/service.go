package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"

	"aster-ai-helpdesk/internal/platform/database"
)

type Service struct {
	repo         *Repository
	allowPrivate bool
	client       *http.Client
	interval     time.Duration
}

func NewService(repo *Repository, allowPrivate bool, interval time.Duration) *Service {
	if interval <= 0 {
		interval = 3 * time.Second
	}
	return &Service{repo: repo, allowPrivate: allowPrivate, interval: interval, client: NewSafeHTTPClient(allowPrivate, 10*time.Second)}
}

// NewSafeHTTPClient builds the outbound client used by Webhook and channel
// reply callbacks: no redirects, bounded timeout, optional private-address
// blocking at dial time (so DNS rebinding cannot bypass validation).
func NewSafeHTTPClient(allowPrivate bool, timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}
	dialer.Control = func(network, address string, _ syscall.RawConn) error {
		if allowPrivate {
			return nil
		}
		host, _, err := net.SplitHostPort(address)
		if err != nil {
			return err
		}
		ip := net.ParseIP(host)
		if ip == nil || blockedIP(ip) {
			return fmt.Errorf("webhook target resolves to a private or unsafe address")
		}
		return nil
	}
	transport := &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 5 * time.Second}
	return &http.Client{
		Timeout: timeout, Transport: transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func blockedIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast()
}

func validateURL(raw string, allowPrivate bool) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return fmt.Errorf("Webhook 地址应为不含凭证的 http(s) URL")
	}
	if !allowPrivate {
		if ip := net.ParseIP(u.Hostname()); ip != nil && blockedIP(ip) {
			return fmt.Errorf("Webhook 地址不能指向内网、回环或链路本地地址")
		}
		if strings.EqualFold(u.Hostname(), "localhost") {
			return fmt.Errorf("Webhook 地址不能指向 localhost")
		}
	}
	return nil
}

func ValidateTargetURL(raw string, allowPrivate bool) error { return validateURL(raw, allowPrivate) }

func (s *Service) Create(ctx context.Context, actor string, in Input) (*CreatedWebhook, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.URL = strings.TrimSpace(in.URL)
	if len([]rune(in.Name)) < 1 || len([]rune(in.Name)) > 80 {
		return nil, fmt.Errorf("Webhook 名称长度需为 1–80 个字符")
	}
	if err := validateURL(in.URL, s.allowPrivate); err != nil {
		return nil, err
	}
	events := uniqueEvents(in.Events)
	if !ValidEvents(events) {
		return nil, fmt.Errorf("至少选择一个有效事件：%s", strings.Join(SupportedEvents, ", "))
	}
	active := true
	if in.IsActive != nil {
		active = *in.IsActive
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return nil, err
	}
	secret := "whsec_" + hex.EncodeToString(raw[:])
	hook, err := s.repo.Create(ctx, Webhook{Name: in.Name, URL: in.URL, Secret: secret, Events: events, IsActive: active, CreatedBy: actor})
	if err != nil {
		return nil, err
	}
	return &CreatedWebhook{Webhook: hook, SigningSecret: secret}, nil
}

func uniqueEvents(events []string) []string {
	out := make([]string, 0, len(events))
	seen := map[string]bool{}
	for _, e := range events {
		if !seen[e] {
			seen[e] = true
			out = append(out, e)
		}
	}
	return out
}

func Sign(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "%d.", timestamp)
	_, _ = mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func (s *Service) Enqueue(ctx context.Context, eventType string, payload map[string]any) error {
	return s.repo.Enqueue(ctx, eventType, payload)
}

func (s *Service) QueueStats(ctx context.Context) (QueueStats, error) {
	return s.repo.QueueStats(ctx)
}

// ProcessDue delivers up to limit due events. Each delivery is signed over
// "<unix_timestamp>.<raw_body>", so receivers can verify integrity and replay
// freshness without any shared API credentials.
func (s *Service) ProcessDue(ctx context.Context, limit int) (int, error) {
	items, err := s.repo.ClaimDue(ctx, limit, 2*time.Minute)
	if err != nil {
		return 0, err
	}
	delivered := 0
	for _, d := range items {
		if !d.IsActive {
			_ = s.repo.MarkFailedAttempt(ctx, d.ID, d.Attempts+1, 0, "webhook is inactive", time.Now().Add(time.Hour), true)
			continue
		}
		body, err := json.Marshal(d.Payload)
		if err != nil {
			continue
		}
		ts := time.Now().Unix()
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.WebhookURL, bytes.NewReader(body))
		if err == nil {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("User-Agent", "Aster-Webhook/1.0")
			req.Header.Set("X-Aster-Event", d.EventType)
			req.Header.Set("X-Aster-Delivery", d.EventID)
			req.Header.Set("X-Aster-Timestamp", strconv.FormatInt(ts, 10))
			req.Header.Set("X-Aster-Signature", Sign(d.WebhookSecret, ts, body))
		}
		attempts := d.Attempts + 1
		status := 0
		if err == nil {
			resp, reqErr := s.client.Do(req)
			if reqErr != nil {
				err = reqErr
			} else {
				status = resp.StatusCode
				_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
				resp.Body.Close()
				if status < 200 || status >= 300 {
					err = fmt.Errorf("webhook target returned %d", status)
				}
			}
		}
		if err == nil {
			if e := s.repo.MarkDelivered(ctx, d.ID, attempts, status); e != nil {
				return delivered, e
			}
			delivered++
			continue
		}
		backoff := time.Duration(1<<minInt(attempts-1, 5)) * time.Second
		if e := s.repo.MarkFailedAttempt(ctx, d.ID, attempts, status, err.Error(), time.Now().Add(backoff), attempts >= 5); e != nil {
			return delivered, e
		}
	}
	return delivered, nil
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// Start runs the delivery worker until ctx is cancelled.
func (s *Service) Start(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(s.interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				workspaces, err := s.repo.db.WorkspaceIDs(ctx)
				if err != nil {
					log.Printf("[webhook] list workspaces: %v", err)
					continue
				}
				for _, wsID := range workspaces {
					wctx := database.WithWorkspace(ctx, wsID)
					if _, err := s.ProcessDue(wctx, 20); err != nil {
						log.Printf("[webhook] ws=%s worker error: %v", wsID, err)
					}
				}
			}
		}
	}()
}
