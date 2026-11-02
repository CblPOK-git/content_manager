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
	"github.com/cblpok-git/content_manager/internal/dotenv"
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

	sendCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	msgBody := "write msgID to postgres"

	msgID, err := cli.SendText(sendCtx, msgBody)
	if err != nil {
		return fmt.Errorf("send tg text: %w", err)
	}

	err = s.SaveSentMessage(ctx, conf.TelegramChatID, msgID, msgBody)
	if err != nil {
		return fmt.Errorf("save sent message: %w", err)
	}

	logger.Info("message sent", "msg_id", msgID)

	return nil
}
