package links

import (
	"context"
	"sync"
	"time"
)

// LinkCache stores and invalidates CachedLink DTOs for fast slug resolution.
type LinkCache interface {
	Get(ctx context.Context, key string) (*CachedLink, bool, error)
	Put(ctx context.Context, key string, link CachedLink, ttl time.Duration) error
	Forget(ctx context.Context, key string) error
}

// BuildCacheKey formats the SPEC.md section 2 cache key:
// {cache_prefix}{slug} or {cache_prefix}{tenant_id}:{slug} when tenant-scoped.
func BuildCacheKey(prefix, slug string, tenantID *string) string {
	if tenantID != nil && *tenantID != "" {
		return prefix + *tenantID + ":" + slug
	}
	return prefix + slug
}

type cachedLinkEntry struct {
	link      CachedLink
	expiresAt time.Time
}

// MemoryLinkCache is a thread-safe in-memory TTL cache implementing LinkCache.
type MemoryLinkCache struct {
	mu      sync.RWMutex
	entries map[string]cachedLinkEntry
}

// NewMemoryLinkCache creates an empty MemoryLinkCache.
func NewMemoryLinkCache() *MemoryLinkCache {
	return &MemoryLinkCache{
		entries: make(map[string]cachedLinkEntry),
	}
}

// Get returns a cloned CachedLink if present and unexpired.
func (c *MemoryLinkCache) Get(_ context.Context, key string) (*CachedLink, bool, error) {
	now := time.Now()
	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok || !entry.expiresAt.After(now) {
		return nil, false, nil
	}
	cloned := entry.link.Clone()
	return &cloned, true, nil
}

// Put stores a defensive clone of link under key for ttl.
func (c *MemoryLinkCache) Put(_ context.Context, key string, link CachedLink, ttl time.Duration) error {
	if ttl <= 0 {
		return nil
	}
	now := time.Now()
	c.mu.Lock()
	for k, e := range c.entries {
		if !e.expiresAt.After(now) {
			delete(c.entries, k)
		}
	}
	c.entries[key] = cachedLinkEntry{
		link:      link.Clone(),
		expiresAt: now.Add(ttl),
	}
	c.mu.Unlock()
	return nil
}

// Forget removes key from the cache.
func (c *MemoryLinkCache) Forget(_ context.Context, key string) error {
	c.mu.Lock()
	delete(c.entries, key)
	c.mu.Unlock()
	return nil
}
