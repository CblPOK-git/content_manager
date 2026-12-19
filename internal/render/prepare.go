package render

import (
	"fmt"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
)

// PreparePost checks the post files, reads its texts and renders the message.
func PreparePost(root string, p content.Post, loc *time.Location) (Message, error) {
	missing := content.MissingPostFiles(root, p)
	if missing != nil {
		return Message{}, fmt.Errorf("post %d: missing files: %v", p.ID, missing)
	}

	text, repostText, err := content.ReadTexts(root, p)
	if err != nil {
		return Message{}, fmt.Errorf("read post text: %w", err)
	}

	plan, err := PlanPost(root, p, text, repostText, loc)
	if err != nil {
		return Message{}, fmt.Errorf("render plan failed: %w", err)
	}

	return plan, nil
}

// prepareComment checks the comment files and renders the message.
func prepareComment(root string, c content.Comment, groups map[int64]content.Group, loc *time.Location) (Message, error) {
	missing := content.MissingCommentFiles(root, c)
	if missing != nil {
		return Message{}, fmt.Errorf("comment %d: missing files: %v", c.ID, missing)
	}

	plan, err := PlanComment(root, c, groups, loc)
	if err != nil {
		return Message{}, fmt.Errorf("render plan failed: %w", err)
	}

	return plan, nil
}

// PrepareComments checks the files of every comment and renders them, in the
// same order. One bad comment fails them all.
func PrepareComments(root string, cs []content.Comment, groups map[int64]content.Group, loc *time.Location) ([]Message, error) {
	var res []Message
	for _, c := range cs {
		m, err := prepareComment(root, c, groups, loc)
		if err != nil {
			return nil, err
		}
		res = append(res, m)
	}
	return res, nil
}
