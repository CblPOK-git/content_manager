// Command preview_tg publishes one post, with its comments or without, to see how
// it looks in Telegram. It writes nothing to the database.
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
	"slices"
	"syscall"
	"time"

	"github.com/cblpok-git/content_manager/internal/config"
	"github.com/cblpok-git/content_manager/internal/content"
	"github.com/cblpok-git/content_manager/internal/dotenv"
	"github.com/cblpok-git/content_manager/internal/publisher"
	"github.com/cblpok-git/content_manager/internal/render"
	"github.com/cblpok-git/content_manager/internal/telegram"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(logger); err != nil {
		logger.Error("preview failed", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	postNr := flag.Int("nr", 0, "index of the post in the manifest")
	postID := flag.Int64("id", 0, "VK id of the post; overrides -nr")
	commentID := flag.Int64("comment", 0, "VK id of a comment: send only this one, under the post; 0 sends all")
	noComments := flag.Bool("no-comments", false, "send only the post")
	flag.Parse()
	if *noComments && *commentID != 0 {
		return errors.New("-comment and -no-comments exclude each other")
	}

	err := dotenv.Load(".env")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("load dotenv: %w", err)
	}
	conf, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	export, err := content.Load(conf.ContentRoot)
	if err != nil {
		return fmt.Errorf("load export: %w", err)
	}
	post, err := content.PickPost(export.Posts, *postNr, *postID)
	if err != nil {
		return err
	}
	var comments []content.Comment
	if !*noComments {
		comments, err = pickComments(export.Comments[post.ID], *commentID)
		if err != nil {
			return fmt.Errorf("post %d: %w", post.ID, err)
		}
	}

	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return fmt.Errorf("time load location: %w", err)
	}
	renderer := render.NewRenderer(export, loc)
	msg, err := renderer.PreparePost(post)
	if err != nil {
		return fmt.Errorf("prepare post: %w", err)
	}
	// the commenter renders them again: here only to stop before the post goes out
	if _, err := renderer.PrepareComments(comments, post.ID); err != nil {
		return fmt.Errorf("prepare comments: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	poster, err := telegram.New(ctx, conf.TelegramPublisherToken, conf.TelegramChannelID)
	if err != nil {
		return fmt.Errorf("create publisher client: %w", err)
	}
	var commenter *publisher.Commenter
	if len(comments) > 0 {
		commenter, err = newCommenter(ctx, conf, renderer, logger)
		if err != nil {
			return err
		}
	}

	msgIDs, err := telegram.NewRetrying(poster, 3, logger).Send(ctx, msg)
	if err != nil {
		return fmt.Errorf("send post %d: %w", post.ID, err)
	}
	logger.Info("post sent", "post_id", post.ID, "kind", msg.Kind, "msg_ids", msgIDs)
	if commenter == nil {
		return nil
	}

	n, err := commenter.FinishPost(ctx, comments, post.ID, msgIDs[0])
	if err != nil {
		return fmt.Errorf("%d comments sent, then: %w", n, err)
	}
	logger.Info("comments sent", "post_id", post.ID, "comments_amount", n)
	return nil
}

// pickComments returns the comments in the order of sending: all of them, or
// the one with the given id when it is not 0.
func pickComments(all []content.Comment, id int64) ([]content.Comment, error) {
	cs := content.ThreadOrder(content.RestoreDeleted(all))
	if id == 0 {
		return cs, nil
	}
	i := slices.IndexFunc(cs, func(c content.Comment) bool { return c.ID == id })
	if i < 0 {
		return nil, fmt.Errorf("no comment %d", id)
	}
	return cs[i : i+1], nil
}

// newCommenter makes the commenter of cmd/bot, but with no database.
func newCommenter(ctx context.Context, conf config.Config, r *render.Renderer, logger *slog.Logger) (*publisher.Commenter, error) {
	if conf.TelegramCommenterToken == "" {
		return nil, errors.New("TELEGRAM_COMMENTER_TOKEN must not be empty")
	}
	if conf.TelegramCommentsChatID == 0 {
		return nil, errors.New("TELEGRAM_COMMENTS_CHAT_ID must not be empty")
	}
	cli, err := telegram.New(ctx, conf.TelegramCommenterToken, conf.TelegramCommentsChatID)
	if err != nil {
		return nil, fmt.Errorf("create commenter client: %w", err)
	}
	return publisher.NewCommenter(newMemoryStore(), cli, telegram.NewRetrying(cli, 3, logger), publisher.CommenterConfig{
		PostsChatID:    conf.TelegramChannelID,
		CommentsChatID: conf.TelegramCommentsChatID,
		Render:         r,
		Pause:          5 * time.Second,
	}), nil
}
