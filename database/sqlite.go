package database

import (
	"context"
	"database/sql"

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
	const query = `select name from sqlite_master
	where type = 'table'
	and name not glob 'sqlite_*'
	order by name`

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

func (s *sqlite) PingContext(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *sqlite) Close() error {
	return s.db.Close()
}
