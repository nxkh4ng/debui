package config

import (
	"bufio"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    Config
		wantErr error
	}{
		{
			name:    "all fields",
			content: "DEBUI_PORT=9090\nDEBUI_DRIVER=postgres\nDEBUI_DSN=file:app.db\n",
			want:    Config{Port: "9090", Driver: "postgres", DSN: "file:app.db"},
		},
		{
			name:    "defaults when port and driver omitted",
			content: "DEBUI_DSN=file:app.db\n",
			want:    Config{Port: defaultPort, Driver: defaultDriver, DSN: "file:app.db"},
		},
		{
			name:    "missing DSN",
			content: "DEBUI_PORT=9090\nDEBUI_DRIVER=postgres\n",
			wantErr: ErrDSNRequired,
		},
		{
			name:    "empty file",
			content: "",
			wantErr: ErrDSNRequired,
		},
		{
			name:    "skips comments and blank lines",
			content: "# comment\n   \nDEBUI_DSN=file:app.db\n",
			want:    Config{Port: defaultPort, Driver: defaultDriver, DSN: "file:app.db"},
		},
		{
			name:    "ignores non DEBUI keys",
			content: "PORT=1111\nDSN=x\ndebui_dsn=y\n",
			wantErr: ErrDSNRequired,
		},
		{
			name:    "trims whitespace and CRLF",
			content: "  DEBUI_PORT = 9090  \r\n\tDEBUI_DSN = file:x.db \r\n",
			want:    Config{Port: "9090", Driver: defaultDriver, DSN: "file:x.db"},
		},
		{
			name:    "skips lines without equals",
			content: "DEBUI_DSN\n",
			wantErr: ErrDSNRequired,
		},
		{
			name:    "keeps equals in value",
			content: "DEBUI_DSN=file:app.db?mode=rw&cache=shared\n",
			want: Config{
				Port:   defaultPort,
				Driver: defaultDriver,
				DSN:    "file:app.db?mode=rw&cache=shared",
			},
		},
		{
			name:    "last duplicate wins",
			content: "DEBUI_DSN=first\nDEBUI_DSN=second\n",
			want:    Config{Port: defaultPort, Driver: defaultDriver, DSN: "second"},
		},
		{
			name:    "ignores unknown DEBUI keys",
			content: "DEBUI_FOO=bar\nDEBUI_DSN=file:app.db\n",
			want:    Config{Port: defaultPort, Driver: defaultDriver, DSN: "file:app.db"},
		},
		{
			name:    "empty port and driver use defaults",
			content: "DEBUI_PORT=\nDEBUI_DRIVER=\nDEBUI_DSN=file:app.db\n",
			want:    Config{Port: defaultPort, Driver: defaultDriver, DSN: "file:app.db"},
		},
		{
			name:    "empty DSN is missing",
			content: "DEBUI_PORT=\nDEBUI_DRIVER=\nDEBUI_DSN=\n",
			wantErr: ErrDSNRequired,
		},
		{
			name:    "propagates scanner error on too long line",
			content: "DEBUI_DSN=" + strings.Repeat("a", bufio.MaxScanTokenSize) + "\n",
			wantErr: bufio.ErrTooLong,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), ".env")
			if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
				t.Fatalf("writing test env: %v", err)
			}

			got, err := Load(path)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Load() error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Load() unexpected error: %v", err)
			}
			if *got != tt.want {
				t.Errorf("Load() = %+v, want %+v", *got, tt.want)
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.env")

	if _, err := Load(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Load() error = %v, want %v", err, fs.ErrNotExist)
	}
}
