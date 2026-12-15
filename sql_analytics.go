package links

import (
	"context"
	"fmt"
	"strings"
)

// BuildClicksPerDayQuery constructs the dialect-rebound SQL query and args for ClicksPerDay.
func (s *SQLStore) BuildClicksPerDayQuery(filter AnalyticsFilter) (string, []any) {
	clicksTbl := s.dialect.Quote(s.tables.LinkClicks)
	dateExpr := s.dialect.DateTruncExpr("created_at")
	where, args := s.clickWhereClauses("", filter)

	rawSQL := fmt.Sprintf(
		`SELECT %s AS click_date, COUNT(*) AS total_clicks, COUNT(DISTINCT ip_hash) AS unique_visitors,
		        COALESCE(SUM(CASE WHEN is_qr_scan = %s THEN 1 ELSE 0 END), 0) AS qr_scans
		 FROM %s%s
		 GROUP BY %s
		 ORDER BY click_date ASC`,
		dateExpr, s.dialect.trueLiteral(), clicksTbl, where, dateExpr,
	)
	return s.dialect.Rebind(rawSQL), args
}

// ClicksPerDay aggregates clicks, unique visitors, and QR scans grouped by YYYY-MM-DD ascending.
func (s *SQLStore) ClicksPerDay(ctx context.Context, filter AnalyticsFilter) ([]DailyClicksPoint, error) {
	query, args := s.BuildClicksPerDayQuery(filter)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []DailyClicksPoint
	for rows.Next() {
		var pt DailyClicksPoint
		if err := rows.Scan(&pt.Date, &pt.TotalClicks, &pt.UniqueVisitors, &pt.QRScans); err != nil {
			return nil, err
		}
		out = append(out, pt)
	}
	return out, rows.Err()
}

// BuildCountryByLinkMatrixQuery constructs the dialect-rebound SQL query and args for CountryByLinkMatrix.
func (s *SQLStore) BuildCountryByLinkMatrixQuery(filter AnalyticsFilter) (string, []any) {
	clicksTbl := s.dialect.Quote(s.tables.LinkClicks)
	linksTbl := s.dialect.Quote(s.tables.Links)
	countryExpr := s.dialect.nullIfEmpty("c.country_code")
	where, args := s.clickWhereClauses("c.", filter)

	rawSQL := fmt.Sprintf(
		`SELECT %s AS country_code, c.link_id, l.slug, COUNT(*) AS total_clicks, COUNT(DISTINCT c.ip_hash) AS unique_visitors
		 FROM %s c
		 INNER JOIN %s l ON l.id = c.link_id%s
		 GROUP BY %s, c.link_id, l.slug
		 ORDER BY total_clicks DESC, c.link_id ASC, country_code ASC`,
		countryExpr, clicksTbl, linksTbl, where, countryExpr,
	)
	return s.dialect.Rebind(rawSQL), args
}

// CountryByLinkMatrix aggregates clicks and unique visitors by country code and link.
func (s *SQLStore) CountryByLinkMatrix(ctx context.Context, filter AnalyticsFilter) ([]CountryLinkMatrixRow, error) {
	query, args := s.BuildCountryByLinkMatrixQuery(filter)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CountryLinkMatrixRow
	for rows.Next() {
		var row CountryLinkMatrixRow
		if err := rows.Scan(&row.CountryCode, &row.LinkID, &row.Slug, &row.TotalClicks, &row.UniqueVisitors); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

// BuildCampaignFunnelQuery constructs the dialect-rebound SQL query and args for CampaignFunnelComparison.
func (s *SQLStore) BuildCampaignFunnelQuery(filter AnalyticsFilter) (string, []any) {
	campTbl := s.dialect.Quote(s.tables.LinkCampaigns)
	linksTbl := s.dialect.Quote(s.tables.Links)
	clicksTbl := s.dialect.Quote(s.tables.LinkClicks)
	tenantCol := s.dialect.Quote(s.tenancyColumn)

	var args []any

	linksTenant := ""
	if filter.TenantID != nil && *filter.TenantID != "" {
		linksTenant = fmt.Sprintf(" AND %s = ?", tenantCol)
		args = append(args, *filter.TenantID)
	}

	var clickConds []string
	clickConds = append(clickConds, "k.campaign_id = c.id")
	if filter.From != nil {
		clickConds = append(clickConds, "k.created_at >= ?")
		args = append(args, s.dialect.bindTime(*filter.From))
	}
	if filter.To != nil {
		clickConds = append(clickConds, "k.created_at <= ?")
		args = append(args, s.dialect.bindTime(*filter.To))
	}
	if filter.TenantID != nil && *filter.TenantID != "" {
		clickConds = append(clickConds, "k."+tenantCol+" = ?")
		args = append(args, *filter.TenantID)
	}

	campWhere := "c.deleted_at IS NULL"
	if filter.TenantID != nil && *filter.TenantID != "" {
		campWhere += " AND c." + tenantCol + " = ?"
		args = append(args, *filter.TenantID)
	}

	falseLit := "0"
	if s.dialect != DialectSQLite && s.dialect != DialectSQLServer {
		falseLit = "FALSE"
	}

	rawSQL := fmt.Sprintf(
		`SELECT c.id, c.name, c.slug, COALESCE(lc.total_links, 0) AS total_links,
		        COUNT(k.id) AS total_clicks,
		        COUNT(DISTINCT k.ip_hash) AS unique_visitors,
		        COALESCE(SUM(CASE WHEN k.is_qr_scan = %s THEN 1 ELSE 0 END), 0) AS qr_scans,
		        COALESCE(SUM(CASE WHEN k.id IS NOT NULL AND k.is_robot = %s THEN 1 ELSE 0 END), 0) AS human_clicks,
		        COALESCE(SUM(CASE WHEN k.is_robot = %s THEN 1 ELSE 0 END), 0) AS bot_clicks
		 FROM %s c
		 LEFT JOIN (
		     SELECT campaign_id, COUNT(*) AS total_links
		     FROM %s
		     WHERE deleted_at IS NULL%s
		     GROUP BY campaign_id
		 ) lc ON lc.campaign_id = c.id
		 LEFT JOIN %s k ON %s
		 WHERE %s
		 GROUP BY c.id, c.name, c.slug, lc.total_links
		 ORDER BY total_clicks DESC, c.id ASC`,
		s.dialect.trueLiteral(), falseLit, s.dialect.trueLiteral(),
		campTbl, linksTbl, linksTenant, clicksTbl, strings.Join(clickConds, " AND "), campWhere,
	)
	return s.dialect.Rebind(rawSQL), args
}

// CampaignFunnelComparison compares reach, QR scans, and human vs bot clicks across campaigns.
func (s *SQLStore) CampaignFunnelComparison(ctx context.Context, filter AnalyticsFilter) ([]CampaignFunnelSummary, error) {
	query, args := s.BuildCampaignFunnelQuery(filter)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []CampaignFunnelSummary
	for rows.Next() {
		var row CampaignFunnelSummary
		if err := rows.Scan(
			&row.CampaignID, &row.CampaignName, &row.CampaignSlug,
			&row.TotalLinks, &row.TotalClicks, &row.UniqueVisitors,
			&row.QRScans, &row.HumanClicks, &row.BotClicks,
		); err != nil {
			return nil, err
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *SQLStore) clickWhereClauses(alias string, filter AnalyticsFilter) (string, []any) {
	var clauses []string
	var args []any
	if filter.LinkID != nil {
		clauses = append(clauses, alias+"link_id = ?")
		args = append(args, *filter.LinkID)
	}
	if filter.From != nil {
		clauses = append(clauses, alias+"created_at >= ?")
		args = append(args, s.dialect.bindTime(*filter.From))
	}
	if filter.To != nil {
		clauses = append(clauses, alias+"created_at <= ?")
		args = append(args, s.dialect.bindTime(*filter.To))
	}
	if filter.TenantID != nil && *filter.TenantID != "" {
		clauses = append(clauses, alias+s.dialect.Quote(s.tenancyColumn)+" = ?")
		args = append(args, *filter.TenantID)
	}
	if len(clauses) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}
