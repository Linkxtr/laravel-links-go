package links

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
)

var slugPattern = regexp.MustCompile(`^[a-zA-Z0-9_\-]+$`)

// LinkFilter scopes link listing queries by tenant, owner, status, or campaign.
type LinkFilter struct {
	TenantID   *string
	OwnerType  *string
	OwnerID    *string
	Status     *LinkStatus
	CampaignID *int64
}

// AnalyticsFilter scopes analytics aggregation queries across time, link, and tenant.
type AnalyticsFilter struct {
	LinkID   *int64
	From     *time.Time
	To       *time.Time
	TenantID *string
}

// LinkStore abstracts persistence for campaigns, links, pixels, clicks, and analytics.
type LinkStore interface {
	CreateCampaign(ctx context.Context, campaign *LinkCampaign) error
	FindCampaignByID(ctx context.Context, id int64, tenantID *string) (*LinkCampaign, error)
	FindCampaignBySlug(ctx context.Context, slug string, tenantID *string) (*LinkCampaign, error)

	CreatePixel(ctx context.Context, pixel *LinkPixel) error
	FindPixelByID(ctx context.Context, id int64, tenantID *string) (*LinkPixel, error)
	UpdatePixel(ctx context.Context, pixel *LinkPixel) error
	DeletePixel(ctx context.Context, id int64, tenantID *string) error

	CreateLink(ctx context.Context, link *Link, pixelIDs []int64) error
	UpdateLink(ctx context.Context, link *Link, pixelIDs *[]int64) error
	DeleteLink(ctx context.Context, id int64, tenantID *string) error
	FindLinkByID(ctx context.Context, id int64, tenantID *string) (*Link, error)
	FindLinkBySlug(ctx context.Context, slug string, tenantID *string) (*Link, error)
	ListLinks(ctx context.Context, filter LinkFilter) ([]Link, error)

	RecordClick(ctx context.Context, click *LinkClick) error

	ClicksPerDay(ctx context.Context, filter AnalyticsFilter) ([]DailyClicksPoint, error)
	CountryByLinkMatrix(ctx context.Context, filter AnalyticsFilter) ([]CountryLinkMatrixRow, error)
	CampaignFunnelComparison(ctx context.Context, filter AnalyticsFilter) ([]CampaignFunnelSummary, error)
}

// IsValidSlug reports whether slug matches the SPEC.md regex [a-zA-Z0-9_\-]+.
func IsValidSlug(slug string) bool {
	return len(slug) > 0 && len(slug) <= 64 && slugPattern.MatchString(slug)
}

func prepareNewLink(link *Link) error {
	if link == nil {
		return ErrInvalidDestinationURL
	}
	if !IsValidSlug(link.Slug) {
		return ErrInvalidSlug
	}
	if strings.TrimSpace(link.DestinationURL) == "" {
		return ErrInvalidDestinationURL
	}
	if link.UUID == "" {
		link.UUID = uuid.NewString()
	}
	if link.Status == "" {
		link.Status = LinkStatusActive
	}
	if !link.Status.IsValid() {
		return ErrInvalidStatus
	}
	if link.RedirectType == 0 {
		link.RedirectType = Redirect302
	}
	if !link.RedirectType.IsValid() {
		return ErrInvalidRedirectType
	}
	now := time.Now().UTC()
	if link.CreatedAt.IsZero() {
		link.CreatedAt = now
	}
	if link.UpdatedAt.IsZero() {
		link.UpdatedAt = now
	}
	return nil
}

func prepareNewCampaign(c *LinkCampaign) error {
	if c == nil || strings.TrimSpace(c.Slug) == "" {
		return ErrInvalidSlug
	}
	if c.UUID == "" {
		c.UUID = uuid.NewString()
	}
	now := time.Now().UTC()
	if c.CreatedAt.IsZero() {
		c.CreatedAt = now
	}
	if c.UpdatedAt.IsZero() {
		c.UpdatedAt = now
	}
	return nil
}

func prepareNewPixel(p *LinkPixel) error {
	if p == nil || !p.Provider.IsValid() {
		return ErrInvalidPixelProvider
	}
	if p.UUID == "" {
		p.UUID = uuid.NewString()
	}
	now := time.Now().UTC()
	if p.CreatedAt.IsZero() {
		p.CreatedAt = now
	}
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = now
	}
	return nil
}

func tenantMatches(recordTenant, queryTenant *string) bool {
	if queryTenant == nil || *queryTenant == "" {
		return true
	}
	return recordTenant != nil && *recordTenant == *queryTenant
}

func stringPtrEquals(a, b *string) bool {
	if b == nil || *b == "" {
		return true
	}
	return a != nil && *a == *b
}

func clickMatchesFilter(click LinkClick, filter AnalyticsFilter) bool {
	if !tenantMatches(click.TenantID, filter.TenantID) {
		return false
	}
	if filter.LinkID != nil && click.LinkID != *filter.LinkID {
		return false
	}
	if filter.From != nil && click.CreatedAt.Before(*filter.From) {
		return false
	}
	if filter.To != nil && click.CreatedAt.After(*filter.To) {
		return false
	}
	return true
}
