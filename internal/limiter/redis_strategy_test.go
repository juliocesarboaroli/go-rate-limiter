package limiter

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestRedisStrategy(t *testing.T) (*RedisStrategy, *miniredis.Miniredis) {
	t.Helper()

	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("failed to start miniredis: %v", err)
	}
	t.Cleanup(mr.Close)

	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })

	return NewRedisStrategy(client), mr
}

func TestRedisStrategy_IncrementCountsRequests(t *testing.T) {
	strategy, _ := newTestRedisStrategy(t)
	ctx := context.Background()

	for i := int64(1); i <= 3; i++ {
		count, err := strategy.Increment(ctx, "test:key", time.Second)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if count != i {
			t.Fatalf("expected count %d, got %d", i, count)
		}
	}
}

func TestRedisStrategy_IncrementResetsAfterWindowExpires(t *testing.T) {
	strategy, mr := newTestRedisStrategy(t)
	ctx := context.Background()

	count, err := strategy.Increment(ctx, "test:key", time.Second)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected count 1, got %d", count)
	}

	mr.FastForward(2 * time.Second)

	count, err = strategy.Increment(ctx, "test:key", time.Second)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected counter to reset to 1 after window expiration, got %d", count)
	}
}

func TestRedisStrategy_BlockAndIsBlocked(t *testing.T) {
	strategy, _ := newTestRedisStrategy(t)
	ctx := context.Background()

	blocked, err := strategy.IsBlocked(ctx, "test:key")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if blocked {
		t.Fatal("expected key not to be blocked initially")
	}

	if err := strategy.Block(ctx, "test:key", time.Minute); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	blocked, err = strategy.IsBlocked(ctx, "test:key")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !blocked {
		t.Fatal("expected key to be blocked")
	}
}

func TestRedisStrategy_BlockExpiresAfterDuration(t *testing.T) {
	strategy, mr := newTestRedisStrategy(t)
	ctx := context.Background()

	if err := strategy.Block(ctx, "test:key", time.Second); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	mr.FastForward(2 * time.Second)

	blocked, err := strategy.IsBlocked(ctx, "test:key")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if blocked {
		t.Fatal("expected block to have expired")
	}
}
