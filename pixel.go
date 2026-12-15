package links

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"html/template"
	"net/url"
	"strings"
)

// PixelScriptRenderer renders XSS-hardened HTML snippets for retargeting pixels.
type PixelScriptRenderer struct {
	AllowCustomScripts bool
}

// RenderAll renders all pixels joined by newlines, skipping disabled or empty custom scripts.
func (r PixelScriptRenderer) RenderAll(pixels []PixelPayload) (string, error) {
	chunks := make([]string, 0, len(pixels))
	for _, pixel := range pixels {
		rendered, err := r.Render(pixel)
		if errors.Is(err, ErrCustomScriptsDisabled) {
			continue
		}
		if err != nil {
			return "", err
		}
		if rendered != "" {
			chunks = append(chunks, rendered)
		}
	}
	return strings.Join(chunks, "\n"), nil
}

// Render renders a single retargeting pixel payload.
// Custom pixels return ErrCustomScriptsDisabled when AllowCustomScripts is false.
func (r PixelScriptRenderer) Render(pixel PixelPayload) (string, error) {
	switch pixel.Provider {
	case PixelProviderMeta:
		return renderMetaPixel(pixel.PixelID)
	case PixelProviderTikTok:
		return renderTikTokPixel(pixel.PixelID)
	case PixelProviderGA4:
		return renderGA4Pixel(pixel.PixelID)
	case PixelProviderSnapchat:
		return renderSnapchatPixel(pixel.PixelID)
	case PixelProviderCustom:
		if !r.AllowCustomScripts {
			return "", ErrCustomScriptsDisabled
		}
		if pixel.CustomScript == nil {
			return "", nil
		}
		return strings.TrimSpace(*pixel.CustomScript), nil
	default:
		return "", fmt.Errorf("%w: %q", ErrInvalidPixelProvider, pixel.Provider)
	}
}

func renderMetaPixel(pixelID string) (string, error) {
	jsID, err := encodeJSHexString(pixelID)
	if err != nil {
		return "", err
	}
	urlID := html.EscapeString(url.QueryEscape(pixelID))

	return fmt.Sprintf(`<script>
!function(f,b,e,v,n,t,s){if(f.fbq)return;n=f.fbq=function(){n.callMethod?
n.callMethod.apply(n,arguments):n.queue.push(arguments)};if(!f._fbq)f._fbq=n;
n.push=n;n.loaded=!0;n.version='2.0';n.queue=[];t=b.createElement(e);t.async=!0;
t.src=v;s=b.getElementsByTagName(e)[0];s.parentNode.insertBefore(t,s)}(window,
document,'script','https://connect.facebook.net/en_US/fbevents.js');
fbq('init', %s);
fbq('track', 'PageView');
</script>
<noscript><img height="1" width="1" style="display:none" src="https://www.facebook.com/tr?id=%s&amp;ev=PageView&amp;noscript=1" alt=""></noscript>`, jsID, urlID), nil
}

func renderTikTokPixel(pixelID string) (string, error) {
	jsID, err := encodeJSHexString(pixelID)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`<script>
!function(w,d,t){w.TiktokAnalyticsObject=t;var ttq=w[t]=w[t]||[];ttq.methods=["page","track","identify","instances","debug","on","off","once","ready","alias","group","enableCookie","disableCookie"];ttq.setAndDefer=function(t,e){t[e]=function(){t.push([e].concat(Array.prototype.slice.call(arguments,0)))}};for(var i=0;i<ttq.methods.length;i++)ttq.setAndDefer(ttq,ttq.methods[i]);ttq.instance=function(t){for(var e=ttq._i[t]||[],n=0;n<ttq.methods.length;n++)ttq.setAndDefer(e,ttq.methods[n]);return e};ttq.load=function(e,n){var i="https://analytics.tiktok.com/i18n/pixel/events.js";ttq._i=ttq._i||{};ttq._i[e]=[];ttq._i[e]._u=i;ttq._t=ttq._t||{};ttq._t[e]=+new Date;ttq._o=ttq._o||{};ttq._o[e]=n||{};var o=document.createElement("script");o.type="text/javascript";o.async=!0;o.src=i+"?sdkid="+e+"&lib="+t;var a=document.getElementsByTagName("script")[0];a.parentNode.insertBefore(o,a)};
ttq.load(%s);
ttq.page();
}(window,document,'ttq');
</script>`, jsID), nil
}

func renderGA4Pixel(measurementID string) (string, error) {
	jsID, err := encodeJSHexString(measurementID)
	if err != nil {
		return "", err
	}
	urlID := html.EscapeString(url.QueryEscape(measurementID))
	return fmt.Sprintf(`<script async src="https://www.googletagmanager.com/gtag/js?id=%s"></script>
<script>
window.dataLayer = window.dataLayer || [];
function gtag(){dataLayer.push(arguments);}
gtag('js', new Date());
gtag('config', %s);
</script>`, urlID, jsID), nil
}

func renderSnapchatPixel(pixelID string) (string, error) {
	jsID, err := encodeJSHexString(pixelID)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`<script>
(function(e,t,n){if(e.snaptr)return;var a=e.snaptr=function(){a.handleRequest?a.handleRequest.apply(a,arguments):a.queue.push(arguments)};a.queue=[];var s='script';var r=t.createElement(s);r.async=!0;r.src=n;var u=t.getElementsByTagName(s)[0];u.parentNode.insertBefore(r,u);})(window,document,'https://sc-static.net/scevent.min.js');
snaptr('init', %s);
snaptr('track', 'PAGE_VIEW');
</script>`, jsID), nil
}

// encodeJSHexString matches PHP's JSON_HEX_TAG | JSON_HEX_AMP | JSON_HEX_APOS | JSON_HEX_QUOT.
func encodeJSHexString(value string) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	if len(raw) < 2 {
		return string(raw), nil
	}
	inner := string(raw[1 : len(raw)-1])
	replacer := strings.NewReplacer(
		`'`, `\u0027`,
		`\"`, `\u0022`,
	)
	return `"` + replacer.Replace(inner) + `"`, nil
}

var pixelBridgeTemplate = template.Must(template.New("pixel-bridge").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <meta http-equiv="refresh" content="{{.RefreshSeconds}};url={{.DestinationURL}}">
    <title>Redirecting...</title>
    {{.PixelsHTML}}
</head>
<body>
    <noscript>
        <p>Redirecting... <a href="{{.DestinationURL}}">Continue to destination</a></p>
    </noscript>
    <script>
        (function () {
            var destination = {{.DestinationJSON}};
            setTimeout(function () {
                window.location.replace(destination);
            }, {{.DelayMS}});
        })();
    </script>
</body>
</html>`))

// RenderPixelBridgePage renders the XSS-hardened HTTP 200 interstitial HTML Pixel Bridge.
func RenderPixelBridgePage(destinationURL, pixelsHTML string, delayMS int) (string, error) {
	if delayMS < 0 {
		delayMS = 0
	}
	refreshSeconds := 1
	if delayMS > 1000 {
		refreshSeconds = (delayMS + 999) / 1000
	}
	destJSON, err := encodeJSHexString(destinationURL)
	if err != nil {
		return "", err
	}

	var buf bytes.Buffer
	err = pixelBridgeTemplate.Execute(&buf, struct {
		RefreshSeconds  int
		DestinationURL  string
		DestinationJSON template.JS
		PixelsHTML      template.HTML
		DelayMS         int
	}{
		RefreshSeconds:  refreshSeconds,
		DestinationURL:  destinationURL,
		DestinationJSON: template.JS(destJSON),
		PixelsHTML:      template.HTML(pixelsHTML),
		DelayMS:         delayMS,
	})
	if err != nil {
		return "", err
	}
	return buf.String(), nil
}

var passwordChallengeTemplate = template.Must(template.New("password-challenge").Parse(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>Password Protected Short Link</title>
</head>
<body>
    <main>
        <h1>Password Required</h1>
        <p>This destination URL for <code>{{.Slug}}</code> is password protected.</p>
        {{if .Error}}<p role="alert">{{.Error}}</p>{{end}}
        <form method="POST" action="{{.ActionURL}}">
            <label for="password">Password</label>
            <input id="password" type="password" name="password" required autocomplete="current-password">
            <button type="submit">Unlock Link</button>
        </form>
    </main>
</body>
</html>`))

// RenderPasswordChallengePage renders the HTTP 403 HTML form for password-protected short links.
func RenderPasswordChallengePage(slug, actionURL, errMsg string) (string, error) {
	var buf bytes.Buffer
	err := passwordChallengeTemplate.Execute(&buf, struct {
		Slug      string
		ActionURL string
		Error     string
	}{
		Slug:      slug,
		ActionURL: actionURL,
		Error:     errMsg,
	})
	if err != nil {
		return "", err
	}
	return buf.String(), nil
}
