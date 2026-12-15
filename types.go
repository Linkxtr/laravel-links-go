package links

import (
	"maps"
	"time"
)

// Link represents a persisted short link record matching the `links` table.
type Link struct {
	ID             int64              `json:"id"`
	UUID           string             `json:"uuid"`
	TenantID       *string            `json:"tenant_id,omitempty"`
	OwnerType      *string            `json:"owner_type,omitempty"`
	OwnerID        *string            `json:"owner_id,omitempty"`
	CampaignID     *int64             `json:"campaign_id,omitempty"`
	Slug           string             `json:"slug"`
	DestinationURL string             `json:"destination_url"`
	Title          *string            `json:"title,omitempty"`
	UTMParams      map[string]*string `json:"utm_params,omitempty"`
	Status         LinkStatus         `json:"status"`
	RedirectType   RedirectType       `json:"redirect_type"`
	ExpiresAt      *time.Time         `json:"expires_at,omitempty"`
	MaxClicks      *int64             `json:"max_clicks,omitempty"`
	ClicksCount    int64              `json:"clicks_count"`
	PasswordHash   *string            `json:"password_hash,omitempty"`
	QROptions      map[string]any     `json:"qr_options,omitempty"`
	CreatedBy      *int64             `json:"created_by,omitempty"`
	CreatedAt      time.Time          `json:"created_at"`
	UpdatedAt      time.Time          `json:"updated_at"`
	DeletedAt      *time.Time         `json:"deleted_at,omitempty"`
	Pixels         []LinkPixel        `json:"pixels,omitempty"`
}

// ToCachedLink converts a Link (and its active pixels) into a CachedLink DTO.
func (l Link) ToCachedLink() CachedLink {
	pixels := make([]PixelPayload, 0, len(l.Pixels))
	for _, p := range l.Pixels {
		if p.IsActive && p.DeletedAt == nil {
			pixels = append(pixels, p.ToPayload())
		}
	}

	var utmCopy map[string]*string
	if l.UTMParams != nil {
		utmCopy = make(map[string]*string, len(l.UTMParams))
		for k, v := range l.UTMParams {
			utmCopy[k] = cloneStringPtr(v)
		}
	}

	return CachedLink{
		ID:             l.ID,
		UUID:           l.UUID,
		Slug:           l.Slug,
		DestinationURL: l.DestinationURL,
		UTMParams:      utmCopy,
		Status:         l.Status,
		RedirectType:   l.RedirectType,
		ExpiresAt:      cloneTimePtr(l.ExpiresAt),
		MaxClicks:      cloneInt64Ptr(l.MaxClicks),
		ClicksCount:    l.ClicksCount,
		PasswordHash:   cloneStringPtr(l.PasswordHash),
		CampaignID:     cloneInt64Ptr(l.CampaignID),
		TenantID:       cloneStringPtr(l.TenantID),
		Pixels:         pixels,
	}
}

// CachedLink is the cache-first DTO stored for fast slug redirect resolution.
type CachedLink struct {
	ID             int64              `json:"id"`
	UUID           string             `json:"uuid"`
	Slug           string             `json:"slug"`
	DestinationURL string             `json:"destination_url"`
	UTMParams      map[string]*string `json:"utm_params,omitempty"`
	Status         LinkStatus         `json:"status"`
	RedirectType   RedirectType       `json:"redirect_type"`
	ExpiresAt      *time.Time         `json:"expires_at,omitempty"`
	MaxClicks      *int64             `json:"max_clicks,omitempty"`
	ClicksCount    int64              `json:"clicks_count"`
	PasswordHash   *string            `json:"password_hash,omitempty"`
	CampaignID     *int64             `json:"campaign_id,omitempty"`
	TenantID       *string            `json:"tenant_id,omitempty"`
	Pixels         []PixelPayload     `json:"pixels,omitempty"`
}

// IsActive reports whether the link status is active.
func (c CachedLink) IsActive() bool {
	return c.Status == LinkStatusActive
}

// IsExpired reports whether ExpiresAt is set and at or before now (defaults to time.Now()).
func (c CachedLink) IsExpired(now ...time.Time) bool {
	if c.ExpiresAt == nil {
		return false
	}
	ref := time.Now()
	if len(now) > 0 && !now[0].IsZero() {
		ref = now[0]
	}
	return !c.ExpiresAt.After(ref)
}

// IsLimitReached reports whether MaxClicks is set and ClicksCount >= *MaxClicks.
func (c CachedLink) IsLimitReached() bool {
	return c.MaxClicks != nil && c.ClicksCount >= *c.MaxClicks
}

// IsPasswordProtected reports whether a non-empty PasswordHash is configured.
func (c CachedLink) IsPasswordProtected() bool {
	return c.PasswordHash != nil && *c.PasswordHash != ""
}

// HasPixels reports whether at least one active pixel is attached to the link.
func (c CachedLink) HasPixels() bool {
	return len(c.Pixels) > 0
}

// Clone returns a deep copy of c so cached values cannot alias across callers.
func (c CachedLink) Clone() CachedLink {
	out := c
	out.ExpiresAt = cloneTimePtr(c.ExpiresAt)
	out.MaxClicks = cloneInt64Ptr(c.MaxClicks)
	out.PasswordHash = cloneStringPtr(c.PasswordHash)
	out.CampaignID = cloneInt64Ptr(c.CampaignID)
	out.TenantID = cloneStringPtr(c.TenantID)
	if c.UTMParams != nil {
		out.UTMParams = make(map[string]*string, len(c.UTMParams))
		for k, v := range c.UTMParams {
			out.UTMParams[k] = cloneStringPtr(v)
		}
	}
	if c.Pixels != nil {
		out.Pixels = make([]PixelPayload, len(c.Pixels))
		for i, p := range c.Pixels {
			out.Pixels[i] = PixelPayload{
				Provider:     p.Provider,
				PixelID:      p.PixelID,
				CustomScript: cloneStringPtr(p.CustomScript),
			}
		}
	}
	return out
}

// LinkCampaign groups related short links and shared campaign UTM metadata.
type LinkCampaign struct {
	ID          int64      `json:"id"`
	UUID        string     `json:"uuid"`
	TenantID    *string    `json:"tenant_id,omitempty"`
	OwnerType   *string    `json:"owner_type,omitempty"`
	OwnerID     *string    `json:"owner_id,omitempty"`
	Name        string     `json:"name"`
	Slug        string     `json:"slug"`
	Description *string    `json:"description,omitempty"`
	UTMSource   *string    `json:"utm_source,omitempty"`
	UTMMedium   *string    `json:"utm_medium,omitempty"`
	UTMCampaign *string    `json:"utm_campaign,omitempty"`
	IsActive    bool       `json:"is_active"`
	StartsAt    *time.Time `json:"starts_at,omitempty"`
	EndsAt      *time.Time `json:"ends_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	DeletedAt   *time.Time `json:"deleted_at,omitempty"`
}

// LinkPixel defines a retargeting pixel attached to one or more short links.
type LinkPixel struct {
	ID           int64         `json:"id"`
	UUID         string        `json:"uuid"`
	TenantID     *string       `json:"tenant_id,omitempty"`
	OwnerType    *string       `json:"owner_type,omitempty"`
	OwnerID      *string       `json:"owner_id,omitempty"`
	Name         string        `json:"name"`
	Provider     PixelProvider `json:"provider"`
	PixelID      string        `json:"pixel_id"`
	CustomScript *string       `json:"custom_script,omitempty"`
	IsActive     bool          `json:"is_active"`
	CreatedAt    time.Time     `json:"created_at"`
	UpdatedAt    time.Time     `json:"updated_at"`
	DeletedAt    *time.Time    `json:"deleted_at,omitempty"`
}

// ToPayload extracts the renderable PixelPayload from p.
func (p LinkPixel) ToPayload() PixelPayload {
	return PixelPayload{
		Provider:     p.Provider,
		PixelID:      p.PixelID,
		CustomScript: cloneStringPtr(p.CustomScript),
	}
}

// PixelPayload carries the minimal pixel fields needed by PixelScriptRenderer.
type PixelPayload struct {
	Provider     PixelProvider `json:"provider"`
	PixelID      string        `json:"pixel_id"`
	CustomScript *string       `json:"custom_script,omitempty"`
}

// LinkClick represents a single privacy-safe click event stored in `link_clicks`.
type LinkClick struct {
	ID             int64      `json:"id"`
	LinkID         int64      `json:"link_id"`
	CampaignID     *int64     `json:"campaign_id,omitempty"`
	TenantID       *string    `json:"tenant_id,omitempty"`
	IPHash         string     `json:"ip_hash"`
	CountryCode    *string    `json:"country_code,omitempty"`
	City           *string    `json:"city,omitempty"`
	DeviceType     DeviceType `json:"device_type"`
	OS             *string    `json:"os,omitempty"`
	Browser        *string    `json:"browser,omitempty"`
	ReferrerDomain *string    `json:"referrer_domain,omitempty"`
	ReferrerURL    *string    `json:"referrer_url,omitempty"`
	IsRobot        bool       `json:"is_robot"`
	IsQRScan       bool       `json:"is_qr_scan"`
	CreatedAt      time.Time  `json:"created_at"`
}

// GeoLocation holds resolved ISO-3166-1 alpha-2 country code and optional city.
type GeoLocation struct {
	CountryCode *string `json:"country_code,omitempty"`
	City        *string `json:"city,omitempty"`
}

// ClientDeviceProfile holds parsed User-Agent device, OS, browser, and bot flags.
type ClientDeviceProfile struct {
	DeviceType DeviceType `json:"device_type"`
	OS         *string    `json:"os,omitempty"`
	Browser    *string    `json:"browser,omitempty"`
	IsRobot    bool       `json:"is_robot"`
}

// DailyClicksPoint represents aggregated daily click metrics sorted ascending by Date.
type DailyClicksPoint struct {
	Date           string `json:"date"`
	TotalClicks    int    `json:"totalClicks"`
	UniqueVisitors int    `json:"uniqueVisitors"`
	QRScans        int    `json:"qrScans"`
}

// CountryLinkMatrixRow represents click volume per country and link.
type CountryLinkMatrixRow struct {
	CountryCode    string `json:"countryCode"`
	LinkID         int64  `json:"linkId"`
	Slug           string `json:"slug"`
	TotalClicks    int    `json:"totalClicks"`
	UniqueVisitors int    `json:"uniqueVisitors"`
}

// CampaignFunnelSummary compares campaign reach, human vs bot clicks, and QR scans.
type CampaignFunnelSummary struct {
	CampaignID     int64  `json:"campaignId"`
	CampaignName   string `json:"campaignName"`
	CampaignSlug   string `json:"campaignSlug"`
	TotalLinks     int    `json:"totalLinks"`
	TotalClicks    int    `json:"totalClicks"`
	UniqueVisitors int    `json:"uniqueVisitors"`
	QRScans        int    `json:"qrScans"`
	HumanClicks    int    `json:"humanClicks"`
	BotClicks      int    `json:"botClicks"`
}

// UTMMap converts a map[string]string into map[string]*string for Link.UTMParams.
func UTMMap(values map[string]string) map[string]*string {
	if values == nil {
		return nil
	}
	out := make(map[string]*string, len(values))
	for k, v := range values {
		val := v
		out[k] = &val
	}
	return out
}

func cloneStringPtr(v *string) *string {
	if v == nil {
		return nil
	}
	cp := *v
	return &cp
}

func cloneInt64Ptr(v *int64) *int64 {
	if v == nil {
		return nil
	}
	cp := *v
	return &cp
}

func cloneTimePtr(v *time.Time) *time.Time {
	if v == nil {
		return nil
	}
	cp := *v
	return &cp
}

func cloneAnyMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	return maps.Clone(src)
}
