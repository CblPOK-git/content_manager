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

// threadSpacing shifts a reply in a thread to the right: the group is flat, so
// this tells replies from the top of a thread. The spaces are non-breaking:
// rich HTML collapses ordinary ones.
var threadSpacing = strings.Repeat("\u00a0", 8)

// commentText renders a comment as Telegram HTML: the author, the text, then
// the date and likes, separated by blank lines. A deleted comment shows only
// its author, if known. groups gives the names of the groups that comment.
func commentText(c content.Comment, textAttachments []string, groups map[int64]content.Group, loc *time.Location) string {
	body, stats := commentParts(c, textAttachments, groups, loc)
	if body == "" || stats == "" {
		return body + stats
	}
	return body + "\n\n" + stats
}

// commentParts renders what goes above the media of a comment, the author and
// the text, and what goes below it, the date and likes. Either may be empty.
func commentParts(c content.Comment, textAttachments []string, groups map[int64]content.Group, loc *time.Location) (body, stats string) {
	spacing := ""
	if c.Thread != nil {
		spacing = threadSpacing
	}

	var parts []string
	if a := author(c, groups); a != "" {
		parts = append(parts, spacing+a)
	}
	if c.Deleted {
		// the date of a restored one is its reply's, so it is not shown
		parts = append(parts, spacing+"<i>комментарий удалён</i>")
		return strings.Join(parts, "\n\n"), ""
	}

	if text := embedTextAttachments(c.Text, textAttachments); text != "" {
		parts = append(parts, indent(html.EscapeString(vkmarkup.ToPlain(text)), spacing))
	}

	stats = spacing + formatDate(c.Date, loc)
	if c.Likes != 0 {
		stats += " · ❤️ " + strconv.FormatInt(c.Likes, 10)
	}
	return strings.Join(parts, "\n\n"), stats
}

// indent puts spacing before every line that is not empty.
func indent(text, spacing string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = spacing + l
		}
	}
	return strings.Join(lines, "\n")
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

// PlanComment renders a comment with its attachments, ready to be sent. A
// comment with media is always rich: only there the media can stand between
// the text and the date, as in VK. In an ordinary message it is on top.
func PlanComment(root string, c content.Comment, groups map[int64]content.Group, loc *time.Location) (Message, error) {
	media, textAttachments, articles, err := splitAttachments(c.Attachments, c.Problems)
	if err != nil {
		return Message{}, fmt.Errorf("comment %d: %w", c.ID, err)
	}
	if len(articles) != 0 {
		return Message{}, fmt.Errorf("comment %d: unsupported attachment type article", c.ID)
	}
	_, files, err := planMedia(root, c.Dir, media)
	if err != nil {
		return Message{}, fmt.Errorf("comment %d: %w", c.ID, err)
	}

	text := commentText(c, textAttachments, groups, loc)
	if len(files) == 0 && fitsIntoOrdinaryMessage(KindText, text) {
		return Message{Kind: KindText, Text: text, HTML: true}, nil
	}

	body, stats := commentParts(c, textAttachments, groups, loc)
	rich := htmlParagraph(body) + htmlMedia(files) + htmlParagraph(stats)
	return Message{Kind: KindRich, Text: rich, Files: files, HTML: true}, nil
}

// htmlParagraph makes a rich HTML paragraph, where a line break is <br>.
func htmlParagraph(text string) string {
	if text == "" {
		return ""
	}
	return "<p>" + strings.ReplaceAll(text, "\n", "<br>") + "</p>"
}

// htmlMedia refers to the uploaded files from rich HTML. Several photos and
// videos form a collage, like an album; other files cannot be in one.
func htmlMedia(files []File) string {
	var b strings.Builder
	collage := len(files) > 1
	for _, f := range files {
		b.WriteString(htmlMediaTag(f))
		if f.Type != MediaPhoto && f.Type != MediaVideo {
			collage = false
		}
	}
	if collage {
		return "<tg-collage>" + b.String() + "</tg-collage>"
	}
	return b.String()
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
