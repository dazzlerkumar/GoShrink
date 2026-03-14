package service

import (
	"context"
	"fmt"
	"time"

	"github.com/dazzlerkumar/goshrink/internal/store"
	"github.com/dazzlerkumar/goshrink/pkg/base62"
	"github.com/dazzlerkumar/goshrink/pkg/snowflake"
)

const cacheTTL = 3600 // 1 hour

type URLService struct {
	urlStore   store.URLStore
	cacheStore store.CacheStore
	idGen      *snowflake.Generator
}

func NewURLService(us store.URLStore, cs store.CacheStore, idGen *snowflake.Generator) *URLService {
	return &URLService{urlStore: us, cacheStore: cs, idGen: idGen}
}

func (s *URLService) Shorten(ctx context.Context, longURL string) (string, error) {
	id := s.idGen.NextID()
	shortCode := base62.Encode(id)

	record := store.URLRecord{
		ID:        id,
		ShortCode: shortCode,
		LongURL:   longURL,
	}

	if err := s.urlStore.Save(ctx, record); err != nil {
		return "", fmt.Errorf("saving url: %w", err)
	}

	// Populate cache immediately on write (write-through)
	_ = s.cacheStore.Set(ctx, shortCode, longURL, cacheTTL)

	return shortCode, nil
}

func (s *URLService) Resolve(ctx context.Context, shortCode string) (string, error) {
	// 1. Check cache first
	longURL, err := s.cacheStore.Get(ctx, shortCode)
	if err == nil {
		go s.trackClick(shortCode) // non-blocking analytics
		return longURL, nil
	}

	// 2. Cache miss — hit the database
	record, err := s.urlStore.FindByShortCode(ctx, shortCode)
	if err != nil {
		return "", fmt.Errorf("finding short code: %w", err)
	}
	if record == nil {
		return "", fmt.Errorf("short code not found")
	}

	// 3. Check expiry
	if record.ExpiresAt != nil && time.Now().Unix() > *record.ExpiresAt {
		return "", fmt.Errorf("link has expired")
	}

	// 4. Populate cache for next request
	_ = s.cacheStore.Set(ctx, shortCode, record.LongURL, cacheTTL)

	go s.trackClick(shortCode) // non-blocking analytics
	return record.LongURL, nil
}

func (s *URLService) trackClick(shortCode string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = s.urlStore.IncrementClickCount(ctx, shortCode)
}
