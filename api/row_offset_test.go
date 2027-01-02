package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nxkh4ng/debui/database"
)

func TestTableRowsOffset(t *testing.T) {
	t.Parallel()

	rows := database.TableRows{
		Columns: []string{"id", "name"},
		Rows:    [][]any{{int64(1), "Alice"}, {int64(2), nil}},
	}
	wantBody := `{"columns":["id","name"],"rows":[[1,"Alice"],[2,null]]}`

	tests := []struct {
		name       string
		query      string
		wantLimit  int
		wantOffset int
	}{
		{
			name:       "default limit and offset",
			query:      "",
			wantLimit:  defaultRowsLimit,
			wantOffset: 0,
		},
		{
			name:       "empty offset uses default",
			query:      "?offset=",
			wantLimit:  defaultRowsLimit,
			wantOffset: 0,
		},
		{
			name:       "zero offset",
			query:      "?offset=0",
			wantLimit:  defaultRowsLimit,
			wantOffset: 0,
		},
		{
			name:       "custom offset",
			query:      "?offset=10",
			wantLimit:  defaultRowsLimit,
			wantOffset: 10,
		},
		{
			name:       "limit and offset",
			query:      "?limit=5&offset=10",
			wantLimit:  5,
			wantOffset: 10,
		},
		{
			name:       "max limit with offset",
			query:      fmt.Sprintf("?limit=%d&offset=2", maxRowsLimit),
			wantLimit:  maxRowsLimit,
			wantOffset: 2,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db := fakeDB{rows: rows}
			req := httptest.NewRequest(
				http.MethodGet,
				"/api/tables/users/rows"+tt.query,
				http.NoBody,
			)
			req.SetPathValue("table", "users")
			rec := httptest.NewRecorder()

			TableRows(&db)(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			if got, want := rec.Header().Get("Content-Type"), "application/json"; got != want {
				t.Errorf("Content-Type = %q, want %q", got, want)
			}
			if got := rec.Body.String(); got != wantBody {
				t.Errorf("body = %q, want %q", got, wantBody)
			}
			if db.gotTable != "users" {
				t.Errorf("GetTableRows() table = %q, want %q", db.gotTable, "users")
			}
			if db.gotLimit != tt.wantLimit {
				t.Errorf("GetTableRows() limit = %d, want %d", db.gotLimit, tt.wantLimit)
			}
			if db.gotOffset != tt.wantOffset {
				t.Errorf("GetTableRows() offset = %d, want %d", db.gotOffset, tt.wantOffset)
			}
		})
	}
}

func TestTableRowsInvalidOffset(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		query string
	}{
		{name: "negative", query: "?offset=-1"},
		{name: "not a number", query: "?offset=abc"},
		{name: "float", query: "?offset=1.5"},
		{name: "overflow", query: "?offset=999999999999999999999999999"},
		{name: "valid limit invalid offset", query: "?limit=5&offset=-1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var db fakeDB
			req := httptest.NewRequest(
				http.MethodGet,
				"/api/tables/users/rows"+tt.query,
				http.NoBody,
			)
			req.SetPathValue("table", "users")
			rec := httptest.NewRecorder()

			TableRows(&db)(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusBadRequest)
			}
			if got, want := rec.Header().Get("Content-Type"), "application/json"; got != want {
				t.Errorf("Content-Type = %q, want %q", got, want)
			}
			if got, want := rec.Body.String(), `{"error":"invalid offset"}`; got != want {
				t.Errorf("body = %q, want %q", got, want)
			}
			if db.gotTable != "" || db.gotLimit != 0 || db.gotOffset != 0 {
				t.Errorf(
					"GetTableRows() called (table=%q, limit=%d, offset=%d), want not called",
					db.gotTable, db.gotLimit, db.gotOffset,
				)
			}
		})
	}
}
