package links

import (
	"net"
	"net/http"
	"os"
	"strings"
)

const maxCityLength = 100

// GeoDetector resolves visitor country code and city from request headers or IP.
type GeoDetector interface {
	Detect(headers http.Header, ipAddress string) GeoLocation
}

// CloudflareGeoDetector resolves GeoLocation from CDN/proxy headers
// (CF-IPCountry, CloudFront-Viewer-Country, X-Country-Code, and matching city headers).
type CloudflareGeoDetector struct{}

// Detect extracts normalized ISO-3166-1 alpha-2 country codes and trimmed cities from headers.
func (CloudflareGeoDetector) Detect(headers http.Header, _ string) GeoLocation {
	normalized := normalizeHeaderMap(headers)
	rawCountry := firstHeaderValue(normalized, "cf-ipcountry", "cloudfront-viewer-country", "x-country-code")
	rawCity := firstHeaderValue(normalized, "cf-ipcity", "cloudfront-viewer-city", "x-city")

	return GeoLocation{
		CountryCode: sanitizeCountryCode(rawCountry),
		City:        sanitizeCityName(rawCity),
	}
}

// MaxMindReader resolves country ISO code and city name for a parsed IP address.
type MaxMindReader interface {
	LookupCity(ip net.IP) (countryCode, city string, err error)
}

// MaxMindReaderFunc adapts a lookup function to the MaxMindReader interface.
type MaxMindReaderFunc func(ip net.IP) (countryCode, city string, err error)

// LookupCity implements MaxMindReader.
func (f MaxMindReaderFunc) LookupCity(ip net.IP) (string, string, error) {
	return f(ip)
}

// MaxMindOpener lazily opens a MaxMind .mmdb reader from a filesystem path.
type MaxMindOpener func(databasePath string) (MaxMindReader, error)

// MaxMindGeoDetector resolves GeoLocation via a local .mmdb database reader hook.
// It gracefully returns empty GeoLocation values when the IP, file, or reader is unavailable.
type MaxMindGeoDetector struct {
	databasePath string
	reader       MaxMindReader
	opener       MaxMindOpener
}

// NewMaxMindGeoDetector constructs a MaxMindGeoDetector backed by databasePath and reader.
func NewMaxMindGeoDetector(databasePath string, reader MaxMindReader) *MaxMindGeoDetector {
	return &MaxMindGeoDetector{
		databasePath: databasePath,
		reader:       reader,
	}
}

// NewMaxMindGeoDetectorWithOpener constructs a MaxMindGeoDetector that opens databasePath via opener.
func NewMaxMindGeoDetectorWithOpener(databasePath string, opener MaxMindOpener) *MaxMindGeoDetector {
	return &MaxMindGeoDetector{
		databasePath: databasePath,
		opener:       opener,
	}
}

// Detect parses ipAddress, verifies databasePath exists, and delegates lookup to the reader hook.
func (m *MaxMindGeoDetector) Detect(_ http.Header, ipAddress string) GeoLocation {
	if m == nil || strings.TrimSpace(ipAddress) == "" || strings.TrimSpace(m.databasePath) == "" {
		return GeoLocation{}
	}
	ip := net.ParseIP(strings.TrimSpace(ipAddress))
	if ip == nil {
		return GeoLocation{}
	}
	info, err := os.Stat(m.databasePath)
	if err != nil || info.IsDir() {
		return GeoLocation{}
	}

	reader := m.resolveReader()
	if reader == nil {
		return GeoLocation{}
	}

	country, city, err := reader.LookupCity(ip)
	if err != nil {
		return GeoLocation{}
	}
	return GeoLocation{
		CountryCode: sanitizeCountryCode(country),
		City:        sanitizeCityName(city),
	}
}

func (m *MaxMindGeoDetector) resolveReader() MaxMindReader {
	if m.reader != nil {
		return m.reader
	}
	if m.opener == nil {
		return nil
	}
	reader, err := m.opener(m.databasePath)
	if err != nil {
		return nil
	}
	return reader
}

// NullGeoDetector disables GeoIP resolution and always returns empty GeoLocation values.
type NullGeoDetector struct{}

// Detect implements GeoDetector by always returning an empty GeoLocation.
func (NullGeoDetector) Detect(http.Header, string) GeoLocation {
	return GeoLocation{}
}

func normalizeHeaderMap(headers http.Header) map[string]string {
	out := make(map[string]string, len(headers))
	for k, vals := range headers {
		if len(vals) == 0 {
			continue
		}
		out[strings.ToLower(k)] = vals[0]
	}
	return out
}

func firstHeaderValue(headers map[string]string, keys ...string) string {
	for _, k := range keys {
		if v, ok := headers[k]; ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func sanitizeCountryCode(raw string) *string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) != 2 {
		return nil
	}
	for i := 0; i < 2; i++ {
		c := trimmed[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return nil
		}
	}
	upper := strings.ToUpper(trimmed)
	return &upper
}

func sanitizeCityName(raw string) *string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	runes := []rune(trimmed)
	if len(runes) > maxCityLength {
		trimmed = string(runes[:maxCityLength])
	}
	return &trimmed
}
