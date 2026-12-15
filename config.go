package links

import "time"

// TableNames defines customizable SQL table names matching SPEC.md.
type TableNames struct {
	Links         string `json:"links"`
	LinkCampaigns string `json:"link_campaigns"`
	LinkPixels    string `json:"link_pixels"`
	LinkPixel     string `json:"link_pixel"`
	LinkClicks    string `json:"link_clicks"`
}

// DefaultTableNames returns the standard Linkxtr Links table names.
func DefaultTableNames() TableNames {
	return TableNames{
		Links:         "links",
		LinkCampaigns: "link_campaigns",
		LinkPixels:    "link_pixels",
		LinkPixel:     "link_pixel",
		LinkClicks:    "link_clicks",
	}
}

// WithDefaults fills any empty table name with its specification default.
func (t TableNames) WithDefaults() TableNames {
	d := DefaultTableNames()
	if t.Links == "" {
		t.Links = d.Links
	}
	if t.LinkCampaigns == "" {
		t.LinkCampaigns = d.LinkCampaigns
	}
	if t.LinkPixels == "" {
		t.LinkPixels = d.LinkPixels
	}
	if t.LinkPixel == "" {
		t.LinkPixel = d.LinkPixel
	}
	if t.LinkClicks == "" {
		t.LinkClicks = d.LinkClicks
	}
	return t
}

// Config configures the redirection engine, pixel bridge, caching, privacy, and routing.
type Config struct {
	RoutesEnabled       bool          `json:"routes_enabled"`
	Prefix              string        `json:"prefix"`
	Domain              string        `json:"domain"`
	DefaultRedirectType RedirectType  `json:"default_redirect_type"`
	TenancyColumn       string        `json:"tenancy_column"`
	OwnerEnabled        bool          `json:"owner_enabled"`
	GeoDriver           string        `json:"geo_driver"`
	MaxMindDatabasePath string        `json:"maxmind_database_path"`
	PixelDelayMS        int           `json:"pixel_delay_ms"`
	AllowCustomScripts  bool          `json:"allow_custom_scripts"`
	CacheEnabled        bool          `json:"cache_enabled"`
	CacheStore          string        `json:"cache_store"`
	CachePrefix         string        `json:"cache_prefix"`
	CacheTTL            time.Duration `json:"cache_ttl"`
	IPHashSalt          string        `json:"ip_hash_salt"`
	QRQueryParam        string        `json:"qr_query_param"`
	QRQueryValue        string        `json:"qr_query_value"`
	TableNames          TableNames    `json:"table_names"`
}

// DefaultConfig returns the specification-compliant default configuration.
func DefaultConfig() Config {
	return Config{
		RoutesEnabled:       true,
		Prefix:              "l",
		DefaultRedirectType: Redirect302,
		TenancyColumn:       "tenant_id",
		OwnerEnabled:        false,
		GeoDriver:           "cloudflare",
		PixelDelayMS:        250,
		AllowCustomScripts:  false,
		CacheEnabled:        true,
		CachePrefix:         "laravel-links:slug:",
		CacheTTL:            24 * time.Hour,
		IPHashSalt:          "laravel-links-default-salt",
		QRQueryParam:        "src",
		QRQueryValue:        "qr",
		TableNames:          DefaultTableNames(),
	}
}

// WithDefaults normalizes empty fields on cfg to specification defaults.
func (c Config) WithDefaults() Config {
	d := DefaultConfig()
	if c.Prefix == "" {
		c.Prefix = d.Prefix
	}
	if !c.DefaultRedirectType.IsValid() {
		c.DefaultRedirectType = d.DefaultRedirectType
	}
	if c.TenancyColumn == "" {
		c.TenancyColumn = d.TenancyColumn
	}
	if c.GeoDriver == "" {
		c.GeoDriver = d.GeoDriver
	}
	if c.PixelDelayMS < 0 {
		c.PixelDelayMS = d.PixelDelayMS
	}
	if c.CachePrefix == "" {
		c.CachePrefix = d.CachePrefix
	}
	if c.CacheTTL <= 0 {
		c.CacheTTL = d.CacheTTL
	}
	if c.IPHashSalt == "" {
		c.IPHashSalt = d.IPHashSalt
	}
	if c.QRQueryParam == "" {
		c.QRQueryParam = d.QRQueryParam
	}
	if c.QRQueryValue == "" {
		c.QRQueryValue = d.QRQueryValue
	}
	c.TableNames = c.TableNames.WithDefaults()
	return c
}
