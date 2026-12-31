package moderation

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

type memStore struct {
	labels map[Post]Decision
	err    error
}

func (m *memStore) SetLabel(_ context.Context, post Post, from, to string) (bool, error) {
	if m.err != nil || m.labels[post].Label != from {
		return false, m.err
	}
	m.labels[post] = Decision{to, time.Now()}
	return true, nil
}

func (m *memStore) PostLabel(_ context.Context, post Post) (Decision, error) {
	return m.labels[post], m.err
}

// shown is what the buttons say: rows are split by "/".
func shown(rows [][]Button) string {
	var lines []string
	for _, row := range rows {
		var texts []string
		for _, b := range row {
			texts = append(texts, b.Text)
		}
		lines = append(lines, strings.Join(texts, ", "))
	}
	return strings.Join(lines, " / ")
}

var testConfig = Config{
	Labels:   []Label{{"ok", "Можно"}, {"funny", "Весёлое"}, {"bad", "Нельзя"}},
	EditDays: 7,
}

const (
	allLabels  = "Можно, Весёлое / Нельзя"
	badChosen  = "Нельзя · изменить"
	badEditing = "← Оставить: Нельзя / Можно, Весёлое"
)

func TestHandle(t *testing.T) {
	post := Post{SourceGroupID: -1, ID: 63}
	set := func(from, to string) Tap { return Tap{Action: Set, Post: post, From: from, To: to} }
	edit, keep := Tap{Action: Edit, Post: post}, Tap{Action: Keep, Post: post}

	tests := []struct {
		name       string
		label      string // before the tap
		tap        Tap
		wantAnswer string
		wantLabel  string
		wantShown  string
	}{
		{"first label", "", set("", "bad"), "Нельзя", "bad", badChosen},
		{"double tap on it", "bad", set("", "bad"), "Нельзя", "bad", badChosen},
		{"late first label", "bad", set("", "ok"), "Уже решено: Нельзя", "bad", badChosen},
		{"edit changes nothing yet", "bad", edit, "Выбери новую метку", "bad", badEditing},
		{"keep", "bad", keep, "Нельзя", "bad", badChosen},
		{"change", "bad", set("bad", "ok"), "Можно", "ok", "Можно · изменить"},
		{"change of a label that is not there any more", "bad", set("funny", "ok"), "Уже решено: Нельзя", "bad", badChosen},
		{"label not in the config", "bad", set("bad", "gone"), "Такой метки больше нет", "bad", badChosen},
		{"edit without a label", "", edit, "Метки ещё нет", "", allLabels},
		{"unknown action", "bad", Tap{Action: "x", Post: post}, "Неизвестная кнопка", "bad", badChosen},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &memStore{labels: map[Post]Decision{}}
			if tt.label != "" {
				store.labels[post] = Decision{tt.label, time.Now().Add(-6 * 24 * time.Hour)}
			}
			answer, rows, err := NewService(store, testConfig).Handle(context.Background(), tt.tap)
			if err != nil || answer != tt.wantAnswer {
				t.Errorf("answer = %q, %v, want %q", answer, err, tt.wantAnswer)
			}
			if store.labels[post].Label != tt.wantLabel {
				t.Errorf("label = %q, want %q", store.labels[post].Label, tt.wantLabel)
			}
			if got := shown(rows); got != tt.wantShown {
				t.Errorf("buttons = %q, want %q", got, tt.wantShown)
			}
		})
	}
}

// However many times one taps the same place, a label does not change.
func TestTapsInOnePlace(t *testing.T) {
	post := Post{SourceGroupID: -1, ID: 63}
	store := &memStore{labels: map[Post]Decision{post: {"bad", time.Now()}}}
	s := NewService(store, testConfig)
	rows, err := s.Buttons(context.Background(), post)
	if err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if _, rows, err = s.Handle(context.Background(), rows[0][0].Tap); err != nil {
			t.Fatal(err)
		}
		if store.labels[post].Label != "bad" {
			t.Fatalf("label became %q", store.labels[post].Label)
		}
	}
}

func TestStoreFails(t *testing.T) {
	s := NewService(&memStore{err: errors.New("db is down")}, testConfig)
	for _, a := range []Action{Set, Edit, Keep} {
		if answer, rows, err := s.Handle(context.Background(), Tap{Action: a, To: "ok"}); err == nil || answer != "" || rows != nil {
			t.Errorf("%s: Handle = %q, %v, %v, want only an error", a, answer, rows, err)
		}
	}
	if _, err := s.Buttons(context.Background(), Post{}); err == nil {
		t.Error("Buttons: want an error")
	}
}

func TestEditDays(t *testing.T) {
	post := Post{SourceGroupID: -1, ID: 63}
	const late = "Метку можно менять 7 дн., срок прошёл"
	taps := []struct {
		tap  Tap
		want string
	}{
		{Tap{Action: Edit, Post: post}, late},
		{Tap{Action: Set, Post: post, From: "bad", To: "ok"}, late}, // the choice was open all the time
		{Tap{Action: Keep, Post: post}, "Нельзя"},
	}
	for _, tt := range taps {
		store := &memStore{labels: map[Post]Decision{post: {"bad", time.Now().Add(-8 * 24 * time.Hour)}}}
		answer, rows, err := NewService(store, testConfig).Handle(context.Background(), tt.tap)
		if err != nil || answer != tt.want || shown(rows) != "Нельзя" || store.labels[post].Label != "bad" {
			t.Errorf("%s: %q, buttons %q, label %q, %v", tt.tap.Action, answer, shown(rows), store.labels[post].Label, err)
		}

		noLimit := testConfig
		noLimit.EditDays = 0
		if answer, _, err := NewService(store, noLimit).Handle(context.Background(), tt.tap); err != nil || answer == late {
			t.Errorf("%s without a limit: %q, %v", tt.tap.Action, answer, err)
		}
	}
}
