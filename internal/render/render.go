package render

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cblpok-git/content_manager/internal/content"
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

type File struct {
	Path   string // full path to file
	Type   string // photo, video, audio, ...
	Title  string // audio and docs
	Artist string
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

func Plan(root string, p content.Post, postText, repostText string, loc *time.Location) ([]Message, error) {
	if p.Repost != nil {
		return nil, fmt.Errorf("post %d: reposts not supported yet", p.ID)
	}

	caption := Caption(p, postText, loc)
	var kind Kind
	var files []File
	var file File

	if len(p.Attachments) == 0 {
		kind = KindText
	} else if len(p.Attachments) == 1 {
		a := p.Attachments[0]
		path := filepath.Join(root, p.Dir, a.File)
		switch a.Type {
		case "photo":
			kind = KindPhoto
			file = File{Path: path, Type: a.Type}
		case "video":
			kind = KindVideo
			file = File{Path: path, Type: a.Type, Title: a.Title}
			if len(postText) == 0 && a.Title != "" {
				caption = a.Title + "\n" + caption
			}
		case "audio":
			kind = KindAudio
			file = File{Path: path, Type: a.Type, Title: a.Title, Artist: a.Artist}
		case "podcast":
			kind = KindAudio
			file = File{Path: path, Type: a.Type, Title: a.Title, Artist: a.Artist}
		case "doc":
			if a.Animation {
				kind = KindAnimation
				file = File{Path: path, Type: a.Type, Title: a.Title}
			} else {
				kind = KindDocument
				file = File{Path: path, Type: a.Type, Title: a.Title}
			}
		default:
			return nil, fmt.Errorf("post %d: unsupported attachment: %s", p.ID, a.Type)
		}
		files = append(files, file)
	} else {
		if len(p.Attachments) > 10 {
			return nil, fmt.Errorf("post %d: too many attachments, richText not supported yet", p.ID)
		} else {
			for _, a := range p.Attachments {
				path := filepath.Join(root, p.Dir, a.File)
				kind = KindAlbum
				switch a.Type {
				case "photo":
					file = File{Path: path, Type: a.Type, Title: a.Title}
				case "video":
					file = File{Path: path, Type: a.Type, Title: a.Title}
				default:
					return nil, fmt.Errorf("post %d: mixed attachments, richText not supported yet", p.ID)
				}
				files = append(files, file)
			}
		}
	}

	limit := 1024 // caption limit for any media message
	if kind == KindText {
		limit = 4096
	}
	if utf8.RuneCountInString(caption) > limit {
		// TODO: fall back to rich message
		return nil, fmt.Errorf("post %d: text too long for kind %v: richText not supported yet", p.ID, kind)
	}
	msg := Message{kind, caption, files}
	msgs := []Message{}
	msgs = append(msgs, msg)

	return msgs, nil
}
