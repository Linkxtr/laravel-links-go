package links

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// SQLDialect identifies one of the five Laravel-supported SQL database engines.
type SQLDialect string

const (
	// DialectSQLite targets SQLite 3 (including pure-Go modernc.org/sqlite).
	DialectSQLite SQLDialect = "sqlite"
	// DialectMySQL targets MySQL 8+.
	DialectMySQL SQLDialect = "mysql"
	// DialectMariaDB targets MariaDB 10.6+.
	DialectMariaDB SQLDialect = "mariadb"
	// DialectPostgres targets PostgreSQL 14+.
	DialectPostgres SQLDialect = "postgres"
	// DialectSQLServer targets Microsoft SQL Server 2019+.
	DialectSQLServer SQLDialect = "sqlsrv"
)

// ParseSQLDialect parses a SQL dialect or driver name case-insensitively.
func ParseSQLDialect(raw string) (SQLDialect, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "sqlite", "sqlite3":
		return DialectSQLite, nil
	case "mysql":
		return DialectMySQL, nil
	case "mariadb":
		return DialectMariaDB, nil
	case "postgres", "postgresql", "pgx":
		return DialectPostgres, nil
	case "sqlsrv", "mssql", "sqlserver":
		return DialectSQLServer, nil
	default:
		return "", fmt.Errorf("%w: %q", ErrUnsupportedDialect, raw)
	}
}

// IsValid reports whether d is one of the 5 supported SQL dialects.
func (d SQLDialect) IsValid() bool {
	switch d {
	case DialectSQLite, DialectMySQL, DialectMariaDB, DialectPostgres, DialectSQLServer:
		return true
	default:
		return false
	}
}

// String returns the canonical dialect name.
func (d SQLDialect) String() string { return string(d) }

// Quote wraps a SQL identifier (or table.column pair) with dialect-appropriate quotes.
func (d SQLDialect) Quote(ident string) string {
	parts := strings.Split(strings.TrimSpace(ident), ".")
	for i, part := range parts {
		if part == "*" {
			continue
		}
		switch d {
		case DialectMySQL, DialectMariaDB:
			parts[i] = "`" + strings.ReplaceAll(part, "`", "``") + "`"
		case DialectSQLServer:
			parts[i] = "[" + strings.ReplaceAll(part, "]", "]]") + "]"
		default:
			parts[i] = `"` + strings.ReplaceAll(part, `"`, `""`) + `"`
		}
	}
	return strings.Join(parts, ".")
}

// Placeholder returns the 1-based parameter placeholder for d (?, $N, or @pN).
func (d SQLDialect) Placeholder(index int) string {
	switch d {
	case DialectPostgres:
		return "$" + strconv.Itoa(index)
	case DialectSQLServer:
		return "@p" + strconv.Itoa(index)
	default:
		return "?"
	}
}

// Rebind translates ? placeholders into dialect-native placeholders ($1 for Postgres,
// @p1 for SQL Server, ? unchanged for SQLite/MySQL/MariaDB), ignoring ? inside quotes.
func (d SQLDialect) Rebind(query string) string {
	if (d != DialectPostgres && d != DialectSQLServer) || !strings.Contains(query, "?") {
		return query
	}

	var out strings.Builder
	out.Grow(len(query) + 16)
	paramIndex := 0
	var quote byte

	for i := 0; i < len(query); i++ {
		c := query[i]
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"' || c == '`':
			quote = c
		case c == '?' && i+1 < len(query) && query[i+1] == '?':
			out.WriteByte('?')
			i++
			continue
		case c == '?':
			paramIndex++
			out.WriteString(d.Placeholder(paramIndex))
			continue
		}
		out.WriteByte(c)
	}
	return out.String()
}

// DateTruncExpr returns the SQL expression extracting YYYY-MM-DD from column.
func (d SQLDialect) DateTruncExpr(column string) string {
	switch d {
	case DialectMySQL, DialectMariaDB:
		return "DATE_FORMAT(" + column + ", '%Y-%m-%d')"
	case DialectPostgres:
		return "TO_CHAR(" + column + " AT TIME ZONE 'UTC', 'YYYY-MM-DD')"
	case DialectSQLServer:
		return "CONVERT(varchar(10), " + column + ", 23)"
	default:
		return "date(" + column + ")"
	}
}

func (d SQLDialect) bindTime(t time.Time) any {
	if d == DialectSQLite {
		return t.UTC().Format("2006-01-02 15:04:05.999999999")
	}
	return t.UTC()
}

func (d SQLDialect) bindNullTime(t *time.Time) any {
	if t == nil {
		return nil
	}
	return d.bindTime(*t)
}

func (d SQLDialect) bindBool(b bool) any {
	if d == DialectSQLite {
		if b {
			return 1
		}
		return 0
	}
	return b
}

func (d SQLDialect) trueLiteral() string {
	if d == DialectSQLite || d == DialectSQLServer {
		return "1"
	}
	return "TRUE"
}

func (d SQLDialect) nullIfEmpty(expr string) string {
	return "COALESCE(NULLIF(" + expr + ", ''), 'UNKNOWN')"
}
