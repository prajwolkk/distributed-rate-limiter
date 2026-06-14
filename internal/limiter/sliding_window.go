package limiter

import (
	"context"
	_ "embed"
	"time"

	"github.com/redis/go-redis/v9"
)

//go:embed script.lua
var luaScript string

// Limiter coordinates state changes with Redis using an optimized Lua evaluation engine.
type Limiter struct {
	rdb    *redis.Client
	script *redis.Script
}

// NewLimiter creates a thread-safe coordinator and pre-compiles the Lua engine into memory.
func NewLimiter(rdb *redis.Client) *Limiter {
	return &Limiter{
		rdb:    rdb,
		script: redis.NewScript(luaScript),
	}
}

// Allow atomically determines if an identity should be rate-limited within a sliding window.
func (l *Limiter) Allow(ctx context.Context, identifier string, limit int, window time.Duration) (bool, error) {
	now := time.Now()
	nowMs := now.UnixNano() / int64(time.Millisecond)
	clearBeforeMs := nowMs - (window.Milliseconds())

	// Execute the Lua script atomically on the Redis server instance
	keys := []string{identifier}
	args := []interface{}{
		nowMs,
		clearBeforeMs,
		int(window.Seconds()),
		limit,
	}

	result, err := l.script.Run(ctx, l.rdb, keys, args...).Int()
	if err != nil {
		return false, err
	}

	return result == 1, nil
}
