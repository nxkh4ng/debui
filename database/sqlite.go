package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"strings"

	_ "modernc.org/sqlite"
)

type sqlite struct {
	db *sql.DB
}

var _ DB = (*sqlite)(nil)

const (
	maxOpenConns       = 1
	defaultBusyTimeout = "5000"
)

func openSQLite(ctx context.Context, dsn string) (*sqlite, error) {
	normalDSN, err := normalizeDSN(dsn)
	if err != nil {
		return nil, err
	}

	db, err := sql.Open("sqlite", normalDSN)
	if err != nil {
		return nil, err
	}

	db.SetMaxOpenConns(maxOpenConns)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}

	return &sqlite{db: db}, nil
}

func (s *sqlite) ListAllTables(ctx context.Context) ([]string, error) {
	const query = `SELECT name FROM sqlite_master
		WHERE type = 'table'
		AND name NOT GLOB 'sqlite_*'
		ORDER BY name`

	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	tables := make([]string, 0)

	for rows.Next() {
		name := ""
		if err := rows.Scan(&name); err != nil {
			return nil, err
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return tables, nil
}

func (s *sqlite) GetTableSchema(ctx context.Context, table string) (TableSchema, error) {
	name, err := s.findTableName(ctx, table)
	if err != nil {
		return TableSchema{}, err
	}

	query := "PRAGMA main.table_xinfo(" + wrapNameWithQuote(name) + ")"
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return TableSchema{}, err
	}
	defer func() { _ = rows.Close() }()

	columns := make([]Column, 0)

	for rows.Next() {
		var (
			cid              int
			colName, colType string
			notNull          int
			dflt             sql.NullString
			pk, hidden       int
		)

		if err := rows.Scan(
			&cid,
			&colName, &colType,
			&notNull,
			&dflt,
			&pk, &hidden,
		); err != nil {
			return TableSchema{}, err
		}

		col := Column{
			Name:    colName,
			Type:    colType,
			NotNull: notNull != 0,
			PK:      pk,
		}
		if dflt.Valid {
			col.Default = new(dflt.String)
		}

		columns = append(columns, col)
	}
	if err := rows.Err(); err != nil {
		return TableSchema{}, err
	}

	return TableSchema{
		Name:    name,
		Columns: columns,
	}, nil
}

func (s *sqlite) GetTableRows(
	ctx context.Context,
	table string,
	limit, offset int,
) (TableRows, error) {
	if limit < 1 {
		return TableRows{}, fmt.Errorf("invalid limit %d", limit)
	}
	if offset < 0 {
		return TableRows{}, fmt.Errorf("invalid offset %d", offset)
	}

	name, err := s.findTableName(ctx, table)
	if err != nil {
		return TableRows{}, err
	}

	orderBy, err := s.orderByClause(ctx, name)
	if err != nil {
		return TableRows{}, err
	}

	query := fmt.Sprintf(
		"SELECT * FROM %s ORDER BY %s LIMIT ? OFFSET ?",
		wrapNameWithQuote(name), orderBy,
	)
	rows, err := s.db.QueryContext(ctx, query, limit, offset)
	if err != nil {
		return TableRows{}, err
	}
	defer func() { _ = rows.Close() }()

	columns, err := rows.Columns()
	if err != nil {
		return TableRows{}, err
	}

	dests := make([]any, len(columns))
	out := make([][]any, 0)
	for rows.Next() {
		row := make([]any, len(columns))
		for i := range row {
			dests[i] = &row[i]
		}

		if err := rows.Scan(dests...); err != nil {
			return TableRows{}, err
		}

		out = append(out, row)
	}
	if err := rows.Err(); err != nil {
		return TableRows{}, err
	}

	return TableRows{Columns: columns, Rows: out}, nil
}

func (s *sqlite) PingContext(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *sqlite) Close() error {
	return s.db.Close()
}

func (s *sqlite) findTableName(ctx context.Context, table string) (string, error) {
	const query = `SELECT name FROM main.sqlite_master
		WHERE type = 'table'
		AND name = ? COLLATE NOCASE
		AND name NOT GLOB 'sqlite_*'`

	var name string
	err := s.db.QueryRowContext(ctx, query, table).Scan(&name)

	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrTableNotFound
	}
	if err != nil {
		return "", err
	}

	return name, nil
}

func (s *sqlite) orderByClause(ctx context.Context, table string) (string, error) {
	const query = `SELECT name FROM pragma_table_xinfo(?)
		WHERE pk > 0
		ORDER BY pk`

	rows, err := s.db.QueryContext(ctx, query, table)
	if err != nil {
		return "", err
	}
	defer func() { _ = rows.Close() }()

	columns := make([]string, 0)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return "", err
		}
		columns = append(columns, name)
	}
	if err := rows.Err(); err != nil {
		return "", err
	}

	if len(columns) == 0 {
		return "_rowid_", nil
	}
	for i, column := range columns {
		columns[i] = wrapNameWithQuote(column)
	}

	return strings.Join(columns, ", "), nil
}

func normalizeDSN(raw string) (string, error) {
	base, rawQuery, hasQuery := strings.Cut(raw, "?")
	if base == "" {
		return "", errors.New("sqlite DSN is empty")
	}

	q := url.Values{}
	if hasQuery {
		var err error
		q, err = url.ParseQuery(rawQuery)
		if err != nil {
			return "", fmt.Errorf("parse sqlite DSN query: %w", err)
		}
	}

	if !hasBusyTimeout(q) {
		q.Set("_busy_timeout", defaultBusyTimeout)
	}

	return base + "?" + q.Encode(), nil
}

func hasBusyTimeout(q url.Values) bool {
	if q.Get("_busy_timeout") != "" || q.Get("_timeout") != "" {
		return true
	}

	for _, p := range q["_pragma"] {
		name, _, _ := strings.Cut(p, "=")
		if i := strings.IndexByte(name, '('); i >= 0 {
			name = name[:i]
		}

		if strings.EqualFold(strings.TrimSpace(name), "busy_timeout") {
			return true
		}
	}

	return false
}
