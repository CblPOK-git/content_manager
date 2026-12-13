package telegram

import (
	"testing"

	"github.com/go-telegram/bot/models"
)

func TestDiscussionCopy(t *testing.T) {
	const (
		groupID   = int64(-1002)
		channelID = int64(-1001)
		postID    = 50  // the post in the channel
		copyID    = 900 // its copy in the group
	)
	fromChannel := func(msgID int) *models.MessageOrigin {
		return &models.MessageOrigin{
			Type:                 models.MessageOriginTypeChannel,
			MessageOriginChannel: &models.MessageOriginChannel{Chat: models.Chat{ID: channelID}, MessageID: msgID},
		}
	}
	fromUser := &models.MessageOrigin{
		Type:              models.MessageOriginTypeUser,
		MessageOriginUser: &models.MessageOriginUser{},
	}

	tests := []struct {
		name   string
		chatID int64
		auto   bool
		origin *models.MessageOrigin
		want   bool
	}{
		{"copy of our post", groupID, true, fromChannel(postID), true},
		{"copy of another post", groupID, true, fromChannel(postID + 1), false},
		{"another chat", groupID - 1, true, fromChannel(postID), false},
		{"forwarded by hand", groupID, false, fromChannel(postID), false},
		{"ordinary message", groupID, false, nil, false},
		{"no origin", groupID, true, nil, false},
		{"origin is not a channel", groupID, true, fromUser, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := &models.Message{
				ID:                 copyID,
				Chat:               models.Chat{ID: tt.chatID},
				IsAutomaticForward: tt.auto,
				ForwardOrigin:      tt.origin,
			}
			wantID := 0
			if tt.want {
				wantID = copyID
			}
			id, ok := discussionCopy(m, groupID, postID)
			if id != wantID || ok != tt.want {
				t.Errorf("discussionCopy = %d, %v; want %d, %v", id, ok, wantID, tt.want)
			}
		})
	}
}
