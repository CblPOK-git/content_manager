package telegram

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type Client struct {
	bot    *bot.Bot
	chatID int64
}

func New(ctx context.Context, token string, chatID int64) (*Client, error) {
	b, err := bot.New(token, bot.WithSkipGetMe())
	if err != nil {
		return nil, fmt.Errorf("create bot: %w", err)
	}

	if _, err := b.GetMe(ctx); err != nil {
		return nil, fmt.Errorf("get bot info: %w", err)
	}

	return &Client{bot: b, chatID: chatID}, nil
}

func (c *Client) SendText(ctx context.Context, text string) (int, error) {
	msg, err := c.bot.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: c.chatID,
		Text:   text,
	})
	if err != nil {
		return 0, fmt.Errorf("send message: %w", err)
	}
	return msg.ID, nil
}

func (c *Client) SendPhoto(ctx context.Context, path, caption string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("open photo: %w", err)
	}
	defer f.Close()

	msg, err := c.bot.SendPhoto(ctx, &bot.SendPhotoParams{
		ChatID:  c.chatID,
		Photo:   &models.InputFileUpload{Filename: filepath.Base(path), Data: f},
		Caption: caption,
	})
	if err != nil {
		return 0, fmt.Errorf("send photo: %w", err)
	}
	return msg.ID, nil
}
