package render

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cblpok-git/content_manager/internal/content"
)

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
	Kind    Kind
	Text    string
	Files   []File
	ReplyTo int
	HTML    bool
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

// tgMediaType maps a manifest attachment to the Telegram media type used in
// File.Type and in rich markdown links (tg://<type>?id=...).
// Gifs become video: gif documents are rejected inside rich messages.
func tgMediaType(a content.Attachment) (MediaType, error) {
	switch a.Type {
	case "photo", "sticker": // stickers are exported as png, Telegram takes only webp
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

func splitAttachments(atts []content.Attachment, problems []content.Problem) (media []content.Attachment, textAttachments []string, articles []content.Attachment, err error) {
	for _, a := range atts {
		switch a.Type {
		case "photo", "sticker", "video", "audio", "podcast", "doc":
			media = append(media, a)
		case "poll":
			textAttachments = append(textAttachments, "📊 "+a.PollFields.Question+" ("+strconv.Itoa(a.PollFields.Votes)+" проголосовало)")
			for _, pa := range a.PollFields.Answers {
				bar := strings.Repeat("▮", int(pa.Rate/5))
				textAttachments = append(textAttachments, fmt.Sprintf("%s %.0f%% | %s", bar, pa.Rate, pa.Text))
			}
		case "link":
			if a.Title != "" {
				textAttachments = append(textAttachments, a.Title+" "+a.URL)
			}
		case "graffiti": // unsupported
			textAttachments = append(textAttachments, "[graffiti]")
		case "article":
			articles = append(articles, a)
		case "mini_app":
			textAttachments = append(textAttachments, "attachment_type: mini_app")
			textAttachments = append(textAttachments, "title: "+a.Title)
			if a.Description != "" {
				textAttachments = append(textAttachments, "description: "+a.Description)
			}
			textAttachments = append(textAttachments, "url: "+a.URL)
		default:
			return nil, nil, nil, fmt.Errorf("unsupported attachment: %s", a.Type)
		}
	}

	for _, p := range problems {
		textAttachments = append(textAttachments, "[deleted "+p.Type+"] "+p.Artist+" - "+p.Title)
	}
	return media, textAttachments, articles, nil
}

// planMedia picks the message kind for the attachments of a post or a comment
// and describes their files, with ids m0, m1... for rich messages.
func planMedia(root, dir string, media []content.Attachment) (Kind, []File, error) {
	var files []File
	album := true // photos and videos fit an album, anything else needs rich
	for i, a := range media {
		tgType, err := tgMediaType(a)
		if err != nil {
			return 0, nil, err
		}
		if tgType != MediaPhoto && tgType != MediaVideo || a.Animation {
			album = false
		}
		files = append(files, mediaFile(root, dir, a, tgType, "m"+strconv.Itoa(i)))
	}

	switch {
	case len(media) == 0:
		return KindText, nil, nil
	case len(media) > 10 || len(media) > 1 && !album:
		return KindRich, files, nil
	case len(media) > 1:
		return KindAlbum, files, nil
	case media[0].Animation:
		return KindAnimation, files, nil
	}

	switch files[0].Type {
	case MediaPhoto:
		return KindPhoto, files, nil
	case MediaVideo:
		return KindVideo, files, nil
	case MediaAudio:
		return KindAudio, files, nil
	default:
		return KindDocument, files, nil
	}
}

// fitsIntoOrdinaryMessage reports whether text is within the bot limit for this kind of message.
// HTML tags count too, though Telegram does not count them: close enough.
func fitsIntoOrdinaryMessage(kind Kind, text string) bool {
	limit := 1024 // caption limit for any media message
	if kind == KindText {
		limit = 4096
	}
	return utf8.RuneCountInString(text) <= limit
}

// embedTextAttachments appends attachment lines (poll, link, mini app) to the post text,
// separated by a blank line; no separator when either part is empty.
func embedTextAttachments(text string, lines []string) string {
	if len(lines) == 0 {
		return text
	}
	if text == "" {
		return strings.Join(lines, "\n")
	}
	return text + "\n\n" + strings.Join(lines, "\n")
}
