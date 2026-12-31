package database

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestNewSQLite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		makeDSN func(t *testing.T) string
		wantErr bool
	}{
		{
			name:    "in-memory",
			makeDSN: func(*testing.T) string { return ":memory:" },
		},
		{
			name: "file in temp dir",
			makeDSN: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "test.db")
			},
		},
		{
			name: "unwritable path",
			makeDSN: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "missing-dir", "test.db")
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db, err := New(t.Context(), "sqlite", tt.makeDSN(t))
			if tt.wantErr {
				if err == nil {
					t.Fatal("New() error = nil, want non-nil")
				}
				if errors.Is(err, ErrDBNotSupport) {
					t.Errorf("New() error = %v, must not be %v", err, ErrDBNotSupport)
				}
				if db != nil {
					t.Errorf("New() db = %v, want nil", db)
				}
				return
			}

			if err != nil {
				t.Fatalf("New() unexpected error: %v", err)
			}
			if db == nil {
				t.Fatal("New() db = nil, want non-nil")
			}
			if err := db.Close(); err != nil {
				t.Errorf("Close() error = %v", err)
			}
		})
	}
}

func TestNewSQLiteCanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	db, err := New(ctx, "sqlite", ":memory:")
	if err == nil {
		t.Fatal("New() error = nil, want non-nil")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("New() error = %v, want %v", err, context.Canceled)
	}
	if db != nil {
		t.Errorf("New() db = %v, want nil", db)
	}
}

func openSQLiteWithSchema(t *testing.T) *sqlite {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join("..", "testdata", "sqlite", "20261230104435_schema.sql"))
	if err != nil {
		t.Fatalf("reading schema: %v", err)
	}

	_, afterUp, ok := strings.Cut(string(raw), "-- +goose Up")
	if !ok {
		t.Fatal("schema missing -- +goose Up marker")
	}
	up, _, ok := strings.Cut(afterUp, "-- +goose Down")
	if !ok {
		t.Fatal("schema missing -- +goose Down marker")
	}

	s, err := openSQLite(t.Context(), filepath.Join(t.TempDir(), "schema.db"))
	if err != nil {
		t.Fatalf("openSQLite() error: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	if _, err := s.db.ExecContext(t.Context(), up); err != nil {
		t.Fatalf("applying schema: %v", err)
	}

	return s
}

func TestSQLiteListAllTables(t *testing.T) {
	t.Parallel()

	t.Run("schema fixture", func(t *testing.T) {
		t.Parallel()

		s := openSQLiteWithSchema(t)

		got, err := s.ListAllTables(t.Context())
		if err != nil {
			t.Fatalf("ListAllTables() unexpected error: %v", err)
		}

		want := []string{"products", "settings", "users"}
		if !slices.Equal(got, want) {
			t.Errorf("ListAllTables() = %v, want %v", got, want)
		}
	})

	t.Run("empty database", func(t *testing.T) {
		t.Parallel()

		db, err := New(t.Context(), "sqlite", ":memory:")
		if err != nil {
			t.Fatalf("New() unexpected error: %v", err)
		}
		t.Cleanup(func() { _ = db.Close() })

		got, err := db.ListAllTables(t.Context())
		if err != nil {
			t.Fatalf("ListAllTables() unexpected error: %v", err)
		}
		if got == nil {
			t.Fatal("ListAllTables() = nil, want empty non-nil slice")
		}
		if len(got) != 0 {
			t.Errorf("ListAllTables() = %v, want empty", got)
		}
	})
}

func TestSQLiteListAllTablesError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		ctx     func(t *testing.T) context.Context
		closeDB bool
		wantErr error
		wantAny bool
	}{
		{
			name: "canceled context",
			ctx: func(t *testing.T) context.Context {
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				return ctx
			},
			wantErr: context.Canceled,
		},
		{
			name:    "closed db",
			ctx:     func(t *testing.T) context.Context { return t.Context() },
			closeDB: true,
			wantAny: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db, err := New(t.Context(), "sqlite", ":memory:")
			if err != nil {
				t.Fatalf("New() unexpected error: %v", err)
			}
			t.Cleanup(func() { _ = db.Close() })

			if tt.closeDB {
				if err := db.Close(); err != nil {
					t.Fatalf("Close() error: %v", err)
				}
			}

			tables, err := db.ListAllTables(tt.ctx(t))
			switch {
			case tt.wantAny:
				if err == nil {
					t.Fatal("ListAllTables() error = nil, want error")
				}
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("ListAllTables() error = %v, want %v", err, tt.wantErr)
				}
			}
			if tables != nil {
				t.Errorf("ListAllTables() = %v, want nil", tables)
			}
		})
	}
}

func TestSQLitePingContext(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		ctx     func(t *testing.T) context.Context
		closeDB bool
		wantErr error
		wantAny bool
	}{
		{
			name: "healthy",
			ctx:  func(t *testing.T) context.Context { return t.Context() },
		},
		{
			name: "canceled context",
			ctx: func(t *testing.T) context.Context {
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				return ctx
			},
			wantErr: context.Canceled,
		},
		{
			name:    "closed db",
			ctx:     func(t *testing.T) context.Context { return t.Context() },
			closeDB: true,
			wantAny: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db, err := New(t.Context(), "sqlite", ":memory:")
			if err != nil {
				t.Fatalf("New() unexpected error: %v", err)
			}
			t.Cleanup(func() { _ = db.Close() })

			if tt.closeDB {
				if err := db.Close(); err != nil {
					t.Fatalf("Close() error = %v", err)
				}
			}

			err = db.PingContext(tt.ctx(t))
			switch {
			case tt.wantAny:
				if err == nil {
					t.Fatal("PingContext() error = nil, want error")
				}
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("PingContext() error = %v, want %v", err, tt.wantErr)
				}
			default:
				if err != nil {
					t.Errorf("PingContext() error = %v, want nil", err)
				}
			}
		})
	}
}

func columnsEqual(got, want []Column) bool {
	return slices.EqualFunc(got, want, func(a, b Column) bool {
		if a.Name != b.Name ||
			a.Type != b.Type ||
			a.NotNull != b.NotNull ||
			a.PK != b.PK {
			return false
		}
		switch {
		case a.Default == nil && b.Default == nil:
			return true
		case a.Default == nil || b.Default == nil:
			return false
		default:
			return *a.Default == *b.Default
		}
	})
}

func TestSQLiteGetTableSchema(t *testing.T) {
	t.Parallel()

	usersColumns := []Column{
		{Name: "id", Type: "INTEGER", NotNull: false, Default: nil, PK: 1},
		{Name: "name", Type: "TEXT", NotNull: true, Default: nil, PK: 0},
	}

	tests := []struct {
		name        string
		input       string
		wantName    string
		wantColumns []Column
	}{
		{
			name:        "users",
			input:       "users",
			wantName:    "users",
			wantColumns: usersColumns,
		},
		{
			name:        "case insensitive lookup",
			input:       "USERS",
			wantName:    "users",
			wantColumns: usersColumns,
		},
		{
			name:     "products",
			input:    "products",
			wantName: "products",
			wantColumns: []Column{
				{Name: "id", Type: "INTEGER", NotNull: false, Default: nil, PK: 1},
				{Name: "sku", Type: "TEXT", NotNull: true, Default: nil, PK: 0},
			},
		},
		{
			name:     "settings without rowid",
			input:    "settings",
			wantName: "settings",
			wantColumns: []Column{
				{Name: "key", Type: "TEXT", NotNull: true, Default: nil, PK: 1},
				{Name: "value", Type: "TEXT", NotNull: false, Default: nil, PK: 0},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := openSQLiteWithSchema(t)

			got, err := s.GetTableSchema(t.Context(), tt.input)
			if err != nil {
				t.Fatalf("GetTableSchema() unexpected error: %v", err)
			}
			if got.Name != tt.wantName {
				t.Errorf("GetTableSchema() Name = %q, want %q", got.Name, tt.wantName)
			}
			if got.Columns == nil {
				t.Fatal("GetTableSchema() Columns = nil, want non-nil slice")
			}
			if !columnsEqual(got.Columns, tt.wantColumns) {
				t.Errorf("GetTableSchema() Columns = %+v, want %+v", got.Columns, tt.wantColumns)
			}
		})
	}

	t.Run("default value and composite primary key", func(t *testing.T) {
		t.Parallel()

		s := openSQLiteWithSchema(t)

		_, err := s.db.ExecContext(t.Context(), `CREATE TABLE orders (
			tenant_id INTEGER NOT NULL,
			order_id INTEGER NOT NULL,
			note TEXT DEFAULT 'n/a',
			PRIMARY KEY (tenant_id, order_id)
		)`)
		if err != nil {
			t.Fatalf("creating table: %v", err)
		}

		got, err := s.GetTableSchema(t.Context(), "orders")
		if err != nil {
			t.Fatalf("GetTableSchema() unexpected error: %v", err)
		}

		defaultNote := "'n/a'"
		want := []Column{
			{Name: "tenant_id", Type: "INTEGER", NotNull: true, PK: 1},
			{Name: "order_id", Type: "INTEGER", NotNull: true, PK: 2},
			{Name: "note", Type: "TEXT", NotNull: false, Default: &defaultNote, PK: 0},
		}
		if !columnsEqual(got.Columns, want) {
			t.Errorf("GetTableSchema() Columns = %+v, want %+v", got.Columns, want)
		}
	})

	t.Run("quoted table name", func(t *testing.T) {
		t.Parallel()

		s := openSQLiteWithSchema(t)

		_, err := s.db.ExecContext(t.Context(), `CREATE TABLE "odd ""table" (
			id INTEGER PRIMARY KEY,
			label TEXT DEFAULT 'x'
		)`)
		if err != nil {
			t.Fatalf("creating table: %v", err)
		}

		got, err := s.GetTableSchema(t.Context(), `odd "table`)
		if err != nil {
			t.Fatalf("GetTableSchema() unexpected error: %v", err)
		}
		if got.Name != `odd "table` {
			t.Errorf("GetTableSchema() Name = %q, want %q", got.Name, `odd "table`)
		}

		defaultLabel := "'x'"
		want := []Column{
			{Name: "id", Type: "INTEGER", NotNull: false, PK: 1},
			{Name: "label", Type: "TEXT", NotNull: false, Default: &defaultLabel, PK: 0},
		}
		if !columnsEqual(got.Columns, want) {
			t.Errorf("GetTableSchema() Columns = %+v, want %+v", got.Columns, want)
		}
	})
}

func TestSQLiteGetTableSchemaError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		ctx     func(t *testing.T) context.Context
		closeDB bool
		wantErr error
		wantAny bool
	}{
		{name: "missing table", input: "missing", wantErr: ErrTableNotFound},
		{name: "view is not a table", input: "active_users", wantErr: ErrTableNotFound},
		{name: "sqlite internal table", input: "sqlite_sequence", wantErr: ErrTableNotFound},
		{
			name:  "canceled context",
			input: "users",
			ctx: func(t *testing.T) context.Context {
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				return ctx
			},
			wantErr: context.Canceled,
		},
		{name: "closed db", input: "users", closeDB: true, wantAny: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := openSQLiteWithSchema(t)

			if tt.closeDB {
				if err := s.Close(); err != nil {
					t.Fatalf("Close() error: %v", err)
				}
			}

			ctx := t.Context()
			if tt.ctx != nil {
				ctx = tt.ctx(t)
			}

			got, err := s.GetTableSchema(ctx, tt.input)
			if got.Name != "" || got.Columns != nil {
				t.Errorf("GetTableSchema() = %+v, want zero value", got)
			}

			switch {
			case tt.wantAny:
				if err == nil {
					t.Fatal("GetTableSchema() error = nil, want error")
				}
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("GetTableSchema() error = %v, want %v", err, tt.wantErr)
				}
			default:
				if err != nil {
					t.Errorf("GetTableSchema() unexpected error: %v", err)
				}
			}
		})
	}
}

func TestSQLiteFindTableName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		input   string
		want    string
		wantErr error
	}{
		{name: "exact name", input: "users", want: "users"},
		{name: "case insensitive", input: "USERS", want: "users"},
		{name: "view is not a table", input: "active_users", wantErr: ErrTableNotFound},
		{name: "sqlite internal table", input: "sqlite_sequence", wantErr: ErrTableNotFound},
		{name: "missing table", input: "missing", wantErr: ErrTableNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := openSQLiteWithSchema(t)

			got, err := s.findTableName(t.Context(), tt.input)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("findTableName() error = %v, want %v", err, tt.wantErr)
				}
				if got != "" {
					t.Errorf("findTableName() = %q, want empty", got)
				}
				return
			}

			if err != nil {
				t.Fatalf("findTableName() unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("findTableName() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSQLiteFindTableNameError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		ctx     func(t *testing.T) context.Context
		closeDB bool
		wantErr error
		wantAny bool
	}{
		{
			name: "canceled context",
			ctx: func(t *testing.T) context.Context {
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				return ctx
			},
			wantErr: context.Canceled,
		},
		{
			name:    "closed db",
			ctx:     func(t *testing.T) context.Context { return t.Context() },
			closeDB: true,
			wantAny: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, err := openSQLite(t.Context(), filepath.Join(t.TempDir(), "test.db"))
			if err != nil {
				t.Fatalf("openSQLite() error: %v", err)
			}
			t.Cleanup(func() { _ = s.Close() })

			if tt.closeDB {
				if err := s.Close(); err != nil {
					t.Fatalf("Close() error: %v", err)
				}
			}

			got, err := s.findTableName(tt.ctx(t), "users")
			if got != "" {
				t.Errorf("findTableName() = %q, want empty", got)
			}

			switch {
			case tt.wantAny:
				if err == nil {
					t.Fatal("findTableName() error = nil, want error")
				}
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("findTableName() error = %v, want %v", err, tt.wantErr)
				}
			}
		})
	}
}
