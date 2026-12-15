package links_test

import (
	"errors"
	"testing"
	"time"

	links "github.com/Linkxtr/laravel-links-go"
)

func TestEnumsAndParsers(t *testing.T) {
	t.Parallel()

	for _, status := range []string{"active", "paused", "archived", " ACTIVE "} {
		got, err := links.ParseLinkStatus(status)
		if err != nil {
			t.Fatalf("ParseLinkStatus(%q) unexpected error: %v", status, err)
		}
		if !got.IsValid() {
			t.Fatalf("expected %q to be valid", got)
		}
	}
	if _, err := links.ParseLinkStatus("deleted"); !errors.Is(err, links.ErrInvalidStatus) {
		t.Fatalf("expected ErrInvalidStatus, got %v", err)
	}

	for _, code := range []int{301, 302, 307, 308} {
		rt, err := links.ParseRedirectType(code)
		if err != nil || !rt.IsValid() || rt.Int() != code {
			t.Fatalf("ParseRedirectType(%d) = %v, %v", code, rt, err)
		}
	}
	if _, err := links.ParseRedirectType(303); !errors.Is(err, links.ErrInvalidRedirectType) {
		t.Fatalf("expected ErrInvalidRedirectType, got %v", err)
	}

	for _, raw := range []string{"desktop", "mobile", "tablet", "bot", "other"} {
		dt, err := links.ParseDeviceType(raw)
		if err != nil || !dt.IsValid() || dt.String() != raw {
			t.Fatalf("ParseDeviceType(%q) = %v, %v", raw, dt, err)
		}
	}
	if _, err := links.ParseDeviceType("watch"); !errors.Is(err, links.ErrInvalidDeviceType) {
		t.Fatalf("expected ErrInvalidDeviceType, got %v", err)
	}

	for _, raw := range []string{"meta", "tiktok", "ga4", "snapchat", "custom"} {
		pp, err := links.ParsePixelProvider(raw)
		if err != nil || !pp.IsValid() || pp.String() != raw {
			t.Fatalf("ParsePixelProvider(%q) = %v, %v", raw, pp, err)
		}
	}
	if _, err := links.ParsePixelProvider("linkedin"); !errors.Is(err, links.ErrInvalidPixelProvider) {
		t.Fatalf("expected ErrInvalidPixelProvider, got %v", err)
	}
}

func TestCachedLinkHelpers(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)
	past := now.Add(-time.Second)
	future := now.Add(time.Minute)
	maxTen := int64(10)
	secret := "$2a$10$examplehash"

	active := links.CachedLink{
		ID:             1,
		UUID:           "uuid-1",
		Slug:           "launch",
		DestinationURL: "https://example.com",
		Status:         links.LinkStatusActive,
		RedirectType:   links.Redirect302,
		ExpiresAt:      &future,
		MaxClicks:      &maxTen,
		ClicksCount:    9,
		PasswordHash:   &secret,
		Pixels: []links.PixelPayload{
			{Provider: links.PixelProviderMeta, PixelID: "123"},
		},
	}

	if !active.IsActive() {
		t.Fatal("expected IsActive() == true")
	}
	if active.IsExpired(now) {
		t.Fatal("expected IsExpired(now) == false")
	}
	if active.IsLimitReached() {
		t.Fatal("expected IsLimitReached() == false")
	}
	if !active.IsPasswordProtected() {
		t.Fatal("expected IsPasswordProtected() == true")
	}
	if !active.HasPixels() {
		t.Fatal("expected HasPixels() == true")
	}

	// Expiry boundary: expires_at <= now() is expired.
	atBoundary := active
	atBoundary.ExpiresAt = &now
	if !atBoundary.IsExpired(now) {
		t.Fatal("expected expires_at == now to be expired")
	}
	atBoundary.ExpiresAt = &past
	if !atBoundary.IsExpired(now) {
		t.Fatal("expected expires_at < now to be expired")
	}

	// Limit boundary: clicks_count >= max_clicks is limit reached.
	atLimit := active
	atLimit.ClicksCount = 10
	if !atLimit.IsLimitReached() {
		t.Fatal("expected clicks_count == max_clicks to reach limit")
	}
}

func TestSentinelErrorsDistinct(t *testing.T) {
	t.Parallel()

	errs := []error{
		links.ErrLinkNotFound,
		links.ErrLinkExpired,
		links.ErrLinkLimitReached,
		links.ErrPasswordRequired,
		links.ErrInvalidPassword,
		links.ErrCustomScriptsDisabled,
	}
	for i := range errs {
		if errs[i] == nil {
			t.Fatalf("sentinel error %d is nil", i)
		}
		for j := i + 1; j < len(errs); j++ {
			if errors.Is(errs[i], errs[j]) {
				t.Fatalf("sentinel errors %d and %d overlap", i, j)
			}
		}
	}
}
