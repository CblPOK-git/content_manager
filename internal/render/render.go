package render

import (
	"fmt"
	"html"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cblpok-git/content_manager/internal/content"
	"github.com/cblpok-git/content_manager/internal/vkmarkup"
)

func Caption(p content.Post, text string, loc *time.Location) string {
	var parts []string
	t := time.Unix(p.Date, 0).In(loc)
	parts = append(parts, t.Format("2006-01-02 15:04"))
	parts = append(parts, "❤️ "+fmt.Sprintf("%d", p.Likes))
	parts = append(parts, "📢 "+fmt.Sprintf("%d", p.Reposts))
	parts = append(parts, "💬 "+fmt.Sprintf("%d", p.Comments))
	if p.Views != nil {
		parts = append(parts, "👁 "+fmt.Sprintf("%d", *p.Views))
	}

	bottomStr := strings.Join(parts, " · ")

	delimiter := ""
	if len(text) != 0 {
		delimiter = "\n\n"
	}
	return text + delimiter + bottomStr

}

type Kind int

const (
	KindText Kind = iota
	KindPhoto
	KindVideo
	KindAlbum
	KindAudio
	KindAnimation
	KindDocument
	KindRich
)

// MediaType is a Telegram media type: the tg://<type>?id= scheme in rich
// markdown and the InputMedia kind in telegram.
type MediaType string

const (
	MediaPhoto    MediaType = "photo"
	MediaVideo    MediaType = "video"
	MediaAudio    MediaType = "audio"
	MediaDocument MediaType = "document"
)

type File struct {
	Path   string // full path to file
	Type   MediaType
	Title  string // audio and docs
	Artist string
	ID     string // rich message only: media id referenced from markdown as tg://photo?id=<ID>
}

type Message struct {
	Kind  Kind
	Text  string
	Files []File
}

func (k Kind) String() string {
	switch k {
	case KindText:
		return "text"
	case KindPhoto:
		return "photo"
	case KindVideo:
		return "video"
	case KindAlbum:
		return "album"
	case KindAudio:
		return "audio"
	case KindAnimation:
		return "animation"
	case KindDocument:
		return "document"
	case KindRich:
		return "rich"
	default:
		return fmt.Sprintf("Kind(%d)", int(k))
	}
}

// telegramify maps a manifest attachment to the Telegram media type used in
// File.Type and in rich markdown links (tg://<type>?id=...).
// Gifs become video: gif documents are rejected inside rich messages.
func telegramify(a content.Attachment) (MediaType, error) {
	switch a.Type {
	case "photo":
		return MediaPhoto, nil
	case "video":
		return MediaVideo, nil
	case "audio", "podcast":
		return MediaAudio, nil
	case "doc":
		if a.Animation {
			return MediaVideo, nil
		}
		return MediaDocument, nil
	default:
		return "", fmt.Errorf("unsupported attachment: %s", a.Type)
	}
}

func splitAttachments(atts []content.Attachment, problems []content.Problem) (media []content.Attachment, lines []string, err error) {
	for _, a := range atts {
		switch a.Type {
		case "photo", "video", "audio", "podcast", "doc":
			media = append(media, a)
		case "poll":
			lines = append(lines, "📊 "+a.PollFields.Question+" ("+strconv.Itoa(a.PollFields.Votes)+" проголосовало)")
			for _, pa := range a.PollFields.Answers {
				bar := strings.Repeat("▮", int(pa.Rate/5))
				lines = append(lines, fmt.Sprintf("%s %.0f%% | %s", bar, pa.Rate, pa.Text))
			}
		case "link":
			lines = append(lines, a.URL)
			// maybe reuse vkmarkup? turn link into [#alias|text|url]
			// do nothing for now, text already contains link, attachment will be useful in richtext
			// todo handle properly when handling urls in richText
		// case "article": //todo
		case "mini_app":
			lines = append(lines, "attachment_type: mini_app")
			lines = append(lines, "title: "+a.Title)
			if a.Description != "" {
				lines = append(lines, "description: "+a.Description)
			}
			lines = append(lines, "url: "+a.URL)
		default:
			return nil, nil, fmt.Errorf("unsupported attachment: %s", a.Type)
		}
	}

	for _, p := range problems {
		lines = append(lines, "[deleted "+p.Type+"] "+p.Artist+" - "+p.Title)
	}
	return media, lines, nil
}

func Plan(root string, p content.Post, postText, repostText string, loc *time.Location) ([]Message, error) {
	rawText := postText // rich messages convert VK markup on their own, into markdown links
	postText = vkmarkup.ToPlain(postText)
	repostText = vkmarkup.ToPlain(repostText)

	var kind Kind
	var files []File
	var file File

	media, lines, err := splitAttachments(p.Attachments, p.Problems)
	if err != nil {
		return nil, fmt.Errorf("post %d: split post attachments: %w", p.ID, err)
	}

	caption := Caption(p, withLines(postText, lines), loc)

	if len(media) == 0 {
		kind = KindText
	} else if len(media) == 1 {
		a := media[0]
		tgType, err := telegramify(a)
		if err != nil {
			return nil, fmt.Errorf("post %d: %w", p.ID, err)
		}
		file = File{Path: filepath.Join(root, p.Dir, a.File), Type: tgType, Title: a.Title, Artist: a.Artist, ID: "m0"}
		switch tgType {
		case MediaPhoto:
			kind = KindPhoto
		case MediaVideo:
			kind = KindVideo
			if a.Animation {
				kind = KindAnimation
			} else if len(postText) == 0 && a.Title != "" {
				caption = a.Title + "\n" + caption
			}
		case MediaAudio:
			kind = KindAudio
		case MediaDocument:
			kind = KindDocument
		}
		files = append(files, file)
	} else {
		kind = KindAlbum
		if len(media) > 10 {
			kind = KindRich
		}
		for i, a := range media {
			tgType, err := telegramify(a)
			if err != nil {
				return nil, fmt.Errorf("post %d: %w", p.ID, err)
			}
			// photos and videos fit an album, anything else needs rich
			if tgType != MediaPhoto && tgType != MediaVideo || a.Animation {
				kind = KindRich
			}
			file = File{Path: filepath.Join(root, p.Dir, a.File), Type: tgType, Title: a.Title, Artist: a.Artist, ID: "m" + strconv.Itoa(i)}
			files = append(files, file)
		}
	}

	limit := 1024 // caption limit for any media message
	if kind == KindText {
		limit = 4096
	}
	if utf8.RuneCountInString(caption) > limit {
		kind = KindRich
	}
	if p.Repost != nil {
		kind = KindRich
	}
	if kind == KindRich {
		// media links in attachment order, then the escaped caption
		var b strings.Builder
		for _, f := range files {
			fmt.Fprintf(&b, "![](tg://%s?id=%s)\n\n", f.Type, f.ID) // media must be a separate block
		}
		escaped := make([]string, len(lines))
		for i, l := range lines {
			escaped[i] = vkmarkup.StripMarkdown(l)
		}
		text := Caption(p, withLines(vkmarkup.ToRich(rawText), escaped), loc)
		if p.Repost != nil {
			text = "\n\n---\n\n" + text
			var repostTextWithDeleted string

			if p.Repost.Deleted {
				repostTextWithDeleted = "[" + p.Repost.DeletedReason + "]\n"
			} else {
				repostTextWithDeleted = repostText + "\n"
			}

			repostAttachments, repostLines, err := splitAttachments(p.Repost.Attachments, p.Repost.Problems)
			if err != nil {
				return nil, fmt.Errorf("post %d: split repost attachments: %w", p.ID, err)
			}

			for _, l := range repostLines {
				repostTextWithDeleted = repostTextWithDeleted + "\n" + l
			}
			text = "\n\n" + htmlQuote(repostTextWithDeleted) + "\n\n" + text

			var repostMedia strings.Builder
			for i, a := range repostAttachments {
				tgType, err := telegramify(a)
				if err != nil {
					return nil, fmt.Errorf("post %d: %w", p.ID, err)
				}
				repostAttachment := File{Path: filepath.Join(root, p.Dir, a.File), Type: tgType, Title: a.Title, Artist: a.Artist, ID: "m" + strconv.Itoa(100+i)}
				files = append(files, repostAttachment)
				fmt.Fprintf(&repostMedia, "\n![](tg://%s?id=%s)\n\n", repostAttachment.Type, repostAttachment.ID)
			}
			text = repostMedia.String() + text

			var repostFromName string
			if p.Repost.FromName != nil {
				repostFromName = *p.Repost.FromName
			} else {
				repostFromName = "NULL"
			}
			text = "\n\n<blockquote><cite>" + repostFromName + "</cite>repost from</blockquote>\n\n" + text
			text = "\n\n---\n\n" + text
		}
		text = hardBreaks(text) // markdown joins single newlines
		b.WriteString(text)
		caption = b.String()
	}

	msg := Message{kind, caption, files}
	msgs := []Message{}
	msgs = append(msgs, msg)

	return msgs, nil
}

// withLines appends attachment lines (poll, link, mini app) to the post text,
// separated by a blank line; no separator when either part is empty.
func withLines(text string, lines []string) string {
	if len(lines) == 0 {
		return text
	}
	if text == "" {
		return strings.Join(lines, "\n")
	}
	return text + "\n\n" + strings.Join(lines, "\n")
}

// hardBreaks turns single newlines into markdown hard line breaks ("\" + newline).
// Blank lines stay blank: they separate paragraphs and media blocks, and rich
// messages accept media only as a separate block.
func hardBreaks(s string) string {
	lines := strings.Split(s, "\n")
	for i := 0; i < len(lines)-1; i++ {
		if lines[i] != "" && lines[i+1] != "" && !isMediaLink(lines[i]) && !isMediaLink(lines[i+1]) {
			lines[i] += `\`
		}
	}
	return strings.Join(lines, "\n")
}

func isMediaLink(line string) bool {
	return strings.HasPrefix(line, "![](tg://")
}

// htmlQuote renders text as a rich message <blockquote>. Markdown is not parsed
// inside HTML blocks, so line breaks become <br> instead of "\" and the text is
// HTML-escaped instead of markdown-escaped. The result is a single line, so
// hardBreaks leaves it alone.
func htmlQuote(text string) string {
	text = strings.TrimSpace(text)
	text = strings.ReplaceAll(html.EscapeString(text), "\n", "<br>")
	return "<blockquote>" + text + "</blockquote>"
}
