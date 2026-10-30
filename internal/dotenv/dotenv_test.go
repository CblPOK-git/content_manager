package dotenv

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestLoad(t *testing.T) {
	tests := []struct {
		name    string
		content string
		preset  map[string]string
		want    map[string]string
		wantErr bool
	}{
		{
			name:    "simple",
			content: "DOTENV_TEST_A=1\nDOTENV_TEST_B=hello\n",
			want:    map[string]string{"DOTENV_TEST_A": "1", "DOTENV_TEST_B": "hello"},
		},
		{
			name:    "existing env is not overwritten",
			content: "DOTENV_TEST_B=from_file\n",
			preset:  map[string]string{"DOTENV_TEST_B": "from_env"},
			want:    map[string]string{"DOTENV_TEST_B": "from_env"},
		},
		{
			name:    "# skipped",
			content: "#DOTENV_TEST_C=from_file\n",
			preset:  map[string]string{"DOTENV_TEST_C": "from_env"},
			want:    map[string]string{"DOTENV_TEST_C": "from_env"},
		},
		{
			name:    "newline skipped",
			content: "\nDOTENV_TEST_D=from_file\n",
			want:    map[string]string{"DOTENV_TEST_D": "from_file"},
		},
		{
			name:    "spaces skipped",
			content: "DOTENV_TEST_E  =  from_file\n",
			want:    map[string]string{"DOTENV_TEST_E": "from_file"},
		},
		{
			name:    "two =",
			content: "DOTENV_TEST_F=a=b\n",
			want:    map[string]string{"DOTENV_TEST_F": "a=b"},
		},
		{
			name:    "empty value =",
			content: "DOTENV_TEST_G=\n",
			want:    map[string]string{"DOTENV_TEST_G": ""},
		},
		{
			name:    "existing empty val is not overwritten",
			content: "DOTENV_TEST_H=from_file\n",
			preset:  map[string]string{"DOTENV_TEST_H": ""},
			want:    map[string]string{"DOTENV_TEST_H": ""},
		},
		{
			name:    "no =",
			content: "DOTENV_TEST_G\n",
			wantErr: true,
		},
		{
			name:    "empty key",
			content: "=from_file\n",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			for key := range tt.want {
				os.Unsetenv(key)
				t.Cleanup(func() { os.Unsetenv(key) })
			}
			for key, val := range tt.preset {
				t.Setenv(key, val)
			}

			path := filepath.Join(t.TempDir(), ".env")
			if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
				t.Fatalf("write file: %v", err)
			}

			err := Load(path)

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			for key, want := range tt.want {
				got, ok := os.LookupEnv(key)
				if !ok {
					t.Errorf("%s is not set, want %q", key, want)
					continue
				}
				if got != want {
					t.Errorf("%s = %q, want %q", key, got, want)
				}
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.env")

	err := Load(path)

	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("got %v, want fs.ErrNotExist", err)
	}
}
