package content

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestLoadComments(t *testing.T) {
	got, err := LoadComments("testdata/export")
	if err != nil {
		t.Fatalf("LoadComments: %v", err)
	}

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

func ptr(n int64) *int64 { return &n }

// top makes a top-level comment, reply a reply inside the thread of top.
func top(id int64) Comment { return Comment{ID: id} }
func reply(id, thread, to int64) Comment {
	return Comment{ID: id, Thread: ptr(thread), ReplyTo: ptr(to)}
}

func ids(cs []Comment) []int64 {
	var out []int64
	for _, c := range cs {
		out = append(out, c.ID)
	}
	return out
}

func TestThreadOrder(t *testing.T) {
	tests := []struct {
		name string
		in   []Comment // by date, as in the export
		want []int64
	}{
		{"empty", nil, nil},
		{"flat", []Comment{top(1), top(2), top(3)}, []int64{1, 2, 3}},
		{
			"replies follow their top comment",
			[]Comment{top(1), top(2), reply(3, 1, 1), reply(4, 2, 2), reply(5, 1, 3)},
			[]int64{1, 3, 5, 2, 4},
		},
		{
			// before threads existed a reply was a top-level comment with reply_to
			"old style reply stays in place",
			[]Comment{top(1), {ID: 2, ReplyTo: ptr(1)}, top(3)},
			[]int64{1, 2, 3},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ids(ThreadOrder(tt.in)); !slices.Equal(got, tt.want) {
				t.Errorf("ThreadOrder = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestThreadOrderKeepsInput(t *testing.T) {
	in := []Comment{top(1), top(2), reply(3, 1, 1)}
	ThreadOrder(in)
	if got := ids(in); !slices.Equal(got, []int64{1, 2, 3}) {
		t.Errorf("input changed to %v", got)
	}
}

func TestRestoreDeleted(t *testing.T) {
	// old style reply: no thread, reply_to points to a comment that is gone
	oldReply := Comment{ID: 2, Date: 200, ReplyTo: ptr(50), ReplyToUser: ptr(17)}
	// reply inside thread 1 to a reply that is gone
	threadReply := Comment{ID: 4, Date: 400, Thread: ptr(1), ReplyTo: ptr(60), ReplyToUser: ptr(18)}

	in := []Comment{top(1), oldReply, reply(3, 1, 1), threadReply, reply(5, 1, 60)}
	got := RestoreDeleted(in)

	if gotIDs := ids(got); !slices.Equal(gotIDs, []int64{1, 50, 2, 3, 60, 4, 5}) {
		t.Fatalf("RestoreDeleted = %v, want every lost comment right before its first reply", gotIDs)
	}
	for _, tt := range []struct {
		at     int
		from   int64
		thread *int64
		date   int64
	}{
		{1, 17, nil, 200},    // a top-level one, as the reply to it
		{4, 18, ptr(1), 400}, // in the same thread as the reply to it
	} {
		c := got[tt.at]
		if !c.Deleted || c.From == nil || *c.From != tt.from {
			t.Errorf("comment %d = %+v, want deleted, from %d", c.ID, c, tt.from)
		}
		if (c.Thread == nil) != (tt.thread == nil) || c.Thread != nil && *c.Thread != *tt.thread {
			t.Errorf("comment %d thread = %v, want %v", c.ID, c.Thread, tt.thread)
		}
		// the real date is unknown; the reply's date keeps the list in date order
		if c.Date != tt.date {
			t.Errorf("comment %d date = %d, want %d", c.ID, c.Date, tt.date)
		}
	}
	// the restored comments are what ThreadOrder expects: no comment left without its parent
	ordered := ThreadOrder(got)
	if gotIDs := ids(ordered); !slices.Equal(gotIDs, []int64{1, 3, 60, 4, 5, 50, 2}) {
		t.Errorf("ThreadOrder after RestoreDeleted = %v", gotIDs)
	}
}

func TestRestoreDeletedNothingLost(t *testing.T) {
	in := []Comment{top(1), reply(2, 1, 1), {ID: 3, Deleted: true}, reply(4, 3, 3)}
	if got := ids(RestoreDeleted(in)); !slices.Equal(got, []int64{1, 2, 3, 4}) {
		t.Errorf("RestoreDeleted = %v, want the input as is", got)
	}
	if got := ids(in); !slices.Equal(got, []int64{1, 2, 3, 4}) {
		t.Errorf("input changed to %v", got)
	}
}
