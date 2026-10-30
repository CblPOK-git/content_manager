package telegram

import (
	"context"
	"fmt"

	"github.com/go-telegram/bot"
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
