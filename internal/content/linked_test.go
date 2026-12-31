package content

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLinked(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "linked.json"), `{
		"posts": {"-2_7": {"id": 7, "dir": "linked/-2_7", "from": -2, "attachments": []},
		          "5_8": {"id": 8, "dir": "linked/5_8", "from": null, "attachments": []}},
		"photos": {"-2_9": {"file": "linked/photos/-2_9.jpg"}},
		"problems": {"-3_7": {"type": "wall_post", "problem": "unavailable"}}
	}`)
	l, err := loadLinked(root)
	if err != nil {
		t.Fatalf("loadLinked: %v", err)
	}
	e := &Export{SourceGroupID: -1, Posts: []Post{{ID: 7, Dir: "posts/000007"}}, Linked: l}

	tests := []struct {
		name, key string
		wantDir   string // empty: not found
		wantFrom  int64  // 0: nil
	}{
		{"other group", "-2_7", "linked/-2_7", -2},
		{"person", "5_8", "linked/5_8", 0},
		{"this wall", "-1_7", "posts/000007", -1},
		{"VK did not give it, though our wall has this id", "-3_7", "", 0},
		{"other wall the export missed, though ours has this id", "-9_7", "", 0},
		{"not in the export", "-1_100", "", 0},
		{"broken key", "7", "", 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, ok := e.FindPost(tt.key)
			if ok != (tt.wantDir != "") || p.Dir != tt.wantDir {
				t.Fatalf("FindPost(%s) = %q, %v; want %q", tt.key, p.Dir, ok, tt.wantDir)
			}
			var from int64
			if p.From != nil {
				from = *p.From
			}
			if from != tt.wantFrom {
				t.Errorf("from = %d, want %d", from, tt.wantFrom)
			}
		})
	}
	if l.Photos["-2_9"].File != "linked/photos/-2_9.jpg" {
		t.Errorf("photos = %v", l.Photos)
	}
}

func TestLoadLinkedErrors(t *testing.T) {
	root := t.TempDir()
	if _, err := loadLinked(root); err != nil {
		t.Errorf("an export without linked.json: %v", err)
	}
	writeFile(t, filepath.Join(root, "linked.json"), "{")
	if _, err := loadLinked(root); err == nil {
		t.Error("broken linked.json: want error")
	}
}

// Every level of a repost has a text and files of its own.
func TestNestedRepost(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "posts", "1")
	writeFile(t, filepath.Join(dir, "text.txt"), "own\n")
	writeFile(t, filepath.Join(dir, "repost_2.txt"), "second\n")
	writeFile(t, filepath.Join(dir, "photo_0.jpg"), "x")
	photo := func(file string) []Attachment { return []Attachment{{Type: "photo", File: file}} }
	p := Post{Dir: "posts/1", Repost: &Repost{
		Attachments: photo("photo_0.jpg"),
		Repost:      &Repost{Attachments: photo("photo_1.jpg")},
	}}

	text, reposts, err := ReadTexts(root, p)
	if err != nil || text != "own" || !slices.Equal(reposts, []string{"", "second"}) {
		t.Errorf("ReadTexts = %q, %q, %v; want own, [\"\" second]", text, reposts, err)
	}
	if got := MissingPostFiles(root, p); !slices.Equal(got, []string{"photo_1.jpg: not found"}) {
		t.Errorf("missing = %v, want the photo of the second level", got)
	}
}
