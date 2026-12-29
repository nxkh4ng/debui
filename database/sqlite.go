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

func (s *sqlite) PingContext(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *sqlite) Close() error {
	return s.db.Close()
}
