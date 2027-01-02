package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nxkh4ng/debui/database"
)

func TestNewRoutesTableRowsOffset(t *testing.T) {
	t.Parallel()

	var gotTable string
	var gotLimit, gotOffset int
	s := New("", &fakeDB{
		gotTable:  &gotTable,
		gotLimit:  &gotLimit,
		gotOffset: &gotOffset,
		rows: database.TableRows{
			Columns: []string{"id"},
			Rows:    [][]any{{int64(1)}},
		},
	})

	req := httptest.NewRequest(
		http.MethodGet,
		"/api/tables/users/rows?limit=5&offset=10",
		http.NoBody,
	)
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
	if gotOffset != 10 {
		t.Errorf("GetTableRows() offset = %d, want %d", gotOffset, 10)
	}
}
