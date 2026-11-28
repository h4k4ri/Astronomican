package config

import (
	"os"
	"strconv"
)

type Config struct {
	AppEnv                   string
	HTTPHost                 string
	HTTPPort                 string
	TLSCertFile              string
	TLSKeyFile               string
	TLSHost                  string
	DatabaseURL              string
	EncryptionKey            string
	HTTPClientTimeoutSeconds int
	CORSAllowedOrigins       string
	CookieDomain             string
	CookieSameSite           string
	TrustedProxies           string
}

func Load() *Config {
	return &Config{
		AppEnv:                   getEnv("APP_ENV", "development"),
		HTTPHost:                 getEnv("HTTP_HOST", "0.0.0.0"),
		HTTPPort:                 getEnv("HTTP_PORT", "8910"),
		TLSCertFile:              getEnv("TLS_CERT_FILE", "/data/tls/server.crt"),
		TLSKeyFile:               getEnv("TLS_KEY_FILE", "/data/tls/server.key"),
		TLSHost:                  getEnv("TLS_HOST", getEnv("DOMAIN", "127.0.0.1")),
		DatabaseURL:              getEnv("DATABASE_URL", "postgres://astronomican:astronomican@localhost:5432/astronomican?sslmode=disable"),
		EncryptionKey:            getEnv("ENCRYPTION_KEY", "default-32-bytes-key-change-me!"),
		HTTPClientTimeoutSeconds: getEnvInt("HTTP_CLIENT_TIMEOUT_SECONDS", 60),
		CORSAllowedOrigins:       getEnv("CORS_ALLOWED_ORIGINS", "https://localhost:*,https://127.0.0.1:*,https://[::1]:*"),
		CookieDomain:             getEnv("COOKIE_DOMAIN", ""),
		CookieSameSite:           getEnv("COOKIE_SAMESITE", "Lax"),
		// Peers allowed to set X-Forwarded-For (the Vite proxy runs on loopback).
		TrustedProxies: getEnv("TRUSTED_PROXIES", "127.0.0.1,::1"),
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvInt(key string, defaultValue int) int {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.Atoi(value); err == nil {
			return intValue
		}
	}
	return defaultValue
}
