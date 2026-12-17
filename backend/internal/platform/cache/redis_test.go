package cache

import (
	"context"
	"testing"
	"time"
)

// A Redis outage must fail open: callers get a usable no-op lock plus the
// error, so chat requests are not rejected as "busy".
func TestAcquireLockFailsOpenWhenRedisUnavailable(t *testing.T) {
	c := New("127.0.0.1:1", "", 0)
	defer c.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()

	lock, ok, err := c.AcquireLock(ctx, "aster:test:lock", 5*time.Second)
	if err == nil {
		t.Fatalf("expected an error from an unreachable redis")
	}
	if !ok {
		t.Fatalf("expected fail-open grant (ok=true) when redis is unavailable")
	}
	if lock == nil {
		t.Fatalf("expected a non-nil no-op lock")
	}
	lock.Release(context.Background()) // safe no-op
}
