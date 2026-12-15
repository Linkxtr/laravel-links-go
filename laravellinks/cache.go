package laravellinks

import (
	"context"
	"time"

	"go.laravel.com/cache"

	links "github.com/Linkxtr/laravel-links-go"
)

// LaravelLinkCache implements links.LinkCache backed by go.laravel.com/cache.
type LaravelLinkCache struct {
	storeName string
}

// NewLaravelLinkCache constructs a LaravelLinkCache targeting storeName (default store when empty).
func NewLaravelLinkCache(storeName string) *LaravelLinkCache {
	return &LaravelLinkCache{storeName: storeName}
}

// Get retrieves a CachedLink from Laravel's cache store.
func (c *LaravelLinkCache) Get(ctx context.Context, key string) (*links.CachedLink, bool, error) {
	if c.storeName != "" {
		v, ok, err := cache.Use(c.storeName).Get[links.CachedLink](ctx, key)
		if err != nil || !ok {
			return nil, false, err
		}
		return &v, true, nil
	}
	v, ok, err := cache.Get[links.CachedLink](ctx, key)
	if err != nil || !ok {
		return nil, false, err
	}
	return &v, true, nil
}

// Put stores link under key in Laravel's cache store for ttl.
func (c *LaravelLinkCache) Put(ctx context.Context, key string, link links.CachedLink, ttl time.Duration) error {
	if ttl <= 0 {
		return nil
	}
	if c.storeName != "" {
		return cache.Use(c.storeName).Put(ctx, key, link, ttl)
	}
	return cache.Put(ctx, key, link, ttl)
}

// Forget removes key from Laravel's cache store.
func (c *LaravelLinkCache) Forget(ctx context.Context, key string) error {
	if c.storeName != "" {
		return cache.Use(c.storeName).Forget(ctx, key)
	}
	return cache.Forget(ctx, key)
}
