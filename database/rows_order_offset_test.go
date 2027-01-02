package database

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
)

func TestSQLiteGetTableRowsOrderBy(t *testing.T) {
	t.Parallel()

	t.Run("integer primary key", func(t *testing.T) {
		t.Parallel()

		s := openSQLiteWithSchema(t)

		got, err := s.GetTableRows(t.Context(), "users", 100, 0)
		if err != nil {
			t.Fatalf("GetTableRows() unexpected error: %v", err)
		}

		want := [][]any{
			{int64(1), "Alice"},
			{int64(2), "Bob"},
		}
		if !reflect.DeepEqual(got.Rows, want) {
			t.Errorf("GetTableRows() Rows = %#v, want %#v", got.Rows, want)
		}
	})

	t.Run("composite primary key follows pk position", func(t *testing.T) {
		t.Parallel()

		s := openSQLiteWithSchema(t)
		mustExec(t, s, `CREATE TABLE ordered_pairs (
			tenant_id INTEGER NOT NULL,
			order_id INTEGER NOT NULL,
			PRIMARY KEY (order_id, tenant_id)
		)`)
		// Insert out of PK order so insertion/rowid order differs from PK order.
		mustExec(t, s, `INSERT INTO ordered_pairs (tenant_id, order_id) VALUES
			(2, 10),
			(1, 20),
			(2, 20),
			(1, 10)`)

		got, err := s.GetTableRows(t.Context(), "ordered_pairs", 100, 0)
		if err != nil {
			t.Fatalf("GetTableRows() unexpected error: %v", err)
		}

		// PK is (order_id, tenant_id), so order by order_id then tenant_id.
		want := [][]any{
			{int64(1), int64(10)},
			{int64(2), int64(10)},
			{int64(1), int64(20)},
			{int64(2), int64(20)},
		}
		if !reflect.DeepEqual(got.Rows, want) {
			t.Errorf("GetTableRows() Rows = %#v, want %#v", got.Rows, want)
		}
	})

	t.Run("text primary key in rowid table", func(t *testing.T) {
		t.Parallel()

		s := openSQLiteWithSchema(t)
		mustExec(t, s, `CREATE TABLE labels (
			code TEXT PRIMARY KEY,
			label TEXT
		)`)
		mustExec(t, s, `INSERT INTO labels (code, label) VALUES
			('b', 'two'),
			('a', 'one'),
			('c', 'three')`)

		got, err := s.GetTableRows(t.Context(), "labels", 100, 0)
		if err != nil {
			t.Fatalf("GetTableRows() unexpected error: %v", err)
		}

		want := [][]any{
			{"a", "one"},
			{"b", "two"},
			{"c", "three"},
		}
		if !reflect.DeepEqual(got.Rows, want) {
			t.Errorf("GetTableRows() Rows = %#v, want %#v", got.Rows, want)
		}
	})

	t.Run("without rowid schema fixture", func(t *testing.T) {
		t.Parallel()

		s := openSQLiteWithSchema(t)

		got, err := s.GetTableRows(t.Context(), "settings", 100, 0)
		if err != nil {
			t.Fatalf("GetTableRows() unexpected error: %v", err)
		}

		// settings is WITHOUT ROWID with PK key; lexicographic PK order.
		want := [][]any{
			{"language", nil},
			{"theme", "dark"},
		}
		if !reflect.DeepEqual(got.Rows, want) {
			t.Errorf("GetTableRows() Rows = %#v, want %#v", got.Rows, want)
		}
	})

	t.Run("no primary key uses rowid fallback", func(t *testing.T) {
		t.Parallel()

		s := openSQLiteWithSchema(t)
		mustExec(t, s, `CREATE TABLE no_pk (v TEXT)`)
		mustExec(t, s, `INSERT INTO no_pk (v) VALUES ('b'), ('a'), ('c')`)

		got, err := s.GetTableRows(t.Context(), "no_pk", 100, 0)
		if err != nil {
			t.Fatalf("GetTableRows() unexpected error: %v", err)
		}

		// No PK: fallback _rowid_ keeps insertion order.
		want := [][]any{{"b"}, {"a"}, {"c"}}
		if !reflect.DeepEqual(got.Rows, want) {
			t.Errorf("GetTableRows() Rows = %#v, want %#v", got.Rows, want)
		}
	})

	t.Run("user column named rowid does not shadow fallback", func(t *testing.T) {
		t.Parallel()

		s := openSQLiteWithSchema(t)
		mustExec(t, s, `CREATE TABLE has_rowid (
			rowid TEXT,
			v TEXT
		)`)
		mustExec(t, s, `INSERT INTO has_rowid (rowid, v) VALUES
			('z', 'first'),
			('a', 'second')`)

		got, err := s.GetTableRows(t.Context(), "has_rowid", 100, 0)
		if err != nil {
			t.Fatalf("GetTableRows() unexpected error: %v", err)
		}

		// Fallback uses _rowid_, not the declared rowid column.
		want := [][]any{
			{"z", "first"},
			{"a", "second"},
		}
		if !reflect.DeepEqual(got.Rows, want) {
			t.Errorf("GetTableRows() Rows = %#v, want %#v", got.Rows, want)
		}
	})

	t.Run("quoted primary key column", func(t *testing.T) {
		t.Parallel()

		s := openSQLiteWithSchema(t)
		mustExec(t, s, `CREATE TABLE quoted_pk (
			"pk ""id" TEXT PRIMARY KEY,
			v TEXT
		)`)
		mustExec(t, s, `INSERT INTO quoted_pk (v, "pk ""id") VALUES
			('two', 'b'),
			('one', 'a')`)

		got, err := s.GetTableRows(t.Context(), "quoted_pk", 100, 0)
		if err != nil {
			t.Fatalf("GetTableRows() unexpected error: %v", err)
		}

		want := [][]any{
			{"a", "one"},
			{"b", "two"},
		}
		if !reflect.DeepEqual(got.Rows, want) {
			t.Errorf("GetTableRows() Rows = %#v, want %#v", got.Rows, want)
		}
	})
}

func TestSQLiteGetTableRowsOffset(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		limit    int
		offset   int
		wantRows [][]any
	}{
		{
			name:     "first page",
			limit:    1,
			offset:   0,
			wantRows: [][]any{{int64(1), "Alice"}},
		},
		{
			name:     "second page",
			limit:    1,
			offset:   1,
			wantRows: [][]any{{int64(2), "Bob"}},
		},
		{
			name:     "offset past end",
			limit:    1,
			offset:   2,
			wantRows: [][]any{},
		},
		{
			name:     "limit larger than remaining",
			limit:    10,
			offset:   1,
			wantRows: [][]any{{int64(2), "Bob"}},
		},
		{
			name:     "full range",
			limit:    10,
			offset:   0,
			wantRows: [][]any{{int64(1), "Alice"}, {int64(2), "Bob"}},
		},
		{
			name:     "offset far past end",
			limit:    10,
			offset:   1000,
			wantRows: [][]any{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := openSQLiteWithSchema(t)

			got, err := s.GetTableRows(t.Context(), "users", tt.limit, tt.offset)
			if err != nil {
				t.Fatalf("GetTableRows() unexpected error: %v", err)
			}
			if got.Columns == nil || got.Rows == nil {
				t.Fatal("GetTableRows() returned nil slice, want non-nil")
			}
			if want := []string{"id", "name"}; !slices.Equal(got.Columns, want) {
				t.Errorf("GetTableRows() Columns = %v, want %v", got.Columns, want)
			}
			if !reflect.DeepEqual(got.Rows, tt.wantRows) {
				t.Errorf("GetTableRows() Rows = %#v, want %#v", got.Rows, tt.wantRows)
			}
		})
	}
}

func TestSQLiteGetTableRowsPaginationOrder(t *testing.T) {
	t.Parallel()

	s := openSQLiteWithSchema(t)
	mustExec(t, s, `CREATE TABLE pages (
		code TEXT PRIMARY KEY,
		n INTEGER
	)`)
	mustExec(t, s, `INSERT INTO pages (code, n) VALUES
		('d', 4),
		('b', 2),
		('e', 5),
		('a', 1),
		('c', 3)`)

	tests := []struct {
		name     string
		limit    int
		offset   int
		wantRows [][]any
	}{
		{
			name:     "page 1",
			limit:    2,
			offset:   0,
			wantRows: [][]any{{"a", int64(1)}, {"b", int64(2)}},
		},
		{
			name:     "page 2",
			limit:    2,
			offset:   2,
			wantRows: [][]any{{"c", int64(3)}, {"d", int64(4)}},
		},
		{
			name:     "page 3",
			limit:    2,
			offset:   4,
			wantRows: [][]any{{"e", int64(5)}},
		},
		{
			name:     "page 4 empty",
			limit:    2,
			offset:   6,
			wantRows: [][]any{},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := s.GetTableRows(t.Context(), "pages", tt.limit, tt.offset)
			if err != nil {
				t.Fatalf("GetTableRows() unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got.Rows, tt.wantRows) {
				t.Errorf("GetTableRows() Rows = %#v, want %#v", got.Rows, tt.wantRows)
			}
		})
	}
}

func TestSQLiteGetTableRowsInvalidPagination(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		limit  int
		offset int
	}{
		{name: "zero limit", limit: 0, offset: 0},
		{name: "negative limit", limit: -1, offset: 0},
		{name: "negative offset", limit: 10, offset: -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := openSQLiteWithSchema(t)

			got, err := s.GetTableRows(t.Context(), "users", tt.limit, tt.offset)
			if err == nil {
				t.Fatal("GetTableRows() error = nil, want non-nil")
			}
			if got.Columns != nil || got.Rows != nil {
				t.Errorf("GetTableRows() = %+v, want zero value", got)
			}
		})
	}
}

func TestSQLiteGetTableRowsError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		table   string
		ctx     func(t *testing.T) context.Context
		closeDB bool
		wantErr error
		wantAny bool
	}{
		{
			name:    "missing table",
			table:   "missing",
			wantErr: ErrTableNotFound,
		},
		{
			name:  "canceled context",
			table: "users",
			ctx: func(t *testing.T) context.Context {
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				return ctx
			},
			wantErr: context.Canceled,
		},
		{
			name:    "closed db",
			table:   "users",
			closeDB: true,
			wantAny: true,
		},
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

			got, err := s.GetTableRows(ctx, tt.table, 100, 0)
			if got.Columns != nil || got.Rows != nil {
				t.Errorf("GetTableRows() = %+v, want zero value", got)
			}

			switch {
			case tt.wantAny:
				if err == nil {
					t.Fatal("GetTableRows() error = nil, want error")
				}
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("GetTableRows() error = %v, want %v", err, tt.wantErr)
				}
			default:
				if err != nil {
					t.Errorf("GetTableRows() unexpected error: %v", err)
				}
			}
		})
	}
}

func mustExec(t *testing.T, s *sqlite, query string) {
	t.Helper()
	if _, err := s.db.ExecContext(t.Context(), query); err != nil {
		t.Fatalf("exec %q: %v", query, err)
	}
}
