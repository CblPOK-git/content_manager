package publisher

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/cblpok-git/content_manager/internal/content"
	"github.com/cblpok-git/content_manager/internal/render"
	"github.com/cblpok-git/content_manager/internal/telegram"
)

type Store interface {
	TakenPostIDs(ctx context.Context, chatID int64) (map[int64]bool, error)
	StartPost(ctx context.Context, postID, chatID int64) error
	MarkSent(ctx context.Context, postID, chatID int64, messageID int) error
	MarkFailed(ctx context.Context, postID, chatID int64, reason error) error
}

type Sender interface {
	Send(ctx context.Context, m render.Message) (int, error)
}

// Poster publishes posts to the channel.
type Poster struct {
	store  Store
	sender Sender
	chatID int64
	root   string // content root
	loc    *time.Location
}

func NewPoster(s Store, sender Sender, chatID int64, root string, loc *time.Location) *Poster {
	return &Poster{store: s, sender: sender, chatID: chatID, root: root, loc: loc}
}

// PublishNext publishes the next post; ok is false when there is nothing to publish now.
func (publ *Poster) PublishNext(ctx context.Context, posts []content.Post) (postID int64, ok bool, err error) {
	taken, err := publ.store.TakenPostIDs(ctx, publ.chatID)
	if err != nil {
		return 0, false, fmt.Errorf("call taken post IDs: %w", err)
	}

	post, found := NextPost(posts, taken)
	if !found {
		return 0, false, nil
	}
	postID = post.ID
	err = publ.store.StartPost(ctx, postID, publ.chatID)
	if err != nil {
		return postID, true, fmt.Errorf("start post %d: %w", postID, err)
	}

	fail := func(err error) (int64, bool, error) {
		if markErr := publ.store.MarkFailed(ctx, postID, publ.chatID, err); markErr != nil {
			err = errors.Join(err, markErr)
		}
		return postID, true, err
	}

	plan, err := render.PreparePost(publ.root, post, publ.loc)
	if err != nil {
		return fail(err)
	}

	msgID, err := publ.sender.Send(ctx, plan)
	if err != nil {
		err = fmt.Errorf("send post %d: %w", postID, err)
		// Without a clear refusal the post may be in the channel: it stays in
		// sending, and the next run marks it unknown for a human to check.
		if !telegram.Refused(err) {
			return postID, true, err
		}
		return fail(err)
	}
	err = publ.store.MarkSent(ctx, postID, publ.chatID, msgID)
	if err != nil {
		return postID, true, fmt.Errorf("mark sent: %w", err)
	}

	return postID, true, nil
}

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
