package render

import (
	"strings"
	"testing"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
)

const testRoot = "../content/testdata/export"

// testRenderer knows no groups and no linked posts.
func testRenderer(root string) *Renderer {
	return NewRenderer(&content.Export{Root: root}, time.UTC)
}

func fixturePost(t *testing.T, id int64) content.Post {
	t.Helper()
	export, err := content.Load(testRoot)
	if err != nil {
		t.Fatalf("load fixtures: %v", err)
	}
	for _, p := range export.Posts {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("no post %d in fixtures", id)
	return content.Post{}
}

func TestPreparePost(t *testing.T) {
	msg, err := testRenderer(testRoot).PreparePost(fixturePost(t, 1))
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
	msg, err := testRenderer(testRoot).PreparePost(fixturePost(t, 3))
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
	_, err := testRenderer(testRoot).PreparePost(p)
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
	if _, err := testRenderer(testRoot).PreparePost(p); err == nil {
		t.Error("want the render error")
	}
}

// A post that VK made by itself says what happened, also when it is quoted.
func TestPostEvent(t *testing.T) {
	const want = "Сообщество обновило фотографию на странице"
	r := testRenderer(testRoot)
	p := fixturePost(t, 2)
	msg, err := r.PreparePost(p)
	if err != nil {
		t.Fatalf("PreparePost: %v", err)
	}
	if !strings.HasPrefix(msg.Text, want+"\n\n") {
		t.Errorf("text = %q, want it to start with the event", msg.Text)
	}

	quoted, _, err := r.newLinks(1).quotePost(content.LinkedPost{Post: p}, "")
	if err != nil {
		t.Fatalf("quotePost: %v", err)
	}
	if !strings.Contains(quoted.text, want) {
		t.Errorf("quote = %q, want the event in it", quoted.text)
	}
}
