package main

import (
	"context"
	"maps"

	"github.com/cblpok-git/content_manager/internal/publisher"
)

// memoryStore stands in for the database: a preview is never continued, so it
// remembers one post and only until the exit.
type memoryStore struct {
	copyID   int // 0: not caught yet
	comments map[int64]publisher.CommentState
}

func newMemoryStore() *memoryStore {
	return &memoryStore{comments: map[int64]publisher.CommentState{}}
}

func (s *memoryStore) DiscussionCopy(ctx context.Context, postID, chatID int64) (int, bool, error) {
	return s.copyID, s.copyID != 0, nil
}

func (s *memoryStore) SetDiscussionCopy(ctx context.Context, postID, chatID int64, messageID int) error {
	s.copyID = messageID
	return nil
}

func (s *memoryStore) CommentsOfPost(ctx context.Context, postID, chatID int64) (map[int64]publisher.CommentState, error) {
	return maps.Clone(s.comments), nil
}

func (s *memoryStore) StartComment(ctx context.Context, commentID, postID, chatID int64) error {
	s.comments[commentID] = publisher.CommentState{Status: publisher.StatusSending}
	return nil
}

func (s *memoryStore) MarkCommentSent(ctx context.Context, commentID, chatID int64, messageID int) error {
	s.comments[commentID] = publisher.CommentState{Status: publisher.StatusSent, MessageID: messageID}
	return nil
}

func (s *memoryStore) MarkCommentFailed(ctx context.Context, commentID, chatID int64, reason error) error {
	s.comments[commentID] = publisher.CommentState{Status: publisher.StatusFailed}
	return nil
}

func (s *memoryStore) SetCommentsFinished(ctx context.Context, postID, chatID int64) error {
	return nil
}
