package config

import (
	"os"
	"strconv"
)

type Config struct {
	Port                    int
	HeartbeatSeconds        int
	RedisURL                string
	RequesterAPIKey         string
	RequesterJWTSecret      string
	AuthChallengeTTLSeconds int
	AuthTokenTTLSeconds     int
	WalletDomain            string
	WalletURI               string
	NodeJWTSecret           string
	SQLitePath              string
}

func Load() Config {
	cfg := Config{
		Port:                    3000,
		HeartbeatSeconds:        10,
		RedisURL:                os.Getenv("REDIS_URL"),
		RequesterAPIKey:         getenvDefault("REQUESTER_API_KEY", "dev-api-key"),
		RequesterJWTSecret:      getenvDefault("REQUESTER_JWT_SECRET", "dev-requester-jwt-secret"),
		AuthChallengeTTLSeconds: 300,
		AuthTokenTTLSeconds:     86400,
		WalletDomain:            getenvDefault("WALLET_AUTH_DOMAIN", "localhost"),
		WalletURI:               getenvDefault("WALLET_AUTH_URI", "http://localhost"),
		NodeJWTSecret:           os.Getenv("NODE_JWT_SECRET"),
		SQLitePath:              getenvDefault("SQLITE_PATH", "./data/coordinator.db"),
	}

	if v := os.Getenv("PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.Port = n
		}
	}
	if v := os.Getenv("HEARTBEAT_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.HeartbeatSeconds = n
		}
	}
	if v := os.Getenv("AUTH_CHALLENGE_TTL_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.AuthChallengeTTLSeconds = n
		}
	}
	if v := os.Getenv("AUTH_TOKEN_TTL_SECONDS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.AuthTokenTTLSeconds = n
		}
	}

	return cfg
}

func getenvDefault(key, fallback string) string {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	return v
}
