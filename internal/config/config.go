package config

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	HTTPAddr             string
	PublicBaseURL        string
	ServicePasswordHash  string
	ServicePasswordRaw   string
	JWTSecret            string
	EnablePersistence    bool
	PostgresDSN          string
	RedisAddr            string
	MinIOEndpoint        string
	MinIOAccessKey       string
	MinIOSecretKey       string
	MinIOBucket          string
	MinIOUseSSL          bool
	AllowedOrigins       []string
	RoomDisconnectGraceS int
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:             getEnv("HTTP_ADDR", ":8080"),
		PublicBaseURL:        getEnv("PUBLIC_BASE_URL", "http://localhost:5173"),
		ServicePasswordHash:  os.Getenv("SERVICE_PASSWORD_HASH"),
		ServicePasswordRaw:   os.Getenv("SERVICE_PASSWORD_RAW"),
		JWTSecret:            getEnv("JWT_SECRET", "dev-secret-change-me"),
		EnablePersistence:    getBoolEnv("ENABLE_PERSISTENCE", false),
		PostgresDSN:          getEnv("POSTGRES_DSN", "postgres://postgres:postgres@localhost:5432/fimstrims?sslmode=disable"),
		RedisAddr:            getEnv("REDIS_ADDR", "localhost:6379"),
		MinIOEndpoint:        getEnv("MINIO_ENDPOINT", "localhost:9000"),
		MinIOAccessKey:       getEnv("MINIO_ACCESS_KEY", "minioadmin"),
		MinIOSecretKey:       getEnv("MINIO_SECRET_KEY", "minioadmin"),
		MinIOBucket:          getEnv("MINIO_BUCKET", "fimstrims-chat"),
		MinIOUseSSL:          getEnv("MINIO_USE_SSL", "false") == "true",
		AllowedOrigins:       []string{getEnv("ALLOWED_ORIGIN", "http://localhost:5173")},
		RoomDisconnectGraceS: getIntEnv("ROOM_DISCONNECT_GRACE_SECONDS", 90),
	}

	if cfg.ServicePasswordHash == "" && cfg.ServicePasswordRaw == "" {
		return cfg, fmt.Errorf("SERVICE_PASSWORD_HASH is required")
	}
	return cfg, nil
}

func getEnv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getIntEnv(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	i, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return i
}

func getBoolEnv(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	switch v {
	case "1", "true", "TRUE", "yes", "YES", "on", "ON":
		return true
	case "0", "false", "FALSE", "no", "NO", "off", "OFF":
		return false
	default:
		return def
	}
}
