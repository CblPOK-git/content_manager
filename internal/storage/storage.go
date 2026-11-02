package storage

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Storage struct {
	pool *pgxpool.Pool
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

	return &Storage{pool: pool}, nil
}

func (s *Storage) Close() {
	s.pool.Close()
}

func (s *Storage) SaveSentMessage(ctx context.Context, chatID int64, messageID int, body string) error {
	_, err := s.pool.Exec(ctx,
		"INSERT INTO sent_messages (chat_id, message_id, body) VALUES ($1, $2, $3)",
		chatID, messageID, body)
	if err != nil {
		return fmt.Errorf("insert sent message: %w", err)
	}

	return nil
}
