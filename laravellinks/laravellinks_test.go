package laravellinks_test

import (
	"bytes"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/laraveltest"

	links "github.com/Linkxtr/laravel-links-go"
	"github.com/Linkxtr/laravel-links-go/laravellinks"
)

func TestLoadConfigFromEnv(t *testing.T) {
	t.Parallel()

	env := config.NewEnv(map[string]string{
		"APP_KEY":                             "base64:appkeyfallback",
		"LARAVEL_LINKS_ROUTES_ENABLED":        "false",
		"LARAVEL_LINKS_PREFIX":                "go",
		"LARAVEL_LINKS_DOMAIN":                "go.example.com",
		"LARAVEL_LINKS_DEFAULT_REDIRECT_TYPE": "301",
		"LARAVEL_LINKS_TENANCY_COLUMN":        "workspace_id",
		"LARAVEL_LINKS_OWNER_ENABLED":         "true",
		"LARAVEL_LINKS_GEO_DRIVER":            "maxmind",
		"LARAVEL_LINKS_MAXMIND_DATABASE_PATH": "/var/lib/GeoLite2-City.mmdb",
		"LARAVEL_LINKS_PIXEL_DELAY_MS":        "500",
		"LARAVEL_LINKS_ALLOW_CUSTOM_SCRIPTS":  "true",
		"LARAVEL_LINKS_CACHE_ENABLED":         "true",
		"LARAVEL_LINKS_CACHE_STORE":           "memory",
		"LARAVEL_LINKS_CACHE_PREFIX":          "links:slug:",
		"LARAVEL_LINKS_CACHE_TTL":             "3600",
		"LARAVEL_LINKS_QR_QUERY_PARAM":        "ref",
		"LARAVEL_LINKS_QR_QUERY_VALUE":        "qrcode",
	})

	cfg, err := laravellinks.LoadConfigFromEnv(env)
	if err != nil {
		t.Fatalf("LoadConfigFromEnv failed: %v", err)
	}
	if cfg.RoutesEnabled || cfg.Prefix != "go" || cfg.Domain != "go.example.com" ||
		cfg.DefaultRedirectType != links.Redirect301 || cfg.TenancyColumn != "workspace_id" ||
		!cfg.OwnerEnabled || cfg.GeoDriver != "maxmind" || cfg.MaxMindDatabasePath != "/var/lib/GeoLite2-City.mmdb" || cfg.PixelDelayMS != 500 ||
		!cfg.AllowCustomScripts || !cfg.CacheEnabled || cfg.CacheStore != "memory" ||
		cfg.CachePrefix != "links:slug:" || cfg.CacheTTL != time.Hour ||
		cfg.IPHashSalt != "base64:appkeyfallback" || cfg.QRQueryParam != "ref" || cfg.QRQueryValue != "qrcode" {
		t.Fatalf("unexpected loaded config: %+v", cfg)
	}

	// GeoDetectorFromConfig resolves cloudflare, maxmind, and null/none drivers.
	if _, ok := laravellinks.GeoDetectorFromConfig(links.Config{GeoDriver: "null"}).(links.NullGeoDetector); !ok {
		t.Fatal("expected NullGeoDetector for null")
	}
	if _, ok := laravellinks.GeoDetectorFromConfig(links.Config{GeoDriver: "none"}).(links.NullGeoDetector); !ok {
		t.Fatal("expected NullGeoDetector for none")
	}
	if _, ok := laravellinks.GeoDetectorFromConfig(links.Config{GeoDriver: "cloudflare"}).(links.CloudflareGeoDetector); !ok {
		t.Fatal("expected CloudflareGeoDetector")
	}
	if _, ok := laravellinks.GeoDetectorFromConfig(cfg).(*links.MaxMindGeoDetector); !ok {
		t.Fatal("expected *MaxMindGeoDetector")
	}

	// Explicit LARAVEL_LINKS_IP_HASH_SALT overrides APP_KEY.
	envWithSalt := config.NewEnv(map[string]string{
		"APP_KEY":                    "app-key",
		"LARAVEL_LINKS_IP_HASH_SALT": "explicit-salt",
	})
	cfg2, err := laravellinks.LoadConfigFromEnv(envWithSalt)
	if err != nil || cfg2.IPHashSalt != "explicit-salt" {
		t.Fatalf("expected explicit salt override, got %q err=%v", cfg2.IPHashSalt, err)
	}

	badEnv := config.NewEnv(map[string]string{"LARAVEL_LINKS_DEFAULT_REDIRECT_TYPE": "418"})
	if _, err := laravellinks.LoadConfigFromEnv(badEnv); err == nil {
		t.Fatal("expected error for invalid redirect type")
	}
}

func TestLaravelLinkCacheAndPackageIntegration(t *testing.T) {
	t.Parallel()

	store := links.NewMemoryStore()
	client := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{
			laravellinks.Package(laravellinks.WithStore(store)),
		},
	}, laraveltest.Env(map[string]string{
		"CACHE_STORE":                "memory",
		"LARAVEL_LINKS_PREFIX":       "go",
		"LARAVEL_LINKS_IP_HASH_SALT": "laravel-test-salt",
	}))
	ctx := client.Context()

	engine := laravellinks.From(ctx)
	if engine == nil {
		t.Fatal("expected laravellinks.From(ctx) to return *links.RedirectionEngine")
	}
	if laravellinks.AnalyticsFrom(ctx) == nil {
		t.Fatal("expected laravellinks.AnalyticsFrom(ctx) to return *links.Analytics")
	}
	defer engine.Close()

	// Seed links & pixels
	px := &links.LinkPixel{
		Name:     "GA4",
		Provider: links.PixelProviderGA4,
		PixelID:  "G-TEST123",
		IsActive: true,
	}
	if err := store.CreatePixel(ctx, px); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateLink(ctx, &links.Link{
		Slug:           "launch",
		DestinationURL: "https://linkx.tr/launch?ref=home#top",
		UTMParams:      links.UTMMap(map[string]string{"utm_source": "laravel"}),
		Status:         links.LinkStatusActive,
		RedirectType:   links.Redirect301,
	}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.CreateLink(ctx, &links.Link{
		Slug:           "pixel-offer",
		DestinationURL: "https://example.com/offer",
		Status:         links.LinkStatusActive,
		RedirectType:   links.Redirect302,
	}, []int64{px.ID}); err != nil {
		t.Fatal(err)
	}
	pwHash, err := links.HashPassword("hunter2")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.CreateLink(ctx, &links.Link{
		Slug:           "vip",
		DestinationURL: "https://example.com/vip",
		Status:         links.LinkStatusActive,
		RedirectType:   links.Redirect302,
		PasswordHash:   &pwHash,
	}, nil); err != nil {
		t.Fatal(err)
	}

	// 1. Plain 301 redirect populates Laravel cache.
	resp := client.WithoutRedirects().Get("/go/launch?src=qr").AssertStatus(http.StatusMovedPermanently)
	loc := resp.Header.Get("Location")
	if !strings.Contains(loc, "ref=home") || !strings.Contains(loc, "utm_source=laravel") || !strings.HasSuffix(loc, "#top") {
		t.Fatalf("unexpected redirect location: %q", loc)
	}
	cacheKey := links.BuildCacheKey("laravel-links:slug:", "launch", nil)
	if has, err := cache.Has(ctx, cacheKey); err != nil || !has {
		t.Fatalf("expected Laravel cache to hold key %q (has=%v, err=%v)", cacheKey, has, err)
	}

	// 2. Pixel bridge 200 HTML response.
	client.Get("/go/pixel-offer").AssertOK().AssertSee("G-TEST123").AssertSee("window.location.replace")

	// 3. Password challenge flow via Laravel session.
	client.Get("/go/vip").AssertStatus(http.StatusForbidden).AssertSee(`action="/go/vip/verify"`)
	client.Post("/go/vip/verify", url.Values{"password": {"wrong"}}).
		AssertStatus(http.StatusForbidden).
		AssertSee("Invalid password.")
	client.WithoutRedirects().Post("/go/vip/verify", url.Values{"password": {"hunter2"}}).
		AssertStatus(http.StatusFound).
		AssertHeader("Location", "/go/vip")
	client.WithoutRedirects().Get("/go/vip").
		AssertStatus(http.StatusFound).
		AssertHeader("Location", "https://example.com/vip")

	// 4. Missing slug returns 404.
	client.Get("/go/unknown-slug").AssertStatus(http.StatusNotFound)

	// 5. Flush async clicks & verify analytics.
	if err := engine.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	daily, err := laravellinks.AnalyticsFrom(ctx).ClicksPerDay(ctx, links.AnalyticsFilter{})
	if err != nil || len(daily) == 0 || daily[0].TotalClicks < 3 || daily[0].QRScans < 1 {
		t.Fatalf("unexpected Laravel analytics daily: %+v, err=%v", daily, err)
	}
}

func TestTemplateFuncs(t *testing.T) {
	t.Parallel()

	cfg := links.DefaultConfig()
	cfg.Prefix = "go"
	cfg.Domain = "go.linkx.tr"

	tpl, err := template.New("links").Funcs(laravellinks.TemplateFuncs(cfg)).Parse(
		`{{ short_url "offer" }}|{{ short_url "offer" "src=qr" }}`,
	)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := tpl.Execute(&out, nil); err != nil {
		t.Fatal(err)
	}
	want := "https://go.linkx.tr/go/offer|https://go.linkx.tr/go/offer?src=qr"
	if out.String() != want {
		t.Fatalf("template output = %q, want %q", out.String(), want)
	}
}
