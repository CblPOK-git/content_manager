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
	"github.com/cblpok-git/content_manager/internal/render"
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

	cli, err := telegram.New(ctx, conf.TelegramToken, conf.TelegramChatID)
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

	manifest, err := content.Load("content/")
	if err != nil {
		return fmt.Errorf("load content: %w", err)
	}

	// for i, p := range manifest.Posts {
	// 	fmt.Printf("Post %d: %+v\n\n", i, p)
	// }
	//24, 6, 58 video
	Nr := 7
	p := manifest.Posts[Nr]
	missing := content.MissingFiles("content/", p)
	if missing != nil {
		return fmt.Errorf("missing media in post %d: %w", Nr, err)
	}

	text, _, err := content.ReadTexts("content/", p)
	if err != nil {
		return fmt.Errorf("read post text: %w", err)
	}

	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return fmt.Errorf("time load location: %w", err)
	}

	plan, err := render.Plan("content/", p, text, "", loc)
	if err != nil {
		return fmt.Errorf("render plan failed for post %d: %w", Nr, err)
	}

	if len(plan) == 1 {
		msgID, err := cli.Send(sendCtx, plan[0])
		err = s.SaveSentMessage(ctx, conf.TelegramChatID, msgID, plan[0].Text)
		if err != nil {
			return fmt.Errorf("save sent message: %w", err)
		}
		logger.Info("message sent", "msg_id", msgID)
	} else {
		return fmt.Errorf("reposts are not supported yet")
	}

	return nil
}
