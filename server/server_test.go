package server

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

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
}

func (f *fakeDB) GetTableRows(
	_ context.Context,
	table string,
	limit int,
) (database.TableRows, error) {
	if f.gotTable != nil {
		*f.gotTable = table
	}
	if f.gotLimit != nil {
		*f.gotLimit = limit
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

func TestRunAndShutdownGraceful(t *testing.T) {
	t.Parallel()

	started := make(chan struct{})
	release := make(chan struct{})
	shutdownStarted := make(chan struct{})

	s := New("127.0.0.1:0", &fakeDB{})
	s.srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		_, _ = w.Write([]byte("done"))
	})
	s.srv.RegisterOnShutdown(func() { close(shutdownStarted) })

	addrCh := make(chan net.Addr, 1)
	s.srv.BaseContext = func(ln net.Listener) context.Context {
		addrCh <- ln.Addr()
		return context.Background()
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan error, 1)
	s.shutdownTimeout = 5 * time.Second
	go func() { done <- s.RunAndShutdown(ctx) }()

	addr := <-addrCh
	client := &http.Client{Timeout: 5 * time.Second}

	type response struct {
		code int
		body string
		err  error
	}
	respCh := make(chan response, 1)
	go func() {
		resp, err := client.Get("http://" + addr.String() + "/")
		if err != nil {
			respCh <- response{err: err}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		respCh <- response{code: resp.StatusCode, body: string(body), err: err}
	}()

	<-started
	cancel()
	<-shutdownStarted

	select {
	case err := <-done:
		t.Fatalf("RunAndShutdown returned before in-flight request finished: %v", err)
	default:
	}

	close(release)

	got := <-respCh
	if got.err != nil {
		t.Fatalf("request failed: %v", got.err)
	}
	if got.code != http.StatusOK || got.body != "done" {
		t.Errorf("response = (%d, %q), want (%d, %q)", got.code, got.body, http.StatusOK, "done")
	}
	if err := <-done; err != nil {
		t.Errorf("RunAndShutdown() error = %v, want nil", err)
	}
}

func TestRunAndShutdownTimeout(t *testing.T) {
	t.Parallel()

	started := make(chan struct{})
	release := make(chan struct{})
	handlerDone := make(chan struct{})

	s := New("127.0.0.1:0", &fakeDB{})
	s.srv.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		<-release
		close(handlerDone)
	})

	addrCh := make(chan net.Addr, 1)
	s.srv.BaseContext = func(ln net.Listener) context.Context {
		addrCh <- ln.Addr()
		return context.Background()
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan error, 1)
	s.shutdownTimeout = 20 * time.Millisecond
	go func() { done <- s.RunAndShutdown(ctx) }()

	addr := <-addrCh
	client := &http.Client{Timeout: 5 * time.Second}
	reqDone := make(chan struct{})
	go func() {
		defer close(reqDone)
		resp, err := client.Get("http://" + addr.String() + "/")
		if err != nil {
			return
		}
		_ = resp.Body.Close()
	}()

	<-started
	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("RunAndShutdown() error = %v, want %v", err, context.DeadlineExceeded)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunAndShutdown did not return after shutdown timeout")
	}

	close(release)
	<-handlerDone
	<-reqDone
}

func TestRunAndShutdownListenError(t *testing.T) {
	t.Parallel()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen() error: %v", err)
	}
	t.Cleanup(func() { _ = ln.Close() })

	s := New(ln.Addr().String(), &fakeDB{})
	s.shutdownTimeout = time.Second
	if err := s.RunAndShutdown(t.Context()); err == nil {
		t.Fatal("RunAndShutdown() error = nil, want listen error")
	}
}

func TestRunAndShutdownServeError(t *testing.T) {
	t.Parallel()

	s := New("127.0.0.1:0", &fakeDB{})
	lnCh := make(chan net.Listener, 1)
	s.srv.BaseContext = func(ln net.Listener) context.Context {
		lnCh <- ln
		return context.Background()
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan error, 1)
	s.shutdownTimeout = time.Second
	go func() { done <- s.RunAndShutdown(ctx) }()

	ln := <-lnCh
	if err := ln.Close(); err != nil {
		t.Fatalf("listener Close() error: %v", err)
	}

	select {
	case err := <-done:
		if !errors.Is(err, net.ErrClosed) {
			t.Fatalf("RunAndShutdown() error = %v, want %v", err, net.ErrClosed)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunAndShutdown did not return after serve error")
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
