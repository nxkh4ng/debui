package database

import (
	"context"
	"errors"
	"strings"
)

var (
	ErrDBNotSupport  = errors.New("db not supported")
	ErrTableNotFound = errors.New("table not found")
)

type Column struct {
	Name    string  `json:"name"`
	Type    string  `json:"type"`
	NotNull bool    `json:"not_null"`
	Default *string `json:"default"`
	PK      int     `json:"pk"`
}

type TableSchema struct {
	Name    string   `json:"name"`
	Columns []Column `json:"columns"`
}

type TableRows struct {
	Columns []string `json:"columns"`
	Rows    [][]any  `json:"rows"`
}

type DB interface {
	ListAllTables(ctx context.Context) ([]string, error)
	GetTableSchema(ctx context.Context, table string) (TableSchema, error)
	GetTableRows(ctx context.Context, table string, limit, offset int) (TableRows, error)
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

func wrapNameWithQuote(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}
