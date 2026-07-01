package middleware

import (
	"log"
	"net"
	"net/http"
	"strings"

	"github.com/juliocesarboaroli/go-rate-limiter/internal/limiter"
)

const TokenHeader = "API_KEY"

const rateLimitMessage = "you have reached the maximum number of requests or actions allowed within a certain time frame"

type RateLimiterMiddleware struct {
	limiter *limiter.Limiter
}

func NewRateLimiterMiddleware(l *limiter.Limiter) *RateLimiterMiddleware {
	return &RateLimiterMiddleware{limiter: l}
}

func (m *RateLimiterMiddleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get(TokenHeader)
		ip := extractIP(r)

		result, err := m.limiter.Allow(r.Context(), ip, token)
		if err != nil {
			log.Printf("rate limiter error: %v", err)
			http.Error(w, "internal server error", http.StatusInternalServerError)
			return
		}

		if !result.Allowed {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(rateLimitMessage))
			return
		}

		next.ServeHTTP(w, r)
	})
}

func extractIP(r *http.Request) string {
	if fwd := r.Header.Get("X-Forwarded-For"); fwd != "" {
		parts := strings.Split(fwd, ",")
		return strings.TrimSpace(parts[0])
	}

	if realIP := r.Header.Get("X-Real-IP"); realIP != "" {
		return strings.TrimSpace(realIP)
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
