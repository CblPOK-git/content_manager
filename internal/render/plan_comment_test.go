package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
)

// testPostID is the post the test comments are under.
const testPostID = 10

func commentWith(text string, atts ...content.Attachment) content.Comment {
	return content.Comment{ID: 11, From: ptr(17), Text: text, Dir: "comments/000011", Attachments: atts}
}

func TestPlanCommentKinds(t *testing.T) {
	photo0 := content.Attachment{Type: "photo", File: "photo_0.jpg"}
	photo1 := content.Attachment{Type: "photo", File: "photo_1.jpg"}
	sticker := content.Attachment{Type: "sticker", File: "sticker_0.png"}
	graffiti := content.Attachment{Type: "graffiti", File: "graffiti_0.png"}
	video := content.Attachment{Type: "video", File: "video_0.mp4"}
	gif := content.Attachment{Type: "doc", File: "doc_0.mp4", Animation: true}
	pdf := content.Attachment{Type: "doc", File: "doc_1.pdf"}
	audio := content.Attachment{Type: "audio", File: "audio_0.mp3"}
	const root = "export"

	tests := []struct {
		name  string
		c     content.Comment
		kind  Kind
		files int
	}{
		{"no media", commentWith("привет"), KindText, 0},
		{"photo", commentWith("привет", photo0), KindRich, 1},
		{"sticker", commentWith("", sticker), KindRich, 1},
		{"graffiti", commentWith("", graffiti), KindRich, 1},
		{"video", commentWith("", video), KindRich, 1},
		{"gif", commentWith("", gif), KindRich, 1},
		{"document", commentWith("", pdf), KindRich, 1},
		{"audio", commentWith("", audio), KindRich, 1},
		{"two photos", commentWith("", photo0, photo1), KindRich, 2},
		{"photo and audio", commentWith("", photo0, audio), KindRich, 2},
		{"long text alone", commentWith(strings.Repeat("я", 3800)), KindText, 0},
		{"text over the message limit", commentWith(strings.Repeat("я", 4100)), KindRich, 0},
		{"long text with a photo", commentWith(strings.Repeat("я", 1100), photo0), KindRich, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := testRenderer(root).PlanComment(tt.c, testPostID)
			if err != nil {
				t.Fatalf("PlanComment: %v", err)
			}
			if m.Kind != tt.kind || len(m.Files) != tt.files {
				t.Errorf("kind %v, %d files; want %v, %d", m.Kind, len(m.Files), tt.kind, tt.files)
			}
			if !m.HTML {
				t.Error("HTML = false: the tags would show as text")
			}
			if tt.kind != KindRich && m.Text != commentText(tt.c, nil, nil, time.UTC) {
				t.Errorf("text = %q, want the same as commentText", m.Text)
			}
			for _, f := range m.Files {
				if filepath.Dir(f.Path) != filepath.Join(root, "comments", "000011") {
					t.Errorf("file %s is not in the comment folder", f.Path)
				}
			}
		})
	}
}

// Attachments without a file become lines between the text and the date.
func TestPlanCommentLines(t *testing.T) {
	c := commentWith("смотри", content.Attachment{Type: "link", Title: "Q&A", URL: "https://e.com/?a=1&b=2"})
	c.Problems = []content.Problem{{Type: "video", Problem: "unavailable", Title: "Клип"}}

	m, err := testRenderer("export").PlanComment(c, testPostID)
	if err != nil {
		t.Fatalf("PlanComment: %v", err)
	}
	if m.Kind != KindText {
		t.Errorf("kind = %v, want text", m.Kind)
	}
	last := -1
	for _, want := range []string{"#комментатор17", "смотри", "Q&amp;A https://e.com/?a=1&amp;b=2", "[deleted video]", "1970-01-01"} {
		at := strings.Index(m.Text, want)
		if at <= last {
			t.Errorf("%q is missing or out of order in\n%s", want, m.Text)
		}
		last = at
	}
}

// In rich HTML the media are tags of their own, and a line break is <br>.
func TestPlanCommentRich(t *testing.T) {
	c := commentWith("раз\nдва < три",
		content.Attachment{Type: "photo", File: "photo_0.jpg"},
		content.Attachment{Type: "video", File: "video_0.mp4"},
		content.Attachment{Type: "audio", File: "audio_0.mp3"},
		content.Attachment{Type: "doc", File: "doc_0.pdf"},
	)
	m, err := testRenderer("export").PlanComment(c, testPostID)
	if err != nil {
		t.Fatalf("PlanComment: %v", err)
	}
	if m.Kind != KindRich {
		t.Fatalf("kind = %v, want rich", m.Kind)
	}
	for _, want := range []string{
		`<img src="tg://photo?id=m0"/>`,
		`<video src="tg://video?id=m1"></video>`,
		`<audio src="tg://audio?id=m2"></audio>`,
		`<tg-document src="tg://document?id=m3"></tg-document>`,
		"<b>#комментатор17</b>",
		"раз<br>два &lt; три",
	} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("no %s in\n%s", want, m.Text)
		}
	}
}

// The order is the one VK has: author, text, media, date.
func TestPlanCommentRichOrder(t *testing.T) {
	photo0 := content.Attachment{Type: "photo", File: "photo_0.jpg"}
	photo1 := content.Attachment{Type: "photo", File: "photo_1.jpg"}
	pdf := content.Attachment{Type: "doc", File: "doc_0.pdf"}
	const (
		img0 = `<img src="tg://photo?id=m0"/>`
		img1 = `<img src="tg://photo?id=m1"/>`
		doc1 = `<tg-document src="tg://document?id=m1"></tg-document>`
		name = "<b>#комментатор17</b>"
		date = "<p>1970-01-01 00:00</p>"
	)
	noAuthor := commentWith("", photo0)
	noAuthor.From = nil

	tests := []struct {
		name string
		c    content.Comment
		want string
	}{
		{"text and photo", commentWith("привет", photo0), "<p>" + name + "<br><br>привет</p>" + img0 + date},
		{"photo alone", commentWith("", photo0), "<p>" + name + "</p>" + img0 + date},
		{"no author, no text", noAuthor, img0 + date},
		{"photos form a collage", commentWith("", photo0, photo1), "<p>" + name + "</p><tg-collage>" + img0 + img1 + "</tg-collage>" + date},
		{"a document cannot be in a collage", commentWith("", photo0, pdf), "<p>" + name + "</p>" + img0 + doc1 + date},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := testRenderer("export").PlanComment(tt.c, testPostID)
			if err != nil {
				t.Fatalf("PlanComment: %v", err)
			}
			if m.Text != tt.want {
				t.Errorf("text =\n%s\nwant\n%s", m.Text, tt.want)
			}
		})
	}
}

func TestPlanCommentErrors(t *testing.T) {
	tests := []struct {
		name string
		att  content.Attachment
		want string
	}{
		{"unknown attachment", content.Attachment{Type: "hologram"}, "hologram"},
		{"article file is absent", content.Attachment{Type: "article", File: "article_0.html"}, "article_0.html"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := testRenderer("export").PlanComment(commentWith("", tt.att), testPostID)
			if err == nil {
				t.Fatal("want error")
			}
			for _, want := range []string{tt.want, "11"} { // the cause and the comment id
				if !strings.Contains(err.Error(), want) {
					t.Errorf("err = %v, want it to name %s", err, want)
				}
			}
		})
	}
}

// PrepareComment checks the files, then plans: as PreparePost does for posts.
func TestPrepareComment(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "comments", "000011")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "photo_0.jpg"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	m, err := testRenderer(root).prepareComment(commentWith("привет", content.Attachment{Type: "photo", File: "photo_0.jpg"}), testPostID)
	if err != nil {
		t.Fatalf("prepareComment: %v", err)
	}
	if m.Kind != KindRich || len(m.Files) != 1 {
		t.Errorf("message = %+v, want one photo", m)
	}

	_, err = testRenderer(root).prepareComment(commentWith("привет", content.Attachment{Type: "photo", File: "nope.jpg"}), testPostID)
	if err == nil {
		t.Fatal("want error for a missing file")
	}
	for _, want := range []string{"nope.jpg", "11"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want it to name %s", err, want)
		}
	}
}

func TestPlanCommentArticle(t *testing.T) {
	r := testRenderer(testRoot)
	c := commentWith("почитай", content.Attachment{Type: "article", File: "article_0.html"})
	c.Dir = "posts/000005"
	m, err := r.PlanComment(c, testPostID)
	if err != nil {
		t.Fatalf("PlanComment: %v", err)
	}
	checkIDs(t, m, 1)
	checkOrder(t, m.Text, "почитай</p>", "# 📰 Тестовая статья", "Первый абзац", "?id=article_0_img_0)", "<p>1970")
}
