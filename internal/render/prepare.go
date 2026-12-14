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

// PrepareComment checks the comment files and renders the message.
func PrepareComment(root string, c content.Comment, groups map[int64]content.Group, loc *time.Location) (Message, error) {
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
