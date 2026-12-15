package links_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/url"
	"testing"
	"time"

	links "github.com/Linkxtr/laravel-links-go"
)

func strPtr(s string) *string { return &s }

func TestMergeUTMParams(t *testing.T) {
	t.Parallel()

	t.Run("nil or empty utm params returns destination unchanged", func(t *testing.T) {
		raw := "https://example.com/pricing?plan=pro#annual"
		if got := links.MergeUTMParams(raw, nil); got != raw {
			t.Fatalf("got %q, want %q", got, raw)
		}
		if got := links.MergeUTMParams(raw, map[string]*string{
			"utm_source": nil,
			"utm_medium": strPtr(""),
		}); got != raw {
			t.Fatalf("got %q, want %q", got, raw)
		}
	})

	t.Run("preserves non-colliding params, overwrites colliding keys, drops empty/null, keeps port and fragment", func(t *testing.T) {
		dest := "https://example.com:8443/checkout?plan=pro&utm_source=old#summary"
		utm := map[string]*string{
			"utm_source":   strPtr("newsletter"),
			"utm_medium":   strPtr("email"),
			"utm_campaign": strPtr("spring-launch"),
			"utm_content":  nil,
			"utm_term":     strPtr(""),
		}
		got := links.MergeUTMParams(dest, utm)

		parsed, err := url.Parse(got)
		if err != nil {
			t.Fatalf("url.Parse(%q) failed: %v", got, err)
		}
		if parsed.Scheme != "https" || parsed.Host != "example.com:8443" || parsed.Path != "/checkout" || parsed.Fragment != "summary" {
			t.Fatalf("unexpected URL structure: %+v", parsed)
		}
		q := parsed.Query()
		if q.Get("plan") != "pro" || q.Get("utm_source") != "newsletter" || q.Get("utm_medium") != "email" || q.Get("utm_campaign") != "spring-launch" {
			t.Fatalf("unexpected query params: %v", q)
		}
		if q.Has("utm_content") || q.Has("utm_term") {
			t.Fatalf("expected nil/empty UTM params to be dropped: %v", q)
		}
	})

	t.Run("appends query cleanly when destination has no existing query", func(t *testing.T) {
		dest := "https://apps.apple.com/app/id123#reviews"
		got := links.MergeUTMParams(dest, links.UTMMap(map[string]string{
			"utm_source": "qr",
		}))
		want := "https://apps.apple.com/app/id123?utm_source=qr#reviews"
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}

func TestHashIPMonthlyRotation(t *testing.T) {
	t.Parallel()

	may := time.Date(2026, 5, 15, 10, 0, 0, 0, time.UTC)
	june := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	got := links.HashIP("203.0.113.42", "my-secret", may)

	mac := hmac.New(sha256.New, []byte("my-secret-2026-05"))
	mac.Write([]byte("203.0.113.42"))
	want := hex.EncodeToString(mac.Sum(nil))

	if got != want || len(got) != 64 {
		t.Fatalf("HashIP = %q (len=%d), want %q", got, len(got), want)
	}

	nextMonth := links.HashIP("203.0.113.42", "my-secret", june)
	if nextMonth == got {
		t.Fatal("expected IP hash to rotate across months")
	}

	// Empty salt falls back to laravel-links-default-salt; empty IP falls back to 127.0.0.1.
	defaultMac := hmac.New(sha256.New, []byte("laravel-links-default-salt-2026-05"))
	defaultMac.Write([]byte("127.0.0.1"))
	wantDefault := hex.EncodeToString(defaultMac.Sum(nil))
	if gotDefault := links.HashIP("", "", may); gotDefault != wantDefault {
		t.Fatalf("default HashIP = %q, want %q", gotDefault, wantDefault)
	}
}

func TestReferrerDomainAndQRScan(t *testing.T) {
	t.Parallel()

	if got := links.ExtractReferrerDomain(""); got != nil {
		t.Fatalf("expected nil for empty referrer, got %q", *got)
	}
	if got := links.ExtractReferrerDomain("/relative/path"); got != nil {
		t.Fatalf("expected nil for hostless referrer, got %q", *got)
	}
	got := links.ExtractReferrerDomain("https://L.Instagram.COM:443/stories?id=1")
	if got == nil || *got != "l.instagram.com" {
		t.Fatalf("ExtractReferrerDomain = %v, want l.instagram.com", got)
	}

	q := url.Values{"src": {"qr"}, "foo": {"bar"}}
	if !links.IsQRScan(q, "", "") {
		t.Fatal("expected default src=qr to match")
	}
	if links.IsQRScan(url.Values{"src": {"email"}}, "", "") {
		t.Fatal("expected src=email not to match qr")
	}
	if !links.IsQRScan(url.Values{"channel": {"print"}}, "channel", "print") {
		t.Fatal("expected custom channel=print to match")
	}
}
