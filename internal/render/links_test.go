package render

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
)

// linkedRenderer has post 7 of the group -2 that links to post 8 of a person,
// that links to post 9; post 5 of our wall -1; and a photo.
func linkedRenderer(t *testing.T) *Renderer {
	t.Helper()
	root := t.TempDir()
	texts := map[string]string{
		"linked/-2_7": "седьмой, см. vk.com/wall3_8 и vk.com/wall-2_7",
		"linked/3_8":  "восьмой, см. vk.com/wall-2_9",
		"linked/-2_9": "девятый",
		"posts/5":     "пятый",
	}
	for dir, text := range texts {
		writeFile(t, filepath.Join(root, dir, "text.txt"), text)
		writeFile(t, filepath.Join(root, dir, "photo_0.jpg"), "x")
	}
	writeFile(t, filepath.Join(root, "linked/photos/-2_1.jpg"), "x")
	post := func(id int64, dir string) content.Post {
		return content.Post{ID: id, Dir: dir, Attachments: []content.Attachment{photo("photo_0.jpg")}}
	}
	return NewRenderer(&content.Export{Root: root, SourceGroupID: -1,
		Posts:  []content.Post{post(5, "posts/5")},
		Groups: map[int64]content.Group{-1: {Name: "Наша"}, -2: {Name: "Чужая"}},
		Linked: content.Linked{
			Posts: map[string]content.LinkedPost{
				"-2_7": {Post: post(7, "linked/-2_7"), From: ptr(-2)},
				"3_8":  {Post: post(8, "linked/3_8")},
				"-2_9": {Post: post(9, "linked/-2_9"), From: ptr(-2)},
			},
			Photos:   map[string]content.LinkedPhoto{"-2_1": {File: "linked/photos/-2_1.jpg"}},
			Problems: map[string]content.Problem{"-2_5": {Problem: "unavailable"}},
		}}, time.UTC)
}

func TestPlanPostLinks(t *testing.T) {
	card := func(url string) content.Attachment {
		return content.Attachment{Type: "link", URL: url, Title: "Карточка"}
	}
	tests := []struct {
		name  string
		post  content.Post
		text  string
		files int      // 0: an ordinary message
		want  []string // in this order
		not   string
	}{
		{"linked post, and the one it links to, no further", content.Post{ID: 1}, "vk.com/wall-2_7", 2,
			[]string{"wall\\-2\\_7", "Чужая</cite>linked post from", "?id=l0m100)", "седьмой", "человек</cite>linked post from", "?id=l0l0m100)", "восьмой", "---", "1970"}, "девятый"},
		{"post of this wall", content.Post{ID: 1}, "vk.com/wall-1_5", 1, []string{"Наша</cite>", "пятый"}, ""},
		{"photo", content.Post{ID: 1}, "vk.com/photo-2_1", 1, []string{"![](tg://photo?id=l0)", "---"}, "blockquote"},
		{"twice in the text, once below", content.Post{ID: 1}, "vk.com/wall-1_5 vk.com/wall-1_5", 1, []string{"пятый"}, "l1m100"},
		{"link in a card only", content.Post{ID: 1, Attachments: []content.Attachment{card("https://vk.com/wall-1_5")}}, "", 1, []string{"Карточка", "пятый"}, ""},
		{"card that repeats the text", content.Post{ID: 1, Attachments: []content.Attachment{card("https://vk.com/wall-1_5")}}, "vk.com/wall-1_5", 1, []string{"пятый"}, "Карточка"},
		{"link in the original", content.Post{ID: 1, Repost: &content.Repost{Attachments: []content.Attachment{card("vk.com/wall-1_5")}}}, "", 1, []string{"repost from", "пятый"}, ""},
		{"VK did not give it", content.Post{ID: 1}, "vk.com/wall-2_5", 0, []string{"vk.com/wall-2_5"}, "blockquote"},
		{"link to itself", content.Post{ID: 5, Dir: "posts/5"}, "vk.com/wall-1_5", 0, []string{"vk.com/wall-1_5"}, "blockquote"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m, err := linkedRenderer(t).PlanPost(tt.post, tt.text, []string{""})
			if err != nil {
				t.Fatalf("PlanPost: %v", err)
			}
			if (m.Kind == KindRich) != (tt.files > 0) {
				t.Errorf("kind = %v with %d quoted files", m.Kind, tt.files)
			}
			checkIDs(t, m, tt.files)
			checkOrder(t, m.Text, tt.want...)
			if tt.not != "" && strings.Contains(m.Text, tt.not) {
				t.Errorf("text has %q:\n%s", tt.not, m.Text)
			}
		})
	}
}

// A linked post does not take the comment down with its documents.
func TestLinkedBigDocs(t *testing.T) {
	r := linkedRenderer(t)
	post := r.export.Linked.Posts["-2_9"]
	for name, size := range map[string]int64{"doc_1.zip": 40_000_000, "doc_2.pdf": 30_000_000} {
		path := filepath.Join(r.export.Root, post.Dir, name)
		writeFile(t, path, "")
		if err := os.Truncate(path, size); err != nil { // sparse, takes no disk
			t.Fatal(err)
		}
		post.Attachments = append(post.Attachments, content.Attachment{Type: "doc", File: name})
	}
	r.export.Linked.Posts["-2_9"] = post

	m, err := r.PlanComment(commentWith("vk.com/wall-2_9"), testPostID)
	if err != nil {
		t.Fatalf("PlanComment: %v", err)
	}
	checkIDs(t, m, 2) // the photo and the smaller document
	checkOrder(t, m.Text, "девятый", "[файл не влез: doc_1.zip, 40 МБ]")
	if err := checkLimits(m); err != nil {
		t.Errorf("checkLimits: %v", err)
	}
}

// With a quote the comment is markdown: its own parts stay HTML paragraphs.
func TestPlanCommentLinks(t *testing.T) {
	c := commentWith("смотри\nvk.com/wall-1_5 < тут", photo("photo_0.jpg"), photo("photo_1.jpg"))
	m, err := linkedRenderer(t).PlanComment(c, testPostID)
	if err != nil {
		t.Fatalf("PlanComment: %v", err)
	}
	if m.Kind != KindRich || m.HTML {
		t.Errorf("kind = %v, HTML = %v; want rich markdown", m.Kind, m.HTML)
	}
	checkIDs(t, m, 3)
	checkOrder(t, m.Text,
		"<p><b>#комментатор17</b><br><br>смотри<br>vk.com/wall-1_5 &lt; тут</p>\n\n",
		"<tg-collage>\n\n![](tg://photo?id=m0)\n![](tg://photo?id=m1)\n\n</tg-collage>\n\n",
		"---\n\n<blockquote><cite>Наша</cite>linked post from</blockquote>\n\n", "пятый",
		"---\n\n<p>1970-01-01 00:00</p>")

	// the post the comment is under is right above it
	m, err = linkedRenderer(t).PlanComment(commentWith("vk.com/wall-1_5"), 5)
	if err != nil || m.Kind != KindText {
		t.Errorf("link to its own post: kind = %v, %v; want text", m.Kind, err)
	}
}
