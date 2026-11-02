package storage

import (
	"context"
	"fmt"

	"github.com/cblpok-git/content_manager/internal/storage/db"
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

func (s *Storage) SaveSentMessage(ctx context.Context, chatID int64, messageID int, body string) error {
	err := s.q.InsertSentMessage(ctx, db.InsertSentMessageParams{
		ChatID:    chatID,
		MessageID: int64(messageID),
		Body:      body,
	})
	if err != nil {
		return fmt.Errorf("insert sent message: %w", err)
	}

	return nil
}
