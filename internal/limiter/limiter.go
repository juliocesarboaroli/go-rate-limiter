package limiter

import (
	"context"
	"fmt"
	"time"
)

type LimitType string

const (
	LimitTypeIP    LimitType = "ip"
	LimitTypeToken LimitType = "token"
)

type TokenConfig struct {
	Limit     int64
	BlockTime time.Duration
}

type Config struct {
	IPLimit     int64
	IPBlockTime time.Duration

	TokenLimit     int64
	TokenBlockTime time.Duration

	TokenLimits map[string]TokenConfig
}

type Result struct {
	Allowed   bool
	LimitType LimitType
	Limit     int64
}

type Limiter struct {
	strategy PersistenceStrategy
	config   Config
}

func NewLimiter(strategy PersistenceStrategy, config Config) *Limiter {
	return &Limiter{
		strategy: strategy,
		config:   config,
	}
}

func (l *Limiter) Allow(ctx context.Context, ip, token string) (*Result, error) {
	if token != "" {
		limit, blockTime := l.resolveTokenConfig(token)
		return l.check(ctx, tokenKey(token), limit, blockTime, LimitTypeToken)
	}

	return l.check(ctx, ipKey(ip), l.config.IPLimit, l.config.IPBlockTime, LimitTypeIP)
}

func (l *Limiter) resolveTokenConfig(token string) (int64, time.Duration) {
	if cfg, ok := l.config.TokenLimits[token]; ok {
		return cfg.Limit, cfg.BlockTime
	}
	return l.config.TokenLimit, l.config.TokenBlockTime
}

func (l *Limiter) check(ctx context.Context, key string, limit int64, blockTime time.Duration, limitType LimitType) (*Result, error) {
	blocked, err := l.strategy.IsBlocked(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("limiter: erro ao verificar bloqueio: %w", err)
	}
	if blocked {
		return &Result{Allowed: false, LimitType: limitType, Limit: limit}, nil
	}

	count, err := l.strategy.Increment(ctx, key, time.Second)
	if err != nil {
		return nil, fmt.Errorf("limiter: erro ao incrementar contador: %w", err)
	}

	if count > limit {
		if err := l.strategy.Block(ctx, key, blockTime); err != nil {
			return nil, fmt.Errorf("limiter: erro ao bloquear chave: %w", err)
		}
		return &Result{Allowed: false, LimitType: limitType, Limit: limit}, nil
	}

	return &Result{Allowed: true, LimitType: limitType, Limit: limit}, nil
}

func ipKey(ip string) string {
	return fmt.Sprintf("rate_limiter:ip:%s", ip)
}

func tokenKey(token string) string {
	return fmt.Sprintf("rate_limiter:token:%s", token)
}
