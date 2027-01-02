package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/nxkh4ng/debui/database"
)

type fakeDB struct {
	pingErr   error
	tables    []string
	tableErr  error
	schema    database.TableSchema
	schemaErr error
	rows      database.TableRows
	rowsErr   error
	gotCtx    context.Context
	gotTable  string
	gotLimit  int
	gotOffset int
}

func (f *fakeDB) GetTableRows(
	_ context.Context,
	table string,
	limit, offset int,
) (database.TableRows, error) {
	f.gotTable = table
	f.gotLimit = limit
	f.gotOffset = offset
	return f.rows, f.rowsErr
}

func (f *fakeDB) GetTableSchema(_ context.Context, table string) (database.TableSchema, error) {
	f.gotTable = table
	return f.schema, f.schemaErr
}

func (f *fakeDB) ListAllTables(ctx context.Context) ([]string, error) {
	return f.tables, f.tableErr
}

func (f *fakeDB) PingContext(ctx context.Context) error {
	f.gotCtx = ctx
	return f.pingErr
}

func (*fakeDB) Close() error { return nil }

func TestLiveness(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		cancelCtx bool
	}{
		{name: "ok"},
		{name: "ignores canceled request context", cancelCtx: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			if tt.cancelCtx {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}

			req := httptest.NewRequest(http.MethodGet, "/livez", http.NoBody).WithContext(ctx)
			rec := httptest.NewRecorder()

			Liveness()(rec, req)

			if rec.Code != http.StatusOK {
				t.Errorf("status = %d, want %d", rec.Code, http.StatusOK)
			}
			if got, want := rec.Body.String(), `"alive"`; got != want {
				t.Errorf("body = %q, want %q", got, want)
			}
		})
	}
}

func TestReadiness(t *testing.T) {
	t.Parallel()

	errPing := errors.New("db down")

	tests := []struct {
		name       string
		pingErr    error
		cancelCtx  bool
		wantStatus int
		wantBody   string
	}{
		{
			name:       "ready",
			wantStatus: http.StatusOK,
			wantBody:   `"ready"`,
		},
		{
			name:       "db error",
			pingErr:    errPing,
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   `{"error":"db unavailable"}`,
		},
		{
			name:       "canceled request context",
			pingErr:    context.Canceled,
			cancelCtx:  true,
			wantStatus: http.StatusServiceUnavailable,
			wantBody:   `{"error":"db unavailable"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			if tt.cancelCtx {
				var cancel context.CancelFunc
				ctx, cancel = context.WithCancel(ctx)
				cancel()
			}

			db := &fakeDB{pingErr: tt.pingErr}
			req := httptest.NewRequest(http.MethodGet, "/readyz", http.NoBody).WithContext(ctx)
			rec := httptest.NewRecorder()

			Readiness(db)(rec, req)

			if rec.Code != tt.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			body := rec.Body.String()
			if body != tt.wantBody {
				t.Errorf("body = %q, want %q", body, tt.wantBody)
			}
			if tt.pingErr != nil && strings.Contains(body, tt.pingErr.Error()) {
				t.Errorf("body leaked internal error: %q", body)
			}
			if db.gotCtx == nil {
				t.Fatal("PingContext was not called")
			}
			if _, ok := db.gotCtx.Deadline(); !ok {
				t.Error("PingContext context has no deadline")
			}
			if tt.cancelCtx && !errors.Is(db.gotCtx.Err(), context.Canceled) {
				t.Errorf("PingContext ctx.Err() = %v, want %v", db.gotCtx.Err(), context.Canceled)
			}
		})
	}
}

func TestWriteJSONMarshalError(t *testing.T) {
	t.Parallel()

	rec := httptest.NewRecorder()

	writeJSON(rec, make(chan int), http.StatusOK)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
	if got, want := rec.Header().Get("Content-Type"), "text/plain; charset=utf-8"; got != want {
		t.Errorf("Content-Type = %q, want %q", got, want)
	}
	body := rec.Body.String()
	if got, want := body, "failed to encode json\n"; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
	if strings.Contains(body, "chan") || strings.Contains(body, "unsupported") {
		t.Errorf("body leaked marshal error: %q", body)
	}
}

type blockingDB struct{}

func (blockingDB) GetTableRows(context.Context, string, int, int) (database.TableRows, error) {
	return database.TableRows{}, nil
}

func (blockingDB) GetTableSchema(context.Context, string) (database.TableSchema, error) {
	return database.TableSchema{}, nil
}

func (blockingDB) ListAllTables(context.Context) ([]string, error) {
	return nil, nil
}

func (blockingDB) PingContext(ctx context.Context) error {
	<-ctx.Done()
	return ctx.Err()
}

func (blockingDB) Close() error {
	return nil
}

func TestReadinessTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/readyz", http.NoBody)

		done := make(chan struct{})
		go func() {
			defer close(done)
			Readiness(blockingDB{})(rec, req)
		}()

		synctest.Sleep(3 * time.Second)
		<-done

		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
		}
		if got, want := rec.Body.String(), `{"error":"db unavailable"}`; got != want {
			t.Errorf("body = %q, want %q", got, want)
		}
	})
}
