package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nxkh4ng/debui/database"
)

func TestTableRows(t *testing.T) {
	t.Parallel()

	errRows := errors.New("db down")

	rows := database.TableRows{
		Columns: []string{"id", "name"},
		Rows:    [][]any{{int64(1), "Alice"}, {int64(2), nil}},
	}

	tests := []struct {
		name       string
		table      string
		query      string
		db         fakeDB
		wantStatus int
		wantBody   string
		wantLimit  int
	}{
		{
			name:       "rows default limit",
			table:      "users",
			db:         fakeDB{rows: rows},
			wantStatus: http.StatusOK,
			wantBody:   `{"columns":["id","name"],"rows":[[1,"Alice"],[2,null]]}`,
			wantLimit:  defaultRowsLimit,
		},
		{
			name:       "rows custom limit",
			table:      "users",
			query:      "?limit=5",
			db:         fakeDB{rows: rows},
			wantStatus: http.StatusOK,
			wantBody:   `{"columns":["id","name"],"rows":[[1,"Alice"],[2,null]]}`,
			wantLimit:  5,
		},
		{
			name:       "rows max limit",
			table:      "users",
			query:      fmt.Sprintf("?limit=%d", maxRowsLimit),
			db:         fakeDB{rows: rows},
			wantStatus: http.StatusOK,
			wantBody:   `{"columns":["id","name"],"rows":[[1,"Alice"],[2,null]]}`,
			wantLimit:  maxRowsLimit,
		},
		{
			name:       "empty limit uses default",
			table:      "users",
			query:      "?limit=",
			db:         fakeDB{rows: rows},
			wantStatus: http.StatusOK,
			wantBody:   `{"columns":["id","name"],"rows":[[1,"Alice"],[2,null]]}`,
			wantLimit:  defaultRowsLimit,
		},
		{
			name:  "empty rows",
			table: "empty",
			db: fakeDB{rows: database.TableRows{
				Columns: []string{"id"},
				Rows:    [][]any{},
			}},
			wantStatus: http.StatusOK,
			wantBody:   `{"columns":["id"],"rows":[]}`,
			wantLimit:  defaultRowsLimit,
		},
		{
			name:       "table not found",
			table:      "missing",
			db:         fakeDB{rowsErr: database.ErrTableNotFound},
			wantStatus: http.StatusNotFound,
			wantBody:   `{"error":"table not found"}`,
			wantLimit:  defaultRowsLimit,
		},
		{
			name:       "db error",
			table:      "users",
			db:         fakeDB{rowsErr: errRows},
			wantStatus: http.StatusInternalServerError,
			wantBody:   `{"error":"failed to get table rows"}`,
			wantLimit:  defaultRowsLimit,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(
				http.MethodGet,
				"/api/tables/"+tt.table+"/rows"+tt.query,
				http.NoBody,
			)
			req.SetPathValue("table", tt.table)
			rec := httptest.NewRecorder()

			TableRows(&tt.db)(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got, want := rec.Header().Get("Content-Type"), "application/json"; got != want {
				t.Errorf("Content-Type = %q, want %q", got, want)
			}

			body := rec.Body.String()
			if body != tt.wantBody {
				t.Errorf("body = %q, want %q", body, tt.wantBody)
			}
			if tt.db.gotTable != tt.table {
				t.Errorf("GetTableRows() table = %q, want %q", tt.db.gotTable, tt.table)
			}
			if tt.db.gotLimit != tt.wantLimit {
				t.Errorf("GetTableRows() limit = %d, want %d", tt.db.gotLimit, tt.wantLimit)
			}
			if tt.db.rowsErr != nil &&
				!errors.Is(tt.db.rowsErr, database.ErrTableNotFound) &&
				strings.Contains(body, tt.db.rowsErr.Error()) {
				t.Errorf("body leaked internal error: %q", body)
			}
		})
	}
}

func TestTableRowsInvalidLimit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		query string
	}{
		{name: "not a number", query: "?limit=abc"},
		{name: "zero", query: "?limit=0"},
		{name: "negative", query: "?limit=-1"},
		{name: "too large", query: fmt.Sprintf("?limit=%d", maxRowsLimit+1)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(
				http.MethodGet,
				"/api/tables/users/rows"+tt.query,
				http.NoBody,
			)
			req.SetPathValue("table", "users")
			rec := httptest.NewRecorder()

			var db fakeDB
			TableRows(&db)(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
			}
			if got, want := rec.Header().Get("Content-Type"), "application/json"; got != want {
				t.Errorf("Content-Type = %q, want %q", got, want)
			}
			if got, want := rec.Body.String(), `{"error":"invalid limit"}`; got != want {
				t.Errorf("body = %q, want %q", got, want)
			}
			if db.gotTable != "" || db.gotLimit != 0 {
				t.Errorf("GetTableRows() called (table=%q, limit=%d), want not called",
					db.gotTable, db.gotLimit)
			}
		})
	}
}
