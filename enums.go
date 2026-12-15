package links

import (
	"fmt"
	"strings"
)

// LinkStatus represents the lifecycle state of a short link.
type LinkStatus string

const (
	// LinkStatusActive allows redirects and click tracking.
	LinkStatusActive LinkStatus = "active"
	// LinkStatusPaused temporarily disables redirects (HTTP 410).
	LinkStatusPaused LinkStatus = "paused"
	// LinkStatusArchived permanently disables redirects (HTTP 410).
	LinkStatusArchived LinkStatus = "archived"
)

// ParseLinkStatus parses a LinkStatus value case-insensitively.
func ParseLinkStatus(raw string) (LinkStatus, error) {
	s := LinkStatus(strings.ToLower(strings.TrimSpace(raw)))
	if !s.IsValid() {
		return "", fmt.Errorf("%w %q; expected active, paused, or archived", ErrInvalidStatus, raw)
	}
	return s, nil
}

// IsValid reports whether s is one of the specification's link statuses.
func (s LinkStatus) IsValid() bool {
	switch s {
	case LinkStatusActive, LinkStatusPaused, LinkStatusArchived:
		return true
	default:
		return false
	}
}

// String returns the canonical string representation of s.
func (s LinkStatus) String() string { return string(s) }

// RedirectType defines the HTTP status code used when redirecting without pixels.
type RedirectType int

const (
	// Redirect301 represents HTTP 301 Moved Permanently.
	Redirect301 RedirectType = 301
	// Redirect302 represents HTTP 302 Found (default).
	Redirect302 RedirectType = 302
	// Redirect307 represents HTTP 307 Temporary Redirect.
	Redirect307 RedirectType = 307
	// Redirect308 represents HTTP 308 Permanent Redirect.
	Redirect308 RedirectType = 308
)

// ParseRedirectType validates an integer HTTP redirect status code.
func ParseRedirectType(code int) (RedirectType, error) {
	rt := RedirectType(code)
	if !rt.IsValid() {
		return 0, fmt.Errorf("%w %d; expected 301, 302, 307, or 308", ErrInvalidRedirectType, code)
	}
	return rt, nil
}

// IsValid reports whether r is one of 301, 302, 307, or 308.
func (r RedirectType) IsValid() bool {
	switch r {
	case Redirect301, Redirect302, Redirect307, Redirect308:
		return true
	default:
		return false
	}
}

// Int returns the integer HTTP status code.
func (r RedirectType) Int() int { return int(r) }

// DeviceType classifies the client device parsed from a User-Agent string.
type DeviceType string

const (
	// DeviceDesktop identifies desktop/laptop browsers.
	DeviceDesktop DeviceType = "desktop"
	// DeviceMobile identifies handheld mobile phones.
	DeviceMobile DeviceType = "mobile"
	// DeviceTablet identifies tablet devices.
	DeviceTablet DeviceType = "tablet"
	// DeviceBot identifies crawlers, social preview fetchers, and CLI clients.
	DeviceBot DeviceType = "bot"
	// DeviceOther is used when the User-Agent header is empty or unrecognized.
	DeviceOther DeviceType = "other"
)

// ParseDeviceType parses a DeviceType value case-insensitively.
func ParseDeviceType(raw string) (DeviceType, error) {
	d := DeviceType(strings.ToLower(strings.TrimSpace(raw)))
	if !d.IsValid() {
		return "", fmt.Errorf("%w %q; expected desktop, mobile, tablet, bot, or other", ErrInvalidDeviceType, raw)
	}
	return d, nil
}

// IsValid reports whether d is a recognized DeviceType.
func (d DeviceType) IsValid() bool {
	switch d {
	case DeviceDesktop, DeviceMobile, DeviceTablet, DeviceBot, DeviceOther:
		return true
	default:
		return false
	}
}

// String returns the canonical string representation of d.
func (d DeviceType) String() string { return string(d) }

// PixelProvider identifies a supported retargeting pixel vendor or custom script.
type PixelProvider string

const (
	// PixelProviderMeta renders a Meta (Facebook) Pixel snippet.
	PixelProviderMeta PixelProvider = "meta"
	// PixelProviderTikTok renders a TikTok Pixel snippet.
	PixelProviderTikTok PixelProvider = "tiktok"
	// PixelProviderGA4 renders a Google Analytics 4 gtag snippet.
	PixelProviderGA4 PixelProvider = "ga4"
	// PixelProviderSnapchat renders a Snapchat Pixel snippet.
	PixelProviderSnapchat PixelProvider = "snapchat"
	// PixelProviderCustom renders an opt-in user-supplied script when enabled.
	PixelProviderCustom PixelProvider = "custom"
)

// ParsePixelProvider parses a PixelProvider value case-insensitively.
func ParsePixelProvider(raw string) (PixelProvider, error) {
	p := PixelProvider(strings.ToLower(strings.TrimSpace(raw)))
	if !p.IsValid() {
		return "", fmt.Errorf("%w %q; expected meta, tiktok, ga4, snapchat, or custom", ErrInvalidPixelProvider, raw)
	}
	return p, nil
}

// IsValid reports whether p is a supported PixelProvider.
func (p PixelProvider) IsValid() bool {
	switch p {
	case PixelProviderMeta, PixelProviderTikTok, PixelProviderGA4, PixelProviderSnapchat, PixelProviderCustom:
		return true
	default:
		return false
	}
}

// String returns the canonical string representation of p.
func (p PixelProvider) String() string { return string(p) }
