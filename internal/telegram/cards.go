package telegram

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"

	"github.com/cblpok-git/content_manager/internal/moderation"
	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

// Moderation cards: the group of the moderators gets a copy of an archive post with
// buttons to label it. The buttons are not in the archive itself: a channel post
// with buttons loses its link to the comments.

// SendCard copies an archive post to the client's chat, the group of the moderators.
func (c *Client) SendCard(ctx context.Context, card moderation.Card, buttons [][]moderation.Button) error {
	if len(card.MessageIDs) == 0 {
		return fmt.Errorf("card of post %d: no messages", card.Post.ID)
	}
	first := card.MessageIDs[0]
	markup := keyboard(buttons, []models.InlineKeyboardButton{
		{Text: "💬 Открыть в архиве", URL: messageURL(card.ChatID, first)},
	})

	if len(card.MessageIDs) == 1 {
		_, err := c.bot.CopyMessage(ctx, &bot.CopyMessageParams{
			ChatID: c.chatID, FromChatID: card.ChatID, MessageID: first, ReplyMarkup: markup,
		})
		if err != nil {
			return fmt.Errorf("copy post %d: %w", card.Post.ID, err)
		}
		return nil
	}

	// an album cannot have buttons, so they go in a reply to it
	copies, err := c.bot.CopyMessages(ctx, &bot.CopyMessagesParams{
		ChatID: c.chatID, FromChatID: card.ChatID, MessageIDs: card.MessageIDs,
	})
	if err != nil {
		return fmt.Errorf("copy album of post %d: %w", card.Post.ID, err)
	}
	// Telegram silently skips the messages it cannot copy
	if len(copies) != len(card.MessageIDs) {
		return fmt.Errorf("copy album of post %d: %d of %d messages copied", card.Post.ID, len(copies), len(card.MessageIDs))
	}
	_, err = c.bot.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:          c.chatID,
		Text:            fmt.Sprintf("Пост %d", card.Post.ID),
		ReplyMarkup:     markup,
		ReplyParameters: &models.ReplyParameters{MessageID: copies[0].ID},
	})
	if err != nil {
		return fmt.Errorf("send buttons of post %d: %w", card.Post.ID, err)
	}
	return nil
}

// TapHandler does what a tapped button says: it returns what to tell the moderator
// and the new buttons of the card.
type TapHandler interface {
	Handle(ctx context.Context, tap moderation.Tap) (answer string, buttons [][]moderation.Button, err error)
}

// ServeCards passes the taps in the client's chat to h until ctx is done.
// Everybody in that chat may tap: who is in the group is a moderator.
func (c *Client) ServeCards(ctx context.Context, h TapHandler, logger *slog.Logger) {
	// one tap at a time, or a card could end up with the buttons of the first of
	// two taps and not of the last
	var mu sync.Mutex
	isTap := func(u *models.Update) bool { return u.CallbackQuery != nil }
	id := c.bot.RegisterHandlerMatchFunc(isTap, func(ctx context.Context, _ *bot.Bot, u *models.Update) {
		mu.Lock()
		defer mu.Unlock()
		if err := c.handleTap(ctx, h, u.CallbackQuery); err != nil {
			logger.Error("button tap", "data", u.CallbackQuery.Data, "err", err)
		}
	})
	defer c.bot.UnregisterHandler(id)

	c.bot.Start(ctx)
}

// handleTap answers every tap: until then the button spins.
func (c *Client) handleTap(ctx context.Context, h TapHandler, q *models.CallbackQuery) error {
	answer, err := c.applyTap(ctx, h, q)
	if answer == "" {
		answer = "Не получилось, попробуй ещё раз"
	}
	_, answerErr := c.bot.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{CallbackQueryID: q.ID, Text: answer})
	if answerErr != nil {
		answerErr = fmt.Errorf("answer: %w", answerErr)
	}
	return errors.Join(err, answerErr)
}

// applyTap returns an answer together with an error when the tap has done its
// work, but the card does not show it.
func (c *Client) applyTap(ctx context.Context, h TapHandler, q *models.CallbackQuery) (answer string, err error) {
	chatID, messageID, link := tappedCard(q)
	if chatID != c.chatID {
		return "Эта кнопка больше не работает", fmt.Errorf("tap in chat %d", chatID)
	}
	tap, err := parseTap(q.Data)
	if err != nil {
		return "Эта кнопка больше не работает", err
	}
	answer, buttons, err := h.Handle(ctx, tap)
	if err != nil {
		return "", err
	}

	_, err = c.bot.EditMessageReplyMarkup(ctx, &bot.EditMessageReplyMarkupParams{
		ChatID: chatID, MessageID: messageID, ReplyMarkup: keyboard(buttons, link),
	})
	// not modified: a double tap, the buttons are what they should be
	if err != nil && !strings.Contains(err.Error(), "message is not modified") {
		return answer, fmt.Errorf("update card: %w", err)
	}
	return answer, nil
}

// tappedCard finds the card and its row with the link, to keep it when the
// buttons change. Telegram does not show an old message, then there is no link.
func tappedCard(q *models.CallbackQuery) (chatID int64, messageID int, link []models.InlineKeyboardButton) {
	if old := q.Message.InaccessibleMessage; old != nil {
		return old.Chat.ID, old.MessageID, nil
	}
	m := q.Message.Message
	if m == nil {
		return 0, 0, nil
	}
	if m.ReplyMarkup != nil {
		for _, row := range m.ReplyMarkup.InlineKeyboard {
			if len(row) > 0 && row[0].URL != "" {
				link = row
			}
		}
	}
	return m.Chat.ID, m.ID, link
}

// keyboard makes the buttons of a card; the link row, if any, goes last.
func keyboard(buttons [][]moderation.Button, link []models.InlineKeyboardButton) *models.InlineKeyboardMarkup {
	var rows [][]models.InlineKeyboardButton
	for _, buttonRow := range buttons {
		var row []models.InlineKeyboardButton
		for _, b := range buttonRow {
			row = append(row, models.InlineKeyboardButton{Text: b.Text, CallbackData: tapData(b.Tap)})
		}
		rows = append(rows, row)
	}
	if len(link) > 0 {
		rows = append(rows, link)
	}
	return &models.InlineKeyboardMarkup{InlineKeyboard: rows}
}

// tapData is what a button sends back, 64 bytes at most:
// "<action>:<wall>:<post>:<old label>:<new label>".
func tapData(t moderation.Tap) string {
	return fmt.Sprintf("%s:%d:%d:%s:%s", t.Action, t.Post.SourceGroupID, t.Post.ID, t.From, t.To)
}

func parseTap(data string) (moderation.Tap, error) {
	parts := strings.Split(data, ":")
	if len(parts) != 5 {
		return moderation.Tap{}, fmt.Errorf("button data %q: want 5 parts", data)
	}
	sourceGroupID, err1 := strconv.ParseInt(parts[1], 10, 64)
	id, err2 := strconv.ParseInt(parts[2], 10, 64)
	if err := errors.Join(err1, err2); err != nil {
		return moderation.Tap{}, fmt.Errorf("button data %q: %w", data, err)
	}
	return moderation.Tap{
		Action: moderation.Action(parts[0]),
		Post:   moderation.Post{SourceGroupID: sourceGroupID, ID: id},
		From:   parts[3], To: parts[4],
	}, nil
}

// messageURL links to a message of a private channel; it opens for members only.
// Bots see the ids of channels with "-100" in front.
func messageURL(chatID int64, messageID int) string {
	return fmt.Sprintf("https://t.me/c/%s/%d", strings.TrimPrefix(strconv.FormatInt(chatID, 10), "-100"), messageID)
}
