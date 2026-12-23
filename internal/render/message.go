package render

import "fmt"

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
