package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestWriteContextError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		err        error
		wantOK     bool
		wantStatus int
		wantBody   string
	}{
		{
			name:       "deadline exceeded",
			err:        context.DeadlineExceeded,
			wantOK:     true,
			wantStatus: http.StatusGatewayTimeout,
			wantBody:   `{"error":"query timeout"}`,
		},
		{
			name:       "wrapped deadline exceeded",
			err:        fmt.Errorf("query: %w", context.DeadlineExceeded),
			wantOK:     true,
			wantStatus: http.StatusGatewayTimeout,
			wantBody:   `{"error":"query timeout"}`,
		},
		{
			name:       "canceled",
			err:        context.Canceled,
			wantOK:     true,
			wantStatus: statusClientClosedRequest,
			wantBody:   `{"error":"request canceled"}`,
		},
		{
			name:       "wrapped canceled",
			err:        fmt.Errorf("query: %w", context.Canceled),
			wantOK:     true,
			wantStatus: statusClientClosedRequest,
			wantBody:   `{"error":"request canceled"}`,
		},
		{
			name:   "other error",
			err:    errors.New("db down"),
			wantOK: false,
		},
		{
			name:   "nil error",
			err:    nil,
			wantOK: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			gotOK := writeContextError(rec, tt.err)

			if gotOK != tt.wantOK {
				t.Fatalf("writeContextError() = %v, want %v", gotOK, tt.wantOK)
			}
			if !tt.wantOK {
				if rec.Body.Len() != 0 {
					t.Errorf("body = %q, want empty", rec.Body.String())
				}
				if got := rec.Header().Get("Content-Type"); got != "" {
					t.Errorf("Content-Type = %q, want empty", got)
				}
				return
			}

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			if got, want := rec.Header().Get("Content-Type"), "application/json"; got != want {
				t.Errorf("Content-Type = %q, want %q", got, want)
			}
			if got := rec.Body.String(); got != tt.wantBody {
				t.Errorf("body = %q, want %q", got, tt.wantBody)
			}
		})
	}
}

func TestHandlerContextErrors(t *testing.T) {
	t.Parallel()

	contextErrors := []struct {
		name       string
		err        error
		wantStatus int
		wantBody   string
	}{
		{
			name:       "deadline exceeded",
			err:        context.DeadlineExceeded,
			wantStatus: http.StatusGatewayTimeout,
			wantBody:   `{"error":"query timeout"}`,
		},
		{
			name:       "wrapped deadline exceeded",
			err:        fmt.Errorf("db: %w", context.DeadlineExceeded),
			wantStatus: http.StatusGatewayTimeout,
			wantBody:   `{"error":"query timeout"}`,
		},
		{
			name:       "canceled",
			err:        context.Canceled,
			wantStatus: statusClientClosedRequest,
			wantBody:   `{"error":"request canceled"}`,
		},
		{
			name:       "wrapped canceled",
			err:        fmt.Errorf("db: %w", context.Canceled),
			wantStatus: statusClientClosedRequest,
			wantBody:   `{"error":"request canceled"}`,
		},
	}

	handlers := []struct {
		name string
		path string
		make func(error) http.Handler
	}{
		{
			name: "tables",
			path: "/api/tables",
			make: func(err error) http.Handler {
				return Tables(&fakeDB{tableErr: err})
			},
		},
		{
			name: "table schema",
			path: "/api/tables/users/schema",
			make: func(err error) http.Handler {
				return TableSchema(&fakeDB{schemaErr: err})
			},
		},
		{
			name: "table rows",
			path: "/api/tables/users/rows",
			make: func(err error) http.Handler {
				return TableRows(&fakeDB{rowsErr: err})
			},
		},
	}

	for _, h := range handlers {
		for _, ce := range contextErrors {
			t.Run(h.name+"/"+ce.name, func(t *testing.T) {
				t.Parallel()

				req := httptest.NewRequest(http.MethodGet, h.path, http.NoBody)
				req.SetPathValue("table", "users")
				rec := httptest.NewRecorder()

				h.make(ce.err).ServeHTTP(rec, req)

				if rec.Code != ce.wantStatus {
					t.Errorf("status = %d, want %d", rec.Code, ce.wantStatus)
				}
				if got, want := rec.Header().Get("Content-Type"), "application/json"; got != want {
					t.Errorf("Content-Type = %q, want %q", got, want)
				}
				if got := rec.Body.String(); got != ce.wantBody {
					t.Errorf("body = %q, want %q", got, ce.wantBody)
				}
			})
		}
	}
}
