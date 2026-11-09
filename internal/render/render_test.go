package render

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
)

const testRoot = "../content/testdata/export"

func TestCaption(t *testing.T) {
	views := int64(500)

	tests := []struct {
		name string
		post content.Post
		text string
		want string
	}{
		{
			name: "text and stats separated by blank line",
			post: content.Post{Date: 1400000000, Likes: 12, Reposts: 3, Comments: 4},
			text: "Hello",
			want: "Hello\n\n2014-05-13 16:53 · ❤️ 12 · 📢 3 · 💬 4",
		},
		{
			name: "no text: stats only, no leading newlines",
			post: content.Post{Date: 1400000000, Likes: 12, Reposts: 3, Comments: 4},
			text: "",
			want: "2014-05-13 16:53 · ❤️ 12 · 📢 3 · 💬 4",
		},
		{
			name: "views shown when present",
			post: content.Post{Date: 1400000000, Likes: 1, Reposts: 2, Comments: 3, Views: &views},
			text: "",
			want: "2014-05-13 16:53 · ❤️ 1 · 📢 2 · 💬 3 · 👁 500",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Caption(tt.post, tt.text, time.UTC)
			if got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestPlan(t *testing.T) {
	m, err := content.Load(testRoot)
	if err != nil {
		t.Fatalf("load fixtures: %v", err)
	}

	photo := func(name string) content.Attachment {
		return content.Attachment{Type: "photo", File: name}
	}
	inline := func(atts ...content.Attachment) content.Post {
		return content.Post{ID: 100, Date: 1400000000, Dir: "posts/000100", Attachments: atts}
	}

	tests := []struct {
		name      string
		post      content.Post
		text      string
		wantErr   bool
		wantKind  Kind
		wantFiles []string // file names relative to the post dir
		wantText  string   // expected message text; empty means Caption(post, text)
	}{
		{
			name:      "fixture 1: photo with text",
			post:      m.Posts[0],
			text:      "Первый пост\n",
			wantKind:  KindPhoto,
			wantFiles: []string{"photo_0.jpg"},
		},
		{
			name:      "fixture 2: photo without text",
			post:      m.Posts[1],
			wantKind:  KindPhoto,
			wantFiles: []string{"photo_0.jpg"},
		},
		{
			name:    "fixture 3: repost is not supported yet",
			post:    m.Posts[2],
			wantErr: true,
		},
		{
			name:    "fixture 4: audio + poll + link is not supported yet",
			post:    m.Posts[3],
			wantErr: true,
		},
		{
			name:     "no attachments: text message",
			post:     inline(),
			text:     "just text",
			wantKind: KindText,
		},
		{
			name:      "three photos: album",
			post:      inline(photo("photo_0.jpg"), photo("photo_1.jpg"), photo("photo_2.jpg")),
			wantKind:  KindAlbum,
			wantFiles: []string{"photo_0.jpg", "photo_1.jpg", "photo_2.jpg"},
		},
		{
			name:      "photo and video: album",
			post:      inline(photo("photo_0.jpg"), content.Attachment{Type: "video", File: "video_0.mp4"}),
			wantKind:  KindAlbum,
			wantFiles: []string{"photo_0.jpg", "video_0.mp4"},
		},
		{
			name:      "single video without text: title goes into caption",
			post:      inline(content.Attachment{Type: "video", File: "video_0.mp4", Title: "My video"}),
			wantKind:  KindVideo,
			wantFiles: []string{"video_0.mp4"},
			wantText:  "My video\n2014-05-13 16:53 · ❤️ 0 · 📢 0 · 💬 0",
		},
		{
			name:      "single video with text: title is not added",
			post:      inline(content.Attachment{Type: "video", File: "video_0.mp4", Title: "My video"}),
			text:      "Look at this",
			wantKind:  KindVideo,
			wantFiles: []string{"video_0.mp4"},
		},
		{
			name:      "single video without text and title: no leading newline",
			post:      inline(content.Attachment{Type: "video", File: "video_0.mp4"}),
			wantKind:  KindVideo,
			wantFiles: []string{"video_0.mp4"},
			wantText:  "2014-05-13 16:53 · ❤️ 0 · 📢 0 · 💬 0",
		},
		{
			name:      "single animation",
			post:      inline(content.Attachment{Type: "doc", File: "doc_0.mp4", Animation: true}),
			wantKind:  KindAnimation,
			wantFiles: []string{"doc_0.mp4"},
		},
		{
			name:      "single pdf: document",
			post:      inline(content.Attachment{Type: "doc", File: "doc_0.pdf"}),
			wantKind:  KindDocument,
			wantFiles: []string{"doc_0.pdf"},
		},
		{
			name:    "photo with caption over 1024 is not supported yet",
			post:    inline(photo("photo_0.jpg")),
			text:    strings.Repeat("а", 2000),
			wantErr: true,
		},
		{
			name:     "text up to 4096 fits a text message",
			post:     inline(),
			text:     strings.Repeat("а", 3000),
			wantKind: KindText,
		},
		{
			name:    "text over 4096 is not supported yet",
			post:    inline(),
			text:    strings.Repeat("а", 5000),
			wantErr: true,
		},
		{
			name:    "eleven photos are not supported yet",
			post:    inline(photo("1"), photo("2"), photo("3"), photo("4"), photo("5"), photo("6"), photo("7"), photo("8"), photo("9"), photo("10"), photo("11")),
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msgs, err := Plan(testRoot, tt.post, tt.text, "", time.UTC)

			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %d message(s) of kind %v", len(msgs), msgs[0].Kind)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(msgs) != 1 {
				t.Fatalf("got %d messages, want 1", len(msgs))
			}

			msg := msgs[0]
			if msg.Kind != tt.wantKind {
				t.Errorf("kind = %v, want %v", msg.Kind, tt.wantKind)
			}
			wantText := tt.wantText
			if wantText == "" {
				wantText = Caption(tt.post, tt.text, time.UTC)
			}
			if msg.Text != wantText {
				t.Errorf("text = %q, want %q", msg.Text, wantText)
			}

			if len(msg.Files) != len(tt.wantFiles) {
				t.Fatalf("got %d files, want %d", len(msg.Files), len(tt.wantFiles))
			}
			for i, f := range msg.Files {
				want := filepath.Join(testRoot, tt.post.Dir, tt.wantFiles[i])
				if f.Path != want {
					t.Errorf("file %d path = %q, want %q", i, f.Path, want)
				}
			}
		})
	}
}

func TestKindString(t *testing.T) {
	if got := KindAlbum.String(); got != "album" {
		t.Errorf("KindAlbum.String() = %q, want album", got)
	}
	if got := Kind(99).String(); got != "Kind(99)" {
		t.Errorf("Kind(99).String() = %q, want Kind(99)", got)
	}
}
