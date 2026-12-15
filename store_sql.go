package links

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var safeIdentPattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

// SQLStoreOption customizes SQLStore configuration.
type SQLStoreOption func(*SQLStore)

// WithTableNames configures custom SQL table names on SQLStore.
func WithTableNames(tables TableNames) SQLStoreOption {
	return func(s *SQLStore) {
		s.tables = tables.WithDefaults()
	}
}

// WithTenancyColumn configures the tenant identifier column name (default "tenant_id").
func WithTenancyColumn(column string) SQLStoreOption {
	return func(s *SQLStore) {
		if safeIdentPattern.MatchString(column) {
			s.tenancyColumn = column
		}
	}
}

// SQLStore implements LinkStore on top of standard database/sql across all 5 Laravel DB dialects.
type SQLStore struct {
	db            *sql.DB
	dialect       SQLDialect
	tables        TableNames
	tenancyColumn string
}

// NewSQLStore constructs a SQLStore for db and dialect.
func NewSQLStore(db *sql.DB, dialect SQLDialect, opts ...SQLStoreOption) (*SQLStore, error) {
	if !dialect.IsValid() {
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedDialect, dialect)
	}
	s := &SQLStore{
		db:            db,
		dialect:       dialect,
		tables:        DefaultTableNames(),
		tenancyColumn: "tenant_id",
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s, nil
}

// Dialect returns the configured SQLDialect.
func (s *SQLStore) Dialect() SQLDialect { return s.dialect }

// Migrate runs the 5-table DDL migration for the configured dialect.
func (s *SQLStore) Migrate(ctx context.Context) error {
	schema, err := NewSQLSchema(s.dialect, s.tables)
	if err != nil {
		return err
	}
	return schema.Migrate(ctx, s.db)
}

// Rollback drops the 5 tables in reverse dependency order.
func (s *SQLStore) Rollback(ctx context.Context) error {
	schema, err := NewSQLSchema(s.dialect, s.tables)
	if err != nil {
		return err
	}
	return schema.Rollback(ctx, s.db)
}

// CreateCampaign inserts a new LinkCampaign.
func (s *SQLStore) CreateCampaign(ctx context.Context, c *LinkCampaign) error {
	if err := prepareNewCampaign(c); err != nil {
		return err
	}
	query := fmt.Sprintf(
		`INSERT INTO %s (uuid, %s, owner_type, owner_id, name, slug, description, utm_source, utm_medium, utm_campaign, is_active, starts_at, ends_at, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.dialect.Quote(s.tables.LinkCampaigns), s.dialect.Quote(s.tenancyColumn),
	)
	id, err := s.insertReturningID(ctx, s.db, query,
		c.UUID, c.TenantID, c.OwnerType, c.OwnerID, c.Name, c.Slug, c.Description,
		c.UTMSource, c.UTMMedium, c.UTMCampaign, s.dialect.bindBool(c.IsActive),
		s.dialect.bindNullTime(c.StartsAt), s.dialect.bindNullTime(c.EndsAt),
		s.dialect.bindTime(c.CreatedAt), s.dialect.bindTime(c.UpdatedAt),
	)
	if err != nil {
		return mapSQLUniqueErr(err, ErrDuplicateSlug)
	}
	c.ID = id
	return nil
}

// FindCampaignByID retrieves a non-deleted campaign by ID and optional tenant scope.
func (s *SQLStore) FindCampaignByID(ctx context.Context, id int64, tenantID *string) (*LinkCampaign, error) {
	return s.findCampaign(ctx, "id = ?", id, tenantID)
}

// FindCampaignBySlug retrieves a non-deleted campaign by slug and optional tenant scope.
func (s *SQLStore) FindCampaignBySlug(ctx context.Context, slug string, tenantID *string) (*LinkCampaign, error) {
	return s.findCampaign(ctx, "slug = ?", slug, tenantID)
}

func (s *SQLStore) findCampaign(ctx context.Context, cond string, val any, tenantID *string) (*LinkCampaign, error) {
	args := []any{val}
	tenantClause := ""
	if tenantID != nil && *tenantID != "" {
		tenantClause = fmt.Sprintf(" AND %s = ?", s.dialect.Quote(s.tenancyColumn))
		args = append(args, *tenantID)
	}
	query := s.dialect.Rebind(fmt.Sprintf(
		`SELECT id, uuid, %s, owner_type, owner_id, name, slug, description, utm_source, utm_medium, utm_campaign, is_active, starts_at, ends_at, created_at, updated_at
		 FROM %s WHERE %s AND deleted_at IS NULL%s`,
		s.dialect.Quote(s.tenancyColumn), s.dialect.Quote(s.tables.LinkCampaigns), cond, tenantClause,
	))
	row := s.db.QueryRowContext(ctx, query, args...)
	c, err := scanCampaignRow(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCampaignNotFound
	}
	return c, err
}

// CreatePixel inserts a new LinkPixel.
func (s *SQLStore) CreatePixel(ctx context.Context, p *LinkPixel) error {
	if err := prepareNewPixel(p); err != nil {
		return err
	}
	query := fmt.Sprintf(
		`INSERT INTO %s (uuid, %s, owner_type, owner_id, name, provider, pixel_id, custom_script, is_active, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.dialect.Quote(s.tables.LinkPixels), s.dialect.Quote(s.tenancyColumn),
	)
	id, err := s.insertReturningID(ctx, s.db, query,
		p.UUID, p.TenantID, p.OwnerType, p.OwnerID, p.Name, p.Provider.String(), p.PixelID,
		p.CustomScript, s.dialect.bindBool(p.IsActive),
		s.dialect.bindTime(p.CreatedAt), s.dialect.bindTime(p.UpdatedAt),
	)
	if err != nil {
		return err
	}
	p.ID = id
	return nil
}

// FindPixelByID retrieves a non-deleted LinkPixel by ID and optional tenant scope.
func (s *SQLStore) FindPixelByID(ctx context.Context, id int64, tenantID *string) (*LinkPixel, error) {
	args := []any{id}
	tenantClause := ""
	if tenantID != nil && *tenantID != "" {
		tenantClause = fmt.Sprintf(" AND %s = ?", s.dialect.Quote(s.tenancyColumn))
		args = append(args, *tenantID)
	}
	query := s.dialect.Rebind(fmt.Sprintf(
		`SELECT id, uuid, %s, owner_type, owner_id, name, provider, pixel_id, custom_script, is_active, created_at, updated_at
		 FROM %s WHERE id = ? AND deleted_at IS NULL%s`,
		s.dialect.Quote(s.tenancyColumn), s.dialect.Quote(s.tables.LinkPixels), tenantClause,
	))
	p, err := scanPixelRow(s.db.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPixelNotFound
	}
	return p, err
}

// UpdatePixel updates an existing non-deleted LinkPixel.
func (s *SQLStore) UpdatePixel(ctx context.Context, p *LinkPixel) error {
	if p == nil || !p.Provider.IsValid() {
		return ErrInvalidPixelProvider
	}
	p.UpdatedAt = time.Now().UTC()
	query := s.dialect.Rebind(fmt.Sprintf(
		`UPDATE %s SET name = ?, provider = ?, pixel_id = ?, custom_script = ?, is_active = ?, updated_at = ?
		 WHERE id = ? AND deleted_at IS NULL`,
		s.dialect.Quote(s.tables.LinkPixels),
	))
	res, err := s.db.ExecContext(ctx, query, p.Name, p.Provider.String(), p.PixelID, p.CustomScript, s.dialect.bindBool(p.IsActive), s.dialect.bindTime(p.UpdatedAt), p.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrPixelNotFound
	}
	return nil
}

// DeletePixel soft-deletes a LinkPixel.
func (s *SQLStore) DeletePixel(ctx context.Context, id int64, tenantID *string) error {
	return s.softDeleteByID(ctx, s.tables.LinkPixels, id, tenantID, ErrPixelNotFound)
}

// CreateLink inserts a Link and attaches pixelIDs inside a transaction.
func (s *SQLStore) CreateLink(ctx context.Context, l *Link, pixelIDs []int64) error {
	if err := prepareNewLink(l); err != nil {
		return err
	}
	utmJSON, err := marshalNullableJSON(l.UTMParams)
	if err != nil {
		return err
	}
	qrJSON, err := marshalNullableJSON(l.QROptions)
	if err != nil {
		return err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	query := fmt.Sprintf(
		`INSERT INTO %s (uuid, %s, owner_type, owner_id, campaign_id, slug, destination_url, title, utm_params, status, redirect_type, expires_at, max_clicks, clicks_count, password_hash, qr_options, created_by, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.dialect.Quote(s.tables.Links), s.dialect.Quote(s.tenancyColumn),
	)
	id, err := s.insertReturningID(ctx, tx, query,
		l.UUID, l.TenantID, l.OwnerType, l.OwnerID, l.CampaignID, l.Slug, l.DestinationURL,
		l.Title, utmJSON, l.Status.String(), l.RedirectType.Int(),
		s.dialect.bindNullTime(l.ExpiresAt), l.MaxClicks, l.ClicksCount, l.PasswordHash,
		qrJSON, l.CreatedBy, s.dialect.bindTime(l.CreatedAt), s.dialect.bindTime(l.UpdatedAt),
	)
	if err != nil {
		return mapSQLUniqueErr(err, ErrDuplicateSlug)
	}
	l.ID = id
	if err := s.syncPixelsTx(ctx, tx, l.ID, pixelIDs); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	l.Pixels, err = s.loadActivePixels(ctx, l.ID)
	return err
}

// UpdateLink updates a Link and optionally replaces attached pixelIDs when pixelIDs != nil.
func (s *SQLStore) UpdateLink(ctx context.Context, l *Link, pixelIDs *[]int64) error {
	if l == nil || !IsValidSlug(l.Slug) {
		return ErrInvalidSlug
	}
	if !l.Status.IsValid() {
		return ErrInvalidStatus
	}
	if !l.RedirectType.IsValid() {
		return ErrInvalidRedirectType
	}
	utmJSON, err := marshalNullableJSON(l.UTMParams)
	if err != nil {
		return err
	}
	qrJSON, err := marshalNullableJSON(l.QROptions)
	if err != nil {
		return err
	}
	l.UpdatedAt = time.Now().UTC()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	query := s.dialect.Rebind(fmt.Sprintf(
		`UPDATE %s SET campaign_id = ?, slug = ?, destination_url = ?, title = ?, utm_params = ?, status = ?, redirect_type = ?, expires_at = ?, max_clicks = ?, password_hash = ?, qr_options = ?, updated_at = ?
		 WHERE id = ? AND deleted_at IS NULL`,
		s.dialect.Quote(s.tables.Links),
	))
	res, err := tx.ExecContext(ctx, query,
		l.CampaignID, l.Slug, l.DestinationURL, l.Title, utmJSON, l.Status.String(),
		l.RedirectType.Int(), s.dialect.bindNullTime(l.ExpiresAt), l.MaxClicks,
		l.PasswordHash, qrJSON, s.dialect.bindTime(l.UpdatedAt), l.ID,
	)
	if err != nil {
		return mapSQLUniqueErr(err, ErrDuplicateSlug)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrLinkNotFound
	}
	if pixelIDs != nil {
		delQuery := s.dialect.Rebind(fmt.Sprintf(`DELETE FROM %s WHERE link_id = ?`, s.dialect.Quote(s.tables.LinkPixel)))
		if _, err := tx.ExecContext(ctx, delQuery, l.ID); err != nil {
			return err
		}
		if err := s.syncPixelsTx(ctx, tx, l.ID, *pixelIDs); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	l.Pixels, err = s.loadActivePixels(ctx, l.ID)
	return err
}

// DeleteLink soft-deletes a Link.
func (s *SQLStore) DeleteLink(ctx context.Context, id int64, tenantID *string) error {
	return s.softDeleteByID(ctx, s.tables.Links, id, tenantID, ErrLinkNotFound)
}

// FindLinkByID retrieves a non-deleted Link by ID with its active pixels.
func (s *SQLStore) FindLinkByID(ctx context.Context, id int64, tenantID *string) (*Link, error) {
	return s.findLink(ctx, "id = ?", id, tenantID)
}

// FindLinkBySlug retrieves a non-deleted Link by slug with its active pixels.
func (s *SQLStore) FindLinkBySlug(ctx context.Context, slug string, tenantID *string) (*Link, error) {
	return s.findLink(ctx, "slug = ?", slug, tenantID)
}

// BuildFindLinkBySlugQuery exposes the dialect-rebound slug lookup SQL for diagnostics/testing.
func (s *SQLStore) BuildFindLinkBySlugQuery(slug string, tenantID *string) (string, []any) {
	return s.buildFindLinkQuery("slug = ?", slug, tenantID)
}

func (s *SQLStore) buildFindLinkQuery(cond string, val any, tenantID *string) (string, []any) {
	args := []any{val}
	tenantClause := ""
	if tenantID != nil && *tenantID != "" {
		tenantClause = fmt.Sprintf(" AND %s = ?", s.dialect.Quote(s.tenancyColumn))
		args = append(args, *tenantID)
	}
	query := s.dialect.Rebind(fmt.Sprintf(
		`SELECT id, uuid, %s, owner_type, owner_id, campaign_id, slug, destination_url, title, utm_params, status, redirect_type, expires_at, max_clicks, clicks_count, password_hash, qr_options, created_by, created_at, updated_at
		 FROM %s WHERE %s AND deleted_at IS NULL%s`,
		s.dialect.Quote(s.tenancyColumn), s.dialect.Quote(s.tables.Links), cond, tenantClause,
	))
	return query, args
}

func (s *SQLStore) findLink(ctx context.Context, cond string, val any, tenantID *string) (*Link, error) {
	query, args := s.buildFindLinkQuery(cond, val, tenantID)
	l, err := scanLinkRow(s.db.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLinkNotFound
	}
	if err != nil {
		return nil, err
	}
	l.Pixels, err = s.loadActivePixels(ctx, l.ID)
	if err != nil {
		return nil, err
	}
	return l, nil
}

// ListLinks returns non-deleted links matching filter ordered by ID ascending.
func (s *SQLStore) ListLinks(ctx context.Context, filter LinkFilter) ([]Link, error) {
	var clauses []string
	var args []any
	clauses = append(clauses, "deleted_at IS NULL")
	if filter.TenantID != nil && *filter.TenantID != "" {
		clauses = append(clauses, s.dialect.Quote(s.tenancyColumn)+" = ?")
		args = append(args, *filter.TenantID)
	}
	if filter.OwnerType != nil && *filter.OwnerType != "" {
		clauses = append(clauses, "owner_type = ?")
		args = append(args, *filter.OwnerType)
	}
	if filter.OwnerID != nil && *filter.OwnerID != "" {
		clauses = append(clauses, "owner_id = ?")
		args = append(args, *filter.OwnerID)
	}
	if filter.Status != nil {
		clauses = append(clauses, "status = ?")
		args = append(args, filter.Status.String())
	}
	if filter.CampaignID != nil {
		clauses = append(clauses, "campaign_id = ?")
		args = append(args, *filter.CampaignID)
	}

	query := s.dialect.Rebind(fmt.Sprintf(
		`SELECT id, uuid, %s, owner_type, owner_id, campaign_id, slug, destination_url, title, utm_params, status, redirect_type, expires_at, max_clicks, clicks_count, password_hash, qr_options, created_by, created_at, updated_at
		 FROM %s WHERE %s ORDER BY id ASC`,
		s.dialect.Quote(s.tenancyColumn), s.dialect.Quote(s.tables.Links), strings.Join(clauses, " AND "),
	))
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Link
	for rows.Next() {
		l, err := scanLinkRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		pixels, err := s.loadActivePixels(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Pixels = pixels
	}
	return out, nil
}

// RecordClick persists a LinkClick and atomically increments links.clicks_count in a transaction.
func (s *SQLStore) RecordClick(ctx context.Context, c *LinkClick) error {
	if c == nil {
		return nil
	}
	if c.CreatedAt.IsZero() {
		c.CreatedAt = time.Now().UTC()
	}
	if c.DeviceType == "" {
		c.DeviceType = DeviceOther
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	insertSQL := fmt.Sprintf(
		`INSERT INTO %s (link_id, campaign_id, %s, ip_hash, country_code, city, device_type, os, browser, referrer_domain, referrer_url, is_robot, is_qr_scan, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		s.dialect.Quote(s.tables.LinkClicks), s.dialect.Quote(s.tenancyColumn),
	)
	id, err := s.insertReturningID(ctx, tx, insertSQL,
		c.LinkID, c.CampaignID, c.TenantID, c.IPHash, c.CountryCode, c.City,
		c.DeviceType.String(), c.OS, c.Browser, c.ReferrerDomain, c.ReferrerURL,
		s.dialect.bindBool(c.IsRobot), s.dialect.bindBool(c.IsQRScan), s.dialect.bindTime(c.CreatedAt),
	)
	if err != nil {
		return err
	}
	c.ID = id

	incSQL := s.dialect.Rebind(fmt.Sprintf(
		`UPDATE %s SET clicks_count = clicks_count + 1 WHERE id = ? AND deleted_at IS NULL`,
		s.dialect.Quote(s.tables.Links),
	))
	if _, err := tx.ExecContext(ctx, incSQL, c.LinkID); err != nil {
		return err
	}
	return tx.Commit()
}

type sqlExecQuerier interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func (s *SQLStore) insertReturningID(ctx context.Context, q sqlExecQuerier, rawQuery string, args ...any) (int64, error) {
	switch s.dialect {
	case DialectPostgres:
		rebound := s.dialect.Rebind(rawQuery + " RETURNING id")
		var id int64
		if err := q.QueryRowContext(ctx, rebound, args...).Scan(&id); err != nil {
			return 0, err
		}
		return id, nil
	case DialectSQLServer:
		idx := strings.Index(strings.ToUpper(rawQuery), "VALUES")
		withOutput := rawQuery
		if idx > 0 {
			withOutput = rawQuery[:idx] + "OUTPUT INSERTED.id " + rawQuery[idx:]
		}
		var id int64
		if err := q.QueryRowContext(ctx, s.dialect.Rebind(withOutput), args...).Scan(&id); err != nil {
			return 0, err
		}
		return id, nil
	default:
		res, err := q.ExecContext(ctx, s.dialect.Rebind(rawQuery), args...)
		if err != nil {
			return 0, err
		}
		return res.LastInsertId()
	}
}

func (s *SQLStore) syncPixelsTx(ctx context.Context, tx *sql.Tx, linkID int64, pixelIDs []int64) error {
	if len(pixelIDs) == 0 {
		return nil
	}
	now := s.dialect.bindTime(time.Now().UTC())
	stmt := s.dialect.Rebind(fmt.Sprintf(
		`INSERT INTO %s (link_id, link_pixel_id, created_at, updated_at) VALUES (?, ?, ?, ?)`,
		s.dialect.Quote(s.tables.LinkPixel),
	))
	for _, pid := range pixelIDs {
		if _, err := tx.ExecContext(ctx, stmt, linkID, pid, now, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *SQLStore) loadActivePixels(ctx context.Context, linkID int64) ([]LinkPixel, error) {
	pixelsTbl := s.dialect.Quote(s.tables.LinkPixels)
	pivotTbl := s.dialect.Quote(s.tables.LinkPixel)
	query := s.dialect.Rebind(fmt.Sprintf(
		`SELECT p.id, p.uuid, p.%s, p.owner_type, p.owner_id, p.name, p.provider, p.pixel_id, p.custom_script, p.is_active, p.created_at, p.updated_at
		 FROM %s p
		 INNER JOIN %s lp ON lp.link_pixel_id = p.id
		 WHERE lp.link_id = ? AND p.is_active = %s AND p.deleted_at IS NULL
		 ORDER BY p.id ASC`,
		s.dialect.Quote(s.tenancyColumn), pixelsTbl, pivotTbl, s.dialect.trueLiteral(),
	))
	rows, err := s.db.QueryContext(ctx, query, linkID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []LinkPixel
	for rows.Next() {
		p, err := scanPixelRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (s *SQLStore) softDeleteByID(ctx context.Context, table string, id int64, tenantID *string, notFoundErr error) error {
	args := []any{s.dialect.bindTime(time.Now().UTC()), id}
	tenantClause := ""
	if tenantID != nil && *tenantID != "" {
		tenantClause = fmt.Sprintf(" AND %s = ?", s.dialect.Quote(s.tenancyColumn))
		args = append(args, *tenantID)
	}
	query := s.dialect.Rebind(fmt.Sprintf(
		`UPDATE %s SET deleted_at = ? WHERE id = ? AND deleted_at IS NULL%s`,
		s.dialect.Quote(table), tenantClause,
	))
	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return notFoundErr
	}
	return nil
}

func marshalNullableJSON(v any) (*string, error) {
	if v == nil {
		return nil, nil
	}
	switch m := v.(type) {
	case map[string]*string:
		if m == nil {
			return nil, nil
		}
	case map[string]any:
		if m == nil {
			return nil, nil
		}
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	s := string(b)
	return &s, nil
}

func mapSQLUniqueErr(err error, dupErr error) error {
	msg := strings.ToLower(err.Error())
	if strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate") || strings.Contains(msg, "23505") || strings.Contains(msg, "1062") {
		return fmt.Errorf("%w: %v", dupErr, err)
	}
	return err
}
