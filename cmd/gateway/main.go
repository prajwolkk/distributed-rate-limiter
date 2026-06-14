package main

import (
	"context"
	"log"
	"net/http"

	"github.com/prajwolkk/distributed-rate-limiter/internal/config"
	"github.com/prajwolkk/distributed-rate-limiter/internal/limiter"
	"github.com/prajwolkk/distributed-rate-limiter/internal/middleware"

	"github.com/redis/go-redis/v9"
)

func main() {
	ctx := context.Background()

	// 1. Load default system configuration mapping
	cfg := config.LoadDefaultConfig()

	// 2. Connect to your local Redis instance pool
	rdb := redis.NewClient(&redis.Options{
		Addr: "localhost:6379", // Default local Redis port
	})

	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("Error: Could not connect to Redis: %v. Is Redis running?", err)
	}
	log.Println("Successfully connected to Redis RAM.")

	// 3. Create your rate limiter coordinator instance
	rateLimiter := limiter.NewLimiter(rdb)

	// 4. Create a mock target API endpoint
	apiHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"message": "Success! You hit the protected API endpoint."}`))
	})

	// 5. Inject configuration map to dynamically resolve tenant boundaries
	// FIXED HERE: We now pass (rateLimiter, cfg) instead of raw maxRequests/timeWindow
	protectedRoutes := middleware.RateLimit(rateLimiter, cfg)(apiHandler)

	// 6. Bind the protected route to our API Gateway path
	http.Handle("/api/v1/resource", protectedRoutes)

	log.Printf("API Gateway Server boot-up successful on http://localhost%s", cfg.Port)
	log.Println("Multi-tenant engine active. Rules configured for: anonymous, premium.")

	if err := http.ListenAndServe(cfg.Port, nil); err != nil {
		log.Fatalf("Gateway server crashed: %v", err)
	}
}