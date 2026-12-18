package httpx

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"aster-ai-helpdesk/internal/platform/apperr"
)

type errorEnvelope struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func TestWriteServiceErrorMapping(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		wantMsg    string
		wantRetry  string
	}{
		{"validation", &apperr.ValidationError{Msg: "参数不合法"}, http.StatusBadRequest, "validation_error", "参数不合法", ""},
		{"forbidden", &apperr.ForbiddenError{}, http.StatusForbidden, "forbidden", "无权访问该会话", ""},
		{"rate limit", &apperr.RateLimitError{RetryAfter: 1500 * time.Millisecond}, http.StatusTooManyRequests, "rate_limited", "请求过于频繁，请在 2 秒后重试", "2"},
		{"busy", &apperr.BusyError{}, http.StatusConflict, "busy", "上一条消息仍在处理中，请稍候", ""},
		{"not found", apperr.ErrNotFound, http.StatusNotFound, "not_found", "记录不存在或已删除", ""},
		{"conflict", apperr.ErrConflict, http.StatusConflict, "conflict", "当前状态不允许该操作", ""},
		{"email taken", apperr.ErrEmailTaken, http.StatusConflict, "email_taken", "该邮箱已注册，请直接登录", ""},
		{"deadline", context.DeadlineExceeded, http.StatusGatewayTimeout, "timeout", "处理超时，请稍后重试", ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			WriteServiceError(rec, tc.err)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
				t.Fatalf("Content-Type = %q", got)
			}
			if got := rec.Header().Get("Cache-Control"); got != "no-store" {
				t.Fatalf("Cache-Control = %q", got)
			}
			if tc.wantRetry != "" && rec.Header().Get("Retry-After") != tc.wantRetry {
				t.Fatalf("Retry-After = %q, want %q", rec.Header().Get("Retry-After"), tc.wantRetry)
			}
			var body errorEnvelope
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode response: %v; body=%s", err, rec.Body.String())
			}
			if body.Error.Code != tc.wantCode || body.Error.Message != tc.wantMsg {
				t.Fatalf("error = %+v, want code=%q message=%q", body.Error, tc.wantCode, tc.wantMsg)
			}
		})
	}
}

func TestWriteServiceErrorHidesUnknownError(t *testing.T) {
	var logs bytes.Buffer
	oldWriter := log.Writer()
	log.SetOutput(&logs)
	defer log.SetOutput(oldWriter)

	rec := httptest.NewRecorder()
	WriteServiceError(rec, errors.New("database password leaked here"))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	var body errorEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Error.Code != "internal_error" || body.Error.Message != "服务暂时不可用，请稍后重试" {
		t.Fatalf("unexpected error body: %+v", body.Error)
	}
	if strings.Contains(rec.Body.String(), "password") {
		t.Fatalf("internal error details leaked to the response: %s", rec.Body.String())
	}
	if !strings.Contains(logs.String(), "database password leaked here") {
		t.Fatalf("internal error was not logged: %q", logs.String())
	}
}

func TestDecodeJSON(t *testing.T) {
	t.Run("valid", func(t *testing.T) {
		var dst struct {
			Name string `json:"name"`
		}
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"aster"}`))
		if err := DecodeJSON(req, &dst); err != nil {
			t.Fatalf("DecodeJSON returned error: %v", err)
		}
		if dst.Name != "aster" {
			t.Fatalf("name = %q, want aster", dst.Name)
		}
	})
	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{"empty", "", "请求体不能为空"},
		{"malformed", "{", "请求格式不正确"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var dst struct{}
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			err := DecodeJSON(req, &dst)
			var ve *apperr.ValidationError
			if !errors.As(err, &ve) || ve.Msg != tc.want {
				t.Fatalf("error = %v, want validation error %q", err, tc.want)
			}
		})
	}
}

func TestQueryInt(t *testing.T) {
	cases := []struct {
		url      string
		fallback int
		min      int
		max      int
		want     int
	}{
		{"/?days=14", 7, 1, 90, 14},
		{"/", 7, 1, 90, 7},
		{"/?days=abc", 7, 1, 90, 7},
		{"/?days=0", 7, 1, 90, 7},
		{"/?days=91", 7, 1, 90, 7},
		{"/?days=90", 7, 1, 90, 90},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(http.MethodGet, tc.url, nil)
		if got := QueryInt(req, "days", tc.fallback, tc.min, tc.max); got != tc.want {
			t.Errorf("QueryInt(%q) = %d, want %d", tc.url, got, tc.want)
		}
	}
}

func TestValidUUID(t *testing.T) {
	if !ValidUUID("123e4567-e89b-12d3-a456-426614174000") {
		t.Fatal("expected canonical UUID to be valid")
	}
	for _, raw := range []string{"", "not-a-uuid", "123e4567"} {
		if ValidUUID(raw) {
			t.Errorf("ValidUUID(%q) = true, want false", raw)
		}
	}
}
