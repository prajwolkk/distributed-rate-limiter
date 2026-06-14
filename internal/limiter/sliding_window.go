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

// RateLimitResult wraps execution signals required for dynamic header rendering
type RateLimitResult struct {
	Allowed   bool
	Remaining int
	ResetTTL  int
}

// Allow atomically determines if an identity should be rate-limited within a sliding window.
func (l *Limiter) Allow(ctx context.Context, identifier string, limit int, window time.Duration) (RateLimitResult, error) {
	now := time.Now()
	nowMs := now.UnixNano() / int64(time.Millisecond)
	clearBeforeMs := nowMs - (window.Milliseconds())

	keys := []string{identifier}
	args := []interface{}{
		nowMs,
		clearBeforeMs,
		int(window.Seconds()),
		limit,
	}

	// Execute the Lua script atomically on the Redis server instance
	result, err := l.script.Run(ctx, l.rdb, keys, args...).Result()
	if err != nil {
		return RateLimitResult{}, err
	}

	// Cast the Redis response into a generic interface slice
	slice, ok := result.([]interface{})
	if !ok || len(slice) < 3 {
		return RateLimitResult{Allowed: false, Remaining: 0, ResetTTL: 0}, nil
	}

	return RateLimitResult{
		Allowed:   slice[0].(int64) == 1,
		Remaining: int(slice[1].(int64)),
		ResetTTL:  int(slice[2].(int64)),
	}, nil
}