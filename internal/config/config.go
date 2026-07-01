package config

import (
	"log"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type TokenLimit struct {
	Limit     int64
	BlockTime time.Duration
}

type Config struct {
	ServerPort string

	RedisAddr     string
	RedisPassword string
	RedisDB       int

	IPRateLimit     int64
	IPBlockDuration time.Duration

	TokenRateLimit     int64
	TokenBlockDuration time.Duration

	TokenLimits map[string]TokenLimit
}

func Load() *Config {
	if err := godotenv.Load(); err != nil {
		log.Println("config: nenhum arquivo .env encontrado, utilizando variáveis de ambiente do sistema")
	}

	cfg := &Config{
		ServerPort: getEnv("SERVER_PORT", "8080"),

		RedisAddr:     getEnv("REDIS_ADDR", "localhost:6379"),
		RedisPassword: getEnv("REDIS_PASSWORD", ""),
		RedisDB:       getEnvAsInt("REDIS_DB", 0),

		IPRateLimit:     getEnvAsInt64("RATE_LIMIT_IP", 5),
		IPBlockDuration: getEnvAsSeconds("RATE_LIMIT_IP_BLOCK_SECONDS", 300),

		TokenRateLimit:     getEnvAsInt64("RATE_LIMIT_TOKEN", 10),
		TokenBlockDuration: getEnvAsSeconds("RATE_LIMIT_TOKEN_BLOCK_SECONDS", 300),

		TokenLimits: parseTokenLimits(getEnv("TOKEN_LIMITS", "")),
	}

	return cfg
}

func parseTokenLimits(raw string) map[string]TokenLimit {
	result := make(map[string]TokenLimit)
	if strings.TrimSpace(raw) == "" {
		return result
	}

	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}

		parts := strings.Split(entry, ":")
		if len(parts) != 3 {
			log.Printf("config: entrada inválida em TOKEN_LIMITS, ignorando: %q", entry)
			continue
		}

		token := strings.TrimSpace(parts[0])
		limit, errLimit := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
		blockSeconds, errBlock := strconv.ParseInt(strings.TrimSpace(parts[2]), 10, 64)
		if token == "" || errLimit != nil || errBlock != nil {
			log.Printf("config: entrada inválida em TOKEN_LIMITS, ignorando: %q", entry)
			continue
		}

		result[token] = TokenLimit{
			Limit:     limit,
			BlockTime: time.Duration(blockSeconds) * time.Second,
		}
	}

	return result
}

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func getEnvAsInt(key string, fallback int) int {
	v := getEnv(key, "")
	if v == "" {
		return fallback
	}
	i, err := strconv.Atoi(v)
	if err != nil {
		log.Printf("config: valor inválido para %s (%q), usando padrão %d", key, v, fallback)
		return fallback
	}
	return i
}

func getEnvAsInt64(key string, fallback int64) int64 {
	v := getEnv(key, "")
	if v == "" {
		return fallback
	}
	i, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		log.Printf("config: valor inválido para %s (%q), usando padrão %d", key, v, fallback)
		return fallback
	}
	return i
}

func getEnvAsSeconds(key string, fallbackSeconds int64) time.Duration {
	seconds := getEnvAsInt64(key, fallbackSeconds)
	return time.Duration(seconds) * time.Second
}
