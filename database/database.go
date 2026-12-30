package database

import (
	"context"
	"errors"
)

var ErrDBNotSupport = errors.New("db not supported")

type DB interface {
	ListAllTables(ctx context.Context) ([]string, error)
	PingContext(ctx context.Context) error
	Close() error
}

func New(ctx context.Context, dbName, dsn string) (DB, error) {
	switch dbName {
	case "sqlite":
		s, err := openSQLite(ctx, dsn)
		if err != nil {
			return nil, err
		}
		return s, nil
	default:
		return nil, ErrDBNotSupport
	}
}
