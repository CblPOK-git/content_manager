package moderation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadConfig(t *testing.T) {
	tests := []struct{ name, data, wantErr string }{
		{"good", `{"labels":[{"key":"funny","title":"Весёлое"},{"key":"sad_2","title":"Грустное"}]}`, ""},
		{"negative days", `{"edit_days":-1,"labels":[{"key":"a","title":"x"}]}`, "edit_days"},
		{"misspelled field", `{"edit_day":7,"labels":[{"key":"a","title":"x"}]}`, "edit_day"},
		{"no labels key", `{}`, "no labels"},
		{"empty", `{"labels":[]}`, "no labels"},
		{"not json", `funny`, "invalid"},
		{"bad key", `{"labels":[{"key":"Весёлое","title":"x"}]}`, "want 1-16"},
		{"colon in a key", `{"labels":[{"key":"a:b","title":"x"}]}`, "want 1-16"},
		{"no title", `{"labels":[{"key":"a"}]}`, "no title"},
		{"twice", `{"labels":[{"key":"a","title":"x"},{"key":"a","title":"y"}]}`, "twice"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "moderation_config.json")
			if err := os.WriteFile(path, []byte(tt.data), 0o644); err != nil {
				t.Fatal(err)
			}
			c, err := LoadConfig(path)
			if tt.wantErr == "" && (err != nil || len(c.Labels) != 2) {
				t.Errorf("LoadConfig = %v, %v", c, err)
			}
			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Errorf("err = %v, want %q in it", err, tt.wantErr)
			}
		})
	}
	if _, err := LoadConfig("../../moderation_config.example.json"); err != nil {
		t.Errorf("the example: %v", err)
	}
}
