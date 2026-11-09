package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/cblpok-git/content_manager/internal/content"
)

type Config struct {
	TelegramToken  string
	TelegramChatID int64
	DatabaseURL    string
	ContentRoot    string
}

func Load() (Config, error) {
	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	if token == "" {
		return Config{}, errors.New("TELEGRAM_BOT_TOKEN is not set")
	}

	contentRoot := os.Getenv("CONTENT_ROOT")
	if contentRoot == "" {
		contentRoot = content.DefaultRoot
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is not set")
	}

	chatID, err := strconv.ParseInt(os.Getenv("TELEGRAM_CHAT_ID"), 10, 64)
	if err != nil {
		return Config{}, fmt.Errorf("parse TELEGRAM_CHAT_ID: %w", err)
	}

	conf := Config{
		TelegramToken:  token,
		TelegramChatID: chatID,
		DatabaseURL:    databaseURL,
		ContentRoot:    contentRoot,
	}

	return conf, nil
}
