// Package moderation lets the moderators label the posts of the archive. How they
// are asked and where the labels are kept is not its business.
package moderation

import (
	"context"
	"fmt"
	"slices"
	"time"
)

// Post is a VK post. Ids repeat from wall to wall, so it takes both.
type Post struct {
	SourceGroupID int64 // of the wall, as in content.Export
	ID            int64
}

// Card is a post to label.
type Card struct {
	Post       Post
	ChatID     int64 // the archive channel
	MessageIDs []int // the post there; an album has several messages
}

// Action is what a button of a card does.
type Action string

const (
	Set  Action = "set"  // changes the label
	Edit Action = "edit" // offers other labels, changes nothing
	Keep Action = "keep" // back from Edit
)

// Tap is what a button sends when it is tapped.
type Tap struct {
	Action   Action
	Post     Post
	From, To string // Set only: the label the card showed, empty for none, and the new one
}

// Button is a button of a card.
type Button struct {
	Text string
	Tap  Tap
}

// Decision is the label of a post, the zero value when it has none.
type Decision struct {
	Label string // key
	At    time.Time
}

// Store keeps the labels.
type Store interface {
	// SetLabel reports false and changes nothing when the label is not from any
	// more; an empty from is a post without a label.
	SetLabel(ctx context.Context, post Post, from, to string) (bool, error)
	PostLabel(ctx context.Context, post Post) (Decision, error)
}

// Service tells what the buttons of a card are and saves what the moderators tap.
type Service struct {
	store Store
	conf  Config
}

func NewService(store Store, conf Config) *Service {
	return &Service{store: store, conf: conf}
}

// Buttons returns the rows of buttons for a new card.
func (s *Service) Buttons(ctx context.Context, post Post) ([][]Button, error) {
	d, err := s.store.PostLabel(ctx, post)
	if err != nil {
		return nil, err
	}
	return s.rows(post, d), nil
}

// Handle does what the tapped button says. It returns what to tell the moderator
// and the new buttons of the card.
//
// A label is not easy to change by accident: it takes two taps in different
// places. The first one only offers the labels, and puts Keep where it was, so
// a double tap is harmless. A tap on a card that shows an old label, because
// somebody has just changed it, does nothing. After Config.EditDays the label
// stays for good.
func (s *Service) Handle(ctx context.Context, tap Tap) (answer string, rows [][]Button, err error) {
	d, err := s.store.PostLabel(ctx, tap.Post)
	if err != nil {
		return "", nil, err
	}
	switch tap.Action {
	case Set:
		answer, d, err = s.set(ctx, tap, d)
		if err != nil {
			return "", nil, err
		}
	case Edit:
		switch {
		case d.Label == "":
			answer = "Метки ещё нет"
		case s.final(d):
			answer = s.tooLate()
		default:
			return "Выбери новую метку", s.editRows(tap.Post, d.Label), nil
		}
	case Keep:
		answer = s.title(d.Label)
	default:
		answer = "Неизвестная кнопка"
	}
	return answer, s.rows(tap.Post, d), nil
}

// set changes the label if it may be changed. It returns what to tell the
// moderator and the label that the post has after all.
func (s *Service) set(ctx context.Context, tap Tap, d Decision) (string, Decision, error) {
	switch {
	case d.Label == tap.To: // a double tap
		return s.title(d.Label), d, nil
	case s.final(d):
		return s.tooLate(), d, nil
	case !slices.ContainsFunc(s.conf.Labels, func(l Label) bool { return l.Key == tap.To }): // an old card
		return "Такой метки больше нет", d, nil
	}

	ok, err := s.store.SetLabel(ctx, tap.Post, tap.From, tap.To)
	if err != nil {
		return "", Decision{}, err
	}
	d, err = s.store.PostLabel(ctx, tap.Post)
	if err != nil {
		return "", Decision{}, err
	}
	if !ok {
		return "Уже решено: " + s.title(d.Label), d, nil
	}
	return s.title(d.Label), d, nil
}

func (s *Service) tooLate() string {
	return fmt.Sprintf("Метку можно менять %d дн., срок прошёл", s.conf.EditDays)
}

// final reports whether it is too late to change the label.
func (s *Service) final(d Decision) bool {
	limit := time.Duration(s.conf.EditDays) * 24 * time.Hour
	return d.Label != "" && limit > 0 && time.Since(d.At) > limit
}

// rows offers the labels, or shows the one the post has.
func (s *Service) rows(post Post, d Decision) [][]Button {
	switch {
	case d.Label == "":
		return s.choice(post, "")
	case s.final(d): // a button cannot be without an action, Keep changes nothing
		return [][]Button{{{Text: s.title(d.Label), Tap: Tap{Action: Keep, Post: post}}}}
	default:
		return [][]Button{{{Text: s.title(d.Label) + " · изменить", Tap: Tap{Action: Edit, Post: post}}}}
	}
}

// editRows offers the labels instead of the one the post has.
func (s *Service) editRows(post Post, label string) [][]Button {
	keep := Button{Text: "← Оставить: " + s.title(label), Tap: Tap{Action: Keep, Post: post}}
	return append([][]Button{{keep}}, s.choice(post, label)...)
}

const labelsInRow = 2

// choice has a button for every label but the current one.
func (s *Service) choice(post Post, current string) [][]Button {
	var buttons []Button
	for _, l := range s.conf.Labels {
		if l.Key != current {
			buttons = append(buttons, Button{Text: l.Title, Tap: Tap{Action: Set, Post: post, From: current, To: l.Key}})
		}
	}
	return slices.Collect(slices.Chunk(buttons, labelsInRow))
}

// title is what a label is called. One that is not in the config any more goes by its key.
func (s *Service) title(key string) string {
	for _, l := range s.conf.Labels {
		if l.Key == key {
			return l.Title
		}
	}
	return key
}
