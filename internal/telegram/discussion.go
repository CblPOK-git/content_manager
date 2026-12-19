package telegram

import (
	"context"
	"fmt"
	"time"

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

const copyTimeout = time.Minute

// WaitDiscussionCopy waits for the group's copy of a channel post and returns
// its id. The client's chat must be the discussion group.
func (c *Client) WaitDiscussionCopy(ctx context.Context, channelMsgID int) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, copyTimeout)
	defer cancel() // also stops the polling

	found := make(chan int, 1)
	isCopy := func(u *models.Update) bool {
		if u.Message == nil {
			return false // not a message: an edit, a reaction, ...
		}
		_, ok := discussionCopy(u.Message, c.chatID, channelMsgID)
		return ok
	}
	handlerID := c.bot.RegisterHandlerMatchFunc(isCopy, func(_ context.Context, _ *bot.Bot, u *models.Update) {
		found <- u.Message.ID
	})
	defer c.bot.UnregisterHandler(handlerID)

	go c.bot.Start(ctx)

	select {
	case id := <-found:
		return id, nil
	case <-ctx.Done():
		return 0, fmt.Errorf("wait for the copy of post %d: %w", channelMsgID, ctx.Err())
	}
}
