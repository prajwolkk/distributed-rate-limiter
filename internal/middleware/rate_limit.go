package middleware

import (
	"net"
	"net/http"
	"strconv"

	"github.com/prajwolkk/distributed-rate-limiter/internal/config"
	"github.com/prajwolkk/distributed-rate-limiter/internal/limiter"
)

// RateLimit creates an HTTP middleware that intercepts requests and enforces dynamic configurations.
func RateLimit(limitObj *limiter.Limiter, cfg *config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// 1. Dynamic Tenant Selection: Extract Tier from header, fallback to anonymous
			tier := r.Header.Get("X-Tier")
			rule, exists := cfg.Tiers[tier]
			if !exists {
				tier = "anonymous"
				rule = cfg.Tiers["anonymous"]
			}

			// 2. Extract the user's identity and strip the ephemeral port
			ip, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				ip = r.RemoteAddr
			}
			
			// Partition the tracking keys in Redis based on Tier + IP
			redisKey := tier + ":" + ip

			// 3. Drive over to our sliding_window.go coordinator
			res, err := limitObj.Allow(r.Context(), redisKey, rule.MaxRequests, rule.Window)
			if err != nil {
				// Fail-safe: if Redis goes down, we throw a 500 server error
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				return
			}

			// 4. Inject standard FAANG operational screening headers
			w.Header().Set("X-RateLimit-Limit", strconv.Itoa(rule.MaxRequests))
			w.Header().Set("X-RateLimit-Remaining", strconv.Itoa(res.Remaining))
			w.Header().Set("X-RateLimit-Reset", strconv.Itoa(res.ResetTTL))

			// 5. Handle structural blocking if capacity exhausted
			if !res.Allowed {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				w.Write([]byte(`{"error": "Too many requests matching your consumption tier. Please slow down."}`))
				return 
			}

			// Approved! Forward to next handler
			next.ServeHTTP(w, r)
		})
	}
}