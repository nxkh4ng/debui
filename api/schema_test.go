package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nxkh4ng/debui/database"
)

func TestTableSchemas(t *testing.T) {
	t.Parallel()

	errSchema := errors.New("db down")

	schema := database.TableSchema{
		Name: "users",
		Columns: []database.Column{
			{Name: "id", Type: "INTEGER", NotNull: false, Default: nil, PK: 1},
			{Name: "name", Type: "TEXT", NotNull: true, Default: nil, PK: 0},
		},
	}

	tests := []struct {
		name       string
		table      string
		db         fakeDB
		wantStatus int
		wantBody   string
	}{
		{
			name:       "schema",
			table:      "users",
			db:         fakeDB{schema: schema},
			wantStatus: http.StatusOK,
			wantBody:   `{"name":"users","columns":[{"name":"id","type":"INTEGER","not_null":false,"default":null,"pk":1},{"name":"name","type":"TEXT","not_null":true,"default":null,"pk":0}]}`,
		},
		{
			name:       "table not found",
			table:      "missing",
			db:         fakeDB{schemaErr: database.ErrTableNotFound},
			wantStatus: http.StatusNotFound,
			wantBody:   `{"error":"table not found"}`,
		},
		{
			name:       "db error",
			table:      "users",
			db:         fakeDB{schemaErr: errSchema},
			wantStatus: http.StatusInternalServerError,
			wantBody:   `{"error":"failed to get table schema"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			req := httptest.NewRequest(
				http.MethodGet,
				"/api/tables/"+tt.table+"/schema",
				http.NoBody,
			)
			req.SetPathValue("table", tt.table)
			rec := httptest.NewRecorder()

			TableSchema(&tt.db)(rec, req)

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
				t.Errorf("GetTableSchema() table = %q, want %q", tt.db.gotTable, tt.table)
			}

			if tt.db.schemaErr != nil &&
				!errors.Is(tt.db.schemaErr, database.ErrTableNotFound) &&
				strings.Contains(body, tt.db.schemaErr.Error()) {
				t.Errorf("body leaked internal error: %q", body)
			}
		})
	}
}
