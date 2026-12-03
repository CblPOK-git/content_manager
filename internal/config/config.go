package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"

	"github.com/cblpok-git/content_manager/internal/content"
)

type Config struct {
	TelegramPublisherToken string
	TelegramChannelID      int64
	DatabaseURL            string
	ContentRoot            string

	// The comments bot and its discussion group. Optional here: only the
	// commands that post comments need them, and they check it themselves.
	TelegramCommenterToken string
	TelegramCommentsChatID int64
}

func Load() (Config, error) {
	token := os.Getenv("TELEGRAM_PUBLISHER_TOKEN")
	if token == "" {
		return Config{}, errors.New("TELEGRAM_PUBLISHER_TOKEN is not set")
	}

	contentRoot := os.Getenv("CONTENT_ROOT")
	if contentRoot == "" {
		contentRoot = content.DefaultRoot
	}

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is not set")
	}

	channelID, err := strconv.ParseInt(os.Getenv("TELEGRAM_CHANNEL_ID"), 10, 64)
	if err != nil {
		return Config{}, fmt.Errorf("parse TELEGRAM_CHANNEL_ID: %w", err)
	}

	var commentsChatID int64
	if s := os.Getenv("TELEGRAM_COMMENTS_CHAT_ID"); s != "" {
		commentsChatID, err = strconv.ParseInt(s, 10, 64)
		if err != nil {
			return Config{}, fmt.Errorf("parse TELEGRAM_COMMENTS_CHAT_ID: %w", err)
		}
	}

	conf := Config{
		TelegramPublisherToken: token,
		TelegramChannelID:      channelID,
		DatabaseURL:            databaseURL,
		ContentRoot:            contentRoot,
		TelegramCommenterToken: os.Getenv("TELEGRAM_COMMENTER_TOKEN"),
		TelegramCommentsChatID: commentsChatID,
	}

	return conf, nil
}
