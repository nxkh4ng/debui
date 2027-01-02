package database

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestNewSQLite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		makeDSN func(t *testing.T) string
		wantErr bool
	}{
		{
			name:    "in-memory",
			makeDSN: func(*testing.T) string { return ":memory:" },
		},
		{
			name: "file in temp dir",
			makeDSN: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "test.db")
			},
		},
		{
			name: "unwritable path",
			makeDSN: func(t *testing.T) string {
				return filepath.Join(t.TempDir(), "missing-dir", "test.db")
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db, err := New(t.Context(), "sqlite", tt.makeDSN(t))
			if tt.wantErr {
				if err == nil {
					t.Fatal("New() error = nil, want non-nil")
				}
				if errors.Is(err, ErrDBNotSupport) {
					t.Errorf("New() error = %v, must not be %v", err, ErrDBNotSupport)
				}
				if db != nil {
					t.Errorf("New() db = %v, want nil", db)
				}
				return
			}

			if err != nil {
				t.Fatalf("New() unexpected error: %v", err)
			}
			if db == nil {
				t.Fatal("New() db = nil, want non-nil")
			}
			if err := db.Close(); err != nil {
				t.Errorf("Close() error = %v", err)
			}
		})
	}
}

func TestNewSQLiteCanceledContext(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	db, err := New(ctx, "sqlite", ":memory:")
	if err == nil {
		t.Fatal("New() error = nil, want non-nil")
	}
	if !errors.Is(err, context.Canceled) {
		t.Errorf("New() error = %v, want %v", err, context.Canceled)
	}
	if db != nil {
		t.Errorf("New() db = %v, want nil", db)
	}
}

func TestSQLitePingContext(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		ctx     func(t *testing.T) context.Context
		closeDB bool
		wantErr error
		wantAny bool
	}{
		{
			name: "healthy",
			ctx:  func(t *testing.T) context.Context { return t.Context() },
		},
		{
			name: "canceled context",
			ctx: func(t *testing.T) context.Context {
				ctx, cancel := context.WithCancel(t.Context())
				cancel()
				return ctx
			},
			wantErr: context.Canceled,
		},
		{
			name:    "closed db",
			ctx:     func(t *testing.T) context.Context { return t.Context() },
			closeDB: true,
			wantAny: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db, err := New(t.Context(), "sqlite", ":memory:")
			if err != nil {
				t.Fatalf("New() unexpected error: %v", err)
			}
			t.Cleanup(func() { _ = db.Close() })

			if tt.closeDB {
				if err := db.Close(); err != nil {
					t.Fatalf("Close() error = %v", err)
				}
			}

			err = db.PingContext(tt.ctx(t))
			switch {
			case tt.wantAny:
				if err == nil {
					t.Fatal("PingContext() error = nil, want error")
				}
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("PingContext() error = %v, want %v", err, tt.wantErr)
				}
			default:
				if err != nil {
					t.Errorf("PingContext() error = %v, want nil", err)
				}
			}
		})
	}
}

func TestNormalizeDSN(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		raw      string
		wantBase string
		wantQ    url.Values
	}{
		{
			name:     "plain path",
			raw:      "./dev.db",
			wantBase: "./dev.db",
			wantQ:    url.Values{"_busy_timeout": {"5000"}},
		},
		{
			name:     "memory",
			raw:      ":memory:",
			wantBase: ":memory:",
			wantQ:    url.Values{"_busy_timeout": {"5000"}},
		},
		{
			name:     "file URI keeps existing params",
			raw:      "file:./dev.db?mode=ro&cache=shared",
			wantBase: "file:./dev.db",
			wantQ: url.Values{
				"_busy_timeout": {"5000"},
				"mode":          {"ro"},
				"cache":         {"shared"},
			},
		},
		{
			name:     "keeps _busy_timeout",
			raw:      "./dev.db?_busy_timeout=1000",
			wantBase: "./dev.db",
			wantQ:    url.Values{"_busy_timeout": {"1000"}},
		},
		{
			name:     "keeps _timeout alias",
			raw:      "./dev.db?_timeout=1000",
			wantBase: "./dev.db",
			wantQ:    url.Values{"_timeout": {"1000"}},
		},
		{
			name:     "keeps _pragma busy_timeout",
			raw:      "file:./dev.db?_pragma=busy_timeout(1000)",
			wantBase: "file:./dev.db",
			wantQ:    url.Values{"_pragma": {"busy_timeout(1000)"}},
		},
		{
			name:     "unrelated pragma still gets default",
			raw:      "./dev.db?_pragma=foreign_keys(1)",
			wantBase: "./dev.db",
			wantQ: url.Values{
				"_pragma":       {"foreign_keys(1)"},
				"_busy_timeout": {"5000"},
			},
		},
		{
			name:     "empty query string",
			raw:      "./dev.db?",
			wantBase: "./dev.db",
			wantQ:    url.Values{"_busy_timeout": {"5000"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := normalizeDSN(tt.raw)
			if err != nil {
				t.Fatalf("normalizeDSN() unexpected error: %v", err)
			}
			gotBase, gotQ := mustParseDSN(t, got)
			if gotBase != tt.wantBase {
				t.Errorf("base = %q, want %q", gotBase, tt.wantBase)
			}
			if !reflect.DeepEqual(gotQ, tt.wantQ) {
				t.Errorf("query = %v, want %v", gotQ, tt.wantQ)
			}
		})
	}

	errorTests := []struct {
		name string
		raw  string
	}{
		{name: "empty", raw: ""},
		{name: "missing base", raw: "?mode=ro"},
		{name: "invalid query", raw: "file:./dev.db?%zz"},
	}
	for _, tt := range errorTests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if _, err := normalizeDSN(tt.raw); err == nil {
				t.Fatal("normalizeDSN() error = nil, want non-nil")
			}
		})
	}
}

func TestHasBusyTimeout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		q    url.Values
		want bool
	}{
		{
			name: "empty",
			q:    url.Values{},
			want: false,
		},
		{
			name: "shorthand",
			q:    url.Values{"_busy_timeout": {"1000"}},
			want: true,
		},
		{
			name: "alias",
			q:    url.Values{"_timeout": {"1000"}},
			want: true,
		},
		{
			name: "pragma paren",
			q:    url.Values{"_pragma": {"busy_timeout(1000)"}},
			want: true,
		},
		{
			name: "pragma equals",
			q:    url.Values{"_pragma": {"busy_timeout=1000"}},
			want: true,
		},
		{
			name: "pragma case and space",
			q:    url.Values{"_pragma": {"BUSY_TIMEOUT (1000)"}},
			want: true,
		},
		{
			name: "other pragma",
			q:    url.Values{"_pragma": {"foreign_keys(1)"}},
			want: false,
		},
		{
			name: "second pragma",
			q:    url.Values{"_pragma": {"foreign_keys(1)", "busy_timeout(1000)"}},
			want: true,
		},
		{
			name: "empty value",
			q:    url.Values{"_busy_timeout": {""}},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := hasBusyTimeout(tt.q); got != tt.want {
				t.Errorf("hasBusyTimeout(%v) = %v, want %v", tt.q, got, tt.want)
			}
		})
	}
}

func TestOpenSQLiteBusyTimeout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		dsn  string
		want int
	}{
		{name: "default", dsn: ":memory:", want: 5000},
		{name: "user override", dsn: ":memory:?_busy_timeout=1234", want: 1234},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, err := openSQLite(t.Context(), tt.dsn)
			if err != nil {
				t.Fatalf("openSQLite() unexpected error: %v", err)
			}
			t.Cleanup(func() { _ = s.Close() })

			var got int
			if err := s.db.QueryRowContext(
				t.Context(), "PRAGMA busy_timeout",
			).Scan(&got); err != nil {
				t.Fatalf("query busy_timeout: %v", err)
			}
			if got != tt.want {
				t.Errorf("PRAGMA busy_timeout = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestOpenSQLiteMaxOpenConns(t *testing.T) {
	t.Parallel()

	s, err := openSQLite(t.Context(), ":memory:")
	if err != nil {
		t.Fatalf("openSQLite() unexpected error: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	if got := s.db.Stats().MaxOpenConnections; got != maxOpenConns {
		t.Errorf("MaxOpenConnections = %d, want %d", got, maxOpenConns)
	}
}

func TestOpenSQLiteInvalidDSN(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		dsn  string
	}{
		{name: "empty", dsn: ""},
		{name: "missing base", dsn: "?mode=ro"},
		{name: "invalid query", dsn: ":memory:?%zz"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			s, err := openSQLite(t.Context(), tt.dsn)
			if err == nil {
				t.Fatal("openSQLite() error = nil, want non-nil")
			}
			if s != nil {
				t.Errorf("openSQLite() = %v, want nil", s)
			}
		})
	}
}

func openSQLiteWithSchema(t *testing.T) *sqlite {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join("..", "testdata", "sqlite", "20261230104435_schema.sql"))
	if err != nil {
		t.Fatalf("reading schema: %v", err)
	}

	_, afterUp, ok := strings.Cut(string(raw), "-- +goose Up")
	if !ok {
		t.Fatal("schema missing -- +goose Up marker")
	}
	up, _, ok := strings.Cut(afterUp, "-- +goose Down")
	if !ok {
		t.Fatal("schema missing -- +goose Down marker")
	}

	s, err := openSQLite(t.Context(), filepath.Join(t.TempDir(), "schema.db"))
	if err != nil {
		t.Fatalf("openSQLite() error: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })

	if _, err := s.db.ExecContext(t.Context(), up); err != nil {
		t.Fatalf("applying schema: %v", err)
	}

	return s
}

func mustParseDSN(t *testing.T, dsn string) (string, url.Values) {
	t.Helper()
	base, raw, ok := strings.Cut(dsn, "?")
	if !ok {
		t.Fatalf("dsn %q has no query", dsn)
	}
	q, err := url.ParseQuery(raw)
	if err != nil {
		t.Fatalf("parse query of %q: %v", dsn, err)
	}
	return base, q
}
