package content

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestLoadComments(t *testing.T) {
	got, err := LoadComments("testdata/export")
	if err != nil {
		t.Fatalf("LoadComments: %v", err)
	}

	ptr := func(n int64) *int64 { return &n }
	want := map[int64][]Comment{
		1: {
			{ID: 11, Date: 1500000100, From: ptr(1), Text: "Первый коммент", Likes: 5,
				Dir: "comments/000011", Attachments: []Attachment{}, Problems: []Problem{}},
			{ID: 12, Date: 1500000200, From: ptr(2), Text: "Ответ первому",
				ReplyTo: ptr(11), ReplyToUser: ptr(1), Thread: ptr(11), ByPostAuthor: true,
				Dir: "comments/000012", Attachments: []Attachment{}, Problems: []Problem{}},
			{ID: 13, Date: 1500000300, From: ptr(-100), Likes: 1,
				Dir:         "comments/000013",
				Attachments: []Attachment{{Type: "photo", File: "photo_1.jpg"}},
				Problems:    []Problem{{Type: "video", Problem: "unavailable"}}},
		},
		3: {
			{ID: 14, Date: 1500000400, Deleted: true,
				Dir: "comments/000014", Attachments: []Attachment{}, Problems: []Problem{}},
		},
	}

	if len(got) != len(want) {
		t.Errorf("comments under %d posts, want %d", len(got), len(want))
	}
	for postID, comments := range want {
		if len(got[postID]) != len(comments) {
			t.Errorf("post %d: %d comments, want %d", postID, len(got[postID]), len(comments))
			continue
		}
		for i, c := range comments {
			if !reflect.DeepEqual(got[postID][i], c) {
				t.Errorf("post %d, comment %d:\n got %+v\nwant %+v", postID, c.ID, got[postID][i], c)
			}
		}
	}
}

func TestLoadCommentsMissingFile(t *testing.T) {
	if _, err := LoadComments(t.TempDir()); err == nil {
		t.Error("want error when there is no comments.json")
	}
}

func TestLoadCommentsBadJSON(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "comments.json"), []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadComments(root); err == nil {
		t.Error("want error for broken JSON")
	}
}

// A thread always points to an existing comment of the same post; anything
// else means a broken export, and later code relies on it.
func TestLoadCommentsBrokenThread(t *testing.T) {
	root := t.TempDir()
	data := `{"comments": {"1": [{"id": 11}], "2": [{"id": 12, "thread": 11, "reply_to": 11}]}}`
	if err := os.WriteFile(filepath.Join(root, "comments.json"), []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := LoadComments(root)
	if err == nil {
		t.Fatal("want error for a thread that is not among the post's comments")
	}
	for _, want := range []string{"12", "11"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want it to name comment %s and its thread", err, want)
		}
	}
}
