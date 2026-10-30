package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/signal"

	"github.com/cblpok-git/content_manager/internal/config"
	"github.com/cblpok-git/content_manager/internal/dotenv"
	"github.com/cblpok-git/content_manager/internal/telegram"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run() error {
	err := dotenv.Load(".env")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("load dotenv: %w", err)
	}

	conf, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}
	cli, err := telegram.New(conf.TelegramToken, conf.TelegramChatID)
	if err != nil {
		return fmt.Errorf("create tg client: %w", err)
	}

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()

	msgID, err := cli.SendText(ctx, "Hello, World!")
	if err != nil {
		return fmt.Errorf("send tg text: %w", err)
	}

	fmt.Println("message sent, msgID:", msgID)

	return nil
}
