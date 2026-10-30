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

func New(token string, chatID int64) (*Client, error) {
	b, err := bot.New(token)
	if err != nil {
		return nil, fmt.Errorf("create bot: %w", err)
	}

	client := Client{
		bot:    b,
		chatID: chatID,
	}

	return &client, nil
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
