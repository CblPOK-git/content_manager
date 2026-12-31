package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/cblpok-git/content_manager/internal/moderation"
	"github.com/cblpok-git/content_manager/internal/storage/db"
	"github.com/jackc/pgx/v5"
)

// SetLabel changes the label of a post from one to another; an empty from is
// a post without a label. It reports false and changes nothing when the post
// has another label by now.
func (s *Storage) SetLabel(ctx context.Context, post moderation.Post, from, to string) (bool, error) {
	var n int64
	var err error
	if from == "" {
		n, err = s.q.AddLabel(ctx, db.AddLabelParams{
			SourceGroupID: post.SourceGroupID, SourcePostID: post.ID, Label: to,
		})
	} else {
		n, err = s.q.ChangeLabel(ctx, db.ChangeLabelParams{
			SourceGroupID: post.SourceGroupID, SourcePostID: post.ID, OldLabel: from, NewLabel: to,
		})
	}
	if err != nil {
		return false, fmt.Errorf("set label: %w", err)
	}
	return n > 0, nil
}

// PostLabel returns the label of a post, the zero Decision when it has none.
func (s *Storage) PostLabel(ctx context.Context, post moderation.Post) (moderation.Decision, error) {
	row, err := s.q.PostLabel(ctx, db.PostLabelParams{SourceGroupID: post.SourceGroupID, SourcePostID: post.ID})
	if errors.Is(err, pgx.ErrNoRows) {
		return moderation.Decision{}, nil
	}
	if err != nil {
		return moderation.Decision{}, fmt.Errorf("post label: %w", err)
	}
	return moderation.Decision{Label: row.Label, At: row.DecidedAt.Time}, nil
}
