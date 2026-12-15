package links

import (
	"net/url"
	"strings"
)

// MergeUTMParams losslessly merges non-empty utmParams into destinationURL,
// preserving existing non-colliding query parameters, port, path, and #fragment,
// while overwriting colliding keys with utmParams values.
func MergeUTMParams(destinationURL string, utmParams map[string]*string) string {
	filtered := filterNonEmptyUTM(utmParams)
	if len(filtered) == 0 {
		return destinationURL
	}

	parsed, err := url.Parse(destinationURL)
	if err != nil {
		return appendFallbackQuery(destinationURL, filtered)
	}

	query := parsed.Query()
	for k, v := range filtered {
		query.Set(k, v)
	}
	parsed.RawQuery = query.Encode()
	return parsed.String()
}

func filterNonEmptyUTM(utmParams map[string]*string) map[string]string {
	if len(utmParams) == 0 {
		return nil
	}
	filtered := make(map[string]string, len(utmParams))
	for k, v := range utmParams {
		if v == nil || *v == "" {
			continue
		}
		filtered[k] = *v
	}
	return filtered
}

func appendFallbackQuery(rawURL string, params map[string]string) string {
	base, fragment, hasFragment := strings.Cut(rawURL, "#")
	values := url.Values{}
	for k, v := range params {
		values.Set(k, v)
	}
	separator := "?"
	if strings.Contains(base, "?") {
		separator = "&"
	}
	rebuilt := base + separator + values.Encode()
	if hasFragment {
		rebuilt += "#" + fragment
	}
	return rebuilt
}
