package main

import (
	"context"
	"errors"
	"flag"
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
	"github.com/cblpok-git/content_manager/internal/render"
	"github.com/cblpok-git/content_manager/internal/telegram"
)

// main loads post from archive and publishes in tg, no interactions with DB
func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(logger); err != nil {
		logger.Error("tg publication failed", "err", err)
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

	sendCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	posts, err := content.LoadPosts(conf.ContentRoot)
	if err != nil {
		return fmt.Errorf("load content: %w", err)
	}

	nr := flag.Int("nr", 0, "index of the post in the manifest")
	id := flag.Int64("id", 0, "VK id of the post; overrides -nr")
	flag.Parse()

	p, err := content.PickPost(posts, *nr, *id)
	if err != nil {
		return err
	}

	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return fmt.Errorf("time load location: %w", err)
	}

	plan, err := render.PreparePost(conf.ContentRoot, p, loc)
	if err != nil {
		return fmt.Errorf("prepare post: %w", err)
	}

	msgID, err := cli.Send(sendCtx, plan)
	if err != nil {
		return fmt.Errorf("send message: %w", err)
	}
	logger.Info("post sent", "post_id", p.ID, "kind", plan.Kind, "msg_id", msgID)

	return nil
}
