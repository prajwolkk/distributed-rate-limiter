package main

import (
	"context"
	"log"
	"net/http"
	"time"

	"github.com/prajwolkk/distributed-rate-limiter/internal/limiter"
	"github.com/prajwolkk/distributed-rate-limiter/internal/middleware"

	"github.com/redis/go-redis/v9"
)

func main() {
	// 1. Initialize a background context for Redis network calls
	ctx := context.Background()

	// 2. Connect to your local Redis instance pool
	rdb := redis.NewClient(&redis.Options{
		Addr:     "localhost:6379", // Default local Redis port
		Password: "",               // No password for local development
		DB:       0,                // Default database allocation
	})

	// Run a quick ping check to make sure Redis is actually running
	if err := rdb.Ping(ctx).Err(); err != nil {
		log.Fatalf("Error: Could not connect to Redis: %v. Is Redis running?", err)
	}
	log.Println("Successfully connected to Redis RAM.")

	// 3. Create your rate limiter coordinator instance
	rateLimiter := limiter.NewLimiter(rdb)

	// 4. Create a mock target API endpoint (The "Inside Room")
	apiHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"message": "Success! You hit the protected API endpoint."}`))
	})

	// 5. Configure the rules and wrap the API with our Guard Middleware
	// Rule: Maximum of 5 requests every 10 seconds per user IP
	maxRequests := 5
	timeWindow := 10 * time.Second

	protectedRoutes := middleware.RateLimit(rateLimiter, maxRequests, timeWindow)(apiHandler)

	// 6. Bind the protected route to our API Gateway path
	http.Handle("/api/v1/resource", protectedRoutes)

	log.Println("API Gateway Server boot-up successful on http://localhost:8080")
	log.Println("Security rules applied: Max 5 requests per 10 seconds.")

	// Start the server and listen on port 8080
	if err := http.ListenAndServe(":8080", nil); err != nil {
		log.Fatalf("Gateway server crashed: %v", err)
	}
}
