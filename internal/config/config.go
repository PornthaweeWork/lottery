// Package config loads application settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds every runtime setting of the service.
type Config struct {
	HTTPAddr            string
	GRPCAddr            string
	MongoURI            string
	MongoDatabase       string
	MongoConnectTimeout time.Duration
	JWTSecret           string
	JWTIssuer           string
	JWTTTL              time.Duration
	BcryptCost          int
	UserCountInterval   time.Duration
	ShutdownTimeout     time.Duration
	LogLevel            string
}

// Load reads the configuration from environment variables, applying
// defaults for everything except JWT_SECRET, which is mandatory.
func Load() (Config, error) {
	var errs []error

	cfg := Config{
		HTTPAddr:      getString("HTTP_ADDR", ":8080"),
		GRPCAddr:      getString("GRPC_ADDR", ":9090"),
		MongoURI:      getString("MONGO_URI", "mongodb://localhost:27017"),
		MongoDatabase: getString("MONGO_DATABASE", "user_management"),
		JWTSecret:     os.Getenv("JWT_SECRET"),
		JWTIssuer:     getString("JWT_ISSUER", "user-management-api"),
		LogLevel:      getString("LOG_LEVEL", "info"),
	}
	cfg.MongoConnectTimeout = getDuration("MONGO_CONNECT_TIMEOUT", 10*time.Second, &errs)
	cfg.JWTTTL = getDuration("JWT_TTL", time.Hour, &errs)
	cfg.UserCountInterval = getDuration("USER_COUNT_INTERVAL", 10*time.Second, &errs)
	cfg.ShutdownTimeout = getDuration("SHUTDOWN_TIMEOUT", 15*time.Second, &errs)
	cfg.BcryptCost = getInt("BCRYPT_COST", 12, &errs)

	if cfg.JWTSecret == "" {
		errs = append(errs, errors.New("JWT_SECRET is required"))
	}
	return cfg, errors.Join(errs...)
}

func getString(key, fallback string) string {
	if value, ok := os.LookupEnv(key); ok && value != "" {
		return value
	}
	return fallback
}

func getDuration(key string, fallback time.Duration, errs *[]error) time.Duration {
	raw, ok := os.LookupEnv(key)
	if !ok || raw == "" {
		return fallback
	}
	value, err := time.ParseDuration(raw)
	if err != nil || value <= 0 {
		*errs = append(*errs, fmt.Errorf("%s must be a positive duration such as 30s or 1h", key))
		return fallback
	}
	return value
}

func getInt(key string, fallback int, errs *[]error) int {
	raw, ok := os.LookupEnv(key)
	if !ok || raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		*errs = append(*errs, fmt.Errorf("%s must be an integer", key))
		return fallback
	}
	return value
}
