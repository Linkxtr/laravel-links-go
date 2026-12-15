// Package laravellinks integrates github.com/Linkxtr/laravel-links-go with
// go.laravel.com (LARAVEL_LINKS_* environment config, Laravel cache backend,
// web.Handler routes, template helpers, console commands, and laravel.Package).
package laravellinks

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/config"

	links "github.com/Linkxtr/laravel-links-go"
)

// LoadConfigFromEnv loads short-link defaults from LARAVEL_LINKS_* environment variables.
// When no *config.Env is provided, it reads from config.ReadEnv(config.Root()).
func LoadConfigFromEnv(envs ...*config.Env) (links.Config, error) {
	var env *config.Env
	if len(envs) > 0 && envs[0] != nil {
		env = envs[0]
	} else {
		env = config.ReadEnv(config.Root())
	}

	cfg := links.DefaultConfig()
	cfg.RoutesEnabled = env.Bool("LARAVEL_LINKS_ROUTES_ENABLED", cfg.RoutesEnabled)
	if prefix := strings.TrimSpace(env.String("LARAVEL_LINKS_PREFIX", "")); prefix != "" {
		cfg.Prefix = strings.Trim(prefix, "/")
	}
	cfg.Domain = strings.TrimSpace(env.String("LARAVEL_LINKS_DOMAIN", ""))
	cfg.DefaultRedirectType = envValue(env, "LARAVEL_LINKS_DEFAULT_REDIRECT_TYPE", cfg.DefaultRedirectType, parseRedirectType)

	if col := strings.TrimSpace(env.String("LARAVEL_LINKS_TENANCY_COLUMN", "")); col != "" {
		cfg.TenancyColumn = col
	}
	cfg.OwnerEnabled = env.Bool("LARAVEL_LINKS_OWNER_ENABLED", cfg.OwnerEnabled)
	if drv, ok := env.Lookup("LARAVEL_LINKS_GEO_DRIVER"); ok && strings.TrimSpace(drv) != "" {
		cfg.GeoDriver = strings.ToLower(strings.TrimSpace(drv))
	}
	cfg.MaxMindDatabasePath = strings.TrimSpace(env.String("LARAVEL_LINKS_MAXMIND_DATABASE_PATH", ""))
	cfg.PixelDelayMS = envValue(env, "LARAVEL_LINKS_PIXEL_DELAY_MS", cfg.PixelDelayMS, parseNonNegativeInt)
	cfg.AllowCustomScripts = env.Bool("LARAVEL_LINKS_ALLOW_CUSTOM_SCRIPTS", cfg.AllowCustomScripts)
	cfg.CacheEnabled = env.Bool("LARAVEL_LINKS_CACHE_ENABLED", cfg.CacheEnabled)
	cfg.CacheStore = strings.TrimSpace(env.String("LARAVEL_LINKS_CACHE_STORE", ""))
	if cp := env.String("LARAVEL_LINKS_CACHE_PREFIX", ""); cp != "" {
		cfg.CachePrefix = cp
	}
	if _, ok := env.Lookup("LARAVEL_LINKS_CACHE_TTL"); ok {
		cfg.CacheTTL = envValue(env, "LARAVEL_LINKS_CACHE_TTL", cfg.CacheTTL, parseTTLDuration)
	}

	if salt := strings.TrimSpace(env.String("LARAVEL_LINKS_IP_HASH_SALT", "")); salt != "" {
		cfg.IPHashSalt = salt
	} else if appKey := strings.TrimSpace(env.String("APP_KEY", "")); appKey != "" {
		cfg.IPHashSalt = appKey
	}

	if qp := strings.TrimSpace(env.String("LARAVEL_LINKS_QR_QUERY_PARAM", "")); qp != "" {
		cfg.QRQueryParam = qp
	}
	if qv := strings.TrimSpace(env.String("LARAVEL_LINKS_QR_QUERY_VALUE", "")); qv != "" {
		cfg.QRQueryValue = qv
	}

	if err := env.Err(); err != nil {
		return cfg, err
	}
	return cfg.WithDefaults(), nil
}

// GeoDetectorFromConfig builds the configured links.GeoDetector ("cloudflare", "maxmind", or "null"/"none").
func GeoDetectorFromConfig(cfg links.Config, opener ...links.MaxMindOpener) links.GeoDetector {
	switch strings.ToLower(strings.TrimSpace(cfg.GeoDriver)) {
	case "null", "none", "disabled":
		return links.NullGeoDetector{}
	case "maxmind":
		var op links.MaxMindOpener
		if len(opener) > 0 {
			op = opener[0]
		}
		return links.NewMaxMindGeoDetectorWithOpener(cfg.MaxMindDatabasePath, op)
	default:
		return links.CloudflareGeoDetector{}
	}
}

func envValue[T any](env *config.Env, key string, fallback T, parse func(string) (T, error)) T {
	raw, ok := env.Lookup(key)
	if !ok {
		return fallback
	}
	v, err := parse(raw)
	if err == nil {
		return v
	}
	return env.Value(key, fallback, func(s string) (T, error) {
		val, parseErr := parse(s)
		if parseErr != nil {
			var zero T
			return zero, errors.New("is invalid: " + parseErr.Error())
		}
		return val, nil
	})
}

func parseRedirectType(raw string) (links.RedirectType, error) {
	code, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return 0, errors.New("must be 301, 302, 307, or 308")
	}
	return links.ParseRedirectType(code)
}

func parseNonNegativeInt(raw string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 0 {
		return 0, errors.New("must be a non-negative integer")
	}
	return n, nil
}

func parseTTLDuration(raw string) (time.Duration, error) {
	trimmed := strings.TrimSpace(raw)
	if secs, err := strconv.Atoi(trimmed); err == nil {
		if secs < 0 {
			return 0, errors.New("must be >= 0 seconds")
		}
		return time.Duration(secs) * time.Second, nil
	}
	d, err := time.ParseDuration(trimmed)
	if err != nil || d < 0 {
		return 0, errors.New("must be non-negative seconds or a valid duration")
	}
	return d, nil
}
