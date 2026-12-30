package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTables(t *testing.T) {
	t.Parallel()

	errList := errors.New("db down")

	tests := []struct {
		name       string
		db         fakeDB
		wantStatus int
		wantBody   string
	}{
		{
			name:       "tables",
			db:         fakeDB{tables: []string{"products", "settings", "users"}},
			wantStatus: http.StatusOK,
			wantBody:   `["products","settings","users"]`,
		},
		{
			name:       "empty list",
			db:         fakeDB{tables: []string{}},
			wantStatus: http.StatusOK,
			wantBody:   `[]`,
		},
		{
			name:       "db error",
			db:         fakeDB{tableErr: errList},
			wantStatus: http.StatusInternalServerError,
			wantBody:   `{"error":"failed to list tables"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(http.MethodGet, "/api/tables", http.NoBody)
			rec := httptest.NewRecorder()

			Tables(&tt.db)(rec, req)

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
			if tt.db.tableErr != nil && strings.Contains(body, tt.db.tableErr.Error()) {
				t.Errorf("body leaked internal error: %q", body)
			}
		})
	}
}
