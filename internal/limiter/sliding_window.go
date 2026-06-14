package limiter

import (
	"context"
	_ "embed"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

//go:embed script.lua
var luaScript string

type Limiter struct {
	rdb    *redis.Client
	script *redis.Script

	// In-memory fallback structures for structural chaos resilience
	mu       sync.RWMutex
	fallback map[string][]time.Time
}

func NewLimiter(rdb *redis.Client) *Limiter {
	return &Limiter{
		rdb:      rdb,
		script:   redis.NewScript(luaScript),
		fallback: make(map[string][]time.Time),
	}
}

type RateLimitResult struct {
	Allowed   bool
	Remaining int
	ResetTTL  int
	Fallback  bool // Tells us if this decision was made locally
}

// Allow attempts to execute the distributed Redis Lua script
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

	result, err := l.script.Run(ctx, l.rdb, keys, args...).Result()
	if err != nil {
		// Return the error so our middleware layer knows to switch over to fallback mechanisms
		return RateLimitResult{}, err
	}

	slice, ok := result.([]interface{})
	if !ok || len(slice) < 3 {
		return RateLimitResult{Allowed: false, Remaining: 0, ResetTTL: 0, Fallback: false}, nil
	}

	return RateLimitResult{
		Allowed:   slice[0].(int64) == 1,
		Remaining: int(slice[1].(int64)),
		ResetTTL:  int(slice[2].(int64)),
		Fallback:  false,
	}, nil
}

// AllowLocal executes a thread-safe sliding window computation inside pure local server memory
func (l *Limiter) AllowLocal(identifier string, limit int, window time.Duration) RateLimitResult {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-window)

	// Fetch or initialize the slide log for this identifier
	timestamps := l.fallback[identifier]

	// Filter out values older than our strict cutoff window boundary
	var validTimestamps []time.Time
	for _, t := range timestamps {
		if t.After(cutoff) {
			validTimestamps = append(validTimestamps, t)
		}
	}

	allowed := false
	remaining := limit - len(validTimestamps)

	if len(validTimestamps) < limit {
		validTimestamps = append(validTimestamps, now)
		remaining--
		allowed = true
	}

	if remaining < 0 {
		remaining = 0
	}

	// Persist the updated sliding list back into memory map
	l.fallback[identifier] = validTimestamps

	// Calculate a static estimation of reset window duration
	resetTTL := int(window.Seconds())

return RateLimitResult{
		Allowed:   allowed,
		Remaining: remaining,
		ResetTTL:  resetTTL,
		Fallback:  true,
	}
}