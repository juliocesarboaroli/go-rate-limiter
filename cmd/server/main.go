package main

import (
	"log"
	"net/http"

	"github.com/redis/go-redis/v9"

	"github.com/juliocesarboaroli/go-rate-limiter/internal/config"
	"github.com/juliocesarboaroli/go-rate-limiter/internal/limiter"
	"github.com/juliocesarboaroli/go-rate-limiter/internal/middleware"
)

func main() {
	cfg := config.Load()

	redisClient := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})

	strategy := limiter.NewRedisStrategy(redisClient)

	tokenLimits := make(map[string]limiter.TokenConfig, len(cfg.TokenLimits))
	for token, tl := range cfg.TokenLimits {
		tokenLimits[token] = limiter.TokenConfig{Limit: tl.Limit, BlockTime: tl.BlockTime}
	}

	rl := limiter.NewLimiter(strategy, limiter.Config{
		IPLimit:        cfg.IPRateLimit,
		IPBlockTime:    cfg.IPBlockDuration,
		TokenLimit:     cfg.TokenRateLimit,
		TokenBlockTime: cfg.TokenBlockDuration,
		TokenLimits:    tokenLimits,
	})

	rlMiddleware := middleware.NewRateLimiterMiddleware(rl)

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("request accepted"))
	})

	handler := rlMiddleware.Handler(mux)

	addr := ":" + cfg.ServerPort
	log.Printf("rate limiter server listening on %s (redis: %s)", addr, cfg.RedisAddr)
	log.Printf("ip limit: %d req/s (block %s) | default token limit: %d req/s (block %s) | %d custom token limit(s) configured",
		cfg.IPRateLimit, cfg.IPBlockDuration, cfg.TokenRateLimit, cfg.TokenBlockDuration, len(cfg.TokenLimits))

	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatal(err)
	}
}
