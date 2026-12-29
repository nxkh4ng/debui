package database

import (
	"context"
	"errors"
	"path/filepath"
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
