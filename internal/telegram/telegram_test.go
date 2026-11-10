package telegram

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cblpok-git/content_manager/internal/render"
	"github.com/go-telegram/bot"
)

// capturedRequest is what the fake Bot API server saw.
type capturedRequest struct {
	method      string
	richMessage string            // raw rich_message form field
	files       map[string]string // uploaded file name -> content
}

// newFakeClient starts a fake Bot API server that records the request and
// answers with message_id 42.
func newFakeClient(t *testing.T) (*Client, *capturedRequest) {
	t.Helper()
	got := &capturedRequest{files: map[string]string{}}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got.method = r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			t.Errorf("parse multipart: %v", err)
		}
		got.richMessage = r.FormValue("rich_message")
		for name, headers := range r.MultipartForm.File {
			f, _ := headers[0].Open()
			data, _ := io.ReadAll(f)
			f.Close()
			got.files[name] = string(data)
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"ok":true,"result":{"message_id":42,"date":1,"chat":{"id":-100,"type":"channel"}}}`)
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

	msgID, err := c.sendRich(context.Background(), markdown, files)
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
			_, err := c.sendRich(context.Background(), "x", []render.File{tt.file})
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if got.method != "" {
				t.Errorf("request was sent (%s), want none", got.method)
			}
		})
	}
}
