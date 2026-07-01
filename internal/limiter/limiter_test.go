package limiter

import (
	"context"
	"testing"
	"time"
)

func TestLimiter_AllowsRequestsWithinIPLimit(t *testing.T) {
	strategy := newMockStrategy()
	l := NewLimiter(strategy, Config{
		IPLimit:     5,
		IPBlockTime: time.Minute,
	})

	ctx := context.Background()
	for i := 1; i <= 5; i++ {
		result, err := l.Allow(ctx, "1.2.3.4", "")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.Allowed {
			t.Fatalf("expected request %d to be allowed", i)
		}
		if result.LimitType != LimitTypeIP {
			t.Fatalf("expected limit type IP, got %s", result.LimitType)
		}
	}
}

func TestLimiter_BlocksAfterExceedingIPLimit(t *testing.T) {
	strategy := newMockStrategy()
	l := NewLimiter(strategy, Config{
		IPLimit:     3,
		IPBlockTime: time.Minute,
	})

	ctx := context.Background()
	for i := 1; i <= 3; i++ {
		result, _ := l.Allow(ctx, "1.2.3.4", "")
		if !result.Allowed {
			t.Fatalf("expected request %d to be allowed", i)
		}
	}

	result, err := l.Allow(ctx, "1.2.3.4", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result.Allowed {
		t.Fatal("expected 4th request to be blocked")
	}
	if result.LimitType != LimitTypeIP {
		t.Fatalf("expected limit type IP, got %s", result.LimitType)
	}
}

func TestLimiter_DifferentIPsAreTrackedIndependently(t *testing.T) {
	strategy := newMockStrategy()
	l := NewLimiter(strategy, Config{
		IPLimit:     1,
		IPBlockTime: time.Minute,
	})

	ctx := context.Background()

	r1, _ := l.Allow(ctx, "1.1.1.1", "")
	if !r1.Allowed {
		t.Fatal("expected request from 1.1.1.1 to be allowed")
	}

	r2, _ := l.Allow(ctx, "2.2.2.2", "")
	if !r2.Allowed {
		t.Fatal("expected request from a different IP (2.2.2.2) to be allowed")
	}
}

func TestLimiter_StaysBlockedDuringBlockPeriod(t *testing.T) {
	strategy := newMockStrategy()
	l := NewLimiter(strategy, Config{
		IPLimit:     1,
		IPBlockTime: time.Hour,
	})

	ctx := context.Background()

	if _, err := l.Allow(ctx, "1.2.3.4", ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	blockedResult, err := l.Allow(ctx, "1.2.3.4", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if blockedResult.Allowed {
		t.Fatal("expected 2nd request to be blocked")
	}

	stillBlocked, err := l.Allow(ctx, "1.2.3.4", "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if stillBlocked.Allowed {
		t.Fatal("expected request to remain blocked during the block period")
	}
}

func TestLimiter_TokenTakesPrecedenceOverIP(t *testing.T) {
	strategy := newMockStrategy()
	l := NewLimiter(strategy, Config{
		IPLimit:        2,
		IPBlockTime:    time.Minute,
		TokenLimit:     10,
		TokenBlockTime: time.Minute,
	})

	ctx := context.Background()
	ip := "10.0.0.1"
	token := "abc-token"

	if _, err := l.Allow(ctx, ip, ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if _, err := l.Allow(ctx, ip, ""); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	blockedResult, err := l.Allow(ctx, ip, "")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if blockedResult.Allowed {
		t.Fatal("expected IP to be blocked after exceeding the IP limit")
	}

	for i := 1; i <= 10; i++ {
		result, err := l.Allow(ctx, ip, token)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.Allowed {
			t.Fatalf("expected token request %d to be allowed (token must take precedence over IP)", i)
		}
		if result.LimitType != LimitTypeToken {
			t.Fatalf("expected limit type token, got %s", result.LimitType)
		}
	}

	exceeded, err := l.Allow(ctx, ip, token)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if exceeded.Allowed {
		t.Fatal("expected the 11th token request to be blocked")
	}
}

func TestLimiter_CustomTokenLimitOverridesDefaultTokenLimit(t *testing.T) {
	strategy := newMockStrategy()
	l := NewLimiter(strategy, Config{
		TokenLimit:     5,
		TokenBlockTime: time.Minute,
		TokenLimits: map[string]TokenConfig{
			"vip-token": {Limit: 100, BlockTime: time.Minute},
		},
	})

	ctx := context.Background()

	for i := 1; i <= 50; i++ {
		result, err := l.Allow(ctx, "1.1.1.1", "vip-token")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.Allowed {
			t.Fatalf("expected vip-token request %d to be allowed under its custom limit", i)
		}
	}

	for i := 1; i <= 5; i++ {
		result, err := l.Allow(ctx, "1.1.1.1", "generic-token")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !result.Allowed {
			t.Fatalf("expected generic-token request %d to be allowed", i)
		}
	}
	exceeded, err := l.Allow(ctx, "1.1.1.1", "generic-token")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if exceeded.Allowed {
		t.Fatal("expected generic-token to be blocked after exceeding the default token limit")
	}
}
