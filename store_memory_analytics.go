package links

import (
	"cmp"
	"context"
	"slices"
)

// ClicksPerDay aggregates clicks, unique visitors, and QR scans grouped by YYYY-MM-DD ascending.
func (s *MemoryStore) ClicksPerDay(_ context.Context, filter AnalyticsFilter) ([]DailyClicksPoint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	type dayAgg struct {
		total    int
		visitors map[string]struct{}
		qrScans  int
	}
	byDate := make(map[string]*dayAgg)

	for _, click := range s.clicks {
		if !clickMatchesFilter(click, filter) {
			continue
		}
		date := click.CreatedAt.UTC().Format("2006-01-02")
		agg, ok := byDate[date]
		if !ok {
			agg = &dayAgg{visitors: make(map[string]struct{})}
			byDate[date] = agg
		}
		agg.total++
		agg.visitors[click.IPHash] = struct{}{}
		if click.IsQRScan {
			agg.qrScans++
		}
	}

	points := make([]DailyClicksPoint, 0, len(byDate))
	for date, agg := range byDate {
		points = append(points, DailyClicksPoint{
			Date:           date,
			TotalClicks:    agg.total,
			UniqueVisitors: len(agg.visitors),
			QRScans:        agg.qrScans,
		})
	}
	slices.SortFunc(points, func(a, b DailyClicksPoint) int {
		return cmp.Compare(a.Date, b.Date)
	})
	return points, nil
}

// CountryByLinkMatrix aggregates clicks and unique visitors by country and link,
// sorting by totalClicks DESC, linkId ASC, countryCode ASC.
func (s *MemoryStore) CountryByLinkMatrix(_ context.Context, filter AnalyticsFilter) ([]CountryLinkMatrixRow, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	type matrixKey struct {
		country string
		linkID  int64
	}
	type matrixAgg struct {
		slug     string
		total    int
		visitors map[string]struct{}
	}
	groups := make(map[matrixKey]*matrixAgg)

	for _, click := range s.clicks {
		if !clickMatchesFilter(click, filter) {
			continue
		}
		link, ok := s.links[click.LinkID]
		if !ok {
			continue
		}
		country := "UNKNOWN"
		if click.CountryCode != nil && *click.CountryCode != "" {
			country = *click.CountryCode
		}
		k := matrixKey{country: country, linkID: click.LinkID}
		agg, exists := groups[k]
		if !exists {
			agg = &matrixAgg{slug: link.Slug, visitors: make(map[string]struct{})}
			groups[k] = agg
		}
		agg.total++
		agg.visitors[click.IPHash] = struct{}{}
	}

	rows := make([]CountryLinkMatrixRow, 0, len(groups))
	for k, agg := range groups {
		rows = append(rows, CountryLinkMatrixRow{
			CountryCode:    k.country,
			LinkID:         k.linkID,
			Slug:           agg.slug,
			TotalClicks:    agg.total,
			UniqueVisitors: len(agg.visitors),
		})
	}
	slices.SortFunc(rows, func(a, b CountryLinkMatrixRow) int {
		if c := cmp.Compare(b.TotalClicks, a.TotalClicks); c != 0 {
			return c
		}
		if c := cmp.Compare(a.LinkID, b.LinkID); c != 0 {
			return c
		}
		return cmp.Compare(a.CountryCode, b.CountryCode)
	})
	return rows, nil
}

// CampaignFunnelComparison aggregates reach, QR scans, and human vs bot clicks per campaign,
// sorted by totalClicks DESC.
func (s *MemoryStore) CampaignFunnelComparison(_ context.Context, filter AnalyticsFilter) ([]CampaignFunnelSummary, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	linkCounts := make(map[int64]int)
	for _, l := range s.links {
		if l.DeletedAt == nil && l.CampaignID != nil && tenantMatches(l.TenantID, filter.TenantID) {
			linkCounts[*l.CampaignID]++
		}
	}

	type campAgg struct {
		total    int
		visitors map[string]struct{}
		qr       int
		human    int
		bot      int
	}
	stats := make(map[int64]*campAgg)
	for _, click := range s.clicks {
		if click.CampaignID == nil || !clickMatchesFilter(click, AnalyticsFilter{From: filter.From, To: filter.To, TenantID: filter.TenantID}) {
			continue
		}
		agg, ok := stats[*click.CampaignID]
		if !ok {
			agg = &campAgg{visitors: make(map[string]struct{})}
			stats[*click.CampaignID] = agg
		}
		agg.total++
		agg.visitors[click.IPHash] = struct{}{}
		if click.IsQRScan {
			agg.qr++
		}
		if click.IsRobot {
			agg.bot++
		} else {
			agg.human++
		}
	}

	var out []CampaignFunnelSummary
	for _, c := range s.campaigns {
		if c.DeletedAt != nil || !tenantMatches(c.TenantID, filter.TenantID) {
			continue
		}
		agg := stats[c.ID]
		summary := CampaignFunnelSummary{
			CampaignID:   c.ID,
			CampaignName: c.Name,
			CampaignSlug: c.Slug,
			TotalLinks:   linkCounts[c.ID],
		}
		if agg != nil {
			summary.TotalClicks = agg.total
			summary.UniqueVisitors = len(agg.visitors)
			summary.QRScans = agg.qr
			summary.HumanClicks = agg.human
			summary.BotClicks = agg.bot
		}
		out = append(out, summary)
	}
	slices.SortFunc(out, func(a, b CampaignFunnelSummary) int {
		if c := cmp.Compare(b.TotalClicks, a.TotalClicks); c != 0 {
			return c
		}
		return cmp.Compare(a.CampaignID, b.CampaignID)
	})
	return out, nil
}
