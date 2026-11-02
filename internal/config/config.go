package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	TelegramToken  string
	TelegramChatID int64
	DatabaseURL    string
}

func Load() (Config, error) {
	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	if token == "" {
		return Config{}, errors.New("TELEGRAM_BOT_TOKEN is not set")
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
	}

	return conf, nil
}
