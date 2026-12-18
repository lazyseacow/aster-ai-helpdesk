package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"

	"aster-ai-helpdesk/internal/platform/database"
)

// Cache wraps Redis and provides the small set of primitives the app needs:
// JSON caching, distributed locks, rate limiting and lightweight presence.
type Cache struct {
	rdb *redis.Client
}

func New(addr, password string, db int) *Cache {
	rdb := redis.NewClient(&redis.Options{
		Addr:         addr,
		Password:     password,
		DB:           db,
		DialTimeout:  2 * time.Second,
		ReadTimeout:  2 * time.Second,
		WriteTimeout: 2 * time.Second,
	})
	return &Cache{rdb: rdb}
}

func (c *Cache) Close() error {
	if c == nil || c.rdb == nil {
		return nil
	}
	return c.rdb.Close()
}

// Client exposes the underlying Redis client for features that need Pub/Sub
// (cross-instance realtime fan-out). Returns nil when Redis is not configured.
func (c *Cache) Client() *redis.Client {
	if c == nil {
		return nil
	}
	return c.rdb
}

func (c *Cache) Ping(ctx context.Context) error {
	if c == nil || c.rdb == nil {
		return errors.New("redis not configured")
	}
	return c.rdb.Ping(ctx).Err()
}

func (c *Cache) GetJSON(ctx context.Context, key string, dest any) (bool, error) {
	if c == nil || c.rdb == nil {
		return false, nil
	}
	raw, err := c.rdb.Get(ctx, key).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return false, nil
		}
		return false, err
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return false, err
	}
	return true, nil
}

func (c *Cache) SetJSON(ctx context.Context, key string, value any, ttl time.Duration) error {
	if c == nil || c.rdb == nil {
		return nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return c.rdb.Set(ctx, key, raw, ttl).Err()
}

func (c *Cache) Del(ctx context.Context, keys ...string) error {
	if c == nil || c.rdb == nil || len(keys) == 0 {
		return nil
	}
	return c.rdb.Del(ctx, keys...).Err()
}

// Lock is a Redis-backed mutex that keeps concurrent requests for the same
// conversation from generating overlapping replies.
type Lock struct {
	cache *Cache
	key   string
	token string
}

func (c *Cache) AcquireLock(ctx context.Context, key string, ttl time.Duration) (*Lock, bool, error) {
	if c == nil || c.rdb == nil {
		return &Lock{}, true, nil
	}
	token := uuid.NewString()
	ok, err := c.rdb.SetNX(ctx, key, token, ttl).Result()
	if err != nil {
		// Redis unavailable: report the error but treat the lock as a no-op
		// grant so callers fail open instead of rejecting the request as busy.
		return &Lock{}, true, err
	}
	if !ok {
		return nil, false, nil
	}
	return &Lock{cache: c, key: key, token: token}, true, nil
}

// Renew extends the lock TTL only while the caller still owns the token. It
// returns false when the lock was lost or Redis is unreachable.
func (l *Lock) Renew(ctx context.Context, ttl time.Duration) bool {
	if l == nil || l.cache == nil || l.cache.rdb == nil || l.token == "" {
		return true
	}
	script := redis.NewScript(`
		if redis.call('GET', KEYS[1]) == ARGV[1] then
			return redis.call('PEXPIRE', KEYS[1], ARGV[2])
		end
		return 0`)
	n, err := script.Run(ctx, l.cache.rdb, []string{l.key}, l.token, ttl.Milliseconds()).Int64()
	return err == nil && n == 1
}

func (l *Lock) Release(ctx context.Context) {
	if l == nil || l.cache == nil || l.cache.rdb == nil || l.token == "" {
		return
	}
	script := redis.NewScript(`
		if redis.call('GET', KEYS[1]) == ARGV[1] then
			return redis.call('DEL', KEYS[1])
		end
		return 0`)
	_ = script.Run(ctx, l.cache.rdb, []string{l.key}, l.token).Err()
}

// RateLimit increments a fixed-window counter and reports whether the request
// is allowed, how many requests remain and when the window resets.
func (c *Cache) RateLimit(ctx context.Context, key string, limit int, window time.Duration) (allowed bool, remaining int, retryAfter time.Duration, err error) {
	if c == nil || c.rdb == nil {
		return true, limit, 0, nil
	}
	seconds := int(window.Seconds())
	if seconds < 1 {
		seconds = 1
	}
	script := redis.NewScript(`
		local current = redis.call('INCR', KEYS[1])
		if current == 1 then
			redis.call('EXPIRE', KEYS[1], ARGV[1])
		end
		local ttl = redis.call('TTL', KEYS[1])
		return {current, ttl}`)
	res, err := script.Run(ctx, c.rdb, []string{key}, seconds).Int64Slice()
	if err != nil {
		return true, limit, 0, err
	}
	if len(res) != 2 {
		return true, limit, 0, fmt.Errorf("unexpected rate limit response")
	}
	current, ttl := int(res[0]), time.Duration(res[1])*time.Second
	if ttl < 0 {
		ttl = window
	}
	remaining = limit - current
	if remaining < 0 {
		remaining = 0
	}
	return current <= limit, remaining, ttl, nil
}

// PresenceHeartbeat records that a conversation is actively polling for updates.
func (c *Cache) PresenceHeartbeat(ctx context.Context, conversationID string) {
	if c == nil || c.rdb == nil {
		return
	}
	_ = c.rdb.ZAdd(ctx, presenceKey(ctx), redis.Z{Score: float64(time.Now().Unix()), Member: conversationID}).Err()
	_ = c.rdb.Expire(ctx, presenceKey(ctx), 24*time.Hour).Err()
}

func (c *Cache) PresenceRemove(ctx context.Context, conversationID string) {
	if c == nil || c.rdb == nil {
		return
	}
	_ = c.rdb.ZRem(ctx, presenceKey(ctx), conversationID).Err()
}

func (c *Cache) OnlineConversationCount(ctx context.Context, within time.Duration) (int, error) {
	if c == nil || c.rdb == nil {
		return 0, nil
	}
	cutoff := time.Now().Add(-within).Unix()
	n, err := c.rdb.ZCount(ctx, presenceKey(ctx), fmt.Sprintf("(%d", cutoff), "+inf").Result()
	return int(n), err
}

func presenceKey(ctx context.Context) string {
	ws := database.WorkspaceID(ctx)
	if ws == "" {
		ws = database.DefaultWorkspaceID
	}
	return "aster:presence:" + ws + ":conversations"
}
