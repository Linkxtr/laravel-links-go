package links

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// SQLSchema builds and runs SPEC.md 5-table DDL migrations across all 5 SQL dialects.
type SQLSchema struct {
	dialect SQLDialect
	tables  TableNames
}

// NewSQLSchema creates a SQLSchema for dialect with optional custom TableNames.
func NewSQLSchema(dialect SQLDialect, tables ...TableNames) (*SQLSchema, error) {
	if !dialect.IsValid() {
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedDialect, dialect)
	}
	tn := DefaultTableNames()
	if len(tables) > 0 {
		tn = tables[0].WithDefaults()
	}
	return &SQLSchema{dialect: dialect, tables: tn}, nil
}

// UpStatements returns ordered DDL statements creating all 5 tables and indexes.
func (s *SQLSchema) UpStatements() []string {
	var stmts []string
	stmts = append(stmts, s.campaignsDDL()...)
	stmts = append(stmts, s.linksDDL()...)
	stmts = append(stmts, s.pixelsDDL()...)
	stmts = append(stmts, s.pivotDDL()...)
	stmts = append(stmts, s.clicksDDL()...)
	return stmts
}

// DownStatements returns ordered DROP TABLE statements in reverse dependency order.
func (s *SQLSchema) DownStatements() []string {
	d := s.dialect
	order := []string{
		s.tables.LinkClicks,
		s.tables.LinkPixel,
		s.tables.LinkPixels,
		s.tables.Links,
		s.tables.LinkCampaigns,
	}
	stmts := make([]string, 0, len(order))
	for _, tbl := range order {
		if d == DialectSQLServer {
			stmts = append(stmts, fmt.Sprintf("DROP TABLE IF EXISTS %s", d.Quote(tbl)))
			continue
		}
		stmts = append(stmts, fmt.Sprintf("DROP TABLE IF EXISTS %s", d.Quote(tbl)))
	}
	return stmts
}

// Migrate executes all UpStatements inside the database.
func (s *SQLSchema) Migrate(ctx context.Context, db *sql.DB) error {
	for _, stmt := range s.UpStatements() {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("links migrate (%s): %w\nSQL: %s", s.dialect, err, stmt)
		}
	}
	return nil
}

// Rollback executes all DownStatements inside the database.
func (s *SQLSchema) Rollback(ctx context.Context, db *sql.DB) error {
	for _, stmt := range s.DownStatements() {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return fmt.Errorf("links rollback (%s): %w\nSQL: %s", s.dialect, err, stmt)
		}
	}
	return nil
}

func (s *SQLSchema) campaignsDDL() []string {
	d := s.dialect
	tbl := d.Quote(s.tables.LinkCampaigns)
	create := fmt.Sprintf(`CREATE TABLE %s (
	id %s,
	uuid %s NOT NULL UNIQUE,
	tenant_id %s NULL,
	owner_type %s NULL,
	owner_id %s NULL,
	name %s NOT NULL,
	slug %s NOT NULL UNIQUE,
	description %s NULL,
	utm_source %s NULL,
	utm_medium %s NULL,
	utm_campaign %s NULL,
	is_active %s NOT NULL DEFAULT %s,
	starts_at %s NULL,
	ends_at %s NULL,
	created_at %s NULL,
	updated_at %s NULL,
	deleted_at %s NULL
)`,
		tbl, s.pkCol(), s.charCol(36), s.varcharCol(64), s.varcharCol(255), s.varcharCol(64),
		s.varcharCol(150), s.varcharCol(100), s.textCol(),
		s.varcharCol(100), s.varcharCol(100), s.varcharCol(100),
		s.boolCol(), s.boolDefault(true),
		s.timestampCol(), s.timestampCol(), s.timestampCol(), s.timestampCol(), s.timestampCol(),
	)

	return []string{
		create,
		s.indexStmt(s.tables.LinkCampaigns, "idx_link_campaigns_tenant", "tenant_id"),
		s.indexStmt(s.tables.LinkCampaigns, "idx_link_campaigns_active", "is_active"),
		s.indexStmt(s.tables.LinkCampaigns, "idx_link_campaigns_owner", "owner_type", "owner_id"),
	}
}

func (s *SQLSchema) linksDDL() []string {
	d := s.dialect
	tbl := d.Quote(s.tables.Links)
	campTbl := d.Quote(s.tables.LinkCampaigns)
	create := fmt.Sprintf(`CREATE TABLE %s (
	id %s,
	uuid %s NOT NULL UNIQUE,
	tenant_id %s NULL,
	owner_type %s NULL,
	owner_id %s NULL,
	campaign_id %s NULL,
	slug %s NOT NULL UNIQUE,
	destination_url %s NOT NULL,
	title %s NULL,
	utm_params %s NULL,
	status %s NOT NULL DEFAULT 'active',
	redirect_type %s NOT NULL DEFAULT 302,
	expires_at %s NULL,
	max_clicks %s NULL,
	clicks_count %s NOT NULL DEFAULT 0,
	password_hash %s NULL,
	qr_options %s NULL,
	created_by %s NULL,
	created_at %s NULL,
	updated_at %s NULL,
	deleted_at %s NULL,
	CONSTRAINT fk_links_campaign FOREIGN KEY (campaign_id) REFERENCES %s (id) ON DELETE SET NULL
)`,
		tbl, s.pkCol(), s.charCol(36), s.varcharCol(64), s.varcharCol(255), s.varcharCol(64),
		s.bigIntCol(), s.slugCol(), s.textCol(), s.varcharCol(255), s.jsonCol(),
		s.varcharCol(20), s.smallIntCol(), s.timestampCol(), s.intCol(), s.bigIntCol(),
		s.varcharCol(255), s.jsonCol(), s.bigIntCol(),
		s.timestampCol(), s.timestampCol(), s.timestampCol(), campTbl,
	)

	return []string{
		create,
		s.indexStmt(s.tables.Links, "idx_links_tenant", "tenant_id"),
		s.indexStmt(s.tables.Links, "idx_links_status", "status"),
		s.indexStmt(s.tables.Links, "idx_links_expires", "expires_at"),
		s.indexStmt(s.tables.Links, "idx_links_created_by", "created_by"),
		s.indexStmt(s.tables.Links, "idx_links_status_expires", "status", "expires_at"),
		s.indexStmt(s.tables.Links, "idx_links_owner", "owner_type", "owner_id"),
	}
}

func (s *SQLSchema) pixelsDDL() []string {
	d := s.dialect
	tbl := d.Quote(s.tables.LinkPixels)
	create := fmt.Sprintf(`CREATE TABLE %s (
	id %s,
	uuid %s NOT NULL UNIQUE,
	tenant_id %s NULL,
	owner_type %s NULL,
	owner_id %s NULL,
	name %s NOT NULL,
	provider %s NOT NULL,
	pixel_id %s NOT NULL,
	custom_script %s NULL,
	is_active %s NOT NULL DEFAULT %s,
	created_at %s NULL,
	updated_at %s NULL,
	deleted_at %s NULL
)`,
		tbl, s.pkCol(), s.charCol(36), s.varcharCol(64), s.varcharCol(255), s.varcharCol(64),
		s.varcharCol(150), s.varcharCol(32), s.varcharCol(120), s.textCol(),
		s.boolCol(), s.boolDefault(true),
		s.timestampCol(), s.timestampCol(), s.timestampCol(),
	)

	return []string{
		create,
		s.indexStmt(s.tables.LinkPixels, "idx_link_pixels_tenant", "tenant_id"),
		s.indexStmt(s.tables.LinkPixels, "idx_link_pixels_provider", "provider"),
		s.indexStmt(s.tables.LinkPixels, "idx_link_pixels_active", "is_active"),
		s.indexStmt(s.tables.LinkPixels, "idx_link_pixels_owner", "owner_type", "owner_id"),
	}
}

func (s *SQLSchema) pivotDDL() []string {
	d := s.dialect
	tbl := d.Quote(s.tables.LinkPixel)
	linksTbl := d.Quote(s.tables.Links)
	pixelsTbl := d.Quote(s.tables.LinkPixels)
	create := fmt.Sprintf(`CREATE TABLE %s (
	id %s,
	link_id %s NOT NULL,
	link_pixel_id %s NOT NULL,
	created_at %s NULL,
	updated_at %s NULL,
	CONSTRAINT uq_link_pixel UNIQUE (link_id, link_pixel_id),
	CONSTRAINT fk_pivot_link FOREIGN KEY (link_id) REFERENCES %s (id) ON DELETE CASCADE,
	CONSTRAINT fk_pivot_pixel FOREIGN KEY (link_pixel_id) REFERENCES %s (id) ON DELETE CASCADE
)`,
		tbl, s.pkCol(), s.bigIntCol(), s.bigIntCol(), s.timestampCol(), s.timestampCol(), linksTbl, pixelsTbl,
	)
	return []string{create}
}

func (s *SQLSchema) clicksDDL() []string {
	d := s.dialect
	tbl := d.Quote(s.tables.LinkClicks)
	linksTbl := d.Quote(s.tables.Links)
	campTbl := d.Quote(s.tables.LinkCampaigns)

	campaignOnDelete := "ON DELETE SET NULL"
	if d == DialectSQLServer {
		campaignOnDelete = "ON DELETE NO ACTION"
	}

	create := fmt.Sprintf(`CREATE TABLE %s (
	id %s,
	link_id %s NOT NULL,
	campaign_id %s NULL,
	tenant_id %s NULL,
	ip_hash %s NOT NULL,
	country_code %s NULL,
	city %s NULL,
	device_type %s NOT NULL DEFAULT 'other',
	os %s NULL,
	browser %s NULL,
	referrer_domain %s NULL,
	referrer_url %s NULL,
	is_robot %s NOT NULL DEFAULT %s,
	is_qr_scan %s NOT NULL DEFAULT %s,
	created_at %s NOT NULL,
	CONSTRAINT fk_clicks_link FOREIGN KEY (link_id) REFERENCES %s (id) ON DELETE CASCADE,
	CONSTRAINT fk_clicks_campaign FOREIGN KEY (campaign_id) REFERENCES %s (id) %s
)`,
		tbl, s.pkCol(), s.bigIntCol(), s.bigIntCol(), s.varcharCol(64),
		s.charCol(64), s.charCol(2), s.varcharCol(100), s.varcharCol(20),
		s.varcharCol(50), s.varcharCol(50), s.varcharCol(255), s.textCol(),
		s.boolCol(), s.boolDefault(false), s.boolCol(), s.boolDefault(false),
		s.timestampCol(), linksTbl, campTbl, campaignOnDelete,
	)

	return []string{
		create,
		s.indexStmt(s.tables.LinkClicks, "idx_clicks_tenant", "tenant_id"),
		s.indexStmt(s.tables.LinkClicks, "idx_clicks_created_at", "created_at"),
		s.indexStmt(s.tables.LinkClicks, "idx_clicks_link_time", "link_id", "created_at"),
		s.indexStmt(s.tables.LinkClicks, "idx_clicks_campaign_time", "campaign_id", "created_at"),
		s.indexStmt(s.tables.LinkClicks, "idx_clicks_link_country", "link_id", "country_code"),
		s.indexStmt(s.tables.LinkClicks, "idx_clicks_link_device", "link_id", "device_type"),
		s.indexStmt(s.tables.LinkClicks, "idx_clicks_link_referrer", "link_id", "referrer_domain"),
	}
}

func (s *SQLSchema) indexStmt(table, indexName string, cols ...string) string {
	d := s.dialect
	quotedCols := make([]string, len(cols))
	for i, c := range cols {
		quotedCols[i] = d.Quote(c)
	}
	return fmt.Sprintf("CREATE INDEX %s ON %s (%s)", d.Quote(indexName), d.Quote(table), strings.Join(quotedCols, ", "))
}

func (s *SQLSchema) pkCol() string {
	switch s.dialect {
	case DialectMySQL, DialectMariaDB:
		return "BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY"
	case DialectPostgres:
		return "BIGSERIAL PRIMARY KEY"
	case DialectSQLServer:
		return "BIGINT IDENTITY(1,1) NOT NULL PRIMARY KEY"
	default:
		return "INTEGER PRIMARY KEY AUTOINCREMENT"
	}
}

func (s *SQLSchema) slugCol() string {
	if s.dialect == DialectMySQL || s.dialect == DialectMariaDB {
		return "VARCHAR(64) CHARACTER SET utf8mb4 COLLATE utf8mb4_bin"
	}
	return s.varcharCol(64)
}

func (s *SQLSchema) varcharCol(n int) string {
	if s.dialect == DialectSQLServer {
		return fmt.Sprintf("NVARCHAR(%d)", n)
	}
	return fmt.Sprintf("VARCHAR(%d)", n)
}

func (s *SQLSchema) charCol(n int) string {
	return fmt.Sprintf("CHAR(%d)", n)
}

func (s *SQLSchema) textCol() string {
	if s.dialect == DialectSQLServer {
		return "NVARCHAR(MAX)"
	}
	return "TEXT"
}

func (s *SQLSchema) jsonCol() string {
	switch s.dialect {
	case DialectMySQL, DialectMariaDB:
		return "JSON"
	case DialectPostgres:
		return "JSONB"
	case DialectSQLServer:
		return "NVARCHAR(MAX)"
	default:
		return "TEXT"
	}
}

func (s *SQLSchema) bigIntCol() string {
	if s.dialect == DialectMySQL || s.dialect == DialectMariaDB {
		return "BIGINT UNSIGNED"
	}
	return "BIGINT"
}

func (s *SQLSchema) intCol() string {
	if s.dialect == DialectMySQL || s.dialect == DialectMariaDB {
		return "INT UNSIGNED"
	}
	return "INTEGER"
}

func (s *SQLSchema) smallIntCol() string {
	if s.dialect == DialectMySQL || s.dialect == DialectMariaDB {
		return "SMALLINT UNSIGNED"
	}
	return "SMALLINT"
}

func (s *SQLSchema) boolCol() string {
	switch s.dialect {
	case DialectMySQL, DialectMariaDB:
		return "TINYINT(1)"
	case DialectPostgres:
		return "BOOLEAN"
	case DialectSQLServer:
		return "BIT"
	default:
		return "INTEGER"
	}
}

func (s *SQLSchema) boolDefault(v bool) string {
	if s.dialect == DialectSQLite || s.dialect == DialectSQLServer || s.dialect == DialectMySQL || s.dialect == DialectMariaDB {
		if v {
			return "1"
		}
		return "0"
	}
	if v {
		return "TRUE"
	}
	return "FALSE"
}

func (s *SQLSchema) timestampCol() string {
	switch s.dialect {
	case DialectPostgres:
		return "TIMESTAMPTZ"
	case DialectSQLServer:
		return "DATETIME2"
	case DialectMySQL, DialectMariaDB:
		return "DATETIME"
	default:
		return "DATETIME"
	}
}
