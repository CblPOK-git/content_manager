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
		logger.Error("tg piblication failed", "err", err)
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

	p, err := pickPost(posts, *nr, *id)
	if err != nil {
		return err
	}
	missing := content.MissingFiles(conf.ContentRoot, p)
	if missing != nil {
		return fmt.Errorf("post %d: missing files: %v", p.ID, missing)
	}

	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return fmt.Errorf("time load location: %w", err)
	}

	plan, err := render.Prepare(conf.ContentRoot, p, loc)

	msgID, err := cli.Send(sendCtx, plan)
	if err != nil {
		return fmt.Errorf("send message: %w", err)
	}
	logger.Info("message sent", "msg_id", msgID)

	return nil
}

// pickPost finds a post by VK id when id is set, otherwise by index in the manifest.
func pickPost(posts []content.Post, nr int, id int64) (content.Post, error) {
	if id != 0 {
		for _, p := range posts {
			if p.ID == id {
				return p, nil
			}
		}
		return content.Post{}, fmt.Errorf("post with id %d not found", id)
	}
	if nr < 0 || nr >= len(posts) {
		return content.Post{}, fmt.Errorf("post index %d out of range [0, %d)", nr, len(posts))
	}
	return posts[nr], nil
}
