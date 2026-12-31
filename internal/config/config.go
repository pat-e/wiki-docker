package config

import (
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port           string
	DatabaseURL    string
	DataDir        string
	AppURL         string
	MaxUploadBytes int64
	SessionDays    int
	SecureCookies  string // "auto", "true", "false"
	TrustedProxies bool
}

func Load() Config {
	port := envOr("PORT", "8080")
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		host := envOr("DB_HOST", "postgres")
		dbPort := envOr("DB_PORT", "5432")
		user := envOr("DB_USER", "wiki")
		pass := os.Getenv("DB_PASSWORD")
		name := envOr("DB_NAME", "wiki")
		sslMode := envOr("DB_SSLMODE", "disable")
		u := &url.URL{
			Scheme:   "postgres",
			User:     url.UserPassword(user, pass),
			Host:     net.JoinHostPort(host, dbPort),
			Path:     "/" + name,
			RawQuery: url.Values{"sslmode": {sslMode}}.Encode(),
		}
		dbURL = u.String()
	}

	maxUploadMB := envInt("MAX_UPLOAD_MB", 50)
	sessionDays := envInt("SESSION_DAYS", 30)

	return Config{
		Port:           port,
		DatabaseURL:    dbURL,
		DataDir:        envOr("DATA_DIR", "/data"),
		AppURL:         strings.TrimRight(os.Getenv("APP_URL"), "/"),
		MaxUploadBytes: int64(maxUploadMB) * 1024 * 1024,
		SessionDays:    sessionDays,
		SecureCookies:  strings.ToLower(envOr("SECURE_COOKIES", "auto")),
		TrustedProxies: envBool("TRUSTED_PROXIES", true),
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			return n
		}
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	if v := strings.ToLower(os.Getenv(key)); v != "" {
		return v == "1" || v == "true" || v == "yes"
	}
	return fallback
}
