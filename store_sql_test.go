package links_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	links "github.com/Linkxtr/laravel-links-go"
)

func TestSQLDialectPlaceholdersAndDateTrunc(t *testing.T) {
	t.Parallel()

	for _, raw := range []string{"sqlite", "sqlite3", "mysql", "mariadb", "postgres", "postgresql", "sqlsrv", "mssql"} {
		d, err := links.ParseSQLDialect(raw)
		if err != nil {
			t.Fatalf("ParseSQLDialect(%q) failed: %v", raw, err)
		}
		if !d.IsValid() {
			t.Fatalf("expected valid dialect for %q", raw)
		}
	}
	if _, err := links.ParseSQLDialect("oracle"); !errors.Is(err, links.ErrUnsupportedDialect) {
		t.Fatalf("expected ErrUnsupportedDialect, got %v", err)
	}

	rawSQL := "SELECT * FROM links WHERE slug = ? AND tenant_id = ? AND title <> 'what?'"

	if got := links.DialectSQLite.Rebind(rawSQL); got != rawSQL {
		t.Fatalf("SQLite rebind changed SQL: %q", got)
	}
	if got := links.DialectMySQL.Rebind(rawSQL); got != rawSQL {
		t.Fatalf("MySQL rebind changed SQL: %q", got)
	}
	if got := links.DialectMariaDB.Rebind(rawSQL); got != rawSQL {
		t.Fatalf("MariaDB rebind changed SQL: %q", got)
	}
	if got := links.DialectPostgres.Rebind(rawSQL); !strings.Contains(got, "slug = $1 AND tenant_id = $2 AND title <> 'what?'") {
		t.Fatalf("Postgres rebind = %q", got)
	}
	if got := links.DialectSQLServer.Rebind(rawSQL); !strings.Contains(got, "slug = @p1 AND tenant_id = @p2 AND title <> 'what?'") {
		t.Fatalf("SQLServer rebind = %q", got)
	}

	if expr := links.DialectSQLite.DateTruncExpr("created_at"); !strings.Contains(expr, "date(") {
		t.Fatalf("unexpected SQLite DateTruncExpr: %q", expr)
	}
	if expr := links.DialectMySQL.DateTruncExpr("created_at"); !strings.Contains(expr, "DATE_FORMAT(") {
		t.Fatalf("unexpected MySQL DateTruncExpr: %q", expr)
	}
	if expr := links.DialectMariaDB.DateTruncExpr("created_at"); !strings.Contains(expr, "DATE_FORMAT(") {
		t.Fatalf("unexpected MariaDB DateTruncExpr: %q", expr)
	}
	if expr := links.DialectPostgres.DateTruncExpr("created_at"); !strings.Contains(expr, "TO_CHAR(") {
		t.Fatalf("unexpected Postgres DateTruncExpr: %q", expr)
	}
	if expr := links.DialectSQLServer.DateTruncExpr("created_at"); !strings.Contains(expr, "CONVERT(") {
		t.Fatalf("unexpected SQLServer DateTruncExpr: %q", expr)
	}
}

func TestSQLSchemaDDLAcrossAllFiveDialects(t *testing.T) {
	t.Parallel()

	customTables := links.TableNames{
		LinkCampaigns: "app_campaigns",
		Links:         "app_links",
		LinkPixels:    "app_pixels",
		LinkPixel:     "app_link_pixel",
		LinkClicks:    "app_clicks",
	}

	dialects := []links.SQLDialect{
		links.DialectSQLite,
		links.DialectMySQL,
		links.DialectMariaDB,
		links.DialectPostgres,
		links.DialectSQLServer,
	}

	for _, d := range dialects {
		t.Run(string(d), func(t *testing.T) {
			schema, err := links.NewSQLSchema(d, customTables)
			if err != nil {
				t.Fatalf("NewSQLSchema(%s): %v", d, err)
			}
			up := strings.Join(schema.UpStatements(), "\n")
			down := strings.Join(schema.DownStatements(), "\n")

			// All 5 custom table names and key indexes must exist.
			for _, required := range []string{
				"app_campaigns",
				"app_links",
				"app_pixels",
				"app_link_pixel",
				"app_clicks",
				"idx_link_campaigns_owner",
				"idx_links_status_expires",
				"idx_links_owner",
				"idx_link_pixels_owner",
				"uq_link_pixel",
				"idx_clicks_link_time",
				"idx_clicks_campaign_time",
				"idx_clicks_link_country",
				"idx_clicks_link_device",
				"idx_clicks_link_referrer",
			} {
				if !strings.Contains(up, required) {
					t.Fatalf("%s DDL missing %q:\n%s", d, required, up)
				}
			}

			// Dialect-specific assertions from SPEC.md.
			switch d {
			case links.DialectMySQL, links.DialectMariaDB:
				if !strings.Contains(up, "utf8mb4_bin") {
					t.Fatalf("%s DDL missing utf8mb4_bin collation for case-sensitive slug", d)
				}
			case links.DialectPostgres:
				if !strings.Contains(up, "BIGSERIAL") || !strings.Contains(up, "JSONB") {
					t.Fatalf("postgres DDL missing BIGSERIAL/JSONB:\n%s", up)
				}
			case links.DialectSQLServer:
				if !strings.Contains(up, "IDENTITY(1,1)") || !strings.Contains(up, "ON DELETE NO ACTION") {
					t.Fatalf("sqlsrv DDL missing IDENTITY(1,1) or ON DELETE NO ACTION:\n%s", up)
				}
			}

			// Down statements drop clicks before links/campaigns.
			idxClicks := strings.Index(down, "app_clicks")
			idxLinks := strings.Index(down, "app_links")
			idxCampaigns := strings.Index(down, "app_campaigns")
			if idxClicks < 0 || idxLinks < 0 || idxCampaigns < 0 || !(idxClicks < idxLinks && idxLinks < idxCampaigns) {
				t.Fatalf("%s down DDL order invalid:\n%s", d, down)
			}
		})
	}
}

func TestSQLStoreQueriesForAllFiveDialects(t *testing.T) {
	t.Parallel()

	dialects := []struct {
		dialect     links.SQLDialect
		placeholder string
	}{
		{links.DialectSQLite, "?"},
		{links.DialectMySQL, "?"},
		{links.DialectMariaDB, "?"},
		{links.DialectPostgres, "$1"},
		{links.DialectSQLServer, "@p1"},
	}

	tenant := "acme"
	linkID := int64(7)
	from := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 5, 31, 23, 59, 59, 0, time.UTC)
	filter := links.AnalyticsFilter{
		LinkID:   &linkID,
		From:     &from,
		To:       &to,
		TenantID: &tenant,
	}

	for _, tc := range dialects {
		store, err := links.NewSQLStore(nil, tc.dialect)
		if err != nil {
			t.Fatalf("NewSQLStore(%s): %v", tc.dialect, err)
		}
		qDaily, argsDaily := store.BuildClicksPerDayQuery(filter)
		if !strings.Contains(qDaily, tc.placeholder) || len(argsDaily) != 4 {
			t.Fatalf("%s ClicksPerDay query=%q args=%v", tc.dialect, qDaily, argsDaily)
		}
		qMatrix, argsMatrix := store.BuildCountryByLinkMatrixQuery(filter)
		if !strings.Contains(qMatrix, tc.placeholder) || len(argsMatrix) != 4 {
			t.Fatalf("%s Matrix query=%q args=%v", tc.dialect, qMatrix, argsMatrix)
		}
		qFunnel, argsFunnel := store.BuildCampaignFunnelQuery(filter)
		if !strings.Contains(qFunnel, tc.placeholder) || len(argsFunnel) < 3 {
			t.Fatalf("%s Funnel query=%q args=%v", tc.dialect, qFunnel, argsFunnel)
		}
	}
}

func TestSQLStoreRealSQLiteIntegration(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("sql.Open sqlite: %v", err)
	}
	defer db.Close()

	// Single connection for in-memory SQLite so schema & transactions share the same DB.
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(ctx, "PRAGMA foreign_keys = ON;"); err != nil {
		t.Fatal(err)
	}

	store, err := links.NewSQLStore(db, links.DialectSQLite)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Migrate(ctx); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	tenant := "acme"
	ownerType := "App\\Models\\User"
	ownerID := "user-99"
	utmSrc := "newsletter"
	camp := &links.LinkCampaign{
		TenantID:  &tenant,
		OwnerType: &ownerType,
		OwnerID:   &ownerID,
		Name:      "Launch 2026",
		Slug:      "launch-2026",
		UTMSource: &utmSrc,
		IsActive:  true,
	}
	if err := store.CreateCampaign(ctx, camp); err != nil {
		t.Fatalf("CreateCampaign: %v", err)
	}

	metaPixel := &links.LinkPixel{
		TenantID: &tenant,
		Name:     "Meta",
		Provider: links.PixelProviderMeta,
		PixelID:  "123456",
		IsActive: true,
	}
	inactivePixel := &links.LinkPixel{
		TenantID: &tenant,
		Name:     "Inactive",
		Provider: links.PixelProviderGA4,
		PixelID:  "G-INACTIVE",
		IsActive: false,
	}
	if err := store.CreatePixel(ctx, metaPixel); err != nil {
		t.Fatal(err)
	}
	if err := store.CreatePixel(ctx, inactivePixel); err != nil {
		t.Fatal(err)
	}

	maxClicks := int64(50)
	link := &links.Link{
		TenantID:       &tenant,
		OwnerType:      &ownerType,
		OwnerID:        &ownerID,
		CampaignID:     &camp.ID,
		Slug:           "Spring-Offer",
		DestinationURL: "https://example.com/pricing?plan=pro#faq",
		UTMParams:      links.UTMMap(map[string]string{"utm_source": "email"}),
		Status:         links.LinkStatusActive,
		RedirectType:   links.Redirect301,
		MaxClicks:      &maxClicks,
	}
	if err := store.CreateLink(ctx, link, []int64{metaPixel.ID, inactivePixel.ID}); err != nil {
		t.Fatalf("CreateLink: %v", err)
	}

	// Case-sensitive slug check ("spring-offer" != "Spring-Offer")
	if _, err := store.FindLinkBySlug(ctx, "spring-offer", &tenant); !errors.Is(err, links.ErrLinkNotFound) {
		t.Fatalf("expected case-sensitive slug miss, got %v", err)
	}

	loaded, err := store.FindLinkBySlug(ctx, "Spring-Offer", &tenant)
	if err != nil {
		t.Fatalf("FindLinkBySlug: %v", err)
	}
	if len(loaded.Pixels) != 1 || loaded.Pixels[0].PixelID != "123456" {
		t.Fatalf("expected 1 active pixel, got %+v", loaded.Pixels)
	}
	if loaded.UTMParams["utm_source"] == nil || *loaded.UTMParams["utm_source"] != "email" {
		t.Fatalf("unexpected UTMParams loaded: %+v", loaded.UTMParams)
	}

	// Record clicks & test analytics queries on real SQLite.
	d1 := time.Date(2026, 5, 1, 9, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 5, 2, 14, 0, 0, 0, time.UTC)
	eg := "EG"
	for _, click := range []links.LinkClick{
		{LinkID: link.ID, CampaignID: &camp.ID, TenantID: &tenant, IPHash: "u1", CountryCode: &eg, DeviceType: links.DeviceMobile, IsQRScan: true, CreatedAt: d1},
		{LinkID: link.ID, CampaignID: &camp.ID, TenantID: &tenant, IPHash: "u1", CountryCode: &eg, DeviceType: links.DeviceMobile, IsQRScan: false, CreatedAt: d1},
		{LinkID: link.ID, CampaignID: &camp.ID, TenantID: &tenant, IPHash: "u2", CountryCode: nil, DeviceType: links.DeviceBot, IsRobot: true, CreatedAt: d2},
	} {
		c := click
		if err := store.RecordClick(ctx, &c); err != nil {
			t.Fatalf("RecordClick: %v", err)
		}
	}

	afterClicks, err := store.FindLinkByID(ctx, link.ID, &tenant)
	if err != nil || afterClicks.ClicksCount != 3 {
		t.Fatalf("expected clicks_count=3, got %+v err=%v", afterClicks, err)
	}

	daily, err := store.ClicksPerDay(ctx, links.AnalyticsFilter{LinkID: &link.ID, TenantID: &tenant})
	if err != nil || len(daily) != 2 {
		t.Fatalf("SQLite ClicksPerDay = %+v, err=%v", daily, err)
	}
	if daily[0].Date != "2026-05-01" || daily[0].TotalClicks != 2 || daily[0].UniqueVisitors != 1 || daily[0].QRScans != 1 {
		t.Fatalf("unexpected SQLite day1: %+v", daily[0])
	}

	matrix, err := store.CountryByLinkMatrix(ctx, links.AnalyticsFilter{TenantID: &tenant})
	if err != nil || len(matrix) != 2 {
		t.Fatalf("SQLite CountryByLinkMatrix = %+v, err=%v", matrix, err)
	}
	if matrix[0].CountryCode != "EG" || matrix[1].CountryCode != "UNKNOWN" {
		t.Fatalf("unexpected SQLite matrix: %+v", matrix)
	}

	funnels, err := store.CampaignFunnelComparison(ctx, links.AnalyticsFilter{TenantID: &tenant})
	if err != nil || len(funnels) != 1 {
		t.Fatalf("SQLite CampaignFunnelComparison = %+v, err=%v", funnels, err)
	}
	if funnels[0].TotalLinks != 1 || funnels[0].TotalClicks != 3 || funnels[0].UniqueVisitors != 2 || funnels[0].QRScans != 1 || funnels[0].HumanClicks != 2 || funnels[0].BotClicks != 1 {
		t.Fatalf("unexpected SQLite funnel: %+v", funnels[0])
	}

	// Update link + replace pixels + soft delete + rollback
	link.Status = links.LinkStatusPaused
	newPixels := []int64{}
	if err := store.UpdateLink(ctx, link, &newPixels); err != nil {
		t.Fatalf("UpdateLink: %v", err)
	}
	reloaded, err := store.FindLinkByID(ctx, link.ID, &tenant)
	if err != nil || reloaded.Status != links.LinkStatusPaused || len(reloaded.Pixels) != 0 {
		t.Fatalf("unexpected reloaded link after update: %+v, err=%v", reloaded, err)
	}

	if err := store.DeleteLink(ctx, link.ID, &tenant); err != nil {
		t.Fatalf("DeleteLink: %v", err)
	}
	if _, err := store.FindLinkBySlug(ctx, "Spring-Offer", &tenant); !errors.Is(err, links.ErrLinkNotFound) {
		t.Fatalf("expected ErrLinkNotFound after soft delete, got %v", err)
	}

	if err := store.Rollback(ctx); err != nil {
		t.Fatalf("Rollback: %v", err)
	}
}
