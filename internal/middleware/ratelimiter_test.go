package middleware

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	"github.com/juliocesarboaroli/go-rate-limiter/internal/limiter"
)

func newTestHandler(t *testing.T, cfg limiter.Config) http.Handler {
	t.Helper()

	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("failed to start miniredis: %v", err)
	}
	t.Cleanup(mr.Close)

	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	strategy := limiter.NewRedisStrategy(client)
	l := limiter.NewLimiter(strategy, cfg)
	mw := NewRateLimiterMiddleware(l)

	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	return mw.Handler(next)
}

func TestMiddleware_AllowsRequestsWithinIPLimit(t *testing.T) {
	handler := newTestHandler(t, limiter.Config{IPLimit: 3, IPBlockTime: time.Minute})

	for i := 1; i <= 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "192.168.0.10:1234"
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: expected status 200, got %d", i, rec.Code)
		}
	}
}

func TestMiddleware_BlocksRequestsExceedingIPLimitWithCorrectResponse(t *testing.T) {
	handler := newTestHandler(t, limiter.Config{IPLimit: 2, IPBlockTime: time.Minute})

	for i := 1; i <= 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "192.168.0.20:1234"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d: expected status 200, got %d", i, rec.Code)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.0.20:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected status 429, got %d", rec.Code)
	}

	body, _ := io.ReadAll(rec.Body)
	expected := "you have reached the maximum number of requests or actions allowed within a certain time frame"
	if string(body) != expected {
		t.Fatalf("unexpected response body: %q", body)
	}
}

func TestMiddleware_KeepsBlockingDuringBlockPeriod(t *testing.T) {
	handler := newTestHandler(t, limiter.Config{IPLimit: 1, IPBlockTime: time.Minute})
	ip := "192.168.0.25:1234"

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = ip
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected first request to be allowed, got %d", rec.Code)
	}

	for i := 0; i < 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = ip
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusTooManyRequests {
			t.Fatalf("attempt %d: expected request to remain blocked, got %d", i, rec.Code)
		}
	}
}

func TestMiddleware_TokenTakesPrecedenceOverIP(t *testing.T) {
	handler := newTestHandler(t, limiter.Config{
		IPLimit:        1,
		IPBlockTime:    time.Minute,
		TokenLimit:     5,
		TokenBlockTime: time.Minute,
	})

	ip := "192.168.0.30:1234"

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = ip
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected first IP-only request to be allowed, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = ip
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected IP to be blocked, got %d", rec.Code)
	}

	for i := 1; i <= 5; i++ {
		req = httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = ip
		req.Header.Set(TokenHeader, "premium-token")
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("token request %d: expected status 200 (token must take precedence over IP), got %d", i, rec.Code)
		}
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = ip
	req.Header.Set(TokenHeader, "premium-token")
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected the 6th token request to be blocked, got %d", rec.Code)
	}
}

func TestMiddleware_DifferentTokensAreTrackedIndependently(t *testing.T) {
	handler := newTestHandler(t, limiter.Config{
		TokenLimit:     1,
		TokenBlockTime: time.Minute,
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.0.40:1234"
	req.Header.Set(TokenHeader, "token-a")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected token-a request to be allowed, got %d", rec.Code)
	}

	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	req2.RemoteAddr = "192.168.0.40:1234"
	req2.Header.Set(TokenHeader, "token-b")
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected token-b request to be allowed independently of token-a, got %d", rec2.Code)
	}
}

func TestExtractIP_PrefersXForwardedFor(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.0.0.99:5555"
	req.Header.Set("X-Forwarded-For", "203.0.113.10, 10.0.0.1")

	ip := extractIP(req)
	if ip != "203.0.113.10" {
		t.Fatalf("expected 203.0.113.10, got %s", ip)
	}
}

func TestExtractIP_FallsBackToRemoteAddr(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "198.51.100.5:4242"

	ip := extractIP(req)
	if ip != "198.51.100.5" {
		t.Fatalf("expected 198.51.100.5, got %s", ip)
	}
}
