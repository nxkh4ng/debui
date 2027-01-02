package database

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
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

func TestSQLiteGetTableRows(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		input       string
		wantColumns []string
		wantRows    [][]any
	}{
		{
			name:        "users",
			input:       "users",
			wantColumns: []string{"id", "name"},
			wantRows:    [][]any{{int64(1), "Alice"}, {int64(2), "Bob"}},
		},
		{
			name:        "case insensitive lookup",
			input:       "USERS",
			wantColumns: []string{"id", "name"},
			wantRows:    [][]any{{int64(1), "Alice"}, {int64(2), "Bob"}},
		},
		{
			name:        "products",
			input:       "products",
			wantColumns: []string{"id", "sku"},
			wantRows:    [][]any{{int64(1), "SKU-001"}, {int64(2), "SKU-002"}},
		},
		{
			name:        "settings without rowid",
			input:       "settings",
			wantColumns: []string{"key", "value"},
			wantRows:    [][]any{{"theme", "dark"}, {"language", nil}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := openSQLiteWithSchema(t)

			got, err := s.GetTableRows(t.Context(), tt.input, 100)
			if err != nil {
				t.Fatalf("GetTableRows() unexpected error: %v", err)
			}
			if got.Columns == nil || got.Rows == nil {
				t.Fatal("GetTableRows() returned nil slice, want non-nil")
			}
			if !slices.Equal(got.Columns, tt.wantColumns) {
				t.Errorf("GetTableRows() Columns = %v, want %v", got.Columns, tt.wantColumns)
			}
			if !rowsEqual(got.Rows, tt.wantRows) {
				t.Errorf("GetTableRows() Rows = %v, want %v", got.Rows, tt.wantRows)
			}
		})
	}
}

func TestSQLiteGetTableRowsLimit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		limit   int
		wantLen int
	}{
		{name: "less than row count", limit: 1, wantLen: 1},
		{name: "equal to row count", limit: 2, wantLen: 2},
		{name: "greater than row count", limit: 10, wantLen: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := openSQLiteWithSchema(t)

			got, err := s.GetTableRows(t.Context(), "users", tt.limit)
			if err != nil {
				t.Fatalf("GetTableRows() unexpected error: %v", err)
			}
			if got.Rows == nil {
				t.Fatal("GetTableRows() Rows = nil, want non-nil slice")
			}
			if want := []string{"id", "name"}; !slices.Equal(got.Columns, want) {
				t.Errorf("GetTableRows() Columns = %v, want %v", got.Columns, want)
			}
			if len(got.Rows) != tt.wantLen {
				t.Errorf("GetTableRows() len(Rows) = %d, want %d", len(got.Rows), tt.wantLen)
			}
		})
	}
}

func TestSQLiteGetTableRowsEmptyTable(t *testing.T) {
	t.Parallel()

	s := openSQLiteWithSchema(t)

	if _, err := s.db.ExecContext(t.Context(), `CREATE TABLE empty_table (
		a INTEGER,
		b TEXT
	)`); err != nil {
		t.Fatalf("creating table: %v", err)
	}

	got, err := s.GetTableRows(t.Context(), "empty_table", 100)
	if err != nil {
		t.Fatalf("GetTableRows() unexpected error: %v", err)
	}
	if got.Columns == nil || got.Rows == nil {
		t.Fatal("GetTableRows() returned nil slice, want non-nil")
	}
	if want := []string{"a", "b"}; !slices.Equal(got.Columns, want) {
		t.Errorf("GetTableRows() Columns = %v, want %v", got.Columns, want)
	}
	if len(got.Rows) != 0 {
		t.Errorf("GetTableRows() len(Rows) = %d, want 0", len(got.Rows))
	}
}

func TestSQLiteGetTableRowsMixedTypes(t *testing.T) {
	t.Parallel()

	s := openSQLiteWithSchema(t)

	if _, err := s.db.ExecContext(t.Context(), `CREATE TABLE mixed (v)`); err != nil {
		t.Fatalf("creating table: %v", err)
	}
	if _, err := s.db.ExecContext(t.Context(), `INSERT INTO mixed (v) VALUES
		(NULL),
		(1),
		(2.5),
		('text'),
		(x'0102'),
		(x'')`); err != nil {
		t.Fatalf("inserting rows: %v", err)
	}

	got, err := s.GetTableRows(t.Context(), "mixed", 100)
	if err != nil {
		t.Fatalf("GetTableRows() unexpected error: %v", err)
	}
	if want := []string{"v"}; !slices.Equal(got.Columns, want) {
		t.Errorf("GetTableRows() Columns = %v, want %v", got.Columns, want)
	}

	wantRows := [][]any{
		{nil},
		{int64(1)},
		{float64(2.5)},
		{"text"},
		{[]byte{1, 2}},
		{[]byte{}},
	}
	if !rowsEqual(got.Rows, wantRows) {
		t.Errorf("GetTableRows() Rows = %#v, want %#v", got.Rows, wantRows)
	}
}

func TestSQLiteGetTableRowsQuotedName(t *testing.T) {
	t.Parallel()

	s := openSQLiteWithSchema(t)

	if _, err := s.db.ExecContext(t.Context(), `CREATE TABLE "odd ""table" (
		id INTEGER PRIMARY KEY,
		label TEXT
	)`); err != nil {
		t.Fatalf("creating table: %v", err)
	}
	if _, err := s.db.ExecContext(t.Context(), `INSERT INTO "odd ""table" (id, label)
		VALUES (1, 'x')`); err != nil {
		t.Fatalf("inserting row: %v", err)
	}

	got, err := s.GetTableRows(t.Context(), `odd "table`, 100)
	if err != nil {
		t.Fatalf("GetTableRows() unexpected error: %v", err)
	}
	if want := []string{"id", "label"}; !slices.Equal(got.Columns, want) {
		t.Errorf("GetTableRows() Columns = %v, want %v", got.Columns, want)
	}
	if want := [][]any{{int64(1), "x"}}; !rowsEqual(got.Rows, want) {
		t.Errorf("GetTableRows() Rows = %#v, want %#v", got.Rows, want)
	}
}

func rowsEqual(got, want [][]any) bool {
	canonicalKey := func(row []any) string {
		var b strings.Builder
		for _, v := range row {
			fmt.Fprintf(&b, "%T:%v|", v, v)
		}
		return b.String()
	}

	sortRows := func(rows [][]any) [][]any {
		out := slices.Clone(rows)
		slices.SortFunc(out, func(a, b []any) int {
			return strings.Compare(canonicalKey(a), canonicalKey(b))
		})
		return out
	}

	return reflect.DeepEqual(sortRows(got), sortRows(want))
}

func TestNormalizeDSN(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		raw      string
		wantBase string
		wantQ    url.Values
	}{
		{
			name:     "plain path",
			raw:      "./dev.db",
			wantBase: "./dev.db",
			wantQ:    url.Values{"_busy_timeout": {"5000"}},
		},
		{
			name:     "memory",
			raw:      ":memory:",
			wantBase: ":memory:",
			wantQ:    url.Values{"_busy_timeout": {"5000"}},
		},
		{
			name:     "file URI keeps existing params",
			raw:      "file:./dev.db?mode=ro&cache=shared",
			wantBase: "file:./dev.db",
			wantQ: url.Values{
				"_busy_timeout": {"5000"},
				"mode":          {"ro"},
				"cache":         {"shared"},
			},
		},
		{
			name:     "keeps _busy_timeout",
			raw:      "./dev.db?_busy_timeout=1000",
			wantBase: "./dev.db",
			wantQ:    url.Values{"_busy_timeout": {"1000"}},
		},
		{
			name:     "keeps _timeout alias",
			raw:      "./dev.db?_timeout=1000",
			wantBase: "./dev.db",
			wantQ:    url.Values{"_timeout": {"1000"}},
		},
		{
			name:     "keeps _pragma busy_timeout",
			raw:      "file:./dev.db?_pragma=busy_timeout(1000)",
			wantBase: "file:./dev.db",
			wantQ:    url.Values{"_pragma": {"busy_timeout(1000)"}},
		},
		{
			name:     "unrelated pragma still gets default",
			raw:      "./dev.db?_pragma=foreign_keys(1)",
			wantBase: "./dev.db",
			wantQ: url.Values{
				"_pragma":       {"foreign_keys(1)"},
				"_busy_timeout": {"5000"},
			},
		},
		{
			name:     "empty query string",
			raw:      "./dev.db?",
			wantBase: "./dev.db",
			wantQ:    url.Values{"_busy_timeout": {"5000"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := normalizeDSN(tt.raw)
			if err != nil {
				t.Fatalf("normalizeDSN() unexpected error: %v", err)
			}
			gotBase, gotQ := mustParseDSN(t, got)
			if gotBase != tt.wantBase {
				t.Errorf("base = %q, want %q", gotBase, tt.wantBase)
			}
			if !reflect.DeepEqual(gotQ, tt.wantQ) {
				t.Errorf("query = %v, want %v", gotQ, tt.wantQ)
			}
		})
	}

	errorTests := []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: ""},
		{name: "missing base", raw: "?mode=ro"},
		{name: "invalid query", raw: "file:./dev.db?%zz"},
	}
	for _, tt := range errorTests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := normalizeDSN(tt.raw); err == nil {
				t.Fatal("normalizeDSN() error = nil, want non-nil")
			}
		})
	}
}

func mustParseDSN(t *testing.T, dsn string) (string, url.Values) {
	t.Helper()
	base, raw, ok := strings.Cut(dsn, "?")
	if !ok {
		t.Fatalf("dsn %q has no query", dsn)
	}
	q, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatalf("parse query of %q: %v", dsn, err)
	}
	return base, q
}

func TestHasBusyTimeout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		q    url.Values
		want bool
	}{
		{
			name: "empty",
			q:    url.Values{},
			want: false,
		},
		{
			name: "shorthand",
			q:    url.Values{"_busy_timeout": {"1000"}},
			want: true,
		},
		{
			name: "alias",
			q:    url.Values{"_timeout": {"1000"}},
			want: true,
		},
		{
			name: "pragma paren",
			q:    url.Values{"_pragma": {"busy_timeout(1000)"}},
			want: true,
		},
		{
			name: "pragma equals",
			q:    url.Values{"_pragma": {"busy_timeout=1000"}},
			want: true,
		},
		{
			name: "pragma case and space",
			q:    url.Values{"_pragma": {"BUSY_TIMEOUT (1000)"}},
			want: true,
		},
		{
			name: "other pragma",
			q:    url.Values{"_pragma": {"foreign_keys(1)"}},
			want: false,
		},
		{
			name: "second pragma",
			q:    url.Values{"_pragma": {"foreign_keys(1)", "busy_timeout(1000)"}},
			want: true,
		},
		{
			name: "empty value",
			q:    url.Values{"_busy_timeout": {""}},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := hasBusyTimeout(tt.q); got != tt.want {
				t.Errorf("hasBusyTimeout(%v) = %v, want %v", tt.q, got, tt.want)
			}
		})
	}
}

func TestOpenSQLiteBusyTimeout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		dsn  string
		want int
	}{
		{name: "default", dsn: ":memory:", want: 5000},
		{name: "user override", dsn: ":memory:?_busy_timeout=1234", want: 1234},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, err := openSQLite(t.Context(), tt.dsn)
			if err != nil {
				t.Fatalf("openSQLite() unexpected error: %v", err)
			}
			t.Cleanup(func() { _ = s.Close() })

			var got int
			if err := s.db.QueryRowContext(
				t.Context(), "PRAGMA busy_timeout",
			).Scan(&got); err != nil {
				t.Fatalf("query busy_timeout: %v", err)
			}
			if got != tt.want {
				t.Errorf("PRAGMA busy_timeout = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestOpenSQLiteMaxOpenConns(t *testing.T) {
	t.Parallel()

	s, err := openSQLite(t.Context(), ":memory:")
	if err != nil {
		t.Fatalf("openSQLite() unexpected error: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	if got := s.db.Stats().MaxOpenConnections; got != maxOpenConns {
		t.Errorf("MaxOpenConnections = %d, want %d", got, maxOpenConns)
	}
}

func TestOpenSQLiteInvalidDSN(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		dsn  string
	}{
		{name: "empty", dsn: ""},
		{name: "missing base", dsn: "?mode=ro"},
		{name: "invalid query", dsn: ":memory:?%zz"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, err := openSQLite(t.Context(), tt.dsn)
			if err == nil {
				t.Fatal("openSQLite() error = nil, want non-nil")
			}
			if s != nil {
				t.Errorf("openSQLite() = %v, want nil", s)
			}
		})
	}
}
