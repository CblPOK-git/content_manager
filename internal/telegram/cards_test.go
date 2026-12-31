package telegram

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/cblpok-git/content_manager/internal/moderation"
	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"
)

type call struct {
	method string
	form   map[string]string
}

// newScriptedClient answers every method with the given result, or with an error
// when it starts with "error:", and records the calls. Its chat is -1001234.
func newScriptedClient(t *testing.T, results map[string]string) (*Client, *[]call) {
	t.Helper()
	calls := &[]call{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := call{method: r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:], form: map[string]string{}}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("parse multipart: %v", err)
		} else {
			for name := range r.MultipartForm.Value {
				c.form[name] = r.FormValue(name)
			}
		}
		*calls = append(*calls, c)
		result, ok := results[c.method]
		if !ok {
			t.Errorf("unexpected call of %s", c.method)
		}
		w.Header().Set("Content-Type", "application/json")
		if description, isError := strings.CutPrefix(result, "error:"); isError {
			io.WriteString(w, `{"ok":false,"error_code":400,"description":"`+description+`"}`)
			return
		}
		io.WriteString(w, `{"ok":true,"result":`+result+`}`)
	}))
	t.Cleanup(srv.Close)
	b, err := bot.New("test-token", bot.WithSkipGetMe(), bot.WithServerURL(srv.URL))
	if err != nil {
		t.Fatalf("create bot: %v", err)
	}
	return &Client{bot: b, chatID: -1001234}, calls
}

const archive = -1005678

var (
	testPost    = moderation.Post{SourceGroupID: -1, ID: 63}
	testButtons = [][]moderation.Button{{{Text: "Весёлое", Tap: moderation.Tap{Action: moderation.Set, Post: testPost, To: "funny"}}}}
)

const testData = "set:-1:63::funny"

func TestSendCard(t *testing.T) {
	c, calls := newScriptedClient(t, map[string]string{"copyMessage": `{"message_id":7}`})
	if err := c.SendCard(context.Background(), moderation.Card{Post: testPost, ChatID: archive, MessageIDs: []int{20}}, testButtons); err != nil {
		t.Fatalf("SendCard: %v", err)
	}
	form := (*calls)[0].form
	if form["chat_id"] != "-1001234" || form["from_chat_id"] != "-1005678" || form["message_id"] != "20" {
		t.Errorf("copied %v", form)
	}
	for _, want := range []string{testData, "https://t.me/c/5678/20"} {
		if !strings.Contains(form["reply_markup"], want) {
			t.Errorf("no %q in the buttons %s", want, form["reply_markup"])
		}
	}
}

func TestSendCardAlbum(t *testing.T) {
	c, calls := newScriptedClient(t, map[string]string{
		"copyMessages": `[{"message_id":7},{"message_id":8}]`,
		"sendMessage":  `{"message_id":9,"date":1,"chat":{"id":-1001234,"type":"supergroup"}}`,
	})
	if err := c.SendCard(context.Background(), moderation.Card{Post: testPost, ChatID: archive, MessageIDs: []int{20, 21}}, testButtons); err != nil {
		t.Fatalf("SendCard: %v", err)
	}
	form := (*calls)[1].form
	if !strings.Contains(form["reply_parameters"], `"message_id":7`) || !strings.Contains(form["reply_markup"], testData) {
		t.Errorf("buttons sent as %v", form)
	}
}

func TestSendCardErrors(t *testing.T) {
	c, _ := newScriptedClient(t, map[string]string{"copyMessages": `[{"message_id":7}]`})
	for name, ids := range map[string][]int{"no messages": nil, "a part of the album is not copied": {20, 21}} {
		if err := c.SendCard(context.Background(), moderation.Card{Post: testPost, ChatID: archive, MessageIDs: ids}, testButtons); err == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

type fakeHandler struct {
	err  error
	taps []moderation.Tap
}

func (f *fakeHandler) Handle(_ context.Context, tap moderation.Tap) (string, [][]moderation.Button, error) {
	f.taps = append(f.taps, tap)
	if f.err != nil {
		return "", nil, f.err
	}
	return "Весёлое", testButtons, nil
}

func TestHandleTap(t *testing.T) {
	const link = "https://t.me/c/5678/20"
	inChat := func(id int64) models.MaybeInaccessibleMessage {
		return models.MaybeInaccessibleMessage{Message: &models.Message{ID: 9, Chat: models.Chat{ID: id},
			ReplyMarkup: keyboard(testButtons, []models.InlineKeyboardButton{{Text: "link", URL: link}})}}
	}
	old := models.MaybeInaccessibleMessage{InaccessibleMessage: &models.InaccessibleMessage{MessageID: 9, Chat: models.Chat{ID: -1001234}}}

	tests := []struct {
		name      string
		message   models.MaybeInaccessibleMessage
		data      string
		handleErr error
		editError string // from Telegram
		wantToast string
		wantTaps  int
		wantEdit  bool
		wantErr   bool
	}{
		{"label", inChat(-1001234), testData, nil, "", "Весёлое", 1, true, false},
		{"old message", old, testData, nil, "", "Весёлое", 1, true, false},
		{"double tap", inChat(-1001234), testData, nil, "Bad Request: message is not modified: same", "Весёлое", 1, true, false},
		{"saved, but not shown", inChat(-1001234), testData, nil, "Bad Request: message to edit not found", "Весёлое", 1, true, true},
		{"not saved, not shown", inChat(-1001234), testData, errors.New("db is down"), "", "Не получилось", 1, false, true},
		{"another chat", inChat(5), testData, nil, "", "не работает", 0, false, true},
		{"unknown button", inChat(-1001234), "ok", nil, "", "не работает", 0, false, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			results := map[string]string{
				"editMessageReplyMarkup": `{"message_id":9,"date":1,"chat":{"id":-1001234,"type":"supergroup"}}`,
				"answerCallbackQuery":    `true`,
			}
			if tt.editError != "" {
				results["editMessageReplyMarkup"] = "error:" + tt.editError
			}
			c, calls := newScriptedClient(t, results)
			h := &fakeHandler{err: tt.handleErr}
			q := &models.CallbackQuery{ID: "q", From: models.User{ID: 5}, Data: tt.data, Message: tt.message}
			if err := c.handleTap(context.Background(), h, q); (err != nil) != tt.wantErr {
				t.Errorf("err = %v, want error: %v", err, tt.wantErr)
			}
			if len(h.taps) != tt.wantTaps {
				t.Errorf("handled %v, want %d taps", h.taps, tt.wantTaps)
			}
			last := (*calls)[len(*calls)-1]
			if last.method != "answerCallbackQuery" || !strings.Contains(last.form["text"], tt.wantToast) {
				t.Errorf("last call %v, want an answer with %q", last, tt.wantToast)
			}
			edited := (*calls)[0].method == "editMessageReplyMarkup"
			if edited != tt.wantEdit {
				t.Errorf("edited = %v, want %v", edited, tt.wantEdit)
			}
			if edited && tt.message.Message != nil && !strings.Contains((*calls)[0].form["reply_markup"], link) {
				t.Errorf("the link is lost: %v", (*calls)[0].form)
			}
		})
	}
}

func TestTapData(t *testing.T) {
	long := strings.Repeat("k", 16) // the longest key the config allows
	for _, tap := range []moderation.Tap{
		{Action: moderation.Set, Post: moderation.Post{SourceGroupID: -9999999999, ID: 99999999}, From: long, To: long},
		{Action: moderation.Set, Post: testPost, To: "funny"},
		{Action: moderation.Keep, Post: testPost},
	} {
		data := tapData(tap)
		if len(data) > 64 {
			t.Errorf("%q is %d bytes, Telegram takes 64", data, len(data))
		}
		if got, err := parseTap(data); err != nil || got != tap {
			t.Errorf("round trip of %+v = %+v, %v", tap, got, err)
		}
	}
	for _, bad := range []string{"", "ok", "set:x:63::ad", "set:-1:x::ad", "mod:63:ad", "set:-1:63::ad:1"} {
		if _, err := parseTap(bad); err == nil {
			t.Errorf("parseTap(%q): want error", bad)
		}
	}
}
