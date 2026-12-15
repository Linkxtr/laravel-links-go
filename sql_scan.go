package links

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"
)

type rowScanner interface {
	Scan(dest ...any) error
}

var sqlTimeLayouts = []string{
	"2006-01-02 15:04:05.999999999Z07:00",
	"2006-01-02T15:04:05.999999999Z07:00",
	"2006-01-02 15:04:05.999999999",
	"2006-01-02T15:04:05.999999999",
	"2006-01-02 15:04:05",
	"2006-01-02",
}

func parseFlexibleTime(src any) (time.Time, bool, error) {
	if src == nil {
		return time.Time{}, false, nil
	}
	switch v := src.(type) {
	case time.Time:
		return v.UTC(), true, nil
	case string:
		if v == "" {
			return time.Time{}, false, nil
		}
		for _, layout := range sqlTimeLayouts {
			if t, err := time.ParseInLocation(layout, v, time.UTC); err == nil {
				return t.UTC(), true, nil
			}
		}
		return time.Time{}, false, fmt.Errorf("links: cannot parse timestamp %q", v)
	case []byte:
		return parseFlexibleTime(string(v))
	default:
		return time.Time{}, false, fmt.Errorf("links: unsupported timestamp type %T", src)
	}
}

func scanCampaignRow(row rowScanner) (*LinkCampaign, error) {
	var c LinkCampaign
	var tenantID, ownerType, ownerID, desc, utmSrc, utmMed, utmCamp sql.NullString
	var startsRaw, endsRaw, createdRaw, updatedRaw any

	err := row.Scan(
		&c.ID, &c.UUID, &tenantID, &ownerType, &ownerID, &c.Name, &c.Slug,
		&desc, &utmSrc, &utmMed, &utmCamp, &c.IsActive,
		&startsRaw, &endsRaw, &createdRaw, &updatedRaw,
	)
	if err != nil {
		return nil, err
	}
	c.TenantID = nullStringPtr(tenantID)
	c.OwnerType = nullStringPtr(ownerType)
	c.OwnerID = nullStringPtr(ownerID)
	c.Description = nullStringPtr(desc)
	c.UTMSource = nullStringPtr(utmSrc)
	c.UTMMedium = nullStringPtr(utmMed)
	c.UTMCampaign = nullStringPtr(utmCamp)

	if t, ok, err := parseFlexibleTime(startsRaw); err != nil {
		return nil, err
	} else if ok {
		c.StartsAt = &t
	}
	if t, ok, err := parseFlexibleTime(endsRaw); err != nil {
		return nil, err
	} else if ok {
		c.EndsAt = &t
	}
	if t, ok, err := parseFlexibleTime(createdRaw); err != nil {
		return nil, err
	} else if ok {
		c.CreatedAt = t
	}
	if t, ok, err := parseFlexibleTime(updatedRaw); err != nil {
		return nil, err
	} else if ok {
		c.UpdatedAt = t
	}
	return &c, nil
}

func scanPixelRow(row rowScanner) (*LinkPixel, error) {
	var p LinkPixel
	var tenantID, ownerType, ownerID, customScript sql.NullString
	var provider string
	var createdRaw, updatedRaw any

	err := row.Scan(
		&p.ID, &p.UUID, &tenantID, &ownerType, &ownerID, &p.Name,
		&provider, &p.PixelID, &customScript, &p.IsActive, &createdRaw, &updatedRaw,
	)
	if err != nil {
		return nil, err
	}
	p.TenantID = nullStringPtr(tenantID)
	p.OwnerType = nullStringPtr(ownerType)
	p.OwnerID = nullStringPtr(ownerID)
	p.CustomScript = nullStringPtr(customScript)
	p.Provider = PixelProvider(provider)

	if t, ok, err := parseFlexibleTime(createdRaw); err != nil {
		return nil, err
	} else if ok {
		p.CreatedAt = t
	}
	if t, ok, err := parseFlexibleTime(updatedRaw); err != nil {
		return nil, err
	} else if ok {
		p.UpdatedAt = t
	}
	return &p, nil
}

func scanLinkRow(row rowScanner) (*Link, error) {
	var l Link
	var tenantID, ownerType, ownerID, title, utmJSON, passwordHash, qrJSON sql.NullString
	var campaignID, maxClicks, createdBy sql.NullInt64
	var status string
	var redirectCode int
	var expiresRaw, createdRaw, updatedRaw any

	err := row.Scan(
		&l.ID, &l.UUID, &tenantID, &ownerType, &ownerID, &campaignID,
		&l.Slug, &l.DestinationURL, &title, &utmJSON, &status, &redirectCode,
		&expiresRaw, &maxClicks, &l.ClicksCount, &passwordHash, &qrJSON,
		&createdBy, &createdRaw, &updatedRaw,
	)
	if err != nil {
		return nil, err
	}
	l.TenantID = nullStringPtr(tenantID)
	l.OwnerType = nullStringPtr(ownerType)
	l.OwnerID = nullStringPtr(ownerID)
	l.CampaignID = nullInt64Ptr(campaignID)
	l.Title = nullStringPtr(title)
	l.Status = LinkStatus(status)
	l.RedirectType = RedirectType(redirectCode)
	l.MaxClicks = nullInt64Ptr(maxClicks)
	l.PasswordHash = nullStringPtr(passwordHash)
	l.CreatedBy = nullInt64Ptr(createdBy)

	if utmJSON.Valid && utmJSON.String != "" {
		if err := json.Unmarshal([]byte(utmJSON.String), &l.UTMParams); err != nil {
			return nil, err
		}
	}
	if qrJSON.Valid && qrJSON.String != "" {
		if err := json.Unmarshal([]byte(qrJSON.String), &l.QROptions); err != nil {
			return nil, err
		}
	}
	if t, ok, err := parseFlexibleTime(expiresRaw); err != nil {
		return nil, err
	} else if ok {
		l.ExpiresAt = &t
	}
	if t, ok, err := parseFlexibleTime(createdRaw); err != nil {
		return nil, err
	} else if ok {
		l.CreatedAt = t
	}
	if t, ok, err := parseFlexibleTime(updatedRaw); err != nil {
		return nil, err
	} else if ok {
		l.UpdatedAt = t
	}
	return &l, nil
}

func nullStringPtr(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	s := ns.String
	return &s
}

func nullInt64Ptr(ni sql.NullInt64) *int64 {
	if !ni.Valid {
		return nil
	}
	v := ni.Int64
	return &v
}
