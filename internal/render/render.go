package render

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cblpok-git/content_manager/internal/article"
	"github.com/cblpok-git/content_manager/internal/content"
	"github.com/cblpok-git/content_manager/internal/vkmarkup"
)

func Caption(p content.Post, text string, loc *time.Location) string {
	delimiter := ""
	if len(text) != 0 {
		delimiter = "\n\n"
	}
	return text + delimiter + stats(p, loc)
}

// richCaption appends the stats to rich markdown that already has hard breaks.
// A blank line there is only a paragraph gap, smaller than in a plain caption,
// so a line with a lone hard break ("\") adds a real empty line.
func richCaption(p content.Post, text string, loc *time.Location) string {
	text = strings.TrimRight(text, "\n")
	if text == "" {
		return stats(p, loc)
	}
	return text + "\n\n\\\n" + stats(p, loc)
}

// stats is the bottom line: date, likes, reposts, comments, views.
func stats(p content.Post, loc *time.Location) string {
	var parts []string
	parts = append(parts, formatDate(p.Date, loc))
	parts = append(parts, "❤️ "+fmt.Sprintf("%d", p.Likes))
	parts = append(parts, "📢 "+fmt.Sprintf("%d", p.Reposts))
	parts = append(parts, "💬 "+fmt.Sprintf("%d", p.Comments))
	if p.Views != nil {
		parts = append(parts, "👁 "+fmt.Sprintf("%d", *p.Views))
	}

	return strings.Join(parts, " · ")

}

// formatDate is how posts and comments show their date.
func formatDate(unix int64, loc *time.Location) string {
	return time.Unix(unix, 0).In(loc).Format("2006-01-02 15:04")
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
	Name   string // documents only: file name Telegram shows, see displayName
}

// mediaFile describes an attachment file of the post in dir.
func mediaFile(root, dir string, a content.Attachment, tgType MediaType, id string) File {
	f := File{Path: filepath.Join(root, dir, a.File), Type: tgType, Title: a.Title, Artist: a.Artist, ID: id}
	if tgType == MediaDocument {
		f.Name = displayName(a)
	}
	return f
}

// maxNameRunes limits a document name; Telegram cuts long names in the UI anyway.
const maxNameRunes = 100

// displayName is the document file name for Telegram: the name it was uploaded
// to VK under (title), with the extension of the exported file, which is what
// the file really is. Without a title it is the export name (doc_0.pdf).
func displayName(a content.Attachment) string {
	name := strings.TrimSpace(strings.Map(func(r rune) rune {
		// characters file systems or the multipart header may choke on
		if r < 32 || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '_'
		}
		return r
	}, a.Title))
	if name == "" {
		return a.File
	}

	ext := filepath.Ext(a.File)
	// .bin: VK sent no extension, so the title knows better
	if ext != ".bin" && !strings.EqualFold(filepath.Ext(name), ext) {
		name += ext
	}

	// cut the base, keep the extension
	ext = filepath.Ext(name)
	base := []rune(strings.TrimSuffix(name, ext))
	if limit := maxNameRunes - utf8.RuneCountInString(ext); len(base) > limit {
		name = strings.TrimSpace(string(base[:limit])) + ext
	}
	return name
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

func splitAttachments(atts []content.Attachment, problems []content.Problem) (media []content.Attachment, lines []string, articles []content.Attachment, err error) {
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
			if a.Title != "" {
				lines = append(lines, a.Title+" "+a.URL)
			}
		case "article":
			articles = append(articles, a)
		case "mini_app":
			lines = append(lines, "attachment_type: mini_app")
			lines = append(lines, "title: "+a.Title)
			if a.Description != "" {
				lines = append(lines, "description: "+a.Description)
			}
			lines = append(lines, "url: "+a.URL)
		default:
			return nil, nil, nil, fmt.Errorf("unsupported attachment: %s", a.Type)
		}
	}

	for _, p := range problems {
		lines = append(lines, "[deleted "+p.Type+"] "+p.Artist+" - "+p.Title)
	}
	return media, lines, articles, nil
}

func Plan(root string, p content.Post, postText, repostText string, loc *time.Location) (Message, error) {
	rawText := postText // rich messages convert VK markup on their own, into markdown links
	postText = vkmarkup.ToPlain(postText)
	repostText = vkmarkup.ToPlain(repostText)

	var kind Kind
	var files []File
	var file File

	media, lines, articles, err := splitAttachments(p.Attachments, p.Problems)
	if err != nil {
		return Message{}, fmt.Errorf("post %d: split post attachments: %w", p.ID, err)
	}

	caption := Caption(p, withLines(postText, lines), loc)

	if len(media) == 0 {
		kind = KindText
	} else if len(media) == 1 {
		a := media[0]
		tgType, err := telegramify(a)
		if err != nil {
			return Message{}, fmt.Errorf("post %d: %w", p.ID, err)
		}
		file = mediaFile(root, p.Dir, a, tgType, "m0")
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
				return Message{}, fmt.Errorf("post %d: %w", p.ID, err)
			}
			// photos and videos fit an album, anything else needs rich
			if tgType != MediaPhoto && tgType != MediaVideo || a.Animation {
				kind = KindRich
			}
			file = mediaFile(root, p.Dir, a, tgType, "m"+strconv.Itoa(i))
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
	if p.Repost != nil || len(articles) > 0 {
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
		body := withLines(vkmarkup.ToRich(rawText), escaped)
		for _, a := range articles {
			md, articleFiles, err := renderArticle(filepath.Join(root, p.Dir), a)
			if err != nil {
				return Message{}, fmt.Errorf("post %d: %w", p.ID, err)
			}
			files = append(files, articleFiles...)
			body = joinBlocks(body, md)
		}
		text := body
		if p.Repost != nil {
			text = "\n\n---\n\n" + text
			var repostTextWithDeleted string

			if p.Repost.Deleted {
				repostTextWithDeleted = "[" + p.Repost.DeletedReason + "]\n"
			} else {
				repostTextWithDeleted = repostText + "\n"
			}

			repostAttachments, repostLines, repostArticles, err := splitAttachments(p.Repost.Attachments, p.Repost.Problems)
			if err != nil {
				return Message{}, fmt.Errorf("post %d: split repost attachments: %w", p.ID, err)
			}

			for _, l := range repostLines {
				repostTextWithDeleted = repostTextWithDeleted + "\n" + l
			}
			// markdown is not parsed inside the quote, so the article goes after it
			for i := len(repostArticles) - 1; i >= 0; i-- {
				md, articleFiles, err := renderArticle(filepath.Join(root, p.Dir), repostArticles[i])
				if err != nil {
					return Message{}, fmt.Errorf("post %d: repost: %w", p.ID, err)
				}
				files = append(files, articleFiles...)
				text = joinBlocks(md, text)
			}
			text = "\n\n" + htmlQuote(repostTextWithDeleted) + "\n\n" + text

			var repostMedia strings.Builder
			for i, a := range repostAttachments {
				tgType, err := telegramify(a)
				if err != nil {
					return Message{}, fmt.Errorf("post %d: %w", p.ID, err)
				}
				repostAttachment := mediaFile(root, p.Dir, a, tgType, "m"+strconv.Itoa(100+i))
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
		text = richCaption(p, text, loc)
		b.WriteString(text)
		caption = b.String()
	}

	return Message{kind, caption, files}, nil
}

// mediaIDRe is what Telegram accepts as a rich media id.
var mediaIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// renderArticle turns an exported article (dir is the post folder) into rich
// markdown: a heading with the title, then paragraphs and images in order.
// An image id is its file name without the extension: article files are
// numbered across the post and its original, so the id is unique in the message.
func renderArticle(dir string, a content.Attachment) (string, []File, error) {
	f, err := os.Open(filepath.Join(dir, a.File))
	if err != nil {
		return "", nil, fmt.Errorf("open article: %w", err)
	}
	defer f.Close()

	art, err := article.Parse(f)
	if err != nil {
		return "", nil, fmt.Errorf("article %s: %w", a.File, err)
	}
	title := art.Title // already escaped by the parser
	if title == "" {
		title = vkmarkup.StripMarkdown(a.Title)
	}

	blocks := []string{"# 📰 " + title}
	var files []File
	for _, b := range art.Blocks {
		switch b.Kind {
		case article.Paragraph:
			blocks = append(blocks, b.Text)
		case article.Heading:
			blocks = append(blocks, strings.Repeat("#", b.Level)+" "+b.Text)
		case article.Image:
			id := strings.TrimSuffix(b.Src, filepath.Ext(b.Src))
			if !mediaIDRe.MatchString(id) {
				return "", nil, fmt.Errorf("article %s: image %q: bad media id", a.File, b.Src)
			}
			files = append(files, File{Path: filepath.Join(dir, b.Src), Type: MediaPhoto, ID: id})
			link := "![](tg://photo?id=" + id + ")"
			if b.Text != "" {
				link = "![](tg://photo?id=" + id + ` "` + b.Text + `")`
			}
			blocks = append(blocks, link)
		}
	}
	return strings.Join(blocks, "\n\n"), files, nil
}

// joinBlocks joins two markdown parts with a blank line, skipping empty ones.
func joinBlocks(a, b string) string {
	if a == "" || b == "" {
		return a + b
	}
	return a + "\n\n" + b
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
	// VK texts often separate paragraphs with " \n \n": a space-only line must
	// count as blank, and trailing spaces mean nothing (two of them would even
	// be a markdown hard break of their own)
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " \t")
	}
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
