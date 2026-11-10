package render

import (
	"fmt"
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

func Plan(root string, p content.Post, postText, repostText string, loc *time.Location) ([]Message, error) {
	if p.Repost != nil {
		return nil, fmt.Errorf("post %d: reposts not supported yet", p.ID)
	}

	postText = vkmarkup.StripBlur(postText)
	repostText = vkmarkup.StripBlur(repostText)

	caption := Caption(p, postText, loc)
	var kind Kind
	var files []File
	var file File

	if len(p.Attachments) == 0 {
		kind = KindText
	} else if len(p.Attachments) == 1 {
		a := p.Attachments[0]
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
		if len(p.Attachments) > 10 {
			kind = KindRich
		}
		for i, a := range p.Attachments {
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
	if kind == KindRich {
		// media links in attachment order, then the escaped caption
		var b strings.Builder
		for _, f := range files {
			fmt.Fprintf(&b, "![](tg://%s?id=%s)\n", f.Type, f.ID)
		}
		b.WriteString(vkmarkup.StripMarkdown(caption))
		caption = b.String()
	}

	msg := Message{kind, caption, files}
	msgs := []Message{}
	msgs = append(msgs, msg)

	return msgs, nil
}
