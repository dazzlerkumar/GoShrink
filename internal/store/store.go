package store

import "context"

type URLRecord struct {
	ID        int64
	ShortCode string
	LongURL   string
	ExpiresAt *int64
}

type URLStore interface {
	Save(ctx context.Context, record URLRecord) error
	FindByShortCode(ctx context.Context, code string) (*URLRecord, error)
	IncrementClickCount(ctx context.Context, code string) error
}

type CacheStore interface {
	Get(ctx context.Context, key string) (string, error)
	Set(ctx context.Context, key, value string, ttlSeconds int) error
	Delete(ctx context.Context, key string) error
}
