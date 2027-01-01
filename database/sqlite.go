package database

import (
	"context"
	"database/sql"
	"errors"

	_ "modernc.org/sqlite"
)

type sqlite struct {
	db *sql.DB
}

var _ DB = (*sqlite)(nil)

func openSQLite(ctx context.Context, dsn string) (*sqlite, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}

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

func (s *sqlite) GetTableRows(ctx context.Context, table string, limit int) (TableRows, error) {
	name, err := s.findTableName(ctx, table)
	if err != nil {
		return TableRows{}, err
	}

	query := "SELECT * FROM " + wrapNameWithQuote(name) + " LIMIT ?"
	rows, err := s.db.QueryContext(ctx, query, limit)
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

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", ErrTableNotFound
	case err != nil:
		return "", err
	default:
		return name, nil
	}
}
