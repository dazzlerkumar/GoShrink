package redis

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

type CacheStore struct {
	client *redis.Client
}

func NewCacheStore(addr string) *CacheStore {
	rdb := redis.NewClient(&redis.Options{Addr: addr})
	return &CacheStore{client: rdb}
}

func (c *CacheStore) Get(ctx context.Context, key string) (string, error) {
	return c.client.Get(ctx, key).Result()
}

func (c *CacheStore) Set(ctx context.Context, key, value string, ttlSeconds int) error {
	return c.client.Set(ctx, key, value, time.Duration(ttlSeconds)*time.Second).Err()
}

func (c *CacheStore) Delete(ctx context.Context, key string) error {
	return c.client.Del(ctx, key).Err()
}
