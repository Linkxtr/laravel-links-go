# Changelog

All notable changes to `github.com/Linkxtr/laravel-links-go` will be documented in this file.

## v0.1.0 - 2026-12-15

### Added
- Full `SPEC.md` v1.0.0 behavioral parity in pure Go (`CGO_ENABLED=0`).
- Enums (`LinkStatus`, `RedirectType`, `DeviceType`, `PixelProvider`), DTOs (`Link`, `CachedLink`, `LinkCampaign`, `LinkPixel`, `LinkClick`, `GeoLocation`, `ClientDeviceProfile`, `PixelPayload`, `DailyClicksPoint`, `CountryLinkMatrixRow`, `CampaignFunnelSummary`), and sentinel errors (`ErrLinkNotFound`, `ErrLinkExpired`, `ErrLinkLimitReached`, `ErrPasswordRequired`, `ErrInvalidPassword`, `ErrCustomScriptsDisabled`).
- `MemoryStore` and `MemoryLinkCache` thread-safe in-memory backends.
- `SQLDialect`, `SQLSchema`, and `SQLStore` supporting SQLite (`modernc.org/sqlite`), MySQL, MariaDB, PostgreSQL, and SQL Server with dialect-accurate 5-table DDL migrations, placeholder rebinding (`?`, `$1`, `@p1`), date truncation, composite indexes, optional `tenant_id` scoping, and polymorphic owner columns.
- `CloudflareGeoDetector`, `MaxMindGeoDetector` reader hook, `NullGeoDetector`, and `LightweightAgentDetector`.
- XSS-hardened `PixelScriptRenderer`, `RenderPixelBridgePage`, and `RenderPasswordChallengePage`.
- Lossless `MergeUTMParams`, monthly rotating HMAC-SHA256 `HashIP`, `ExtractReferrerDomain`, and `IsQRScan`.
- `RedirectionEngine`, `Analytics`, standard `net/http` handlers (`RedirectHandler`, `VerifyPasswordHandler`, `NewServeMux`), and `laravellinks` `go.laravel.com` integration package.
