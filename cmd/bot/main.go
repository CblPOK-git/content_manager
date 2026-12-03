package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/cblpok-git/content_manager/internal/config"
	"github.com/cblpok-git/content_manager/internal/content"
	"github.com/cblpok-git/content_manager/internal/dotenv"
	"github.com/cblpok-git/content_manager/internal/publisher"
	"github.com/cblpok-git/content_manager/internal/storage"
	"github.com/cblpok-git/content_manager/internal/telegram"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(logger); err != nil {
		logger.Error("bot failed", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	err := dotenv.Load(".env")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("load dotenv: %w", err)
	}

	conf, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cli, err := telegram.New(ctx, conf.TelegramPublisherToken, conf.TelegramChannelID)
	if err != nil {
		return fmt.Errorf("create tg client: %w", err)
	}

	s, err := storage.New(ctx, conf.DatabaseURL)
	if err != nil {
		return fmt.Errorf("create storage: %w", err)
	}
	defer s.Close()

	sendCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	manifest, err := content.Load(conf.ContentRoot)
	if err != nil {
		return fmt.Errorf("load content: %w", err)
	}

	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return fmt.Errorf("time load location: %w", err)
	}

	sender := telegram.NewRetrying(cli, 3, logger)

	publ := publisher.New(s, sender, conf.TelegramChannelID, conf.ContentRoot, loc)
	n, err := s.FailInterrupted(sendCtx, conf.TelegramChannelID)
	if err != nil {
		return fmt.Errorf("mark interrupted as failed: %w", err)
	}
	if n != 0 {
		logger.Warn("posts interrupted while sending, check the channel", "count", n)
	}
	postID, ok, err := publ.PublishNext(sendCtx, manifest.Posts)
	switch {
	case err != nil:
		logger.Error("publish failed", "post_id", postID, "err", err)
	case !ok:
		logger.Info("nothing to publish")
	default:
		logger.Info("post published", "post_id", postID)
	}

	return nil
}
