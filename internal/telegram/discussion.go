package telegram

import (
	"context"
	"fmt"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// discussionCopy reports whether m is the group's automatic copy of the
// channel post channelMsgID, and returns the copy's id.
func discussionCopy(m *models.Message, commentsGroupID int64, channelMsgID int) (int, bool) {
	if m.Chat.ID == commentsGroupID && m.IsAutomaticForward && m.ForwardOrigin != nil && m.ForwardOrigin.MessageOriginChannel != nil && m.ForwardOrigin.MessageOriginChannel.MessageID == channelMsgID {
		return m.ID, true
	}
	return 0, false
}

func WaitDiscussionCopy(ctx context.Context, token string, discussionGroupID int64, channelMsgID int) (int, error) {
	found := make(chan int, 1)
	h := func(ctx context.Context, b *bot.Bot, update *models.Update) {
		if update.Message == nil {
			return // not a message: an edit, a reaction, ...
		}
		id, ok := discussionCopy(update.Message, discussionGroupID, channelMsgID)
		if ok {
			found <- id
		}
	}

	b, err := bot.New(token, bot.WithDefaultHandler(h))
	if err != nil {
		return 0, fmt.Errorf("create bot: %w", err)
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go b.Start(ctx)

	select {
	case id := <-found:
		return id, nil
	case <-ctx.Done():
		return 0, fmt.Errorf("wait for the copy of post %d: %w", channelMsgID, ctx.Err())
	}

}
