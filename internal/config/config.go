package config

import (
	"cmp"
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
	ModerationConfig       string // path to the file, see moderation.Config

	// The comments bot and its discussion group. Optional here: only the
	// commands that post comments need them, and they check it themselves.
	TelegramCommenterToken string
	TelegramCommentsChatID int64

	// The group of the moderators. Optional too.
	TelegramModeratorsChatID int64
}

func Load() (Config, error) {
	conf := Config{
		TelegramPublisherToken: os.Getenv("TELEGRAM_PUBLISHER_TOKEN"),
		TelegramCommenterToken: os.Getenv("TELEGRAM_COMMENTER_TOKEN"),
		DatabaseURL:            os.Getenv("DATABASE_URL"),
		ContentRoot:            cmp.Or(os.Getenv("CONTENT_ROOT"), content.DefaultRoot),
		ModerationConfig:       cmp.Or(os.Getenv("MODERATION_CONFIG"), "moderation_config.json"),
	}
	var err error
	if conf.TelegramChannelID, err = chatID("TELEGRAM_CHANNEL_ID"); err != nil {
		return Config{}, err
	}
	if conf.TelegramCommentsChatID, err = chatID("TELEGRAM_COMMENTS_CHAT_ID"); err != nil {
		return Config{}, err
	}
	if conf.TelegramModeratorsChatID, err = chatID("TELEGRAM_MODERATORS_CHAT_ID"); err != nil {
		return Config{}, err
	}

	switch {
	case conf.TelegramPublisherToken == "":
		return Config{}, errors.New("TELEGRAM_PUBLISHER_TOKEN is not set")
	case conf.TelegramChannelID == 0:
		return Config{}, errors.New("TELEGRAM_CHANNEL_ID is not set")
	case conf.DatabaseURL == "":
		return Config{}, errors.New("DATABASE_URL is not set")
	}
	return conf, nil
}

// chatID reads the id of a chat, 0 when the variable is not set.
func chatID(name string) (int64, error) {
	s := os.Getenv(name)
	if s == "" {
		return 0, nil
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("parse %s: %w", name, err)
	}
	return id, nil
}
