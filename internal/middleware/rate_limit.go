package middleware

import (
	"context"
	"log"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/prajwolkk/distributed-rate-limiter/internal/config"
	"github.com/prajwolkk/distributed-rate-limiter/internal/limiter"
)

func RateLimit(limitObj *limiter.Limiter, cfg *config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			tier := r.Header.Get("X-Tier")
			rule, exists := cfg.Tiers[tier]
			if !exists {
				tier = "anonymous"
				rule = cfg.Tiers["anonymous"]
			}

			ip, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				ip = r.RemoteAddr
			}
			redisKey := tier + ":" + ip

			// Create an isolated context with a strict 15ms execution budget
			redisCtx, cancel := context.WithTimeout(r.Context(), 15*time.Millisecond)
			defer cancel()

			// Evaluate metrics against the Redis instance pool
			res, err := limitObj.Allow(redisCtx, redisKey, rule.MaxRequests, rule.Window)
			
			if err != nil {
				// FAANG SIGNAL RECEIVED: Log failure and seamlessly drop down to local state engine
				log.Printf("WARN: Redis state layer failure detected: [%v]. Degrading to local memory loop.", err)
				
				// Fallback to local in-memory sliding window evaluation thread
				res = limitObj.AllowLocal(redisKey, rule.MaxRequests, rule.Window)
				
				// Tag the response so downstream clients or proxies see that we're degraded
				w.Header().Set("X-Limiter-Fallback", "true")
			}

			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(rule.MaxRequests))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(res.Remaining))
			w.Header().Set("X-RateLimit-Reset", strconv.Itoa(res.ResetTTL))

			if !res.Allowed {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				w.Write([]byte(`{"error": "Too many requests matching your consumption tier. Please slow down."}`))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}