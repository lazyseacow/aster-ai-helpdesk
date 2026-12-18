package knowledge

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"
)

var (
	htmlTitleRe    = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	htmlDropRe     = regexp.MustCompile(`(?is)<(script|style|noscript|svg|template)[^>]*>.*?</(script|style|noscript|svg|template)>`)
	htmlBreakRe    = regexp.MustCompile(`(?i)</?(p|div|br|li|ul|ol|tr|td|th|table|section|article|header|footer|h[1-6]|pre|blockquote)[^>]*>`)
	htmlCommentRe  = regexp.MustCompile(`(?s)<!--.*?-->`)
	htmlTagRe      = regexp.MustCompile(`(?s)<[^>]+>`)
	multiNewlineRe = regexp.MustCompile(`\n{3,}`)
)

func safeDocumentURL(raw string, allowPrivate bool) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return nil, fmt.Errorf("网页来源必须是http(s) URL且不能包含凭证")
	}
	if !allowPrivate {
		if ip := net.ParseIP(u.Hostname()); ip != nil && blockedDocumentIP(ip) {
			return nil, fmt.Errorf("网页来源不能指向内网、回环或链路本地地址")
		}
		if strings.EqualFold(u.Hostname(), "localhost") {
			return nil, fmt.Errorf("网页来源不能指向 localhost")
		}
	}
	return u, nil
}

func blockedDocumentIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsUnspecified() || ip.IsMulticast()
}

func newDocumentHTTPClient(allowPrivate bool) *http.Client {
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
		if ip == nil || blockedDocumentIP(ip) {
			return errors.New("source target resolves to a private or unsafe address")
		}
		return nil
	}
	return &http.Client{
		Timeout: 12 * time.Second,
		Transport: &http.Transport{
			DialContext:           dialer.DialContext,
			TLSHandshakeTimeout:   5 * time.Second,
			ResponseHeaderTimeout: 8 * time.Second,
		},
		// Redirects can bypass the initial literal-IP check; require an explicit
		// operator-provided URL instead of following them.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

func fetchDocumentSource(ctx context.Context, rawURL string, allowPrivate bool) (string, string, error) {
	u, err := safeDocumentURL(rawURL, allowPrivate)
	if err != nil {
		return "", "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", "Aster-Knowledge-Source/1.0")
	req.Header.Set("Accept", "text/html,text/plain,text/markdown,application/xhtml+xml;q=0.9,*/*;q=0.1")
	resp, err := newDocumentHTTPClient(allowPrivate).Do(req)
	if err != nil {
		return "", "", fmt.Errorf("抓取网页来源失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("抓取网页来源失败: HTTP %d", resp.StatusCode)
	}
	ct, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if ct != "text/html" && ct != "text/plain" && ct != "text/markdown" && ct != "application/xhtml+xml" && ct != "" {
		return "", "", fmt.Errorf("网页来源类型 %q 不支持，请粘贴文本", ct)
	}
	const maxBytes = 2 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return "", "", fmt.Errorf("读取网页来源失败: %w", err)
	}
	if len(raw) > maxBytes {
		return "", "", fmt.Errorf("网页来源超过 2 MiB 上限")
	}
	body := string(raw)
	title := ""
	if ct == "text/html" || ct == "application/xhtml+xml" || strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "html") {
		if m := htmlTitleRe.FindStringSubmatch(body); m != nil {
			title = strings.TrimSpace(html.UnescapeString(htmlTagRe.ReplaceAllString(m[1], "")))
		}
		body = extractHTMLText(body)
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return "", "", fmt.Errorf("网页来源未提取到可用文本（可能是纯 JavaScript 页面）")
	}
	return title, body, nil
}

func extractHTMLText(raw string) string {
	text := htmlCommentRe.ReplaceAllString(raw, " ")
	text = htmlDropRe.ReplaceAllString(text, " ")
	text = htmlBreakRe.ReplaceAllString(text, "\n")
	text = htmlTagRe.ReplaceAllString(text, " ")
	text = html.UnescapeString(text)
	lines := strings.Split(text, "\n")
	clean := make([]string, 0, len(lines))
	for _, line := range lines {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			if len(clean) > 0 && clean[len(clean)-1] != "" {
				clean = append(clean, "")
			}
			continue
		}
		clean = append(clean, strings.Join(fields, " "))
	}
	text = strings.Join(clean, "\n")
	return strings.TrimSpace(multiNewlineRe.ReplaceAllString(text, "\n\n"))
}
