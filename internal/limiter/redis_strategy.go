package limiter

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

const blockedKeySuffix = ":blocked"

type RedisStrategy struct {
	client *redis.Client
}

func NewRedisStrategy(client *redis.Client) *RedisStrategy {
	return &RedisStrategy{client: client}
}

func (r *RedisStrategy) Increment(ctx context.Context, key string, window time.Duration) (int64, error) {
	pipe := r.client.TxPipeline()
	incrCmd := pipe.Incr(ctx, key)
	pipe.ExpireNX(ctx, key, window)

	if _, err := pipe.Exec(ctx); err != nil {
		return 0, err
	}

	return incrCmd.Val(), nil
}

func (r *RedisStrategy) IsBlocked(ctx context.Context, key string) (bool, error) {
	exists, err := r.client.Exists(ctx, key+blockedKeySuffix).Result()
	if err != nil {
		return false, err
	}
	return exists > 0, nil
}

func (r *RedisStrategy) Block(ctx context.Context, key string, duration time.Duration) error {
	return r.client.Set(ctx, key+blockedKeySuffix, "1", duration).Err()
}
