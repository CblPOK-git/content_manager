package render

import (
	"slices"
	"testing"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
)

func ptr(n int64) *int64 { return &n }

// top makes a top-level comment, reply a reply inside the thread of top.
func top(id int64) content.Comment { return content.Comment{ID: id} }
func reply(id, thread, to int64) content.Comment {
	return content.Comment{ID: id, Thread: ptr(thread), ReplyTo: ptr(to)}
}

func ids(cs []content.Comment) []int64 {
	var out []int64
	for _, c := range cs {
		out = append(out, c.ID)
	}
	return out
}

func TestThreadOrder(t *testing.T) {
	tests := []struct {
		name string
		in   []content.Comment // by date, as in the export
		want []int64
	}{
		{"empty", nil, nil},
		{"flat", []content.Comment{top(1), top(2), top(3)}, []int64{1, 2, 3}},
		{
			"replies follow their top comment",
			[]content.Comment{top(1), top(2), reply(3, 1, 1), reply(4, 2, 2), reply(5, 1, 3)},
			[]int64{1, 3, 5, 2, 4},
		},
		{
			// before threads existed a reply was a top-level comment with reply_to
			"old style reply stays in place",
			[]content.Comment{top(1), {ID: 2, ReplyTo: ptr(1)}, top(3)},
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
	in := []content.Comment{top(1), top(2), reply(3, 1, 1)}
	ThreadOrder(in)
	if got := ids(in); !slices.Equal(got, []int64{1, 2, 3}) {
		t.Errorf("input changed to %v", got)
	}
}

func TestCommentText(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	const date = 1500000000              // 2017-07-14 02:40 UTC, 05:40 in Moscow
	const stamp = "\n\n2017-07-14 05:40" // a blank line between the parts

	groups := map[int64]content.Group{-123456789: {Name: "Фыва.Прол"}}

	tests := []struct {
		name string
		c    content.Comment
		want string
	}{
		{
			"person: hashtag to find all their comments",
			content.Comment{From: ptr(17), Text: "привет", Date: date},
			"<b>#комментатор17</b>\n\nпривет" + stamp,
		},
		{
			"likes go after the date",
			content.Comment{From: ptr(17), Text: "привет", Date: date, Likes: 5},
			"<b>#комментатор17</b>\n\nпривет" + stamp + " · ❤️ 5",
		},
		{
			"group: hashtag from its name",
			content.Comment{From: ptr(-123456789), Text: "мы тоже", Date: date},
			"<b>#Фыва_Прол</b>\n\nмы тоже" + stamp,
		},
		{
			// a hashtag stops at "-", so the id goes without it
			"group without a name: hashtag with its id",
			content.Comment{From: ptr(-12345678), Text: "мы тоже", Date: date},
			"<b>#сообщество12345678</b>\n\nмы тоже" + stamp,
		},
		{
			"text is escaped for HTML",
			content.Comment{From: ptr(3), Text: "a < b & c > d", Date: date},
			"<b>#комментатор3</b>\n\na &lt; b &amp; c &gt; d" + stamp,
		},
		{
			"line breaks stay",
			content.Comment{From: ptr(3), Text: "раз\nдва", Date: date},
			"<b>#комментатор3</b>\n\nраз\nдва" + stamp,
		},
		{
			// a photo-only comment: no empty paragraph in between
			"no text",
			content.Comment{From: ptr(17), Date: date},
			"<b>#комментатор17</b>" + stamp,
		},
		{
			// no author line, so nothing to separate from
			"no author",
			content.Comment{Text: "привет", Date: date},
			"привет" + stamp,
		},
		{
			// the same VK wiki markup as in posts
			"VK markup becomes plain text",
			content.Comment{From: ptr(3), Text: "[club12345678|ячсмит] это [#blur|жопа|&$!#]", Date: date},
			"<b>#комментатор3</b>\n\nячсмит это жопа" + stamp,
		},
		{
			// kept in the export only as the top of a thread: no author, no text
			"deleted thread top",
			content.Comment{Deleted: true, Date: date},
			"<i>комментарий удалён</i>",
		},
		{
			// a restored one: the author is known from the replies to it, the
			// date is not (it is the reply's), so no date
			"deleted with a known author",
			content.Comment{From: ptr(17), Deleted: true, Date: date},
			"<b>#комментатор17</b>\n\n<i>комментарий удалён</i>",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CommentText(tt.c, groups, loc); got != tt.want {
				t.Errorf("CommentText =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestRestoreDeleted(t *testing.T) {
	// old style reply: no thread, reply_to points to a comment that is gone
	oldReply := content.Comment{ID: 2, Date: 200, ReplyTo: ptr(50), ReplyToUser: ptr(17)}
	// reply inside thread 1 to a reply that is gone
	threadReply := content.Comment{ID: 4, Date: 400, Thread: ptr(1), ReplyTo: ptr(60), ReplyToUser: ptr(18)}

	in := []content.Comment{top(1), oldReply, reply(3, 1, 1), threadReply, reply(5, 1, 60)}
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
	in := []content.Comment{top(1), reply(2, 1, 1), {ID: 3, Deleted: true}, reply(4, 3, 3)}
	if got := ids(RestoreDeleted(in)); !slices.Equal(got, []int64{1, 2, 3, 4}) {
		t.Errorf("RestoreDeleted = %v, want the input as is", got)
	}
	if got := ids(in); !slices.Equal(got, []int64{1, 2, 3, 4}) {
		t.Errorf("input changed to %v", got)
	}
}

func TestHashtag(t *testing.T) {
	tests := []struct{ name, want string }{
		{"Привет", "Привет"},
		{"Два слова", "Два_слова"},
		{"Фыва.Прол", "Фыва_Прол"},
		{"Вертикальная линия | asdf", "Вертикальная_линия_asdf"},
		{"Цифры «231»", "Цифры_231"},
		{"Китай 红龙", "Китай_红龙"},
		{"  ...по краям...  ", "по_краям"},
		{"2016-2017", ""}, // digits only: not a hashtag
		{"", ""},
	}
	for _, tt := range tests {
		if got := hashtag(tt.name); got != tt.want {
			t.Errorf("hashtag(%q) = %q, want %q", tt.name, got, tt.want)
		}
	}
}
