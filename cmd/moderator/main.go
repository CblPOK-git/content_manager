// Command moderator asks the moderators to label a post: it sends a card to their
// group and answers the buttons until it is stopped. There is no queue yet: the
// post is given by flags. Only one copy may run: Telegram gives the taps of a bot
// to one program.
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

	"github.com/cblpok-git/content_manager/internal/config"
	"github.com/cblpok-git/content_manager/internal/content"
	"github.com/cblpok-git/content_manager/internal/dotenv"
	"github.com/cblpok-git/content_manager/internal/moderation"
	"github.com/cblpok-git/content_manager/internal/storage"
	"github.com/cblpok-git/content_manager/internal/telegram"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(logger); err != nil {
		logger.Error("moderator failed", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	postID := flag.Int64("id", 0, "VK id of the post")
	msgID := flag.Int("msg", 0, "id of its message in the channel, the first one of an album")
	count := flag.Int("count", 1, "how many messages the post takes, more than 1 for an album")
	flag.Parse()
	if *postID <= 0 || *msgID <= 0 || *count < 1 {
		return errors.New("-id and -msg are required, -count must be positive")
	}

	err := dotenv.Load(".env")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("load dotenv: %w", err)
	}
	conf, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	rules, err := moderation.LoadConfig(conf.ModerationConfig)
	if err != nil {
		return err
	}

	if conf.TelegramModeratorsChatID == 0 {
		return errors.New("TELEGRAM_MODERATORS_CHAT_ID must not be empty")
	}
	export, err := content.Load(conf.ContentRoot)
	if err != nil {
		return fmt.Errorf("load export: %w", err)
	}
	if _, err := content.PickPost(export.Posts, 0, *postID); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store, err := storage.New(ctx, conf.DatabaseURL)
	if err != nil {
		return fmt.Errorf("open storage: %w", err)
	}
	defer store.Close()
	client, err := telegram.New(ctx, conf.TelegramPublisherToken, conf.TelegramModeratorsChatID)
	if err != nil {
		return fmt.Errorf("create client: %w", err)
	}
	card := moderation.Card{
		Post:   moderation.Post{SourceGroupID: export.SourceGroupID, ID: *postID},
		ChatID: conf.TelegramChannelID,
	}
	for i := range *count {
		card.MessageIDs = append(card.MessageIDs, *msgID+i)
	}

	service := moderation.NewService(store, rules)
	buttons, err := service.Buttons(ctx, card.Post)
	if err != nil {
		return err
	}
	if err := client.SendCard(ctx, card, buttons); err != nil {
		return err
	}
	logger.Info("card sent, waiting for taps; Ctrl+C to stop", "post_id", *postID)
	client.ServeCards(ctx, service, logger)
	return nil
}
