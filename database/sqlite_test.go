package database

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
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

func TestSQLiteListAllTables(t *testing.T) {
	t.Parallel()

	t.Run("schema fixture", func(t *testing.T) {
		t.Parallel()

		s := openSQLiteWithSchema(t)

		got, err := s.ListAllTables(t.Context())
		if err != nil {
			t.Fatalf("ListAllTables() unexpected error: %v", err)
		}

		want := []string{"products", "settings", "users"}
		if !slices.Equal(got, want) {
			t.Errorf("ListAllTables() = %v, want %v", got, want)
		}
	})

	t.Run("empty database", func(t *testing.T) {
		t.Parallel()

		db, err := New(t.Context(), "sqlite", ":memory:")
		if err != nil {
			t.Fatalf("New() unexpected error: %v", err)
		}
		t.Cleanup(func() { _ = db.Close() })

		got, err := db.ListAllTables(t.Context())
		if err != nil {
			t.Fatalf("ListAllTables() unexpected error: %v", err)
		}
		if got == nil {
			t.Fatal("ListAllTables() = nil, want empty non-nil slice")
		}
		if len(got) != 0 {
			t.Errorf("ListAllTables() = %v, want empty", got)
		}
	})
}

func TestSQLiteListAllTablesError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		ctx     func(t *testing.T) context.Context
		closeDB bool
		wantErr error
		wantAny bool
	}{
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
					t.Fatalf("Close() error: %v", err)
				}
			}

			tables, err := db.ListAllTables(tt.ctx(t))
			switch {
			case tt.wantAny:
				if err == nil {
					t.Fatal("ListAllTables() error = nil, want error")
				}
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("ListAllTables() error = %v, want %v", err, tt.wantErr)
				}
			}
			if tables != nil {
				t.Errorf("ListAllTables() = %v, want nil", tables)
			}
		})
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
