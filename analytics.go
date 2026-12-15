package links

import "context"

// Analytics exposes portable aggregation queries matching SPEC.md section 7.
type Analytics struct {
	store LinkStore
}

// NewAnalytics constructs an Analytics service backed by store.
func NewAnalytics(store LinkStore) *Analytics {
	return &Analytics{store: store}
}

// ClicksPerDay returns daily click, unique visitor, and QR scan counts sorted ascending by date.
func (a *Analytics) ClicksPerDay(ctx context.Context, filter AnalyticsFilter) ([]DailyClicksPoint, error) {
	return a.store.ClicksPerDay(ctx, filter)
}

// CountryByLinkMatrix returns click and unique visitor counts grouped by country and link.
func (a *Analytics) CountryByLinkMatrix(ctx context.Context, filter AnalyticsFilter) ([]CountryLinkMatrixRow, error) {
	return a.store.CountryByLinkMatrix(ctx, filter)
}

// CampaignFunnelComparison compares reach, QR scans, and human vs bot clicks across campaigns.
func (a *Analytics) CampaignFunnelComparison(ctx context.Context, filter AnalyticsFilter) ([]CampaignFunnelSummary, error) {
	return a.store.CampaignFunnelComparison(ctx, filter)
}
