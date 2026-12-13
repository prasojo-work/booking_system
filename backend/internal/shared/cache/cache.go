// Package cache wraps Redis (or any Redis-protocol compatible store such as
// Aiven Valkey). Nothing in this package is allowed to be the source of truth:
// every caller must be able to continue when Redis answers with an error.
package cache

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/redis/go-redis/v9"
)

type Client struct {
	rdb    *redis.Client
	logger *slog.Logger
}

// New builds a Redis client from a URL. A failed initial PING is logged but not
// fatal: the API must keep serving read traffic and the DB-only booking path
// when the cache is unavailable.
func New(ctx context.Context, redisURL string, logger *slog.Logger) (*Client, error) {
	opts, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	opts.DialTimeout = 2 * time.Second
	opts.ReadTimeout = 800 * time.Millisecond
	opts.WriteTimeout = 800 * time.Millisecond
	opts.MaxRetries = 1
	opts.PoolSize = 20
	opts.PoolTimeout = 2 * time.Second

	rdb := redis.NewClient(opts)
	client := &Client{rdb: rdb, logger: logger}

	pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		logger.Warn("redis unavailable at startup; seat locks will fall back to Postgres only",
			"error", err)
	} else {
		logger.Info("redis connected")
	}
	return client, nil
}

func (c *Client) Raw() *redis.Client { return c.rdb }

func (c *Client) Ping(ctx context.Context) error {
	if c == nil || c.rdb == nil {
		return errors.New("redis not configured")
	}
	return c.rdb.Ping(ctx).Err()
}

func (c *Client) Close() error {
	if c == nil || c.rdb == nil {
		return nil
	}
	return c.rdb.Close()
}

// TryLock is a best-effort distributed lock (SET NX PX). Callers must tolerate
// lock loss: it only avoids redundant work, it never guards correctness.
func (c *Client) TryLock(ctx context.Context, key string, ttl time.Duration) (string, bool, error) {
	token := randomToken()
	ok, err := c.rdb.SetNX(ctx, key, token, ttl).Result()
	if err != nil {
		return "", false, err
	}
	return token, ok, nil
}

// Unlock releases a lock only when the caller still owns it.
func (c *Client) Unlock(ctx context.Context, key, token string) {
	if token == "" {
		return
	}
	const script = `
		if redis.call('GET', KEYS[1]) == ARGV[1] then
			return redis.call('DEL', KEYS[1])
		end
		return 0`
	if err := c.rdb.Eval(ctx, script, []string{key}, token).Err(); err != nil && c.logger != nil {
		c.logger.Debug("failed to release redis lock", "key", key, "error", err)
	}
}

func randomToken() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf[:])
}
