package render

import (
	"fmt"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
)

// Renderer turns the posts and comments of an export into messages.
type Renderer struct {
	export *content.Export
	loc    *time.Location // of the dates
}

func NewRenderer(export *content.Export, loc *time.Location) *Renderer {
	return &Renderer{export: export, loc: loc}
}

// PreparePost checks the post files, reads its texts and renders the message.
func (r *Renderer) PreparePost(p content.Post) (Message, error) {
	missing := content.MissingPostFiles(r.export.Root, p)
	if missing != nil {
		return Message{}, fmt.Errorf("post %d: missing files: %v", p.ID, missing)
	}

	text, repostTexts, err := content.ReadTexts(r.export.Root, p)
	if err != nil {
		return Message{}, fmt.Errorf("post %d: %w", p.ID, err)
	}

	m, err := r.PlanPost(p, text, repostTexts)
	if err != nil {
		return Message{}, err
	}
	if err := checkLimits(m); err != nil {
		return Message{}, fmt.Errorf("post %d: %w", p.ID, err)
	}
	return m, nil
}

// prepareComment checks the comment files and renders the message.
func (r *Renderer) prepareComment(c content.Comment, postID int64) (Message, error) {
	missing := content.MissingCommentFiles(r.export.Root, c)
	if missing != nil {
		return Message{}, fmt.Errorf("comment %d: missing files: %v", c.ID, missing)
	}

	m, err := r.PlanComment(c, postID)
	if err != nil {
		return Message{}, err
	}
	if err := checkLimits(m); err != nil {
		return Message{}, fmt.Errorf("comment %d: %w", c.ID, err)
	}
	return m, nil
}

// PrepareComments checks the files of every comment of a post and renders them, in the
// same order. One bad comment fails them all.
func (r *Renderer) PrepareComments(cs []content.Comment, postID int64) ([]Message, error) {
	var res []Message
	for _, c := range cs {
		m, err := r.prepareComment(c, postID)
		if err != nil {
			return nil, err
		}
		res = append(res, m)
	}
	return res, nil
}

// formatDate is how posts and comments show their date.
func formatDate(unix int64, loc *time.Location) string {
	return time.Unix(unix, 0).In(loc).Format("2006-01-02 15:04")
}
