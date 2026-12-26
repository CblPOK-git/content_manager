package render

import (
	"testing"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
)

func ptr(n int64) *int64 { return &n }

func TestCommentText(t *testing.T) {
	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	const date = 1500000000              // 2017-07-14 02:40 UTC, 05:40 in Moscow
	const stamp = "\n\n2017-07-14 05:40" // a blank line between the parts

	const sp = "\u00a0\u00a0\u00a0\u00a0\u00a0\u00a0\u00a0\u00a0" // ordinary spaces would collapse in rich HTML

	groups := map[int64]content.Group{
		-123456789: {Name: "Фыва.Прол"},
		1234:       {Name: "asdf"},
	}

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
			"the author of the post is marked",
			content.Comment{From: ptr(17), Text: "привет", Date: date, ByPostAuthor: true},
			"<b>#комментатор17</b> · автор\n\nпривет" + stamp,
		},
		{
			"person with a name in groups",
			content.Comment{From: ptr(1234), Text: "привет", Date: date},
			"<b>#asdf</b>\n\nпривет" + stamp,
		},
		{
			"reply in a thread: every line is shifted",
			content.Comment{From: ptr(17), Text: "раз\n\nдва", Date: date, Likes: 5, Thread: ptr(1), ReplyTo: ptr(1)},
			sp + "<b>#комментатор17</b>\n\n" + sp + "раз\n\n" + sp + "два\n\n" + sp + "2017-07-14 05:40 · ❤️ 5",
		},
		{
			"reply without text has no empty paragraph",
			content.Comment{From: ptr(17), Date: date, Thread: ptr(1)},
			sp + "<b>#комментатор17</b>\n\n" + sp + "2017-07-14 05:40",
		},
		{
			"deleted reply is shifted too",
			content.Comment{From: ptr(17), Deleted: true, Date: date, Thread: ptr(1)},
			sp + "<b>#комментатор17</b>\n\n" + sp + "<i>комментарий удалён</i>",
		},
		{
			// no thread around it: it stands on its own, the quote shows the rest
			"old style reply is not shifted",
			content.Comment{From: ptr(17), Text: "привет", Date: date, ReplyTo: ptr(1)},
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
			if got := commentText(tt.c, nil, groups, loc); got != tt.want {
				t.Errorf("commentText =\n%q\nwant\n%q", got, tt.want)
			}
		})
	}
}

func TestHashtag(t *testing.T) {
	tests := []struct{ name, want string }{
		{"Привет", "Привет"},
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
