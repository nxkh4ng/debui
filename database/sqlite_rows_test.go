package database

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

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

			got, err := s.GetTableRows(t.Context(), tt.input, 100, 0)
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

			got, err := s.GetTableRows(t.Context(), "users", tt.limit, 0)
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

	got, err := s.GetTableRows(t.Context(), "empty_table", 100, 0)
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

	got, err := s.GetTableRows(t.Context(), "mixed", 100, 0)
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

	got, err := s.GetTableRows(t.Context(), `odd "table`, 100, 0)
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
