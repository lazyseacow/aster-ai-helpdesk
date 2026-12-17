// Package apperr holds the error vocabulary shared by business modules and
// translated to HTTP responses by the transport boundary.
package apperr

import (
	"errors"
	"fmt"
	"time"
)

var (
	ErrNotFound   = errors.New("not found")
	ErrEmailTaken = errors.New("email already registered")
	ErrConflict   = errors.New("conflict")
)

type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

type RateLimitError struct{ RetryAfter time.Duration }

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("请求过于频繁，请在 %d 秒后重试", int(e.RetryAfter.Seconds())+1)
}

type BusyError struct{}

func (e *BusyError) Error() string { return "上一条消息仍在处理中，请稍候" }

type ForbiddenError struct{}

func (e *ForbiddenError) Error() string { return "无权访问该会话" }
