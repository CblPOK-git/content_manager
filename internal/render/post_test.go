package render

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
)

func TestPostCaption(t *testing.T) {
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
			got := postCaption(tt.post, tt.text, time.UTC)
			if got != tt.want {
				t.Errorf("got  %q\nwant %q", got, tt.want)
			}
		})
	}
}

func TestPlanPost(t *testing.T) {
	export, err := content.Load(testRoot)
	if err != nil {
		t.Fatalf("load fixtures: %v", err)
	}
	posts := export.Posts

	photo := func(name string) content.Attachment {
		return content.Attachment{Type: "photo", File: name}
	}
	inline := func(atts ...content.Attachment) content.Post {
		return content.Post{ID: 100, Date: 1400000000, Dir: "posts/000100", Attachments: atts}
	}
	// posts/000005 holds an exported article with one image
	art := content.Attachment{Type: "article", File: "article_0.html", Title: "Тестовая статья"}
	withArticle := content.Post{ID: 5, Date: 1400000000, Dir: "posts/000005", Attachments: []content.Attachment{art}}
	repostArticle := content.Post{ID: 5, Date: 1400000000, Dir: "posts/000005", IsRepost: true,
		Repost: &content.Repost{Attachments: []content.Attachment{art}}}
	articleMD := "# 📰 Тестовая статья\n\n" +
		`Первый абзац: «кавычки» и snake\_case\.` + "\n\n" +
		"![](tg://photo?id=article_0_img_0)\n\n" +
		"Строка до переноса\n" + `строка после\.` + "\n\n" +
		`В конце\. **Это важно**`

	tests := []struct {
		name      string
		post      content.Post
		text      string
		wantErr   bool
		wantKind  Kind
		wantFiles []string    // file names relative to the post dir
		wantText  string      // expected message text; empty means postCaption(post, text)
		wantIDs   []string    // rich media ids; nil means not checked
		wantTypes []MediaType // file types passed to telegram; nil means not checked

		repostText   string   // text of the reposted original
		wantContains []string // substrings of the text; when set, the exact text is not checked
	}{
		{
			name:      "fixture 1: photo with text",
			post:      posts[0],
			text:      "Первый пост",
			wantKind:  KindPhoto,
			wantFiles: []string{"photo_0.jpg"},
		},
		{
			name:      "fixture 2: photo with an event",
			post:      posts[1],
			wantText:  postCaption(posts[1], "Сообщество обновило фотографию на странице", time.UTC),
			wantKind:  KindPhoto,
			wantFiles: []string{"photo_0.jpg"},
		},
		{
			// repost layout is still changing, so only its parts are checked
			name:       "fixture 3: repost of a group",
			post:       posts[2],
			text:       "Свой текст репоста",
			repostText: "Текст оригинала",
			wantKind:   KindRich,
			wantFiles:  []string{"photo_0.jpg", "photo_1.jpg", "podcast_0.mp3"},
			wantIDs:    []string{"m0", "m100", "m101"},
			wantTypes:  []MediaType{MediaPhoto, MediaPhoto, MediaAudio},
			wantContains: []string{
				"![](tg://photo?id=m0)\n\n",
				"\n![](tg://photo?id=m100)\n\n",
				"\n![](tg://audio?id=m101)\n\n",
				"Some Group",
				"Текст оригинала",
				"https://example.com/news", // repost link attachment
				"Свой текст репоста",
			},
		},
		{
			// poll and link have no file: they must become text, not rich media
			// poll becomes text lines; the link has no title, so no card
			name:      "fixture 4: audio + poll + link",
			post:      posts[3],
			text:      "Кошки или собаки?",
			wantKind:  KindAudio,
			wantFiles: []string{"audio_0.mp3"},
			wantText: postCaption(posts[3], "Кошки или собаки?\n\n"+
				"📊 Кошки или собаки? (100 проголосовало)\n"+
				"▮▮▮▮▮ 29% | Кошки\n"+
				"▮▮▮▮▮▮▮▮▮▮▮▮▮▮ 71% | Собаки", time.UTC),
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
			name:     "text up to 4096 fits a text message",
			post:     inline(),
			text:     strings.Repeat("а", 3000),
			wantKind: KindText,
		},
		{
			name:      "ten photos still fit an album",
			post:      inline(photo("1"), photo("2"), photo("3"), photo("4"), photo("5"), photo("6"), photo("7"), photo("8"), photo("9"), photo("10")),
			wantKind:  KindAlbum,
			wantFiles: []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10"},
		},

		// rich messages: media links on top in attachment order, then escaped caption
		{
			name:      "rich: photo with caption over 1024",
			post:      inline(photo("photo_0.jpg")),
			text:      strings.Repeat("а", 2000),
			wantKind:  KindRich,
			wantFiles: []string{"photo_0.jpg"},
			wantIDs:   []string{"m0"},
			wantText:  "![](tg://photo?id=m0)\n\n" + wantRich(strings.Repeat("а", 2000)),
		},
		{
			name:     "rich: text over 4096 without attachments",
			post:     inline(),
			text:     strings.Repeat("а", 5000),
			wantKind: KindRich,
			wantText: wantRich(strings.Repeat("а", 5000)),
		},
		{
			// video + docx, doc must become tg://document
			name:      "rich: video and document",
			post:      inline(content.Attachment{Type: "video", File: "video_0.mp4"}, content.Attachment{Type: "doc", File: "doc_1.docx"}),
			text:      "Hi",
			wantKind:  KindRich,
			wantFiles: []string{"video_0.mp4", "doc_1.docx"},
			wantIDs:   []string{"m0", "m1"},
			wantTypes: []MediaType{MediaVideo, MediaDocument},
			wantText:  "![](tg://video?id=m0)\n\n![](tg://document?id=m1)\n\n" + wantRich("Hi"),
		},
		{
			name:      "rich: photo and podcast, podcast is tg://audio",
			post:      inline(photo("photo_0.jpg"), content.Attachment{Type: "podcast", File: "podcast_1.mp3"}),
			wantKind:  KindRich,
			wantFiles: []string{"photo_0.jpg", "podcast_1.mp3"},
			wantIDs:   []string{"m0", "m1"},
			wantText:  "![](tg://photo?id=m0)\n\n![](tg://audio?id=m1)\n\n" + wantRich(""),
		},
		{
			// gif documents are rejected inside rich, so the animation goes as a video
			name:      "rich: animation next to photo is sent as video",
			post:      inline(photo("photo_0.jpg"), content.Attachment{Type: "doc", File: "doc_1.mp4", Animation: true}),
			wantKind:  KindRich,
			wantFiles: []string{"photo_0.jpg", "doc_1.mp4"},
			wantIDs:   []string{"m0", "m1"},
			wantTypes: []MediaType{MediaPhoto, MediaVideo},
			wantText:  "![](tg://photo?id=m0)\n\n![](tg://video?id=m1)\n\n" + wantRich(""),
		},
		{
			name:      "rich: markdown characters in text are escaped",
			post:      inline(photo("photo_0.jpg"), content.Attachment{Type: "audio", File: "audio_1.mp3"}),
			text:      "2*2 = 4, snake_case",
			wantKind:  KindRich,
			wantFiles: []string{"photo_0.jpg", "audio_1.mp3"},
			wantIDs:   []string{"m0", "m1"},
			wantText:  "![](tg://photo?id=m0)\n\n![](tg://audio?id=m1)\n\n" + wantRich(`2\*2 \= 4, snake\_case`),
		},
		{
			name:      "rich: alias becomes clickable title, plain text gets text and url",
			post:      inline(photo("photo_0.jpg"), content.Attachment{Type: "audio", File: "audio_1.mp3"}),
			text:      "жми [#alias|сюда|https://e.com/a_b]",
			wantKind:  KindRich,
			wantFiles: []string{"photo_0.jpg", "audio_1.mp3"},
			wantText:  "![](tg://photo?id=m0)\n\n![](tg://audio?id=m1)\n\n" + wantRich("жми [сюда](https://e.com/a_b)"),
		},
		{
			name:      "plain: alias as text and url",
			post:      inline(photo("photo_0.jpg")),
			text:      "жми [#alias|сюда|https://e.com/a_b]",
			wantKind:  KindPhoto,
			wantFiles: []string{"photo_0.jpg"},
			wantText:  postCaption(inline(), "жми сюда https://e.com/a_b", time.UTC),
		},
		{
			name:      "rich: eleven photos",
			post:      inline(photo("1"), photo("2"), photo("3"), photo("4"), photo("5"), photo("6"), photo("7"), photo("8"), photo("9"), photo("10"), photo("11")),
			wantKind:  KindRich,
			wantFiles: []string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11"},
			wantIDs:   []string{"m0", "m1", "m2", "m3", "m4", "m5", "m6", "m7", "m8", "m9", "m10"},
			wantText: "![](tg://photo?id=m0)\n\n![](tg://photo?id=m1)\n\n![](tg://photo?id=m2)\n\n![](tg://photo?id=m3)\n\n" +
				"![](tg://photo?id=m4)\n\n![](tg://photo?id=m5)\n\n![](tg://photo?id=m6)\n\n![](tg://photo?id=m7)\n\n" +
				"![](tg://photo?id=m8)\n\n![](tg://photo?id=m9)\n\n![](tg://photo?id=m10)\n\n" + wantRich(""),
		},
		{
			// single attachment too: a long caption turns it into rich with telegram type names
			name:      "rich: single document with caption over 1024",
			post:      inline(content.Attachment{Type: "doc", File: "doc_0.pdf"}),
			text:      strings.Repeat("а", 2000),
			wantKind:  KindRich,
			wantFiles: []string{"doc_0.pdf"},
			wantIDs:   []string{"m0"},
			wantTypes: []MediaType{MediaDocument},
			wantText:  "![](tg://document?id=m0)\n\n" + wantRich(strings.Repeat("а", 2000)),
		},
		{
			name:      "article: rich, after the post text",
			post:      withArticle,
			text:      "Смотри статью",
			wantKind:  KindRich,
			wantFiles: []string{"article_0_img_0.jpg"},
			wantIDs:   []string{"article_0_img_0"},
			wantTypes: []MediaType{MediaPhoto},
			wantText:  wantRich("Смотри статью\n\n" + articleMD),
		},
		{
			name:      "article without post text",
			post:      withArticle,
			wantKind:  KindRich,
			wantFiles: []string{"article_0_img_0.jpg"},
			wantText:  wantRich(articleMD),
		},
		{
			name: "article file missing: error",
			post: content.Post{ID: 5, Dir: "posts/000005", Attachments: []content.Attachment{
				{Type: "article", File: "article_9.html"},
			}},
			wantErr: true,
		},
		{
			name:       "repost article goes after the quote",
			post:       repostArticle,
			repostText: "Текст оригинала",
			wantKind:   KindRich,
			wantFiles:  []string{"article_0_img_0.jpg"},
			wantContains: []string{
				"<blockquote>Текст оригинала</blockquote>\n\n# 📰 Тестовая статья\n\n",
				"\n\n![](tg://photo?id=article_0_img_0)\n\n",
				"Строка до переноса\\\n" + `строка после\.`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg, err := testRenderer(testRoot).PlanPost(tt.post, tt.text, []string{tt.repostText})

			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got message of kind %v", msg.Kind)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if msg.Kind != tt.wantKind {
				t.Errorf("kind = %v, want %v", msg.Kind, tt.wantKind)
			}
			if tt.wantContains != nil {
				for _, sub := range tt.wantContains {
					if !strings.Contains(msg.Text, sub) {
						t.Errorf("text does not contain %q\ntext: %q", sub, msg.Text)
					}
				}
			} else {
				wantText := tt.wantText
				if wantText == "" {
					wantText = postCaption(tt.post, tt.text, time.UTC)
				}
				if msg.Text != wantText {
					t.Errorf("text = %q, want %q", msg.Text, wantText)
				}
			}

			if len(msg.Files) != len(tt.wantFiles) {
				t.Fatalf("got %d files, want %d", len(msg.Files), len(tt.wantFiles))
			}
			for i, f := range msg.Files {
				want := filepath.Join(testRoot, tt.post.Dir, tt.wantFiles[i])
				if f.Path != want {
					t.Errorf("file %d path = %q, want %q", i, f.Path, want)
				}
				if tt.wantIDs != nil && f.ID != tt.wantIDs[i] {
					t.Errorf("file %d id = %q, want %q", i, f.ID, tt.wantIDs[i])
				}
				if tt.wantTypes != nil && f.Type != tt.wantTypes[i] {
					t.Errorf("file %d type = %q, want %q", i, f.Type, tt.wantTypes[i])
				}
			}
		})
	}
}

// wantRich is the caption of the inline test post as it appears in rich markdown,
// with hard line breaks.
func wantRich(text string) string {
	p := content.Post{Date: 1400000000}
	return richCaption(p, hardBreaks(text), time.UTC)
}

func TestHardBreaks(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"single line", "a", "a"},
		{"single newline", "a\nb", "a\\\nb"},
		{"trailing newline", "a\n", "a\n"},
		{"blank line becomes an empty line", "a\n\nb", "a\n\n\\\nb"},
		{"several blank lines are one", "a\n\n\nb", "a\n\n\n\\\nb"},
		{"lines and paragraph", "a\nb\n\nc\nd", "a\\\nb\n\n\\\nc\\\nd"},
		{"media link untouched", "a\n\n![](tg://video?id=m0)\n\nb", "a\n\n![](tg://video?id=m0)\n\nb"},
		{"no break glued to media link", "a\n![](tg://photo?id=m0)\nb", "a\n![](tg://photo?id=m0)\nb"},
		{"space-only line is blank", "a \n \nb", "a\n\n\\\nb"},
		{"tab-only line is blank", "a\n\t\nb", "a\n\n\\\nb"},
		{"no empty line around a heading", "a\n\n# h\n\nb", "a\n\n# h\n\nb"},
		{"no empty line around a rule and a quote", "a\n\n---\n\n<blockquote>q</blockquote>\n\nb", "a\n\n---\n\n<blockquote>q</blockquote>\n\nb"},
		{"autolink is text", "a\n\n<https://e.com>", "a\n\n\\\n<https://e.com>"},
		{"escaped heading is text", "a\n\n\\# b", "a\n\n\\\n\\# b"},
		{"trailing spaces trimmed", "a  \nb", "a\\\nb"}, // two spaces are a hard break in markdown too
		{"leading spaces kept", "a\n  b", "a\\\n  b"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hardBreaks(tt.in); got != tt.want {
				t.Errorf("hardBreaks(%q)\n got  %q\n want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestHTMLQuote(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"single line", "hello", "<blockquote>hello</blockquote>"},
		{"newlines become br", "a\nb\n\nc", "<blockquote>a<br>b<br><br>c</blockquote>"},
		{"trailing newline trimmed", "a\n", "<blockquote>a</blockquote>"},
		{"no text, no quote", " \n", ""},
		{"html escaped", `5 < 6 & "x"`, "<blockquote>5 &lt; 6 &amp; &#34;x&#34;</blockquote>"},
		{"markdown chars kept as is", "snake_case *x*", "<blockquote>snake_case *x*</blockquote>"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := htmlQuote(tt.in); got != tt.want {
				t.Errorf("htmlQuote(%q)\n got  %q\n want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestRichCaption(t *testing.T) {
	p := content.Post{Date: 1400000000, Likes: 1}
	stats := "2014-05-13 16:53 · ❤️ 1 · 📢 0 · 💬 0"
	tests := []struct {
		name string
		in   string
		want string
	}{
		{"empty text: only stats", "", stats},
		{"newlines only: only stats", "\n\n", stats},
		{"empty line via lone hard break", "текст", "текст\n\n\\\n" + stats},
		{"trailing newlines dropped", "текст\n\n", "текст\n\n\\\n" + stats},
		{"after a divider", "x\n\n---\n\n", "x\n\n---\n\n\\\n" + stats},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := richCaption(p, tt.in, time.UTC); got != tt.want {
				t.Errorf("richCaption(%q)\n got  %q\n want %q", tt.in, got, tt.want)
			}
		})
	}
}

// The export marks an article image that VK did not give.
func TestArticleLostImage(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "article_0.html"), `<h1>Статья</h1><p>до</p><figure><img src="article_0_img_missing.jpg"/></figure><p>после</p>`)
	b, err := articleBlock(dir, content.Attachment{Type: "article", File: "article_0.html"}, "")
	if err != nil {
		t.Fatalf("articleBlock: %v", err)
	}
	if len(b.files) != 0 {
		t.Errorf("files = %v, want none", b.files)
	}
	checkOrder(t, b.text, "до", `\[deleted photo\]`, "после")
}

func TestArticleList(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "article_0.html"), `<h1>Статья</h1><p>до</p><ul><li>раз</li><li>два</li></ul><p>после</p>`)
	b, err := articleBlock(dir, content.Attachment{Type: "article", File: "article_0.html"}, "")
	if err != nil {
		t.Fatalf("articleBlock: %v", err)
	}
	want := "# 📰 Статья\n\nдо\n\n\\\n• раз\\\n• два\n\n\\\nпосле"
	if got := hardBreaks(b.text); got != want {
		t.Errorf("article\n got  %q\n want %q", got, want)
	}
}
