package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/cblpok-git/content_manager/internal/storage/db"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Storage struct {
	pool *pgxpool.Pool
	q    *db.Queries
}

func New(ctx context.Context, databaseURL string) (*Storage, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("create pgxpool: %w", err)
	}

	err = pool.Ping(ctx)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping pgxpool: %w", err)
	}

	return &Storage{pool: pool, q: db.New(pool)}, nil
}

func (s *Storage) Close() {
	s.pool.Close()
}

// ErrAlreadyTaken means the post already has a row in this chat.
var ErrAlreadyTaken = errors.New("post already taken")

func (s *Storage) StartPost(ctx context.Context, postID, chatID int64) error {
	err := s.q.StartPost(ctx, db.StartPostParams{
		SourcePostID: postID,
		ChatID:       chatID,
	})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return fmt.Errorf("start post %d in chat %d: %w", postID, chatID, ErrAlreadyTaken)
		}
		return fmt.Errorf("start post: %w", err)
	}
	return nil
}

func (s *Storage) MarkSent(ctx context.Context, postID, chatID int64, messageID int) error {
	n, err := s.q.MessageSent(ctx, db.MessageSentParams{
		MessageID:    pgtype.Int8{Int64: int64(messageID), Valid: true},
		SourcePostID: postID,
		ChatID:       chatID,
	})

	if err != nil {
		return fmt.Errorf("mark sent post: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("mark sent post %d in chat %d: no post in sending state", postID, chatID)
	}
	return nil
}

func (s *Storage) MarkFailed(ctx context.Context, postID, chatID int64, reason error) error {
	n, err := s.q.MessageFailed(ctx, db.MessageFailedParams{
		Error:        pgtype.Text{String: reason.Error(), Valid: true},
		SourcePostID: postID,
		ChatID:       chatID,
	})

	if err != nil {
		return fmt.Errorf("mark failed post: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("mark failed post %d in chat %d: no post in sending state", postID, chatID)
	}
	return nil
}

func (s *Storage) TakenPostIDs(ctx context.Context, chatID int64) (map[int64]bool, error) {
	touched, err := s.q.TouchedPostIDs(ctx, chatID)

	if err != nil {
		return nil, fmt.Errorf("touched post IDs: %w", err)
	}

	res := make(map[int64]bool, len(touched))

	for _, t := range touched {
		res[t] = true
	}

	return res, nil
}

func (s *Storage) FailInterrupted(ctx context.Context, chatID int64) (int64, error) {
	n, err := s.q.InterruptedWhileSending(ctx, chatID)
	if err != nil {
		return 0, fmt.Errorf("mark interrupted sending: %w", err)
	}

	return n, nil
}
