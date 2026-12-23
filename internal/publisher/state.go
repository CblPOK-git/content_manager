package publisher

import "errors"

// Statuses of posts and comments. The CHECK of the tables has the same ones.
const (
	StatusSending = "sending"
	StatusSent    = "sent"
	StatusFailed  = "failed"  // the platform refused it: surely not in the chat
	StatusUnknown = "unknown" // interrupted: in the chat or not, a human checks
)

// CommentState is what became of a comment in a chat. MessageID is set only
// for a sent one.
type CommentState struct {
	Status    string
	MessageID int
}

// ErrAlreadyTaken is what a store returns when the post or comment already has
// a row in this chat: it is sent, being sent, or it may be in the chat already.
var ErrAlreadyTaken = errors.New("already taken")

// ErrRefused is what a Sender returns when the message is surely not in the
// chat. After any other error it may be there.
var ErrRefused = errors.New("refused")
