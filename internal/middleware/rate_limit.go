package middleware

import (
	"net" // <-- ADD THIS IMPORT
	"net/http"
	"time"

	"github.com/prajwolkk/distributed-rate-limiter/internal/limiter"
)

// RateLimit creates an HTTP middleware that intercepts requests and enforces limits.
func RateLimit(limitObj *limiter.Limiter, maxRequests int, window time.Duration) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// 1. Extract the user's identity and strip the ephemeral port
			ip, _, err := net.SplitHostPort(r.RemoteAddr)
			if err != nil {
				// Fallback if the string formatting is unexpected
				ip = r.RemoteAddr
			}

			// 2. Drive over to our sliding_window.go coordinator
			allowed, err := limitObj.Allow(r.Context(), ip, maxRequests, window)
			if err != nil {
				// Fail-safe: if Redis goes down, we throw a 500 server error
				http.Error(w, "Internal Server Error", http.StatusInternalServerError)
				return
			}

			// 3. Handle the true (1) or false (0) decision!
			if !allowed {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusTooManyRequests)
				w.Write([]byte(`{"error": "Too many requests. Please slow down."}`))
				return // STOP HERE! Slams the door closed.
			}

			// SCENARIO A: Redis returned 1 (Approved!)
			next.ServeHTTP(w, r)
		})
	}
}