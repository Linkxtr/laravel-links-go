package links

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"strings"
	"time"
)

const defaultIPHashSalt = "laravel-links-default-salt"

// HashIP computes the monthly rotating HMAC-SHA256 hex digest of clientIP using
// baseSalt + "-" + YYYY-MM. Raw IPs are never stored.
func HashIP(clientIP, baseSalt string, at time.Time) string {
	if strings.TrimSpace(baseSalt) == "" {
		baseSalt = defaultIPHashSalt
	}
	if strings.TrimSpace(clientIP) == "" {
		clientIP = "127.0.0.1"
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}

	monthlySalt := baseSalt + "-" + at.Format("2006-01")
	mac := hmac.New(sha256.New, []byte(monthlySalt))
	_, _ = mac.Write([]byte(clientIP))
	return hex.EncodeToString(mac.Sum(nil))
}

// ExtractReferrerDomain returns the lowercased host parsed from referrer, or nil
// when referrer is empty or has no host component.
func ExtractReferrerDomain(referrer string) *string {
	trimmed := strings.TrimSpace(referrer)
	if trimmed == "" {
		return nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil
	}
	host := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	if host == "" {
		return nil
	}
	return &host
}

// IsQRScan reports whether query[param] equals expected (defaulting to src=qr).
func IsQRScan(query url.Values, param, expected string) bool {
	if param == "" {
		param = "src"
	}
	if expected == "" {
		expected = "qr"
	}
	return query.Get(param) == expected
}
