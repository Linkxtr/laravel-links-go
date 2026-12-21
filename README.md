# laravel-links-go

[![Go Reference](https://pkg.go.dev/badge/github.com/Linkxtr/laravel-links-go.svg)](https://pkg.go.dev/github.com/Linkxtr/laravel-links-go)
[![Go Report Card](https://goreportcard.com/badge/github.com/Linkxtr/laravel-links-go)](https://goreportcard.com/report/github.com/Linkxtr/laravel-links-go)
[![GitHub Release](https://img.shields.io/github/v/release/Linkxtr/laravel-links-go)](https://github.com/Linkxtr/laravel-links-go/releases)
[![Go Version](https://img.shields.io/github/go-mod/go-version/Linkxtr/laravel-links-go/1.x)](go.mod)
[![License](https://img.shields.io/github/license/Linkxtr/laravel-links-go)](LICENSE)
[![CI](https://github.com/Linkxtr/laravel-links-go/actions/workflows/ci.yml/badge.svg?branch=1.x)](https://github.com/Linkxtr/laravel-links-go/actions/workflows/ci.yml)

A clean, modern, pure-Go headless short-link, retargeting pixel bridge, and funnel analytics engine for **Go** and **Laravel for Go** (`go.laravel.com`), engineered with full behavioral parity to [`linkxtr/laravel-links`](https://github.com/Linkxtr/laravel-links) and [`SPEC.md`](https://github.com/Linkxtr/laravel-links/blob/1.x/SPEC.md).

- **100% Pure Go (`CGO_ENABLED=0`)**: Zero CGo, tested with `modernc.org/sqlite` and standard `database/sql` drivers.
- **All 5 Laravel SQL Backends (`SQLDialect` + `SQLSchema` + `SQLStore`)**: Dialect-accurate 5-table DDL migrations, parameter rebinding (`?`, `$1`, `@p1`), date truncation, composite analytics indexes, optional `tenant_id` scoping, and `owner_type`/`owner_id` across **SQLite**, **MySQL**, **MariaDB**, **PostgreSQL**, and **SQL Server**.
- **Thread-Safe In-Memory Backend (`MemoryStore` + `MemoryLinkCache`)**: Zero-dependency `sync.RWMutex` store and TTL cache for standalone apps and unit tests.
- **Cache-First Redirect Lifecycle (`RedirectionEngine`)**: Status/expiry checks (`410`), `max_clicks` enforcement + automatic cache invalidation, bcrypt password gate (`403` + session unlock), QR scan attribution (`?src=qr`), and background async click ingestion.
- **Lossless UTM & Fragment Merging (`MergeUTMParams`)**: Preserves existing query params, overwrites colliding keys, drops empty/nil values, and keeps ports & `#fragments` intact.
- **XSS-Hardened Pixel Bridge (`PixelScriptRenderer`)**: Renders Meta, TikTok, GA4, Snapchat, and opt-in Custom (`AllowCustomScripts`) pixels with JSON hex escaping (`\u003c`, `\u003e`, `\u0026`, `\u0027`, `\u0022`) and `html/template` attribute escaping.
- **Privacy-First IP Hashing & Edge Detectors**: Monthly rotating HMAC-SHA256 `HashIP` (never stores raw IPs), `CloudflareGeoDetector`, `MaxMindGeoDetector` reader hook, `NullGeoDetector`, and in-memory `LightweightAgentDetector` UA/bot heuristics.
- **Portable Funnel Analytics (`Analytics`)**: `ClicksPerDay`, `CountryByLinkMatrix`, and `CampaignFunnelComparison` DTOs.
- **Standard `net/http` & First-Class `go.laravel.com` (`laravellinks`)**: Plug-and-play `links.NewServeMux` or `laravellinks.Package()` with `LARAVEL_LINKS_*` env config, `go.laravel.com/cache`, session-backed password gates, `short_url` template helper, and auto-registered `laravel-links.redirect` / `laravel-links.password.verify` routes.

---

## Installation

```bash
go get github.com/Linkxtr/laravel-links-go@v1.0.0
```

---

## Quick Start (Standalone Pure Go)

```go
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"

	_ "modernc.org/sqlite"

	links "github.com/Linkxtr/laravel-links-go"
)

func main() {
	ctx := context.Background()
	db, err := sql.Open("sqlite", "file:links.db?_pragma=foreign_keys(1)")
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	store, err := links.NewSQLStore(db, links.DialectSQLite)
	if err != nil {
		log.Fatal(err)
	}
	if err := store.Migrate(ctx); err != nil {
		log.Fatal(err)
	}

	_ = store.CreateLink(ctx, &links.Link{
		Slug:           "spring-launch",
		DestinationURL: "https://example.com/pricing?plan=pro#annual",
		UTMParams:      links.UTMMap(map[string]string{"utm_source": "newsletter"}),
		Status:         links.LinkStatusActive,
		RedirectType:   links.Redirect301,
	}, nil)

	engine := links.NewRedirectionEngine(store)
	defer engine.Close()

	log.Fatal(http.ListenAndServe(":8080", links.NewServeMux(engine)))
}
```

---

## Laravel for Go Integration (`laravellinks`)

```go
package main

import (
	laravel "go.laravel.com"

	"github.com/Linkxtr/laravel-links-go/laravellinks"
)

func main() {
	laravel.Run(laravel.Options{
		Packages: []laravel.Package{
			laravellinks.Package(),
		},
	})
}
```

### Environment Variables

| Variable | Default | Description |
| :--- | :--- | :--- |
| `LARAVEL_LINKS_ROUTES_ENABLED` | `true` | Auto-registers `GET /{prefix}/{slug}` (`laravel-links.redirect`) and `POST /{prefix}/{slug}/verify` (`laravel-links.password.verify`). |
| `LARAVEL_LINKS_PREFIX` | `l` | Public short-link URL prefix. |
| `LARAVEL_LINKS_DOMAIN` | `""` | Optional dedicated domain/subdomain for short-link routes. |
| `LARAVEL_LINKS_DEFAULT_REDIRECT_TYPE` | `302` | Fallback redirect status (`301`, `302`, `307`, `308`). |
| `LARAVEL_LINKS_TENANCY_COLUMN` | `tenant_id` | Tenant scoping column name. |
| `LARAVEL_LINKS_OWNER_ENABLED` | `false` | Enables polymorphic owner metadata workflows. |
| `LARAVEL_LINKS_GEO_DRIVER` | `cloudflare` | GeoIP driver (`cloudflare`, `maxmind`, `null`). |
| `LARAVEL_LINKS_MAXMIND_DATABASE_PATH` | `""` | Path to a MaxMind `.mmdb` City database when using `maxmind`. |
| `LARAVEL_LINKS_PIXEL_DELAY_MS` | `250` | Interstitial JS redirect delay in milliseconds on pixel-enabled links. |
| `LARAVEL_LINKS_ALLOW_CUSTOM_SCRIPTS` | `false` | Opt-in gate required to render `PixelProviderCustom` scripts. |
| `LARAVEL_LINKS_CACHE_ENABLED` | `true` | Enables cache-first slug resolution. |
| `LARAVEL_LINKS_CACHE_STORE` | `""` | Named Laravel cache store (defaults to app default store). |
| `LARAVEL_LINKS_CACHE_PREFIX` | `laravel-links:slug:` | Cache key prefix prepended to slugs. |
| `LARAVEL_LINKS_CACHE_TTL` | `86400` | Cache TTL in seconds or Go duration. |
| `LARAVEL_LINKS_IP_HASH_SALT` | `APP_KEY` / default | Base HMAC salt for monthly rotating IP hashes. |
| `LARAVEL_LINKS_QR_QUERY_PARAM` | `src` | Query parameter name checked for QR scan attribution. |
| `LARAVEL_LINKS_QR_QUERY_VALUE` | `qr` | Query parameter value that marks `is_qr_scan = true`. |

### Template Helper

`laravellinks.TemplateFuncs(cfg)` (automatically registered by `laravellinks.Package()`) exposes `short_url`:

```html
<a href="{{ short_url "spring-launch" "src=qr" }}">Scan or Click</a>
```

---

## Verification

```bash
gofmt -l .
go vet ./...
CGO_ENABLED=0 go test -v ./...
go test -race -v ./...
```

---

## License

MIT License — see [LICENSE](LICENSE).
