package links

import (
	"context"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const defaultClickQueueSize = 1024

// ClickEvent carries transient request metadata for asynchronous click ingestion.
// ClientIP is used only in-memory for HMAC hashing and GeoIP lookup and is never persisted.
type ClickEvent struct {
	LinkID     int64
	Slug       string
	CampaignID *int64
	TenantID   *string
	MaxClicks  *int64
	ClientIP   string
	UserAgent  string
	Headers    http.Header
	Referrer   string
	IsQRScan   bool
	ClickedAt  time.Time
}

type clickTask struct {
	event   ClickEvent
	flushCh chan struct{}
}

// EngineOption configures a RedirectionEngine.
type EngineOption func(*RedirectionEngine)

// WithConfig sets the engine configuration.
func WithConfig(cfg Config) EngineOption {
	return func(e *RedirectionEngine) { e.cfg = cfg.WithDefaults() }
}

// WithCache sets a custom LinkCache backend.
func WithCache(cache LinkCache) EngineOption {
	return func(e *RedirectionEngine) { e.cache = cache }
}

// WithGeoDetector sets the GeoDetector implementation.
func WithGeoDetector(geo GeoDetector) EngineOption {
	return func(e *RedirectionEngine) { e.geo = geo }
}

// WithDeviceDetector sets the DeviceDetector implementation.
func WithDeviceDetector(dev DeviceDetector) EngineOption {
	return func(e *RedirectionEngine) { e.device = dev }
}

// WithPixelRenderer sets the PixelScriptRenderer configuration.
func WithPixelRenderer(renderer PixelScriptRenderer) EngineOption {
	return func(e *RedirectionEngine) {
		e.pixels = renderer
		e.pixelConfigured = true
	}
}

// RedirectionEngine orchestrates cache-first slug resolution, validation,
// UTM merging, pixel bridge rendering, and async click persistence.
type RedirectionEngine struct {
	cfg             Config
	store           LinkStore
	cache           LinkCache
	geo             GeoDetector
	device          DeviceDetector
	pixels          PixelScriptRenderer
	pixelConfigured bool
	analytics       *Analytics

	mu     sync.RWMutex
	closed bool
	jobs   chan clickTask
	done   chan struct{}
}

// NewRedirectionEngine constructs a RedirectionEngine with sensible defaults and starts its async click worker.
func NewRedirectionEngine(store LinkStore, opts ...EngineOption) *RedirectionEngine {
	e := &RedirectionEngine{
		cfg:    DefaultConfig(),
		store:  store,
		cache:  NewMemoryLinkCache(),
		geo:    CloudflareGeoDetector{},
		device: LightweightAgentDetector{},
		jobs:   make(chan clickTask, defaultClickQueueSize),
		done:   make(chan struct{}),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(e)
		}
	}
	if !e.pixelConfigured {
		e.pixels = PixelScriptRenderer{AllowCustomScripts: e.cfg.AllowCustomScripts}
	}
	e.analytics = NewAnalytics(store)
	go e.worker()
	return e
}

// Config returns the active engine Config.
func (e *RedirectionEngine) Config() Config { return e.cfg }

// Store returns the underlying LinkStore.
func (e *RedirectionEngine) Store() LinkStore { return e.store }

// PixelRenderer returns the configured PixelScriptRenderer.
func (e *RedirectionEngine) PixelRenderer() PixelScriptRenderer { return e.pixels }

// Analytics returns an Analytics instance backed by the engine's store.
func (e *RedirectionEngine) Analytics() *Analytics { return e.analytics }

// ResolveBySlug performs cache-first lookup of an active link and its active pixels.
func (e *RedirectionEngine) ResolveBySlug(ctx context.Context, slug string, tenantID *string) (*CachedLink, error) {
	if !IsValidSlug(slug) {
		return nil, ErrLinkNotFound
	}
	cacheKey := BuildCacheKey(e.cfg.CachePrefix, slug, tenantID)
	if e.cfg.CacheEnabled && e.cache != nil {
		if hit, ok, err := e.cache.Get(ctx, cacheKey); err == nil && ok && hit != nil {
			return hit, nil
		}
	}

	link, err := e.store.FindLinkBySlug(ctx, slug, tenantID)
	if err != nil {
		return nil, err
	}
	cached := link.ToCachedLink()
	if cached.RedirectType == 0 {
		cached.RedirectType = e.cfg.DefaultRedirectType
	}

	if e.cfg.CacheEnabled && e.cache != nil {
		_ = e.cache.Put(ctx, cacheKey, cached, e.cfg.CacheTTL)
	}
	return &cached, nil
}

// ResolveDestinationURL validates status/expiry, max_clicks, and password authorization,
// then returns the destination URL with UTMs losslessly merged.
func (e *RedirectionEngine) ResolveDestinationURL(link *CachedLink, hasPasswordSession bool, now ...time.Time) (string, error) {
	if link == nil {
		return "", ErrLinkNotFound
	}
	if !link.IsActive() || link.IsExpired(now...) {
		return "", ErrLinkExpired
	}
	if link.IsLimitReached() {
		return "", ErrLinkLimitReached
	}
	if link.IsPasswordProtected() && !hasPasswordSession {
		return "", ErrPasswordRequired
	}
	return MergeUTMParams(link.DestinationURL, link.UTMParams), nil
}

// VerifyPassword checks plainPassword against link.PasswordHash using bcrypt.
func (e *RedirectionEngine) VerifyPassword(link *CachedLink, plainPassword string) error {
	if link == nil || link.PasswordHash == nil || *link.PasswordHash == "" || plainPassword == "" {
		return ErrInvalidPassword
	}
	if err := bcrypt.CompareHashAndPassword([]byte(*link.PasswordHash), []byte(plainPassword)); err != nil {
		return ErrInvalidPassword
	}
	return nil
}

// PasswordSessionKey returns the specification session key name for a link UUID.
func (e *RedirectionEngine) PasswordSessionKey(uuid string) string {
	return "laravel_links_auth_" + uuid
}

// ForgetCachedSlug invalidates cached entries for slug (and optional tenant scope).
func (e *RedirectionEngine) ForgetCachedSlug(ctx context.Context, slug string, tenantID *string) error {
	if e.cache == nil {
		return nil
	}
	plainKey := BuildCacheKey(e.cfg.CachePrefix, slug, nil)
	if err := e.cache.Forget(ctx, plainKey); err != nil {
		return err
	}
	scopedKey := BuildCacheKey(e.cfg.CachePrefix, slug, tenantID)
	if scopedKey != plainKey {
		return e.cache.Forget(ctx, scopedKey)
	}
	return nil
}

// RecordClickAsync enqueues event for background enrichment and persistence.
func (e *RedirectionEngine) RecordClickAsync(event ClickEvent) {
	if event.ClickedAt.IsZero() {
		event.ClickedAt = time.Now().UTC()
	}
	e.mu.RLock()
	closed := e.closed
	if !closed {
		select {
		case e.jobs <- clickTask{event: event}:
		default:
			// Fallback to synchronous persistence under extreme burst to avoid dropping clicks.
			_ = e.ProcessClick(context.Background(), event)
		}
	}
	e.mu.RUnlock()
}

// ProcessClick enriches and persists event synchronously, invalidating cache when max_clicks is set.
func (e *RedirectionEngine) ProcessClick(ctx context.Context, event ClickEvent) error {
	at := event.ClickedAt
	if at.IsZero() {
		at = time.Now().UTC()
	}
	geo := e.geo.Detect(event.Headers, event.ClientIP)
	device := e.device.Detect(event.UserAgent)
	refDomain := ExtractReferrerDomain(event.Referrer)
	var refURL *string
	if trimmed := strings.TrimSpace(event.Referrer); trimmed != "" {
		refURL = &trimmed
	}

	click := &LinkClick{
		LinkID:         event.LinkID,
		CampaignID:     event.CampaignID,
		TenantID:       event.TenantID,
		IPHash:         HashIP(event.ClientIP, e.cfg.IPHashSalt, at),
		CountryCode:    geo.CountryCode,
		City:           geo.City,
		DeviceType:     device.DeviceType,
		OS:             device.OS,
		Browser:        device.Browser,
		ReferrerDomain: refDomain,
		ReferrerURL:    refURL,
		IsRobot:        device.IsRobot,
		IsQRScan:       event.IsQRScan,
		CreatedAt:      at,
	}

	if err := e.store.RecordClick(ctx, click); err != nil {
		return err
	}
	if event.MaxClicks != nil {
		_ = e.ForgetCachedSlug(ctx, event.Slug, event.TenantID)
	}
	return nil
}

// Flush blocks until all previously enqueued async click events are persisted or ctx expires.
func (e *RedirectionEngine) Flush(ctx context.Context) error {
	ch := make(chan struct{})
	e.mu.RLock()
	if e.closed {
		e.mu.RUnlock()
		return nil
	}
	select {
	case e.jobs <- clickTask{flushCh: ch}:
	case <-ctx.Done():
		e.mu.RUnlock()
		return ctx.Err()
	}
	e.mu.RUnlock()

	select {
	case <-ch:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Close drains all queued async clicks and stops the background worker.
func (e *RedirectionEngine) Close() {
	e.mu.Lock()
	if e.closed {
		e.mu.Unlock()
		return
	}
	e.closed = true
	close(e.jobs)
	e.mu.Unlock()
	<-e.done
}

func (e *RedirectionEngine) worker() {
	defer close(e.done)
	for task := range e.jobs {
		if task.flushCh != nil {
			close(task.flushCh)
			continue
		}
		_ = e.ProcessClick(context.Background(), task.event)
	}
}

// HashPassword generates a bcrypt hash compatible with Link.PasswordHash.
func HashPassword(plain string) (string, error) {
	if plain == "" {
		return "", ErrInvalidPassword
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hashed), nil
}

// BuildClickEventFromHTTP extracts transient click attribution details from an HTTP request.
func BuildClickEventFromHTTP(link *CachedLink, r *http.Request, cfg Config) ClickEvent {
	return ClickEvent{
		LinkID:     link.ID,
		Slug:       link.Slug,
		CampaignID: cloneInt64Ptr(link.CampaignID),
		TenantID:   cloneStringPtr(link.TenantID),
		MaxClicks:  cloneInt64Ptr(link.MaxClicks),
		ClientIP:   ExtractClientIP(r),
		UserAgent:  r.UserAgent(),
		Headers:    r.Header.Clone(),
		Referrer:   r.Referer(),
		IsQRScan:   IsQRScan(r.URL.Query(), cfg.QRQueryParam, cfg.QRQueryValue),
		ClickedAt:  time.Now().UTC(),
	}
}

// ExtractClientIP resolves the visitor IP from proxy headers or RemoteAddr without persisting it.
func ExtractClientIP(r *http.Request) string {
	if r == nil {
		return "127.0.0.1"
	}
	for _, header := range []string{"CF-Connecting-IP", "X-Real-IP"} {
		if v := strings.TrimSpace(r.Header.Get(header)); v != "" {
			return v
		}
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		first, _, _ := strings.Cut(xff, ",")
		if trimmed := strings.TrimSpace(first); trimmed != "" {
			return trimmed
		}
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	if ip := strings.TrimSpace(r.RemoteAddr); ip != "" {
		return ip
	}
	return "127.0.0.1"
}
