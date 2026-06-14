package config

import (
	"time"
)

// RateLimitRule holds the velocity window and maximum request capacity for a tier
type RateLimitRule struct {
	MaxRequests int           `json:"max_requests"`
	Window      time.Duration `json:"window"`
}

// Config maps our gateway operational settings and tier classifications
type Config struct {
	ProxyTarget string                   `json:"proxy_target"` // Where to stream clean traffic (e.g., "http://localhost:3000")
	Port        string                   `json:"port"`         // The gateway's active listening port
	Tiers       map[string]RateLimitRule `json:"tiers"`        // Mapping of identities to rules
}

// LoadDefaultConfig provides a dynamic fallback configuration structure.
// This design makes it incredibly easy to switch to a file loader (YAML/JSON) later!
func LoadDefaultConfig() *Config {
	return &Config{
		ProxyTarget: "http://localhost:3000", // The backend application mock address
		Port:        ":8080",
		Tiers: map[string]RateLimitRule{
			"anonymous": {
				MaxRequests: 5,
				Window:      10 * time.Second,
			},
			"premium": {
				MaxRequests: 100,
				Window:      60 * time.Second,
			},
		},
	}
}