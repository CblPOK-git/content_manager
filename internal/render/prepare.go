package render

import (
	"fmt"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
)

// Prepare checks the post files, reads its texts and renders the message.
func Prepare(root string, p content.Post, loc *time.Location) (Message, error) {
	missing := content.MissingFiles(root, p)
	if missing != nil {
		return Message{}, fmt.Errorf("post %d: missing files: %v", p.ID, missing)
	}

	text, repostText, err := content.ReadTexts(root, p)
	if err != nil {
		return Message{}, fmt.Errorf("read post text: %w", err)
	}

	plan, err := Plan(root, p, text, repostText, loc)
	if err != nil {
		return Message{}, fmt.Errorf("render plan failed: %w", err)
	}

	return plan, nil
}
