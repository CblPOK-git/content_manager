package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cblpok-git/content_manager/internal/content"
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

// checkOrder checks that the parts are in text, one after another.
func checkOrder(t *testing.T, text string, parts ...string) {
	t.Helper()
	at := 0
	for _, part := range parts {
		i := strings.Index(text[at:], part)
		if i < 0 {
			t.Fatalf("%q is missing or out of order in\n%s", part, text)
		}
		at += i + len(part)
	}
}

// checkIDs checks that the media ids are unique and that every file is shown.
func checkIDs(t *testing.T, m Message, files int) {
	t.Helper()
	if len(m.Files) != files {
		t.Errorf("%d files, want %d", len(m.Files), files)
	}
	seen := map[string]bool{}
	for _, f := range m.Files {
		if seen[f.ID] {
			t.Errorf("id %s is used twice", f.ID)
		}
		seen[f.ID] = true
		if !strings.Contains(m.Text, "?id="+f.ID+")") {
			t.Errorf("no link to %s in\n%s", f.ID, m.Text)
		}
	}
}

func name(s string) *string { return &s }

func photo(file string) content.Attachment { return content.Attachment{Type: "photo", File: file} }

// The own text goes first, then the repost, then the original of the original.
func TestPlanPostNestedRepost(t *testing.T) {
	p := content.Post{ID: 1, Dir: "posts/1", Attachments: []content.Attachment{photo("photo_0.jpg")},
		Repost: &content.Repost{
			FromName: name("Первая"), Attachments: []content.Attachment{photo("photo_1.jpg")},
			Repost: &content.Repost{FromName: name("Q&A"), Attachments: []content.Attachment{photo("photo_2.jpg")}},
		}}
	m, err := testRenderer("export").PlanPost(p, "свой", []string{"средний", "нижний"})
	if err != nil {
		t.Fatalf("PlanPost: %v", err)
	}
	checkIDs(t, m, 3)
	checkOrder(t, m.Text, "?id=m0)", "свой", "---", "Первая</cite>repost from", "?id=m100)", "средний", "---", "Q&amp;A</cite>repost from", "?id=rm100)", "нижний", "---", "1970")
}

func TestQuoteUnknownSource(t *testing.T) {
	b, err := quoteBlock("dir", content.Repost{}, []string{"текст"}, repostHeader, "")
	if err != nil || !strings.Contains(b.text, "<cite>человек</cite>") {
		t.Errorf("block = %q, %v; want the source called человек", b.text, err)
	}
}
