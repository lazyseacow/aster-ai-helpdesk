// Package httpx contains transport helpers with no business semantics: JSON
// responses, request decoding and the mapping from shared application errors
// to the public HTTP error envelope.
package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"aster-ai-helpdesk/internal/platform/apperr"
)

type apiErrorBody struct {
	Error apiErrorDetail `json:"error"`
}

type apiErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v == nil {
		return
	}
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func WriteError(w http.ResponseWriter, status int, code, message string) {
	WriteJSON(w, status, apiErrorBody{Error: apiErrorDetail{Code: code, Message: message}})
}

func DecodeJSON(r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return &apperr.ValidationError{Msg: "请求体不能为空"}
		}
		return &apperr.ValidationError{Msg: "请求格式不正确"}
	}
	return nil
}

// WriteServiceError maps shared application errors to the stable public HTTP
// error envelope. Unknown errors are logged and rendered generically.
func WriteServiceError(w http.ResponseWriter, err error) {
	var ve *apperr.ValidationError
	var fe *apperr.ForbiddenError
	var rl *apperr.RateLimitError
	var busy *apperr.BusyError
	switch {
	case errors.As(err, &ve):
		WriteError(w, http.StatusBadRequest, "validation_error", ve.Msg)
	case errors.As(err, &fe):
		WriteError(w, http.StatusForbidden, "forbidden", fe.Error())
	case errors.As(err, &rl):
		w.Header().Set("Retry-After", strconv.Itoa(int(rl.RetryAfter.Seconds())+1))
		WriteError(w, http.StatusTooManyRequests, "rate_limited", rl.Error())
	case errors.As(err, &busy):
		WriteError(w, http.StatusConflict, "busy", busy.Error())
	case errors.Is(err, apperr.ErrNotFound):
		WriteError(w, http.StatusNotFound, "not_found", "记录不存在或已删除")
	case errors.Is(err, apperr.ErrConflict):
		WriteError(w, http.StatusConflict, "conflict", "当前状态不允许该操作")
	case errors.Is(err, apperr.ErrEmailTaken):
		WriteError(w, http.StatusConflict, "email_taken", "该邮箱已注册，请直接登录")
	case errors.Is(err, context.DeadlineExceeded):
		WriteError(w, http.StatusGatewayTimeout, "timeout", "处理超时，请稍后重试")
	default:
		log.Printf("[error] %v", err)
		WriteError(w, http.StatusInternalServerError, "internal_error", "服务暂时不可用，请稍后重试")
	}
}

// QueryInt parses an optional bounded integer query parameter, returning the
// fallback when the value is absent, malformed or out of range.
func QueryInt(r *http.Request, key string, fallback, min, max int) int {
	raw := r.URL.Query().Get(key)
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < min || n > max {
		return fallback
	}
	return n
}

func ValidUUID(s string) bool {
	_, err := uuid.Parse(s)
	return err == nil
}

func ContextWithTimeout(r *http.Request, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), d)
}
