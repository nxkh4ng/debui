package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nxkh4ng/debui/database"
)

type fakeDB struct {
	pingErr   error
	tables    []string
	tablesErr error
	schema    database.TableSchema
	schemaErr error
	rows      database.TableRows
	rowsErr   error
	gotTable  *string
	gotLimit  *int
	gotOffset *int
}

func (f *fakeDB) GetTableRows(
	_ context.Context,
	table string,
	limit, offset int,
) (database.TableRows, error) {
	if f.gotTable != nil {
		*f.gotTable = table
	}
	if f.gotLimit != nil {
		*f.gotLimit = limit
	}
	if f.gotOffset != nil {
		*f.gotOffset = offset
	}
	return f.rows, f.rowsErr
}

func (f *fakeDB) GetTableSchema(_ context.Context, table string) (database.TableSchema, error) {
	if f.gotTable != nil {
		*f.gotTable = table
	}
	return f.schema, f.schemaErr
}

func (f *fakeDB) ListAllTables(context.Context) ([]string, error) {
	return f.tables, f.tablesErr
}

func (f *fakeDB) PingContext(context.Context) error {
	return f.pingErr
}

func (*fakeDB) Close() error {
	return nil
}

func TestNewRoutes(t *testing.T) {
	t.Parallel()

	dbErr := errors.New("db down")

	tests := []struct {
		name       string
		method     string
		path       string
		db         fakeDB
		wantStatus int
		wantBody   string
	}{
		{
			name:       "liveness",
			method:     http.MethodGet,
			path:       "/livez",
			wantStatus: http.StatusOK,
			wantBody:   `"alive"`,
		},
		{
			name:       "readiness ok",
			method:     http.MethodGet,
			path:       "/readyz",
			wantStatus: http.StatusOK,
			wantBody:   `"ready"`,
		},
		{
			name:       "readiness db down",
			method:     http.MethodGet,
			path:       "/readyz",
			db:         fakeDB{pingErr: dbErr},
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   `{"error":"db unavailable"}`,
		},
		{
			name:       "tables ok",
			method:     http.MethodGet,
			path:       "/api/tables",
			db:         fakeDB{tables: []string{"products", "settings", "users"}},
			wantStatus: http.StatusOK,
			wantBody:   `["products","settings","users"]`,
		},
		{
			name:       "tables db down",
			method:     http.MethodGet,
			path:       "/api/tables",
			db:         fakeDB{tablesErr: dbErr},
			wantStatus: http.StatusInternalServerError,
			wantBody:   `{"error":"failed to list tables"}`,
		},
		{
			name:       "method not allowed",
			method:     http.MethodPost,
			path:       "/livez",
			wantStatus: http.StatusMethodNotAllowed,
		},
		{
			name:       "not found",
			method:     http.MethodGet,
			path:       "/unknown",
			wantStatus: http.StatusNotFound,
		},
		{
			name:   "table schema ok",
			method: http.MethodGet,
			path:   "/api/tables/users/schema",
			db: fakeDB{
				schema: database.TableSchema{
					Name: "users",
					Columns: []database.Column{
						{Name: "id", Type: "INTEGER", PK: 1},
						{Name: "name", Type: "TEXT", NotNull: true},
					},
				},
			},
			wantStatus: http.StatusOK,
			wantBody:   `{"name":"users","columns":[{"name":"id","type":"INTEGER","not_null":false,"default":null,"pk":1},{"name":"name","type":"TEXT","not_null":true,"default":null,"pk":0}]}`,
		},
		{
			name:       "table schema not found",
			method:     http.MethodGet,
			path:       "/api/tables/missing/schema",
			db:         fakeDB{schemaErr: database.ErrTableNotFound},
			wantStatus: http.StatusNotFound,
			wantBody:   `{"error":"table not found"}`,
		},
		{
			name:       "table schema db down",
			method:     http.MethodGet,
			path:       "/api/tables/users/schema",
			db:         fakeDB{schemaErr: dbErr},
			wantStatus: http.StatusInternalServerError,
			wantBody:   `{"error":"failed to get table schema"}`,
		},
		{
			name:   "table rows ok",
			method: http.MethodGet,
			path:   "/api/tables/users/rows",
			db: fakeDB{
				rows: database.TableRows{
					Columns: []string{"id", "name"},
					Rows:    [][]any{{int64(1), "Alice"}, {int64(2), nil}},
				},
			},
			wantStatus: http.StatusOK,
			wantBody:   `{"columns":["id","name"],"rows":[[1,"Alice"],[2,null]]}`,
		},
		{
			name:       "table rows not found",
			method:     http.MethodGet,
			path:       "/api/tables/missing/rows",
			db:         fakeDB{rowsErr: database.ErrTableNotFound},
			wantStatus: http.StatusNotFound,
			wantBody:   `{"error":"table not found"}`,
		},
		{
			name:       "table rows db down",
			method:     http.MethodGet,
			path:       "/api/tables/users/rows",
			db:         fakeDB{rowsErr: dbErr},
			wantStatus: http.StatusInternalServerError,
			wantBody:   `{"error":"failed to get table rows"}`,
		},
		{
			name:       "table rows invalid limit",
			method:     http.MethodGet,
			path:       "/api/tables/users/rows?limit=0",
			wantStatus: http.StatusBadRequest,
			wantBody:   `{"error":"invalid limit"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s := New("", &tt.db)
			req := httptest.NewRequest(tt.method, tt.path, http.NoBody)
			rec := httptest.NewRecorder()

			s.srv.Handler.ServeHTTP(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if tt.wantBody != "" {
				got := rec.Body.String()
				if got != tt.wantBody {
					t.Errorf("body = %q, want %q", got, tt.wantBody)
				}
				if (tt.db.pingErr != nil || tt.db.tablesErr != nil || tt.db.schemaErr != nil || tt.db.rowsErr != nil) &&
					strings.Contains(got, dbErr.Error()) {
					t.Errorf("body leaked internal error: %q", got)
				}
			}
		})
	}
}

func TestNewRoutesTableSchemaPathValue(t *testing.T) {
	t.Parallel()

	var gotTable string
	s := New("", &fakeDB{
		gotTable: &gotTable,
		schema: database.TableSchema{
			Name: "users",
			Columns: []database.Column{
				{Name: "id", Type: "INTEGER", PK: 1},
			},
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/tables/users/schema", http.NoBody)
	rec := httptest.NewRecorder()

	s.srv.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if gotTable != "users" {
		t.Errorf("GetTableSchema() table = %q, want %q", gotTable, "users")
	}
}

func TestNewRoutesTableRowsPathValue(t *testing.T) {
	t.Parallel()

	var gotTable string
	var gotLimit int
	s := New("", &fakeDB{
		gotTable: &gotTable,
		gotLimit: &gotLimit,
		rows: database.TableRows{
			Columns: []string{"id", "name"},
			Rows:    [][]any{{int64(1), "Alice"}},
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/tables/users/rows?limit=5", http.NoBody)
	rec := httptest.NewRecorder()

	s.srv.Handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if gotTable != "users" {
		t.Errorf("GetTableRows() table = %q, want %q", gotTable, "users")
	}
	if gotLimit != 5 {
		t.Errorf("GetTableRows() limit = %d, want %d", gotLimit, 5)
	}
}
