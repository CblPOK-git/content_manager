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
	"github.com/cblpok-git/content_manager/internal/render"
	"github.com/cblpok-git/content_manager/internal/telegram"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(logger); err != nil {
		logger.Error("post with comments failed", "err", err)
		os.Exit(1)
	}
}

// replyWithTimeout gives every comment its own time limit.
func replyWithTimeout(ctx context.Context, cli *telegram.Retrying, msg render.Message) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel() // runs after every comment
	return cli.Send(ctx, msg)
}

func run(logger *slog.Logger) error {
	postNr := flag.Int("nr", 0, "index of the post in the manifest")
	postID := flag.Int64("id", 0, "VK id of the post; overrides -nr")
	commentID := flag.Int64("comment", 0, "VK id of a comment: send only this one, under the post; 0 sends all")
	flag.Parse()

	err := dotenv.Load(".env")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("load dotenv: %w", err)
	}

	conf, err := config.Load()
	if err != nil {
		return fmt.Errorf("load config: %w", err)
	}

	if conf.TelegramCommenterToken == "" {
		return fmt.Errorf("TELEGRAM_COMMENTER_TOKEN must not be empty")
	}

	if conf.TelegramCommentsChatID == 0 {
		return fmt.Errorf("TELEGRAM_COMMENTS_CHAT_ID must not be empty")
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	sendCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	publisher, err := telegram.New(sendCtx, conf.TelegramPublisherToken, conf.TelegramChannelID)
	if err != nil {
		return fmt.Errorf("create publisher client: %w", err)
	}
	commenter, err := telegram.New(sendCtx, conf.TelegramCommenterToken, conf.TelegramCommentsChatID)
	if err != nil {
		return fmt.Errorf("create commenter client: %w", err)
	}

	retrying := telegram.NewRetrying(commenter, 3, logger)

	posts, err := content.LoadPosts(conf.ContentRoot)
	if err != nil {
		return fmt.Errorf("load content: %w", err)
	}

	p, err := content.PickPost(posts, *postNr, *postID)
	if err != nil {
		return err
	}

	// before sending: a broken comments.json must not leave a post without comments
	comments, err := content.LoadComments(conf.ContentRoot)
	if err != nil {
		return fmt.Errorf("load comments: %w", err)
	}

	toSend := content.ThreadOrder(content.RestoreDeleted(comments[p.ID]))
	if *commentID != 0 {
		i := slices.IndexFunc(toSend, func(c content.Comment) bool { return c.ID == *commentID })
		if i < 0 {
			return fmt.Errorf("no comment %d under post %d", *commentID, p.ID)
		}
		toSend = toSend[i : i+1]
	}

	groups, err := content.LoadGroups(conf.ContentRoot)
	if err != nil {
		return fmt.Errorf("load groups: %w", err)
	}

	loc, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		return fmt.Errorf("time load location: %w", err)
	}

	plan, err := render.PreparePost(conf.ContentRoot, p, loc)
	if err != nil {
		return fmt.Errorf("prepare render: %w", err)
	}
	postMsgID, err := publisher.Send(sendCtx, plan)
	if err != nil {
		return fmt.Errorf("send message: %w", err)
	}
	logger.Info("post sent", "post_id", p.ID, "kind", plan.Kind, "msg_id", postMsgID)

	discussionMsgID, err := telegram.WaitDiscussionCopy(sendCtx, conf.TelegramCommenterToken, conf.TelegramCommentsChatID, postMsgID)
	if err != nil {
		return fmt.Errorf("get discussion msgID: %w", err)
	}

	tgComments := map[int64]int{}

	for _, c := range toSend {
		msg, err := render.PrepareComment(conf.ContentRoot, c, groups, loc)
		if err != nil {
			return fmt.Errorf("render comment: %w", err)
		}

		msg.ReplyTo = replyTarget(c, tgComments, discussionMsgID)

		replyMsgID, err := replyWithTimeout(ctx, retrying, msg)
		if err != nil {
			return fmt.Errorf("send comment %d: %w", c.ID, err)
		}
		tgComments[c.ID] = replyMsgID
		logger.Info("comment sent", "comment_id", c.ID, "kind", msg.Kind, "msg_id", replyMsgID, "reply_to", msg.ReplyTo)
		err = telegram.SleepCtx(ctx, 5*time.Second)
		if err != nil {
			return fmt.Errorf("sleep between comments: %w", err)
		}
	}

	return nil
}

// replyTarget picks the Telegram message a comment answers: the comment it
// replies to, else the top of its thread, else the post itself.
func replyTarget(c content.Comment, sent map[int64]int, postCopy int) int {
	if c.ReplyTo != nil {
		if id, ok := sent[*c.ReplyTo]; ok {
			return id
		}
	}
	if c.Thread != nil {
		if id, ok := sent[*c.Thread]; ok {
			return id
		}
	}
	return postCopy
}
