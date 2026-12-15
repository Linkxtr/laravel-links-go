package links_test

import (
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	links "github.com/Linkxtr/laravel-links-go"
)

func TestGeoDetectors(t *testing.T) {
	t.Parallel()

	cf := links.CloudflareGeoDetector{}
	headers := http.Header{
		"cf-ipcountry":              {"eg"},
		"Cloudfront-Viewer-Country": {"US"},
		"x-city":                    {"  " + strings.Repeat("a", 120) + "  "},
	}
	loc := cf.Detect(headers, "1.2.3.4")
	if loc.CountryCode == nil || *loc.CountryCode != "EG" {
		t.Fatalf("expected EG, got %v", loc.CountryCode)
	}
	if loc.City == nil || len(*loc.City) != 100 {
		t.Fatalf("expected city truncated to 100 chars, got %v", loc.City)
	}

	fallback := cf.Detect(http.Header{
		"CloudFront-Viewer-Country": {"de"},
		"CloudFront-Viewer-City":    {"Berlin"},
	}, "")
	if fallback.CountryCode == nil || *fallback.CountryCode != "DE" || fallback.City == nil || *fallback.City != "Berlin" {
		t.Fatalf("unexpected fallback geo: %+v", fallback)
	}

	invalid := cf.Detect(http.Header{"X-Country-Code": {"USA"}}, "")
	if invalid.CountryCode != nil || invalid.City != nil {
		t.Fatalf("expected invalid country rejected, got %+v", invalid)
	}

	nullDet := links.NullGeoDetector{}
	if g := nullDet.Detect(headers, "1.2.3.4"); g.CountryCode != nil || g.City != nil {
		t.Fatalf("expected NullGeoDetector empty, got %+v", g)
	}

	// MaxMindGeoDetector: missing path or invalid IP -> empty
	mmMissing := links.NewMaxMindGeoDetector("/nonexistent/GeoLite2-City.mmdb", nil)
	if g := mmMissing.Detect(nil, "8.8.8.8"); g.CountryCode != nil || g.City != nil {
		t.Fatalf("expected empty for missing mmdb, got %+v", g)
	}

	// MaxMindGeoDetector with existing temp file + reader hook
	dbFile := filepath.Join(t.TempDir(), "test.mmdb")
	if err := os.WriteFile(dbFile, []byte("stub"), 0o600); err != nil {
		t.Fatal(err)
	}
	mm := links.NewMaxMindGeoDetector(dbFile, links.MaxMindReaderFunc(func(ip net.IP) (string, string, error) {
		if ip.String() == "8.8.8.8" {
			return "us", "Mountain View", nil
		}
		return "", "", errors.New("not found")
	}))
	gotMM := mm.Detect(nil, "8.8.8.8")
	if gotMM.CountryCode == nil || *gotMM.CountryCode != "US" || gotMM.City == nil || *gotMM.City != "Mountain View" {
		t.Fatalf("unexpected MaxMind result: %+v", gotMM)
	}
	if errGeo := mm.Detect(nil, "127.0.0.1"); errGeo.CountryCode != nil || errGeo.City != nil {
		t.Fatalf("expected empty on reader error, got %+v", errGeo)
	}
}

func TestLightweightAgentDetector(t *testing.T) {
	t.Parallel()

	det := links.LightweightAgentDetector{}

	empty := det.Detect("")
	if empty.DeviceType != links.DeviceOther || empty.OS != nil || empty.Browser != nil || empty.IsRobot {
		t.Fatalf("unexpected empty UA profile: %+v", empty)
	}

	cases := []struct {
		name    string
		ua      string
		device  links.DeviceType
		os      string
		browser string
		isRobot bool
	}{
		{
			name:    "googlebot",
			ua:      "Mozilla/5.0 (compatible; Googlebot/2.1; +http://www.google.com/bot.html)",
			device:  links.DeviceBot,
			isRobot: true,
		},
		{
			name:    "curl",
			ua:      "curl/8.5.0",
			device:  links.DeviceBot,
			isRobot: true,
		},
		{
			name:    "iphone safari",
			ua:      "Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.0 Mobile/15E148 Safari/604.1",
			device:  links.DeviceMobile,
			os:      "iOS",
			browser: "Safari",
		},
		{
			name:    "android tablet without mobile",
			ua:      "Mozilla/5.0 (Linux; Android 13; SM-X710) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
			device:  links.DeviceTablet,
			os:      "Android",
			browser: "Chrome",
		},
		{
			name:    "android mobile",
			ua:      "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Mobile Safari/537.36",
			device:  links.DeviceMobile,
			os:      "Android",
			browser: "Chrome",
		},
		{
			name:    "windows 10 edge",
			ua:      "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36 Edg/122.0.0.0",
			device:  links.DeviceDesktop,
			os:      "Windows 10/11",
			browser: "Edge",
		},
		{
			name:    "macos firefox",
			ua:      "Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:124.0) Gecko/20100101 Firefox/124.0",
			device:  links.DeviceDesktop,
			os:      "macOS",
			browser: "Firefox",
		},
		{
			name:    "windows touch tablet",
			ua:      "Mozilla/5.0 (Windows NT 10.0; Win64; x64; Touch) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36",
			device:  links.DeviceTablet,
			os:      "Windows 10/11",
			browser: "Chrome",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := det.Detect(tc.ua)
			if got.DeviceType != tc.device || got.IsRobot != tc.isRobot {
				t.Fatalf("device/bot mismatch: got %+v, want device=%s robot=%v", got, tc.device, tc.isRobot)
			}
			gotOS := ""
			if got.OS != nil {
				gotOS = *got.OS
			}
			gotBrowser := ""
			if got.Browser != nil {
				gotBrowser = *got.Browser
			}
			if gotOS != tc.os || gotBrowser != tc.browser {
				t.Fatalf("os/browser mismatch: got (%q, %q), want (%q, %q)", gotOS, gotBrowser, tc.os, tc.browser)
			}
		})
	}
}

func TestPixelScriptRendererAndBridgeXSSSafety(t *testing.T) {
	t.Parallel()

	xssID := `123"</script><script>alert('xss')&`
	renderer := links.PixelScriptRenderer{AllowCustomScripts: false}

	metaHTML, err := renderer.Render(links.PixelPayload{
		Provider: links.PixelProviderMeta,
		PixelID:  xssID,
	})
	if err != nil {
		t.Fatalf("Meta Render failed: %v", err)
	}
	if strings.Contains(metaHTML, "</script><script>alert") {
		t.Fatalf("raw XSS payload leaked into Meta script:\n%s", metaHTML)
	}
	if !strings.Contains(metaHTML, `\u003c/script\u003e`) || !strings.Contains(metaHTML, `\u0027xss\u0027`) {
		t.Fatalf("expected JSON hex escaping in Meta script:\n%s", metaHTML)
	}

	for _, provider := range []links.PixelProvider{links.PixelProviderTikTok, links.PixelProviderGA4, links.PixelProviderSnapchat} {
		out, err := renderer.Render(links.PixelPayload{Provider: provider, PixelID: "PX-999"})
		if err != nil || out == "" {
			t.Fatalf("provider %s failed: out=%q err=%v", provider, out, err)
		}
	}

	custom := "<script>console.log('ok')</script>"
	if _, err := renderer.Render(links.PixelPayload{Provider: links.PixelProviderCustom, CustomScript: &custom}); !errors.Is(err, links.ErrCustomScriptsDisabled) {
		t.Fatalf("expected ErrCustomScriptsDisabled, got %v", err)
	}

	// RenderAll skips disabled custom pixels cleanly.
	allWhenDisabled, err := renderer.RenderAll([]links.PixelPayload{
		{Provider: links.PixelProviderCustom, CustomScript: &custom},
	})
	if err != nil || allWhenDisabled != "" {
		t.Fatalf("expected empty output when custom disabled, got %q, err=%v", allWhenDisabled, err)
	}

	rendererAllowed := links.PixelScriptRenderer{AllowCustomScripts: true}
	customOut, err := rendererAllowed.Render(links.PixelPayload{Provider: links.PixelProviderCustom, CustomScript: &custom})
	if err != nil || customOut != custom {
		t.Fatalf("expected custom script rendered, got %q err=%v", customOut, err)
	}

	// Pixel Bridge page XSS & delay check.
	destXSS := `https://example.com/?q=</script><script>alert("1")&a='b'`
	page, err := links.RenderPixelBridgePage(destXSS, metaHTML, 250)
	if err != nil {
		t.Fatalf("RenderPixelBridgePage failed: %v", err)
	}
	if !strings.Contains(page, `<meta http-equiv="refresh" content="1;url=`) {
		t.Fatalf("missing meta refresh fallback:\n%s", page)
	}
	if strings.Contains(page, `var destination = "https://example.com/?q=</script>`) {
		t.Fatalf("unescaped destination script tag in bridge:\n%s", page)
	}
	if !strings.Contains(page, "window.location.replace(destination)") || !strings.Contains(page, "250") {
		t.Fatalf("missing JS redirect in bridge:\n%s", page)
	}

	challenge, err := links.RenderPasswordChallengePage("vip-deck", "/l/vip-deck/verify", "Invalid password.")
	if err != nil {
		t.Fatalf("RenderPasswordChallengePage failed: %v", err)
	}
	if !strings.Contains(challenge, "vip-deck") || !strings.Contains(challenge, `role="alert">Invalid password.`) {
		t.Fatalf("unexpected challenge page:\n%s", challenge)
	}
}
