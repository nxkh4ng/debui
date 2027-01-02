package database

import (
	"context"
	"errors"
	"slices"
	"testing"
)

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
