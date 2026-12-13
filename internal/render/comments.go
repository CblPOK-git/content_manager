package render

import (
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/cblpok-git/content_manager/internal/content"
	"github.com/cblpok-git/content_manager/internal/vkmarkup"
)

// RestoreDeleted adds a deleted stand-in for every comment that is replied
// to but missing from the export, right before its first reply.
func RestoreDeleted(cs []content.Comment) []content.Comment {
	seen := map[int64]bool{}
	var allComments []content.Comment
	for _, c := range cs {
		if c.ReplyTo != nil && !seen[*c.ReplyTo] {
			allComments = append(
				allComments,
				content.Comment{
					ID:      *c.ReplyTo,
					Date:    c.Date,
					From:    c.ReplyToUser,
					Thread:  c.Thread,
					Text:    "",
					Deleted: true,
				},
			)
			seen[*c.ReplyTo] = true
		}
		seen[c.ID] = true
		allComments = append(allComments, c)
	}
	return allComments
}

// ThreadOrder puts every top-level comment right before its replies.
func ThreadOrder(cs []content.Comment) []content.Comment {
	threads := map[int64][]content.Comment{}

	for _, c := range cs {
		if c.Thread != nil {
			threads[*c.Thread] = append(threads[*c.Thread], c)
		}
	}

	var result []content.Comment

	for _, c := range cs {
		if c.Thread == nil {
			result = append(result, c)
			result = append(result, threads[c.ID]...)
		}
	}

	return result
}

// CommentText renders a comment as Telegram HTML: the author, the text, then
// the date and likes, separated by blank lines. A deleted comment shows only
// its author, if known. groups gives the names of the groups that comment.
func CommentText(c content.Comment, groups map[int64]content.Group, loc *time.Location) string {
	var parts []string
	if a := author(c, groups); a != "" {
		parts = append(parts, a)
	}
	if c.Deleted {
		// the date of a restored one is its reply's, so it is not shown
		parts = append(parts, "<i>комментарий удалён</i>")
		return strings.Join(parts, "\n\n")
	}

	if c.Text != "" {
		parts = append(parts, html.EscapeString(vkmarkup.ToPlain(c.Text)))
	}
	stats := formatDate(c.Date, loc)
	if c.Likes != 0 {
		stats += " · ❤️ " + strconv.FormatInt(c.Likes, 10)
	}
	parts = append(parts, stats)
	return strings.Join(parts, "\n\n")
}

// author is the first line of a comment, a hashtag, so a tap finds all the
// comments of that author in the group. Empty when the author is unknown.
func author(c content.Comment, groups map[int64]content.Group) string {
	switch {
	case c.From == nil:
		return ""
	case *c.From < 0:
		if tag := hashtag(groups[*c.From].Name); tag != "" {
			return "<b>#" + html.EscapeString(tag) + "</b>"
		}
		// no name: the id, without "-" since a hashtag stops at it
		return fmt.Sprintf("<b>#сообщество%d</b>", -*c.From)
	default:
		return fmt.Sprintf("<b>#комментатор%d</b>", *c.From)
	}
}

// hashtag turns a name into a hashtag body: a hashtag holds only letters,
// digits and "_", so every run of anything else becomes one "_".
// Empty when there is no letter in the name: "#2017" is not a hashtag.
func hashtag(name string) string {
	var b strings.Builder
	gap, letter := false, false
	for _, r := range name {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			gap = true
			continue
		}
		if gap && b.Len() > 0 {
			b.WriteByte('_')
		}
		gap = false
		letter = letter || unicode.IsLetter(r)
		b.WriteRune(r)
	}
	if !letter {
		return ""
	}
	return b.String()
}
