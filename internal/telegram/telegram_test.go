package telegram

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cblpok-git/content_manager/internal/render"
	"github.com/go-telegram/bot"
)

// capturedRequest is what the fake Bot API server saw.
type capturedRequest struct {
	method      string
	richMessage string            // raw rich_message form field
	form        map[string]string // all plain form fields
	files       map[string]string // form part name -> content
	filenames   map[string]string // file name Telegram shows -> content
}

// newFakeClient starts a fake Bot API server that records the request and
// answers with message_id 42; an album gets 42 and 43.
func newFakeClient(t *testing.T) (*Client, *capturedRequest) {
	t.Helper()
	got := &capturedRequest{files: map[string]string{}, filenames: map[string]string{}}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.method = r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			t.Errorf("parse multipart: %v", err)
		}
		got.richMessage = r.FormValue("rich_message")
		got.form = map[string]string{}
		for name := range r.MultipartForm.Value {
			got.form[name] = r.FormValue(name)
		}
		for name, headers := range r.MultipartForm.File {
			f, _ := headers[0].Open()
			data, _ := io.ReadAll(f)
			f.Close()
			got.files[name] = string(data)
			got.filenames[headers[0].Filename] = string(data)
		}
		w.Header().Set("Content-Type", "application/json")
		msg := `{"message_id":42,"date":1,"chat":{"id":-100,"type":"channel"}}`
		if got.method == "sendMediaGroup" {
			msg = "[" + msg + "," + strings.Replace(msg, "42", "43", 1) + "]" // an album is a list of messages
		}
		io.WriteString(w, `{"ok":true,"result":`+msg+`}`)
	}))
	t.Cleanup(srv.Close)

	b, err := bot.New("test-token", bot.WithSkipGetMe(), bot.WithServerURL(srv.URL))
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}
	return &Client{bot: b, chatID: -100}, got
}

func writeFile(t *testing.T, dir, name, data string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSendRich(t *testing.T) {
	dir := t.TempDir()
	photo := writeFile(t, dir, "photo_0.jpg", "PHOTO")
	audio := writeFile(t, dir, "audio_0.mp3", "AUDIO")
	pdf := writeFile(t, dir, "doc_0.pdf", "PDF")

	c, got := newFakeClient(t)
	markdown := "Hello\n\n![](tg://photo?id=m0)\n\n![](tg://audio?id=m1)\n\n![](tg://document?id=m2)"
	files := []render.File{
		{Path: photo, Type: "photo", ID: "m0"},
		{Path: audio, Type: "audio", ID: "m1", Title: "Song", Artist: "Band"},
		{Path: pdf, Type: "document", ID: "m2"},
	}

	msgID, err := c.sendRich(context.Background(), render.Message{Text: markdown, Files: files})
	if err != nil {
		t.Fatalf("sendRich: %v", err)
	}
	if msgID != 42 {
		t.Errorf("msgID = %d, want 42", msgID)
	}
	if got.method != "sendRichMessage" {
		t.Errorf("method = %q, want sendRichMessage", got.method)
	}

	// uploads are named <id><ext>: Telegram needs the extension
	wantFiles := map[string]string{"m0.jpg": "PHOTO", "m1.mp3": "AUDIO", "m2.pdf": "PDF"}
	for name, data := range wantFiles {
		if got.files[name] != data {
			t.Errorf("upload %q = %q, want %q", name, got.files[name], data)
		}
	}

	var rich struct {
		Markdown string `json:"markdown"`
		Media    []struct {
			ID    string `json:"id"`
			Media struct {
				Type      string `json:"type"`
				Media     string `json:"media"`
				Title     string `json:"title"`
				Performer string `json:"performer"`
			} `json:"media"`
		} `json:"media"`
	}
	if err := json.Unmarshal([]byte(got.richMessage), &rich); err != nil {
		t.Fatalf("unmarshal rich_message %q: %v", got.richMessage, err)
	}
	if rich.Markdown != markdown {
		t.Errorf("markdown = %q, want %q", rich.Markdown, markdown)
	}

	want := []struct{ id, typ, media string }{
		{"m0", "photo", "attach://m0.jpg"},
		{"m1", "audio", "attach://m1.mp3"},
		{"m2", "document", "attach://m2.pdf"},
	}
	if len(rich.Media) != len(want) {
		t.Fatalf("got %d media, want %d", len(rich.Media), len(want))
	}
	for i, w := range want {
		m := rich.Media[i]
		if m.ID != w.id || m.Media.Type != w.typ || m.Media.Media != w.media {
			t.Errorf("media %d = {%s %s %s}, want {%s %s %s}", i, m.ID, m.Media.Type, m.Media.Media, w.id, w.typ, w.media)
		}
	}
	if rich.Media[1].Media.Title != "Song" || rich.Media[1].Media.Performer != "Band" {
		t.Errorf("audio meta = %q / %q, want Song / Band", rich.Media[1].Media.Title, rich.Media[1].Media.Performer)
	}
}

func TestSendRichErrors(t *testing.T) {
	dir := t.TempDir()
	photo := writeFile(t, dir, "photo_0.jpg", "PHOTO")

	tests := []struct {
		name string
		file render.File
	}{
		{"empty id", render.File{Path: photo, Type: "photo"}},
		{"unknown type", render.File{Path: photo, Type: "sticker", ID: "m0"}},
		{"missing file", render.File{Path: filepath.Join(dir, "nope.jpg"), Type: "photo", ID: "m0"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, got := newFakeClient(t)
			_, err := c.sendRich(context.Background(), render.Message{Text: "x", Files: []render.File{tt.file}})
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if got.method != "" {
				t.Errorf("request was sent (%s), want none", got.method)
			}
		})
	}
}

// TestSendRichDocumentNames: a document is uploaded under its display name,
// which Telegram shows; the markdown id stays separate. Names must be unique
// in a request, so a repeated one falls back to <id><ext>.
func TestSendRichDocumentNames(t *testing.T) {
	dir := t.TempDir()
	a := writeFile(t, dir, "doc_0.pdf", "A")
	b := writeFile(t, dir, "doc_1.pdf", "B")
	c3 := writeFile(t, dir, "doc_2.pdf", "C")

	c, got := newFakeClient(t)
	files := []render.File{
		{Path: a, Type: "document", ID: "m0", Name: "Заявление.pdf"},
		{Path: b, Type: "document", ID: "m1", Name: "Заявление.pdf"},
		{Path: c3, Type: "document", ID: "m2"},
	}
	if _, err := c.sendRich(context.Background(), render.Message{Text: "x", Files: files}); err != nil {
		t.Fatalf("sendRich: %v", err)
	}
	wantFiles := map[string]string{"Заявление.pdf": "A", "m1.pdf": "B", "m2.pdf": "C"}
	if len(got.files) != len(wantFiles) {
		t.Errorf("got uploads %v, want %v", got.files, wantFiles)
	}
	for name, data := range wantFiles {
		if got.filenames[name] != data {
			t.Errorf("upload %q = %q, want %q", name, got.filenames[name], data)
		}
	}
	if !strings.Contains(got.richMessage, `"id":"m0"`) || !strings.Contains(got.richMessage, `attach://Заявление.pdf`) {
		t.Errorf("rich_message = %s, want id m0 attached as Заявление.pdf", got.richMessage)
	}
}

func TestSendDocumentName(t *testing.T) {
	dir := t.TempDir()
	pdf := writeFile(t, dir, "doc_0.pdf", "PDF")

	tests := []struct {
		name     string
		file     render.File
		wantName string
	}{
		{"display name", render.File{Path: pdf, Type: "document", Name: "Заявление.pdf", Title: "ignored"}, "Заявление.pdf"},
		{"no name: export file name", render.File{Path: pdf, Type: "document"}, "doc_0.pdf"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c, got := newFakeClient(t)
			_, err := c.Send(context.Background(), render.Message{Kind: render.KindDocument, Files: []render.File{tt.file}})
			if err != nil {
				t.Fatalf("Send: %v", err)
			}
			if got.method != "sendDocument" {
				t.Errorf("method = %q, want sendDocument", got.method)
			}
			if got.filenames[tt.wantName] != "PDF" {
				t.Errorf("uploads = %v, want %q", got.filenames, tt.wantName)
			}
		})
	}
}

// Every kind of message can be a reply and can hold HTML; posts are neither.
func TestSendReplyAndHTML(t *testing.T) {
	dir := t.TempDir()
	photo := render.File{Path: writeFile(t, dir, "photo_0.jpg", "PHOTO"), Type: render.MediaPhoto, ID: "m0"}
	video := render.File{Path: writeFile(t, dir, "video_0.mp4", "VIDEO"), Type: render.MediaVideo, ID: "m1"}
	audio := render.File{Path: writeFile(t, dir, "audio_0.mp3", "AUDIO"), Type: render.MediaAudio, ID: "m2"}
	doc := render.File{Path: writeFile(t, dir, "doc_0.pdf", "PDF"), Type: render.MediaDocument, ID: "m3"}

	tests := []struct {
		kind   render.Kind
		files  []render.File
		method string
	}{
		{render.KindText, nil, "sendMessage"},
		{render.KindPhoto, []render.File{photo}, "sendPhoto"},
		{render.KindVideo, []render.File{video}, "sendVideo"},
		{render.KindAudio, []render.File{audio}, "sendAudio"},
		{render.KindAnimation, []render.File{video}, "sendAnimation"},
		{render.KindDocument, []render.File{doc}, "sendDocument"},
		{render.KindAlbum, []render.File{photo, video}, "sendMediaGroup"},
		{render.KindRich, []render.File{photo, audio}, "sendRichMessage"},
	}
	// where the text and its format go differs by method
	check := func(t *testing.T, got *capturedRequest, html bool) {
		t.Helper()
		switch got.method {
		case "sendRichMessage":
			field := `"markdown":"TEXT"`
			if html {
				field = `"html":"TEXT"`
			}
			if !strings.Contains(got.richMessage, field) {
				t.Errorf("rich_message = %s, want %s", got.richMessage, field)
			}
		case "sendMediaGroup":
			if strings.Count(got.form["media"], `"caption":"TEXT"`) != 1 {
				t.Errorf("media = %s, want the caption once", got.form["media"])
			}
			if has := strings.Contains(got.form["media"], `"parse_mode":"HTML"`); has != html {
				t.Errorf("media = %s, HTML mode %v, want %v", got.form["media"], has, html)
			}
		default:
			if got.form["text"]+got.form["caption"] != "TEXT" {
				t.Errorf("form = %v, want the text", got.form)
			}
			if has := got.form["parse_mode"] == "HTML"; has != html {
				t.Errorf("parse_mode = %q, want HTML: %v", got.form["parse_mode"], html)
			}
		}
	}

	for _, tt := range tests {
		t.Run(tt.method, func(t *testing.T) {
			c, got := newFakeClient(t)
			m := render.Message{Kind: tt.kind, Text: "TEXT", Files: tt.files}

			ids, err := c.Send(context.Background(), m)
			if err != nil {
				t.Fatalf("Send: %v", err)
			}
			want := []int{42}
			if tt.kind == render.KindAlbum {
				want = []int{42, 43}
			}
			if !slices.Equal(ids, want) {
				t.Errorf("ids = %v, want %v", ids, want)
			}
			if got.method != tt.method {
				t.Errorf("method = %q, want %q", got.method, tt.method)
			}
			if v, ok := got.form["reply_parameters"]; ok {
				t.Errorf("reply_parameters = %s, want none", v)
			}
			check(t, got, false)

			m.HTML, m.ReplyTo = true, 900
			if _, err := c.Send(context.Background(), m); err != nil {
				t.Fatalf("Send reply: %v", err)
			}
			if v := got.form["reply_parameters"]; !strings.Contains(v, `"message_id":900`) {
				t.Errorf("reply_parameters = %q, want message 900", v)
			}
			check(t, got, true)
		})
	}
}

// Telegram shows a big video square unless it is told the size.
func TestSendVideoSize(t *testing.T) {
	box := func(kind, body string) string {
		return string(binary.BigEndian.AppendUint32(nil, uint32(len(body)+8))) + kind + body
	}
	// a track header: 40 bytes we do not need, the matrix, 1280x720 in 16.16
	matrix := "\x00\x01\x00\x00" + strings.Repeat("\x00", 32)
	data := box("moov", box("trak", box("tkhd", strings.Repeat("\x00", 40)+matrix+"\x05\x00\x00\x00\x02\xd0\x00\x00")))
	dir := t.TempDir()
	video := render.File{Path: writeFile(t, dir, "video_0.mp4", data), Type: render.MediaVideo, ID: "m0", Title: "Video"}
	photo := render.File{Path: writeFile(t, dir, "photo_0.jpg", "PHOTO"), Type: render.MediaPhoto, ID: "m1"}

	tests := []struct {
		kind  render.Kind
		files []render.File
		field string // where the size goes; empty: fields of their own
	}{
		{render.KindVideo, []render.File{video}, ""},
		{render.KindAnimation, []render.File{video}, ""},
		{render.KindAlbum, []render.File{video, photo}, "media"},
		{render.KindRich, []render.File{video}, "rich_message"},
	}
	for _, tt := range tests {
		t.Run(tt.kind.String(), func(t *testing.T) {
			c, got := newFakeClient(t)
			if _, err := c.Send(context.Background(), render.Message{Kind: tt.kind, Files: tt.files}); err != nil {
				t.Fatalf("Send: %v", err)
			}
			if tt.field == "" {
				if got.form["width"] != "1280" || got.form["height"] != "720" {
					t.Errorf("size = %q x %q, want 1280 x 720", got.form["width"], got.form["height"])
				}
			} else if f := got.form[tt.field]; !strings.Contains(f, `"width":1280,"height":720`) {
				t.Errorf("%s = %s, want the size in it", tt.field, f)
			}
			// the header is read first, yet the whole file must go out
			whole := false
			for _, sent := range got.files {
				whole = whole || sent == data
			}
			if !whole {
				t.Error("the video is not sent from its start")
			}
		})
	}
}
