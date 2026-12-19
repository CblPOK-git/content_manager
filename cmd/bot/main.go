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

	cliPoster, err := telegram.New(ctx, conf.TelegramPublisherToken, conf.TelegramChannelID)
	if err != nil {
		return fmt.Errorf("create tg client: %w", err)
	}

	s, err := storage.New(ctx, conf.DatabaseURL)
	if err != nil {
		return fmt.Errorf("create storage: %w", err)
	}
	defer s.Close()

	cliCommenter, err := telegram.New(ctx, conf.TelegramCommenterToken, conf.TelegramCommentsChatID)
	if err != nil {
		return fmt.Errorf("create commenter client: %w", err)
	}

	posts, err := content.LoadPosts(conf.ContentRoot)
	if err != nil {
		return fmt.Errorf("load content: %w", err)
	}
	groups, err := content.LoadGroups(conf.ContentRoot)
	if err != nil {
		return fmt.Errorf("load groups: %w", err)
	}
	comments, err := content.LoadComments(conf.ContentRoot)
	if err != nil {
		return fmt.Errorf("load comments: %w", err)
	}

	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return fmt.Errorf("time load location: %w", err)
	}

	poster := publisher.NewPoster(s, telegram.NewRetrying(cliPoster, 3, logger), conf.TelegramChannelID, conf.ContentRoot, loc)
	commenter := publisher.NewCommenter(s, cliCommenter, telegram.NewRetrying(cliCommenter, 3, logger), publisher.CommenterConfig{
		PostsChatID:    conf.TelegramChannelID,
		CommentsChatID: conf.TelegramCommentsChatID,
		Root:           conf.ContentRoot,
		Groups:         groups,
		Loc:            loc,
		Pause:          5 * time.Second,
	})

	return publisher.NewRunner(s, poster, commenter, logger).RunOnce(ctx, posts, comments)
}
