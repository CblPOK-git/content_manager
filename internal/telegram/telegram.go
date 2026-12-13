package telegram

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/cblpok-git/content_manager/internal/render"
	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type Client struct {
	bot    *bot.Bot
	chatID int64
}

func New(ctx context.Context, token string, chatID int64) (*Client, error) {
	b, err := bot.New(token, bot.WithSkipGetMe())
	if err != nil {
		return nil, fmt.Errorf("create bot: %w", err)
	}

	if _, err := b.GetMe(ctx); err != nil {
		return nil, fmt.Errorf("get bot info: %w", err)
	}

	return &Client{bot: b, chatID: chatID}, nil
}

func (c *Client) sendText(ctx context.Context, text string) (int, error) {
	msg, err := c.bot.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: c.chatID,
		Text:   text,
	})
	if err != nil {
		return 0, fmt.Errorf("send message: %w", err)
	}
	return msg.ID, nil
}

func (c *Client) sendPhoto(ctx context.Context, path, caption string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("open photo: %w", err)
	}
	defer f.Close()

	msg, err := c.bot.SendPhoto(ctx, &bot.SendPhotoParams{
		ChatID:  c.chatID,
		Photo:   &models.InputFileUpload{Filename: filepath.Base(path), Data: f},
		Caption: caption,
	})
	if err != nil {
		return 0, fmt.Errorf("send photo: %w", err)
	}
	return msg.ID, nil
}

func (c *Client) sendVideo(ctx context.Context, path, videoTitle string, caption string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("open video: %w", err)
	}
	defer f.Close()

	msg, err := c.bot.SendVideo(ctx, &bot.SendVideoParams{
		ChatID:  c.chatID,
		Video:   &models.InputFileUpload{Filename: videoTitle, Data: f},
		Caption: caption,
	})
	if err != nil {
		return 0, fmt.Errorf("send video: %w", err)
	}
	return msg.ID, nil
}

func (c *Client) sendAudio(ctx context.Context, path, audioTitle string, audioPerformer string, caption string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("open audio: %w", err)
	}
	defer f.Close()

	msg, err := c.bot.SendAudio(ctx, &bot.SendAudioParams{
		ChatID:    c.chatID,
		Audio:     &models.InputFileUpload{Filename: audioPerformer + " - " + audioTitle, Data: f},
		Caption:   caption,
		Title:     audioTitle,
		Performer: audioPerformer,
	})
	if err != nil {
		return 0, fmt.Errorf("send audio: %w", err)
	}
	return msg.ID, nil
}

func (c *Client) sendAnimation(ctx context.Context, path, caption string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("open animation: %w", err)
	}
	defer f.Close()

	msg, err := c.bot.SendAnimation(ctx, &bot.SendAnimationParams{
		ChatID:    c.chatID,
		Animation: &models.InputFileUpload{Filename: filepath.Base(path), Data: f},
		Caption:   caption,
	})
	if err != nil {
		return 0, fmt.Errorf("send animation: %w", err)
	}
	return msg.ID, nil
}

func (c *Client) sendDocument(ctx context.Context, path, docName string, caption string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("open document: %w", err)
	}
	defer f.Close()

	if docName == "" {
		docName = filepath.Base(path)
	}

	msg, err := c.bot.SendDocument(ctx, &bot.SendDocumentParams{
		ChatID:   c.chatID,
		Document: &models.InputFileUpload{Filename: docName, Data: f},
		Caption:  caption,
	})
	if err != nil {
		return 0, fmt.Errorf("send document: %w", err)
	}
	return msg.ID, nil
}

func (c *Client) sendAlbum(ctx context.Context, files []render.File, caption string) (int, error) {
	var media []models.InputMedia
	for i, file := range files {
		f, err := os.Open(file.Path)
		if err != nil {
			return 0, fmt.Errorf("open album file: %w", err)
		}
		defer f.Close()

		attach := "attach://" + filepath.Base(file.Path)
		// caption only on the first item: Telegram shows it under the whole album
		itemCaption := ""
		if i == 0 {
			itemCaption = caption
		}

		switch file.Type {
		case render.MediaPhoto:
			media = append(media, &models.InputMediaPhoto{Media: attach, MediaAttachment: f, Caption: itemCaption})
		case render.MediaVideo:
			media = append(media, &models.InputMediaVideo{Media: attach, MediaAttachment: f, Caption: itemCaption})
		default:
			return 0, fmt.Errorf("got wrong type %s in photo+video album", file.Type)

		}
	}

	msgs, err := c.bot.SendMediaGroup(ctx, &bot.SendMediaGroupParams{
		ChatID: c.chatID,
		Media:  media, // []models.InputMedia
	})

	if err != nil {
		return 0, fmt.Errorf("send album: %w", err)
	}

	return msgs[0].ID, nil
}

// sendRich sends a rich message (Bot API 10.1+). The markdown references every
// file by its ID, e.g. ![](tg://photo?id=m0). Animations must arrive as "video":
// gif documents are rejected inside rich messages.
func (c *Client) sendRich(ctx context.Context, markdown string, files []render.File) (int, error) {
	var media []models.InputRichMessageMedia
	used := map[string]bool{} // attach names must be unique in a request

	for _, file := range files {
		if file.ID == "" {
			return 0, fmt.Errorf("rich media %s: empty id", file.Path)
		}

		f, err := os.Open(file.Path)
		if err != nil {
			return 0, fmt.Errorf("open rich media: %w", err)
		}
		defer f.Close()

		// Telegram keeps the attach name as the file name, so it needs the extension.
		// A document goes under its display name, which the reader sees; the
		// markdown refers to the id, so the two are independent.
		name := file.ID + filepath.Ext(file.Path)
		if file.Type == render.MediaDocument && file.Name != "" && !used[file.Name] {
			name = file.Name
		}
		used[name] = true
		attach := "attach://" + name

		var m models.InputMedia
		switch file.Type {
		case render.MediaPhoto:
			m = &models.InputMediaPhoto{Media: attach, MediaAttachment: f}
		case render.MediaVideo:
			m = &models.InputMediaVideo{Media: attach, MediaAttachment: f}
		case render.MediaAudio:
			m = &models.InputMediaAudio{Media: attach, MediaAttachment: f, Title: file.Title, Performer: file.Artist}
		case render.MediaDocument:
			m = &models.InputMediaDocument{Media: attach, MediaAttachment: f}
		default:
			return 0, fmt.Errorf("rich media %s: unsupported type %q", file.Path, file.Type)
		}
		media = append(media, models.InputRichMessageMedia{ID: file.ID, Media: m})
	}

	msg, err := c.bot.SendRichMessage(ctx, &bot.SendRichMessageParams{
		ChatID: c.chatID,
		RichMessage: models.InputRichMessage{
			Markdown: markdown,
			Media:    media,
		},
	})
	if err != nil {
		return 0, fmt.Errorf("send rich message: %w", err)
	}
	return msg.ID, nil
}

func (c *Client) Send(ctx context.Context, msgPlan render.Message) (int, error) {
	msgID := 0
	var err error
	switch msgPlan.Kind {
	case render.KindText:
		msgID, err = c.sendText(ctx, msgPlan.Text)
	case render.KindPhoto:
		msgID, err = c.sendPhoto(ctx, msgPlan.Files[0].Path, msgPlan.Text)
	case render.KindVideo:
		msgID, err = c.sendVideo(ctx, msgPlan.Files[0].Path, msgPlan.Files[0].Title, msgPlan.Text)
	case render.KindAudio:
		msgID, err = c.sendAudio(ctx, msgPlan.Files[0].Path, msgPlan.Files[0].Title, msgPlan.Files[0].Artist, msgPlan.Text)
	case render.KindAnimation:
		msgID, err = c.sendAnimation(ctx, msgPlan.Files[0].Path, msgPlan.Text)
	case render.KindDocument:
		msgID, err = c.sendDocument(ctx, msgPlan.Files[0].Path, msgPlan.Files[0].Name, msgPlan.Text)
	case render.KindAlbum:
		msgID, err = c.sendAlbum(ctx, msgPlan.Files, msgPlan.Text)
	case render.KindRich:
		msgID, err = c.sendRich(ctx, msgPlan.Text, msgPlan.Files)
	default:
		return 0, fmt.Errorf("attachment type is not supported yet")
	}
	if err != nil {
		return msgID, fmt.Errorf("send tg msg: %w", err)
	}
	return msgID, nil
}

// Reply sends an HTML text as a reply to the message replyTo of the chat.
func (c *Client) Reply(ctx context.Context, replyTo int, text string) (int, error) {
	msg, err := c.bot.SendMessage(
		ctx,
		&bot.SendMessageParams{
			ChatID:          c.chatID,
			Text:            text,
			ParseMode:       models.ParseModeHTML,
			ReplyParameters: &models.ReplyParameters{MessageID: replyTo},
		})
	if err != nil {
		return 0, fmt.Errorf("reply to message: %w", err)
	}
	return msg.ID, nil
}
