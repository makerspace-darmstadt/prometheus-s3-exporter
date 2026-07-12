// Package config loads and validates the exporter's runtime configuration from
// environment variables.
package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// Config holds all runtime configuration for the exporter.
type Config struct {
	Endpoint   string        // S3 endpoint URL, e.g. https://fsn1.your-objectstorage.com
	AccessKey  string        // AWS_ACCESS_KEY_ID
	SecretKey  string        // AWS_SECRET_ACCESS_KEY
	Region     string        // AWS_REGION (Hetzner accepts any, e.g. "fsn1")
	ListenAddr string        // address the HTTP server binds to
	Timeout    time.Duration // per-bucket HEAD request timeout
}

// Load reads configuration from environment variables and validates it.
func Load() (*Config, error) {
	cfg := &Config{
		Endpoint:   os.Getenv("S3_ENDPOINT"),
		AccessKey:  os.Getenv("AWS_ACCESS_KEY_ID"),
		SecretKey:  os.Getenv("AWS_SECRET_ACCESS_KEY"),
		Region:     getenvDefault("AWS_REGION", "us-east-1"),
		ListenAddr: getenvDefault("LISTEN_ADDRESS", ":8080"),
		Timeout:    getenvDuration("SCRAPE_TIMEOUT", 10*time.Second),
	}

	var missing []string
	if cfg.Endpoint == "" {
		missing = append(missing, "S3_ENDPOINT")
	}
	if cfg.AccessKey == "" {
		missing = append(missing, "AWS_ACCESS_KEY_ID")
	}
	if cfg.SecretKey == "" {
		missing = append(missing, "AWS_SECRET_ACCESS_KEY")
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("missing required configuration: %s", strings.Join(missing, ", "))
	}

	return cfg, nil
}

func getenvDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func getenvDuration(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return fallback
	}
	return d
}
