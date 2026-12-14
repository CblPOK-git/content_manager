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

// commentText renders a comment as Telegram HTML: the author, the text, then
// the date and likes, separated by blank lines. A deleted comment shows only
// its author, if known. groups gives the names of the groups that comment.
func commentText(c content.Comment, textAttachments []string, groups map[int64]content.Group, loc *time.Location) string {
	var parts []string
	if a := author(c, groups); a != "" {
		parts = append(parts, a)
	}
	if c.Deleted {
		// the date of a restored one is its reply's, so it is not shown
		parts = append(parts, "<i>комментарий удалён</i>")
		return strings.Join(parts, "\n\n")
	}

	commentBody := embedTextAttachments(c.Text, textAttachments)

	if commentBody != "" {
		parts = append(parts, html.EscapeString(vkmarkup.ToPlain(commentBody)))
	}
	stats := formatDate(c.Date, loc)
	if c.Likes != 0 {
		stats += " · ❤️ " + strconv.FormatInt(c.Likes, 10)
	}
	parts = append(parts, stats)
	return strings.Join(parts, "\n\n")
}

// author is the first line of a comment, a hashtag, so a tap finds all the
// comments of that author in the group. The name comes from groups; most
// people have none and go by number. Empty when the author is unknown.
func author(c content.Comment, groups map[int64]content.Group) string {
	if c.From == nil {
		return ""
	}
	if tag := hashtag(groups[*c.From].Name); tag != "" {
		return "<b>#" + html.EscapeString(tag) + "</b>"
	}
	if *c.From < 0 {
		// the id goes without "-", since a hashtag stops at it
		return fmt.Sprintf("<b>#сообщество%d</b>", -*c.From)
	}
	return fmt.Sprintf("<b>#комментатор%d</b>", *c.From)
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

// PlanComment renders a comment with its attachments, ready to be sent.
func PlanComment(root string, c content.Comment, groups map[int64]content.Group, loc *time.Location) (Message, error) {
	media, textAttachments, articles, err := splitAttachments(c.Attachments, c.Problems)
	if err != nil {
		return Message{}, fmt.Errorf("comment %d: %w", c.ID, err)
	}
	if len(articles) != 0 {
		return Message{}, fmt.Errorf("comment %d: unsupported attachment type article", c.ID)
	}
	kind, files, err := planMedia(root, c.Dir, media)
	if err != nil {
		return Message{}, fmt.Errorf("comment %d: %w", c.ID, err)
	}

	text := commentText(c, textAttachments, groups, loc)
	if !fitsIntoOrdinaryMessage(kind, text) {
		kind = KindRich
	}

	if kind == KindRich {
		// media links in attachment order, then the escaped caption
		var b strings.Builder
		for _, f := range files {
			b.WriteString(htmlMediaTag(f))
		}
		b.WriteString("<p>")
		b.WriteString(strings.ReplaceAll(text, "\n", "<br>"))
		b.WriteString("</p>")
		text = b.String()
	}

	return Message{Kind: kind, Text: text, Files: files, HTML: true}, nil

}

// htmlMediaTag refers to an uploaded file from rich HTML.
func htmlMediaTag(f File) string {
	src := fmt.Sprintf("tg://%s?id=%s", f.Type, f.ID)
	switch f.Type {
	case MediaPhoto:
		return `<img src="` + src + `"/>`
	case MediaVideo:
		return `<video src="` + src + `"></video>`
	case MediaAudio:
		return `<audio src="` + src + `"></audio>`
	default:
		return `<tg-document src="` + src + `"></tg-document>`
	}
}
