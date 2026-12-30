package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckLimits(t *testing.T) {
	dir := t.TempDir()
	sized := func(name string, size int64) File {
		path := filepath.Join(dir, name)
		writeFile(t, path, "")
		if err := os.Truncate(path, size); err != nil { // sparse, takes no disk
			t.Fatal(err)
		}
		return File{Path: path}
	}
	// the header promises 100 bytes
	cut := filepath.Join(dir, "cut.mp4")
	writeFile(t, cut, "\x00\x00\x00\x64mdat only the start")
	half := sized("half.mp4", MaxUploadBytes/2)
	tests := []struct {
		name string
		m    Message
		want string // in the error; empty: fits
	}{
		{"fits exactly", Message{Files: []File{half, half}}, ""},
		{"files together are over", Message{Files: []File{half, half, sized("one", 1)}}, "cmd/shrink"},
		{"no such file", Message{Files: []File{{Path: filepath.Join(dir, "nope.jpg")}}}, "nope.jpg"},
		{"video cut short", Message{Files: []File{{Path: cut}}}, "cut short"},
		{"long rich text", Message{Kind: KindRich, Text: strings.Repeat("я", maxRichRunes+1)}, "characters"},
		{"longest rich text", Message{Kind: KindRich, Text: strings.Repeat("я", maxRichRunes)}, ""},
	}
	many := Message{Kind: KindRich}
	for range maxRichMedia + 1 {
		many.Files = append(many.Files, sized("small", 1))
	}
	tests = append(tests, struct {
		name string
		m    Message
		want string
	}{"too many media", many, "media"})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := checkLimits(tt.m)
			if tt.want == "" && err != nil || tt.want != "" && (err == nil || !strings.Contains(err.Error(), tt.want)) {
				t.Errorf("err = %v, want %q in it", err, tt.want)
			}
		})
	}
}
