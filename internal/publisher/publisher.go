package publisher

import (
	"github.com/cblpok-git/content_manager/internal/content"
)

// NextPost returns the untaken non-ad post with the smallest id; ok is false when none is left
func NextPost(posts []content.Post, taken map[int64]bool) (content.Post, bool) {

	var result content.Post
	found := false

	for _, p := range posts {
		if !taken[p.ID] && !p.IsAd {
			if !found {
				found = true
				result = p
			} else {
				if result.ID > p.ID {
					result = p
				}
			}
		}
	}

	if found {
		return result, true
	}

	return content.Post{}, false
}
