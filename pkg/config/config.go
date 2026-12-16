package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// GetEnv returns the environment variable value or a fallback default.
func GetEnv(key, fallback string) string {
	if val, ok := os.LookupEnv(key); ok && val != "" {
		return val
	}
	return fallback
}

// MustGetEnv returns the environment variable value or panics if missing.
func MustGetEnv(key string) string {
	val, ok := os.LookupEnv(key)
	if !ok || val == "" {
		panic(fmt.Sprintf("missing required environment variable: %s", key))
	}
	return val
}

// GetEnvInt parses an integer environment variable or returns fallback.
func GetEnvInt(key string, fallback int) int {
	val, ok := os.LookupEnv(key)
	if !ok || val == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(val)
	if err != nil {
		return fallback
	}
	return parsed
}

// GetEnvDuration parses a duration environment variable (e.g. "15m", "30s") or returns fallback.
func GetEnvDuration(key string, fallback time.Duration) time.Duration {
	val, ok := os.LookupEnv(key)
	if !ok || val == "" {
		return fallback
	}
	parsed, err := time.ParseDuration(val)
	if err != nil {
		return fallback
	}
	return parsed
}
