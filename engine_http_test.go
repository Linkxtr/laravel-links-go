package links_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	links "github.com/Linkxtr/laravel-links-go"
)

func TestRedirectionEngineLifecycle(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := links.NewMemoryStore()
	cache := links.NewMemoryLinkCache()
	cfg := links.DefaultConfig()
	cfg.IPHashSalt = "test-salt"
	engine := links.NewRedirectionEngine(
		store,
		links.WithConfig(cfg),
		links.WithCache(cache),
	)
	defer engine.Close()

	hash, err := links.HashPassword("secret-pass")
	if err != nil {
		t.Fatal(err)
	}

	maxTwo := int64(2)
	future := time.Now().UTC().Add(time.Hour)
	link := &links.Link{
		Slug:           "vip-launch",
		DestinationURL: "https://example.com/pricing?plan=pro#faq",
		UTMParams:      links.UTMMap(map[string]string{"utm_source": "email", "utm_medium": ""}),
		Status:         links.LinkStatusActive,
		RedirectType:   links.Redirect301,
		ExpiresAt:      &future,
		MaxClicks:      &maxTwo,
		PasswordHash:   &hash,
	}
	if err := store.CreateLink(ctx, link, nil); err != nil {
		t.Fatal(err)
	}

	// Missing slug -> ErrLinkNotFound
	if _, err := engine.ResolveBySlug(ctx, "missing", nil); !errors.Is(err, links.ErrLinkNotFound) {
		t.Fatalf("expected ErrLinkNotFound, got %v", err)
	}

	// First resolve populates cache.
	cached, err := engine.ResolveBySlug(ctx, "vip-launch", nil)
	if err != nil {
		t.Fatalf("ResolveBySlug: %v", err)
	}
	cacheKey := links.BuildCacheKey(cfg.CachePrefix, "vip-launch", nil)
	if _, ok, _ := cache.Get(ctx, cacheKey); !ok {
		t.Fatal("expected link to be cached after ResolveBySlug")
	}

	// Without password session -> ErrPasswordRequired
	if _, err := engine.ResolveDestinationURL(cached, false); !errors.Is(err, links.ErrPasswordRequired) {
		t.Fatalf("expected ErrPasswordRequired, got %v", err)
	}

	// Wrong password -> ErrInvalidPassword
	if err := engine.VerifyPassword(cached, "wrong"); !errors.Is(err, links.ErrInvalidPassword) {
		t.Fatalf("expected ErrInvalidPassword, got %v", err)
	}
	if err := engine.VerifyPassword(cached, "secret-pass"); err != nil {
		t.Fatalf("expected valid password, got %v", err)
	}

	// With password session -> merged destination URL
	dest, err := engine.ResolveDestinationURL(cached, true)
	if err != nil {
		t.Fatalf("ResolveDestinationURL: %v", err)
	}
	if !strings.Contains(dest, "plan=pro") || !strings.Contains(dest, "utm_source=email") || !strings.HasSuffix(dest, "#faq") {
		t.Fatalf("unexpected merged destination URL: %q", dest)
	}

	// ProcessClick increments clicks_count and invalidates cache because max_clicks is set.
	for i := 0; i < 2; i++ {
		if err := engine.ProcessClick(ctx, links.ClickEvent{
			LinkID:    cached.ID,
			Slug:      cached.Slug,
			MaxClicks: cached.MaxClicks,
			ClientIP:  "203.0.113.10",
			UserAgent: "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) Mobile Safari/604.1",
			Headers:   http.Header{"CF-IPCountry": {"EG"}, "CF-IPCity": {"Cairo"}},
			Referrer:  "https://l.instagram.com/feed",
			IsQRScan:  true,
			ClickedAt: time.Now().UTC(),
		}); err != nil {
			t.Fatalf("ProcessClick %d: %v", i, err)
		}
	}
	if _, ok, _ := cache.Get(ctx, cacheKey); ok {
		t.Fatal("expected cache invalidated when max_clicks is set")
	}

	// Next lookup reflects exhausted clicks_count == 2 -> ErrLinkLimitReached.
	reloaded, err := engine.ResolveBySlug(ctx, "vip-launch", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine.ResolveDestinationURL(reloaded, true); !errors.Is(err, links.ErrLinkLimitReached) {
		t.Fatalf("expected ErrLinkLimitReached, got %v", err)
	}

	// Analytics wrapper check
	daily, err := engine.Analytics().ClicksPerDay(ctx, links.AnalyticsFilter{LinkID: &link.ID})
	if err != nil || len(daily) != 1 || daily[0].TotalClicks != 2 || daily[0].UniqueVisitors != 1 || daily[0].QRScans != 2 {
		t.Fatalf("unexpected analytics daily: %+v, err=%v", daily, err)
	}
}

func TestHTTPHandlersRedirectPixelsAndPasswordFlow(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := links.NewMemoryStore()
	engine := links.NewRedirectionEngine(store)
	defer engine.Close()

	// 1. Plain 301 redirect + QR attribution
	plain := &links.Link{
		Slug:           "docs",
		DestinationURL: "https://linkx.tr/docs",
		Status:         links.LinkStatusActive,
		RedirectType:   links.Redirect301,
	}
	if err := store.CreateLink(ctx, plain, nil); err != nil {
		t.Fatal(err)
	}

	// 2. Pixel bridge link
	pixel := &links.LinkPixel{
		Name:     "Meta",
		Provider: links.PixelProviderMeta,
		PixelID:  "1234567890",
		IsActive: true,
	}
	if err := store.CreatePixel(ctx, pixel); err != nil {
		t.Fatal(err)
	}
	pixelLink := &links.Link{
		Slug:           "promo",
		DestinationURL: "https://example.com/promo",
		Status:         links.LinkStatusActive,
		RedirectType:   links.Redirect302,
	}
	if err := store.CreateLink(ctx, pixelLink, []int64{pixel.ID}); err != nil {
		t.Fatal(err)
	}

	// 3. Password-protected link
	pwHash, err := links.HashPassword("open-sesame")
	if err != nil {
		t.Fatal(err)
	}
	pwLink := &links.Link{
		Slug:           "secret",
		DestinationURL: "https://example.com/secret",
		Status:         links.LinkStatusActive,
		RedirectType:   links.Redirect307,
		PasswordHash:   &pwHash,
	}
	if err := store.CreateLink(ctx, pwLink, nil); err != nil {
		t.Fatal(err)
	}

	// 4. Paused link -> 410
	paused := &links.Link{
		Slug:           "old",
		DestinationURL: "https://example.com/old",
		Status:         links.LinkStatusPaused,
		RedirectType:   links.Redirect302,
	}
	if err := store.CreateLink(ctx, paused, nil); err != nil {
		t.Fatal(err)
	}

	mux := links.NewServeMux(engine)

	// 404 missing
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/l/nope", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", rec.Code)
	}

	// 410 paused
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/l/old", nil))
	if rec.Code != http.StatusGone {
		t.Fatalf("expected 410, got %d", rec.Code)
	}

	// 301 plain redirect with ?src=qr
	rec = httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/l/docs?src=qr", nil)
	req.Header.Set("User-Agent", "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Safari/605.1.15")
	req.Header.Set("CF-IPCountry", "US")
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "https://linkx.tr/docs" {
		t.Fatalf("expected 301 Location=https://linkx.tr/docs, got %d %q", rec.Code, rec.Header().Get("Location"))
	}

	// 200 pixel bridge
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/l/promo", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "fbq('init'") {
		t.Fatalf("expected 200 pixel bridge, got %d:\n%s", rec.Code, rec.Body.String())
	}

	// 403 password challenge
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/l/secret", nil))
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), `action="/l/secret/verify"`) {
		t.Fatalf("expected 403 password challenge, got %d:\n%s", rec.Code, rec.Body.String())
	}

	// Wrong password -> 403 with alert
	formBad := url.Values{"password": {"wrong"}}.Encode()
	reqBad := httptest.NewRequest(http.MethodPost, "/l/secret/verify", strings.NewReader(formBad))
	reqBad.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqBad)
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "Invalid password.") {
		t.Fatalf("expected 403 Invalid password, got %d", rec.Code)
	}

	// Valid password -> 302 + session cookie, then follow-up GET -> 307
	formOK := url.Values{"password": {"open-sesame"}}.Encode()
	reqOK := httptest.NewRequest(http.MethodPost, "/l/secret/verify", strings.NewReader(formOK))
	reqOK.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqOK)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/l/secret" {
		t.Fatalf("expected 302 to /l/secret, got %d %q", rec.Code, rec.Header().Get("Location"))
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie set after password verify")
	}

	reqFollow := httptest.NewRequest(http.MethodGet, "/l/secret", nil)
	for _, c := range cookies {
		reqFollow.AddCookie(c)
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, reqFollow)
	if rec.Code != http.StatusTemporaryRedirect || rec.Header().Get("Location") != "https://example.com/secret" {
		t.Fatalf("expected 307 after unlock, got %d %q", rec.Code, rec.Header().Get("Location"))
	}

	// Wait for async click workers and verify QR scan was persisted.
	if err := engine.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	docsLink, err := store.FindLinkBySlug(ctx, "docs", nil)
	if err != nil || docsLink.ClicksCount != 1 {
		t.Fatalf("expected docs clicks_count=1, got %+v err=%v", docsLink, err)
	}
}
