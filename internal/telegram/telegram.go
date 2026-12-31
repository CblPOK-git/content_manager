package telegram

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/cblpok-git/content_manager/internal/mp4"
	"github.com/cblpok-git/content_manager/internal/publisher"
	"github.com/cblpok-git/content_manager/internal/render"
	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type Client struct {
	bot    *bot.Bot
	chatID int64
}

func New(ctx context.Context, token string, chatID int64) (*Client, error) {
	// updates nobody waits for are dropped; the library's default logs them in full
	ignore := func(context.Context, *bot.Bot, *models.Update) {}
	b, err := bot.New(token, bot.WithSkipGetMe(), bot.WithDefaultHandler(ignore))
	if err != nil {
		return nil, fmt.Errorf("create bot: %w", err)
	}

	if _, err := b.GetMe(ctx); err != nil {
		return nil, fmt.Errorf("get bot info: %w", err)
	}

	return &Client{bot: b, chatID: chatID}, nil
}

// replyParams is nil when m is not a reply: the field is left out of the request.
func replyParams(m render.Message) *models.ReplyParameters {
	if m.ReplyTo == 0 {
		return nil
	}
	return &models.ReplyParameters{MessageID: m.ReplyTo}
}

// parseMode is empty for plain text: the field is left out of the request.
func parseMode(m render.Message) models.ParseMode {
	if m.HTML {
		return models.ParseModeHTML
	}
	return ""
}

func (c *Client) sendText(ctx context.Context, m render.Message) (int, error) {
	msg, err := c.bot.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:          c.chatID,
		Text:            m.Text,
		ParseMode:       parseMode(m),
		ReplyParameters: replyParams(m),
	})
	if err != nil {
		return 0, fmt.Errorf("send message: %w", err)
	}
	return msg.ID, nil
}

func (c *Client) sendPhoto(ctx context.Context, m render.Message) (int, error) {
	file := m.Files[0]
	f, err := os.Open(file.Path)
	if err != nil {
		return 0, fmt.Errorf("open photo: %w", err)
	}
	defer f.Close()

	msg, err := c.bot.SendPhoto(ctx, &bot.SendPhotoParams{
		ChatID:          c.chatID,
		Photo:           &models.InputFileUpload{Filename: filepath.Base(file.Path), Data: f},
		Caption:         m.Text,
		ParseMode:       parseMode(m),
		ReplyParameters: replyParams(m),
	})
	if err != nil {
		return 0, fmt.Errorf("send photo: %w", err)
	}
	return msg.ID, nil
}

// videoInfo reads the frame size, which Telegram does not find out itself for a
// big video: it shows it square. A header we cannot read is no reason not to
// send the video, so then the size is just left out. f goes back to its start.
func videoInfo(f *os.File) (mp4.Info, error) {
	info, err := mp4.Read(f)
	if err != nil {
		info = mp4.Info{}
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return mp4.Info{}, fmt.Errorf("rewind video: %w", err)
	}
	return info, nil
}

func (c *Client) sendVideo(ctx context.Context, m render.Message) (int, error) {
	file := m.Files[0]
	f, err := os.Open(file.Path)
	if err != nil {
		return 0, fmt.Errorf("open video: %w", err)
	}
	defer f.Close()

	info, err := videoInfo(f)
	if err != nil {
		return 0, err
	}
	msg, err := c.bot.SendVideo(ctx, &bot.SendVideoParams{
		ChatID:          c.chatID,
		Video:           &models.InputFileUpload{Filename: file.Title, Data: f},
		Width:           info.Width,
		Height:          info.Height,
		Duration:        info.Seconds,
		Caption:         m.Text,
		ParseMode:       parseMode(m),
		ReplyParameters: replyParams(m),
	})
	if err != nil {
		return 0, fmt.Errorf("send video: %w", err)
	}
	return msg.ID, nil
}

func (c *Client) sendAudio(ctx context.Context, m render.Message) (int, error) {
	file := m.Files[0]
	f, err := os.Open(file.Path)
	if err != nil {
		return 0, fmt.Errorf("open audio: %w", err)
	}
	defer f.Close()

	msg, err := c.bot.SendAudio(ctx, &bot.SendAudioParams{
		ChatID:          c.chatID,
		Audio:           &models.InputFileUpload{Filename: file.Artist + " - " + file.Title, Data: f},
		Caption:         m.Text,
		ParseMode:       parseMode(m),
		ReplyParameters: replyParams(m),
		Title:           file.Title,
		Performer:       file.Artist,
	})
	if err != nil {
		return 0, fmt.Errorf("send audio: %w", err)
	}
	return msg.ID, nil
}

func (c *Client) sendAnimation(ctx context.Context, m render.Message) (int, error) {
	file := m.Files[0]
	f, err := os.Open(file.Path)
	if err != nil {
		return 0, fmt.Errorf("open animation: %w", err)
	}
	defer f.Close()

	info, err := videoInfo(f)
	if err != nil {
		return 0, err
	}
	msg, err := c.bot.SendAnimation(ctx, &bot.SendAnimationParams{
		ChatID:          c.chatID,
		Animation:       &models.InputFileUpload{Filename: filepath.Base(file.Path), Data: f},
		Width:           info.Width,
		Height:          info.Height,
		Duration:        info.Seconds,
		Caption:         m.Text,
		ParseMode:       parseMode(m),
		ReplyParameters: replyParams(m),
	})
	if err != nil {
		return 0, fmt.Errorf("send animation: %w", err)
	}
	return msg.ID, nil
}

func (c *Client) sendDocument(ctx context.Context, m render.Message) (int, error) {
	file := m.Files[0]
	f, err := os.Open(file.Path)
	if err != nil {
		return 0, fmt.Errorf("open document: %w", err)
	}
	defer f.Close()

	docName := file.Name
	if docName == "" {
		docName = filepath.Base(file.Path)
	}

	msg, err := c.bot.SendDocument(ctx, &bot.SendDocumentParams{
		ChatID:          c.chatID,
		Document:        &models.InputFileUpload{Filename: docName, Data: f},
		Caption:         m.Text,
		ParseMode:       parseMode(m),
		ReplyParameters: replyParams(m),
	})
	if err != nil {
		return 0, fmt.Errorf("send document: %w", err)
	}
	return msg.ID, nil
}

func (c *Client) sendAlbum(ctx context.Context, m render.Message) ([]int, error) {
	var media []models.InputMedia
	for i, file := range m.Files {
		f, err := os.Open(file.Path)
		if err != nil {
			return nil, fmt.Errorf("open album file: %w", err)
		}
		defer f.Close()

		attach := "attach://" + filepath.Base(file.Path)
		// caption only on the first item: Telegram shows it under the whole album
		itemCaption := ""
		if i == 0 {
			itemCaption = m.Text
		}

		switch file.Type {
		case render.MediaPhoto:
			media = append(media, &models.InputMediaPhoto{Media: attach, MediaAttachment: f, Caption: itemCaption, ParseMode: parseMode(m)})
		case render.MediaVideo:
			info, err := videoInfo(f)
			if err != nil {
				return nil, err
			}
			media = append(media, &models.InputMediaVideo{Media: attach, MediaAttachment: f, Caption: itemCaption, ParseMode: parseMode(m),
				Width: info.Width, Height: info.Height, Duration: info.Seconds})
		default:
			return nil, fmt.Errorf("got wrong type %s in photo+video album", file.Type)

		}
	}

	msgs, err := c.bot.SendMediaGroup(ctx, &bot.SendMediaGroupParams{
		ChatID:          c.chatID,
		Media:           media, // []models.InputMedia
		ReplyParameters: replyParams(m),
	})

	if err != nil {
		return nil, fmt.Errorf("send album: %w", err)
	}

	ids := make([]int, len(msgs))
	for i, msg := range msgs {
		ids[i] = msg.ID
	}
	return ids, nil
}

// sendRich sends a rich message (Bot API 10.1+). The text is rich markdown, or
// rich HTML when m.HTML is set. It references every file by its ID, e.g.
// ![](tg://photo?id=m0) or <img src="tg://photo?id=m0"/>. Animations must arrive as "video":
// gif documents are rejected inside rich messages.
func (c *Client) sendRich(ctx context.Context, m render.Message) (int, error) {
	var media []models.InputRichMessageMedia
	used := map[string]bool{} // attach names must be unique in a request

	for _, file := range m.Files {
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

		var input models.InputMedia
		switch file.Type {
		case render.MediaPhoto:
			input = &models.InputMediaPhoto{Media: attach, MediaAttachment: f}
		case render.MediaVideo:
			info, err := videoInfo(f)
			if err != nil {
				return 0, err
			}
			input = &models.InputMediaVideo{Media: attach, MediaAttachment: f,
				Width: info.Width, Height: info.Height, Duration: info.Seconds}
		case render.MediaAudio:
			input = &models.InputMediaAudio{Media: attach, MediaAttachment: f, Title: file.Title, Performer: file.Artist}
		case render.MediaDocument:
			input = &models.InputMediaDocument{Media: attach, MediaAttachment: f}
		default:
			return 0, fmt.Errorf("rich media %s: unsupported type %q", file.Path, file.Type)
		}
		media = append(media, models.InputRichMessageMedia{ID: file.ID, Media: input})
	}

	rich := models.InputRichMessage{Media: media}
	if m.HTML {
		rich.HTML = m.Text
	} else {
		rich.Markdown = m.Text
	}

	msg, err := c.bot.SendRichMessage(ctx, &bot.SendRichMessageParams{
		ChatID:          c.chatID,
		RichMessage:     rich,
		ReplyParameters: replyParams(m),
	})
	if err != nil {
		return 0, fmt.Errorf("send rich message: %w", err)
	}
	return msg.ID, nil
}

// Send sends the message and returns its id, or the ids of all messages of an
// album. The error is publisher.ErrRefused when Telegram surely rejected it.
func (c *Client) Send(ctx context.Context, msgPlan render.Message) ([]int, error) {
	ids, err := c.sendByKind(ctx, msgPlan)
	if refused(err) {
		return nil, fmt.Errorf("send tg msg: %w: %w", publisher.ErrRefused, err)
	}
	if err != nil {
		return nil, fmt.Errorf("send tg msg: %w", err)
	}
	return ids, nil
}

func (c *Client) sendByKind(ctx context.Context, msgPlan render.Message) ([]int, error) {
	var send func(context.Context, render.Message) (int, error)
	switch msgPlan.Kind {
	case render.KindAlbum:
		return c.sendAlbum(ctx, msgPlan)
	case render.KindText:
		send = c.sendText
	case render.KindPhoto:
		send = c.sendPhoto
	case render.KindVideo:
		send = c.sendVideo
	case render.KindAudio:
		send = c.sendAudio
	case render.KindAnimation:
		send = c.sendAnimation
	case render.KindDocument:
		send = c.sendDocument
	case render.KindRich:
		send = c.sendRich
	default:
		return nil, fmt.Errorf("attachment type is not supported yet")
	}
	id, err := send(ctx, msgPlan)
	if err != nil {
		return nil, err
	}
	return []int{id}, nil
}
