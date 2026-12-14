package render

import (
	"strings"
	"testing"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
)

func fixturePost(t *testing.T, id int64) content.Post {
	t.Helper()
	posts, err := content.LoadPosts(testRoot)
	if err != nil {
		t.Fatalf("load fixtures: %v", err)
	}
	for _, p := range posts {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("no post %d in fixtures", id)
	return content.Post{}
}

func TestPreparePost(t *testing.T) {
	msg, err := PreparePost(testRoot, fixturePost(t, 1), time.UTC)
	if err != nil {
		t.Fatalf("PreparePost: %v", err)
	}
	if !strings.Contains(msg.Text, "Первый пост") {
		t.Errorf("text = %q, want the post text read from text.txt", msg.Text)
	}
	if len(msg.Files) != 1 {
		t.Errorf("files = %v, want the post photo", msg.Files)
	}
}

// Both texts of a repost are read: its own and the original's.
func TestPreparePostRepost(t *testing.T) {
	msg, err := PreparePost(testRoot, fixturePost(t, 3), time.UTC)
	if err != nil {
		t.Fatalf("PreparePost: %v", err)
	}
	for _, want := range []string{"Свой текст репоста", "Текст оригинала"} {
		if !strings.Contains(msg.Text, want) {
			t.Errorf("text does not contain %q:\n%s", want, msg.Text)
		}
	}
}

func TestPreparePostMissingFiles(t *testing.T) {
	p := content.Post{
		ID:          7,
		Dir:         "posts/000001",
		Attachments: []content.Attachment{{Type: "photo", File: "no_such_photo.jpg"}},
	}
	_, err := PreparePost(testRoot, p, time.UTC)
	if err == nil || !strings.Contains(err.Error(), "no_such_photo.jpg") {
		t.Errorf("err = %v, want one naming the missing file", err)
	}
}

func TestPreparePostRenderError(t *testing.T) {
	p := content.Post{
		ID:          8,
		Dir:         "posts/000001",
		Attachments: []content.Attachment{{Type: "no_such_type"}},
	}
	if _, err := PreparePost(testRoot, p, time.UTC); err == nil {
		t.Error("want the render error")
	}
}
