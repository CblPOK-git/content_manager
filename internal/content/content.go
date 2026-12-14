package content

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/cblpok-git/content_manager/internal/article"
)

const DefaultRoot = "content"

type Post struct {
	ID          int64        `json:"id"`
	Date        int64        `json:"date"`
	Views       *int64       `json:"views"`
	Likes       int64        `json:"likes"`
	Comments    int64        `json:"comments"`
	Reposts     int64        `json:"reposts"`
	Dir         string       `json:"dir"`
	IsRepost    bool         `json:"is_repost"`
	Repost      *Repost      `json:"repost"`
	Attachments []Attachment `json:"attachments"`
	IsAd        bool         `json:"is_ad"`
	Problems    []Problem    `json:"problems"`
	Event       *string      `json:"event"`
}

type Attachment struct {
	Type string `json:"type"`
	File string `json:"file"`

	// audio, podcast, doc, article, link
	Title       string `json:"title"`
	Artist      string `json:"artist"`
	Duration    int    `json:"duration"`
	URL         string `json:"url"`
	Description string `json:"description"`
	Animation   bool   `json:"animation"`

	// poll
	PollFields
}

type PollFields struct {
	Question string       `json:"question"`
	Votes    int          `json:"votes"`
	Answers  []PollAnswer `json:"answers"`
}

type PollAnswer struct {
	Text  string  `json:"text"`
	Votes int     `json:"votes"`
	Rate  float64 `json:"rate"`
}

type Repost struct {
	Date          int64        `json:"date"`
	From          *int64       `json:"from"`
	FromName      *string      `json:"from_name"`
	FromKind      string       `json:"from_kind"`
	Deleted       bool         `json:"deleted"`
	DeletedReason string       `json:"deleted_reason"`
	Attachments   []Attachment `json:"attachments"`
	Problems      []Problem    `json:"problems"`
}

type Problem struct {
	Type    string `json:"type"`
	Problem string `json:"problem"`
	Title   string `json:"title"`
	Artist  string `json:"artist"`
}

// LoadPosts reads manifest.json and returns the posts in its order.
func LoadPosts(root string) ([]Post, error) {
	data, err := os.ReadFile(filepath.Join(root, "manifest.json"))
	if err != nil {
		return nil, fmt.Errorf("read manifest: %w", err)
	}
	var file struct {
		Posts []Post `json:"posts"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("unmarshal manifest: %w", err)
	}
	return file.Posts, nil
}

// PickPost finds a post by VK id when id is set, otherwise by index in the manifest.
func PickPost(posts []Post, nr int, id int64) (Post, error) {
	if id != 0 {
		for _, p := range posts {
			if p.ID == id {
				return p, nil
			}
		}
		return Post{}, fmt.Errorf("post with id %d not found", id)
	}
	if nr < 0 || nr >= len(posts) {
		return Post{}, fmt.Errorf("post index %d out of range [0, %d)", nr, len(posts))
	}
	return posts[nr], nil
}

func readOptional(fname string) (string, error) {
	data, err := os.ReadFile(fname)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func ReadTexts(root string, p Post) (postText, repostText string, err error) {
	postText, err = readOptional(filepath.Join(root, p.Dir, "text.txt"))
	if err != nil {
		return "", "", fmt.Errorf("read post text: %w", err)
	}

	if p.IsRepost {
		repostText, err = readOptional(filepath.Join(root, p.Dir, "repost.txt"))
		if err != nil {
			return "", "", fmt.Errorf("read repost text: %w", err)
		}
	}

	// files end with a newline and VK texts often with spaces: trimmed, they
	// would stack up with the blank line before the stats
	return strings.TrimSpace(postText), strings.TrimSpace(repostText), nil
}

// MissingPostFiles returns attachment files listed in the manifest but absent from the post folder
func MissingPostFiles(root string, p Post) []string {
	attachments := append([]Attachment{}, p.Attachments...)
	if p.Repost != nil {
		attachments = append(attachments, p.Repost.Attachments...)
	}

	return missingFiles(filepath.Join(root, p.Dir), attachments)
}

// missingFiles returns the attachment files absent from dir, a post or comment folder.
func missingFiles(dir string, attachments []Attachment) []string {
	var missing []string

	for _, a := range attachments {
		if a.File == "" {
			continue
		}

		_, err := os.Stat(filepath.Join(dir, a.File))
		if err != nil {
			missing = append(missing, a.File+": not found")
			continue
		}
		if a.Type == "article" {
			missing = append(missing, missingArticleImages(dir, a.File)...)
		}
	}
	return missing
}

// missingArticleImages checks the images an article html refers to: they lie
// next to it and are not listed in the manifest.
func missingArticleImages(dir, file string) []string {
	f, err := os.Open(filepath.Join(dir, file))
	if err != nil {
		return []string{file + ": " + err.Error()}
	}
	defer f.Close()

	art, err := article.Parse(f)
	if err != nil {
		return []string{file + ": " + err.Error()}
	}

	var missing []string
	for _, b := range art.Blocks {
		if b.Kind != article.Image {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, b.Src)); err != nil {
			missing = append(missing, b.Src+": not found ("+file+")")
		}
	}
	return missing
}
