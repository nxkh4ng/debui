package database

import (
	"errors"
	"testing"
)

func TestNewUnsupportedDriver(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		driver string
	}{
		{name: "empty driver", driver: ""},
		{name: "postgres", driver: "postgres"},
		{name: "case sensitive", driver: "SQLITE"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			db, err := New(t.Context(), tt.driver, "ignored")
			if !errors.Is(err, ErrDBNotSupport) {
				t.Fatalf("New() error = %v, want %v", err, ErrDBNotSupport)
			}
			if db != nil {
				t.Errorf("New() db = %v, want nil", db)
			}
		})
	}
}
