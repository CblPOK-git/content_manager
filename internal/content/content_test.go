package content

import (
	"path/filepath"
	"slices"
	"testing"
)

// Маленький экспорт в testdata/export:
//
//	1 — обычный пост: текст и фото, views: null
//	2 — event (смена авы): только фото, без текста
//	3 — репост группы: своё фото; у оригинала фото, подкаст, ссылка без файла и проблемное аудио
//	4 — аудио, опрос и ссылка; у опроса и ссылки файлов нет по природе
//	5 — реклама, репост удалённого поста от человека; фото в манифесте есть, а папки поста нет;
//	    mini_app без файла; проблемное видео
const testRoot = "testdata/export"

func TestLoadManifest(t *testing.T) {
	manifest, err := loadManifest(testRoot)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	posts := manifest.Posts
	if len(posts) != 5 {
		t.Fatalf("got %d posts, want 5", len(posts))
	}

	p1 := posts[0]
	if p1.ID != 1 || p1.Likes != 12 || p1.Dir != "posts/000001" {
		t.Errorf("post 1 basic fields: %+v", p1)
	}
	if p1.Views != nil {
		t.Errorf("post 1 views = %d, want nil", *p1.Views)
	}
	if p1.Repost != nil {
		t.Errorf("post 1 repost = %+v, want nil", p1.Repost)
	}
	if p1.Event != nil {
		t.Errorf("post 1 event = %q, want nil", *p1.Event)
	}

	p2 := posts[1]
	if p2.Event == nil || *p2.Event != "обновило фотографию на странице" {
		t.Errorf("post 2 event = %v, want avatar change", p2.Event)
	}

	p3 := posts[2]
	if p3.Views == nil || *p3.Views != 500 {
		t.Errorf("post 3 views = %v, want 500", p3.Views)
	}
	if p3.Repost == nil {
		t.Fatal("post 3 repost is nil")
	}
	if p3.Repost.FromName == nil || *p3.Repost.FromName != "Some Group" {
		t.Errorf("post 3 repost from_name = %v, want Some Group", p3.Repost.FromName)
	}
	if got := attachmentTypes(p3.Repost.Attachments); !slices.Equal(got, []string{"photo", "podcast", "link"}) {
		t.Errorf("post 3 repost attachment types = %q", got)
	}
	podcast := p3.Repost.Attachments[1]
	if podcast.File != "podcast_0.mp3" || podcast.Artist != "Some Podcast" || podcast.Duration != 3600 {
		t.Errorf("post 3 podcast = %+v", podcast)
	}
	link := p3.Repost.Attachments[2]
	if link.URL != "https://example.com/news" || link.Description != "" {
		t.Errorf("post 3 link = %+v, want url and empty description from null", link)
	}
	if len(p3.Repost.Problems) != 1 || p3.Repost.Problems[0].Type != "audio" || p3.Repost.Problems[0].Problem != "failed" {
		t.Errorf("post 3 repost problems = %+v, want one failed audio", p3.Repost.Problems)
	}

	p4 := posts[3]
	if got := attachmentTypes(p4.Attachments); !slices.Equal(got, []string{"audio", "poll", "link"}) {
		t.Fatalf("post 4 attachment types = %q", got)
	}
	audio := p4.Attachments[0]
	if audio.Artist != "Some Artist" || audio.Title != "Some Song" || audio.Duration != 180 {
		t.Errorf("post 4 audio = %+v", audio)
	}
	poll := p4.Attachments[1]
	if poll.Question != "Кошки или собаки?" || poll.Votes != 100 || len(poll.Answers) != 2 {
		t.Errorf("post 4 poll = %+v", poll)
	} else if a := poll.Answers[1]; a.Text != "Собаки" || a.Votes != 71 || a.Rate != 71 {
		t.Errorf("post 4 poll answer 1 = %+v", a)
	}

	p5 := posts[4]
	if !p5.IsAd {
		t.Error("post 5 is_ad = false, want true")
	}
	if p5.Repost == nil || p5.Repost.From != nil || !p5.Repost.Deleted || p5.Repost.DeletedReason != "Пост удалён" {
		t.Errorf("post 5 repost = %+v, want deleted person repost with nil from", p5.Repost)
	}
	if len(p5.Problems) != 1 || p5.Problems[0].Problem != "unavailable" || p5.Problems[0].Title != "Видео недоступно" {
		t.Errorf("post 5 problems = %+v, want one unavailable video", p5.Problems)
	}
}

func attachmentTypes(as []Attachment) []string {
	var types []string
	for _, a := range as {
		types = append(types, a.Type)
	}
	return types
}

func TestLoadManifestNoSourceGroupID(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "manifest.json"), `{"posts": []}`)
	if _, err := loadManifest(root); err == nil {
		t.Error("a manifest without sourceGroupID: want error")
	}
}

func TestLoadManifestMissing(t *testing.T) {
	if _, err := loadManifest(t.TempDir()); err == nil {
		t.Fatal("expected error, got nil")
	}
}

func TestReadTexts(t *testing.T) {
	manifest, err := loadManifest(testRoot)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	posts := manifest.Posts

	// the fixture files end with "\n": edges are trimmed, they are not part of the text
	tests := []struct {
		name       string
		post       Post
		wantPost   string
		wantRepost []string
	}{
		{"own text only", posts[0], "Первый пост", nil},
		{"event without text", posts[1], "", nil},
		{"repost with both texts", posts[2], "Свой текст репоста", []string{"Текст оригинала"}},
		{"text with poll", posts[3], "Кошки или собаки?", nil},
		{"no post dir at all", posts[4], "", []string{""}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotPost, gotRepost, err := ReadTexts(testRoot, tt.post)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if gotPost != tt.wantPost {
				t.Errorf("post text = %q, want %q", gotPost, tt.wantPost)
			}
			if !slices.Equal(gotRepost, tt.wantRepost) {
				t.Errorf("repost text = %q, want %q", gotRepost, tt.wantRepost)
			}
		})
	}
}

func articlePost(file string) Post {
	return Post{Dir: "posts/000005", Attachments: []Attachment{{Type: "article", File: file}}}
}

func TestMissingPostFiles(t *testing.T) {
	manifest, err := loadManifest(testRoot)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	posts := manifest.Posts

	tests := []struct {
		name string
		post Post
		want []string
	}{
		{"all files present", posts[0], nil},
		{"event photo present", posts[1], nil},
		{"repost: own and original files present, link has no file", posts[2], nil},
		{"poll and link have no files", posts[3], nil},
		{"file listed but absent; mini_app has no file", posts[4], []string{"photo_0.jpg: not found"}},

		// posts/000005 holds articles that are not in the manifest; their images
		// are listed only in the html
		{"article with its image", articlePost("article_0.html"), nil},
		{"article images absent", articlePost("article_1.html"), []string{
			"article_1_img_0.jpg: not found (article_1.html)",
			"article_1_img_1.jpg: not found (article_1.html)",
		}},
		{"article html absent: images not checked", articlePost("article_9.html"), []string{"article_9.html: not found"}},
		{"article image outside the post dir", articlePost("article_2.html"), []string{
			`article_2.html: article image "../000001/photo_0.jpg": want a file name next to the article`,
		}},
		{"repost article images checked too", Post{Dir: "posts/000005", Repost: &Repost{
			Attachments: []Attachment{{Type: "article", File: "article_1.html"}},
		}}, []string{
			"article_1_img_0.jpg: not found (article_1.html)",
			"article_1_img_1.jpg: not found (article_1.html)",
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := MissingPostFiles(testRoot, tt.post)
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestPickPost(t *testing.T) {
	posts := []Post{{ID: 30}, {ID: 10}, {ID: 20}}
	tests := []struct {
		name    string
		nr      int
		id      int64
		want    int64
		wantErr bool
	}{
		{"first by default", 0, 0, 30, false},
		{"by index", 2, 0, 20, false},
		{"by id", 0, 10, 10, false},
		{"id wins over index", 2, 10, 10, false},
		{"no such id", 0, 99, 0, true},
		{"index past the end", 3, 0, 0, true},
		{"negative index", -1, 0, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := PickPost(posts, tt.nr, tt.id)
			if (err != nil) != tt.wantErr || p.ID != tt.want {
				t.Errorf("PickPost = post %d, %v; want post %d, error %v", p.ID, err, tt.want, tt.wantErr)
			}
		})
	}
}
