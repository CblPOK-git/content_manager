package config

import "testing"

func TestLoad(t *testing.T) {
	tests := []struct {
		name           string
		token          string
		channelID      string
		databaseURL    string
		contentRoot    string
		commenterToken string
		commentsChatID string
		wantErr        bool
		want           Config
	}{
		{
			name:           "all set",
			token:          "abc",
			channelID:      "-12345",
			databaseURL:    "asdf",
			contentRoot:    "/data/export",
			commenterToken: "def",
			commentsChatID: "-67890",
			want: Config{TelegramPublisherToken: "abc", TelegramChannelID: -12345, DatabaseURL: "asdf", ContentRoot: "/data/export",
				TelegramCommenterToken: "def", TelegramCommentsChatID: -67890},
		},
		{
			name:        "content root defaults when unset",
			token:       "abc",
			channelID:   "-12345",
			databaseURL: "asdf",
			want:        Config{TelegramPublisherToken: "abc", TelegramChannelID: -12345, DatabaseURL: "asdf", ContentRoot: "content"},
		},
		{
			name:        "comments bot is optional",
			token:       "abc",
			channelID:   "-12345",
			databaseURL: "asdf",
			want:        Config{TelegramPublisherToken: "abc", TelegramChannelID: -12345, DatabaseURL: "asdf", ContentRoot: "content"},
		},
		{
			name:        "token missing",
			token:       "",
			channelID:   "-12345",
			databaseURL: "asdf",
			wantErr:     true,
		},
		{
			name:        "channel id missing",
			token:       "abc",
			channelID:   "",
			databaseURL: "asdf",
			wantErr:     true,
		},
		{
			name:        "dbURL missing",
			token:       "abc",
			channelID:   "-12345",
			databaseURL: "",
			wantErr:     true,
		},
		{
			name:      "channel id not a number",
			token:     "abc",
			channelID: "asdf",
			wantErr:   true,
		},
		{
			name:           "comments chat id not a number",
			token:          "abc",
			channelID:      "-12345",
			databaseURL:    "asdf",
			commentsChatID: "asdf",
			wantErr:        true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TELEGRAM_PUBLISHER_TOKEN", tt.token)
			t.Setenv("TELEGRAM_CHANNEL_ID", tt.channelID)
			t.Setenv("DATABASE_URL", tt.databaseURL)
			t.Setenv("CONTENT_ROOT", tt.contentRoot)
			t.Setenv("TELEGRAM_COMMENTER_TOKEN", tt.commenterToken)
			t.Setenv("TELEGRAM_COMMENTS_CHAT_ID", tt.commentsChatID)

			got, err := Load()

			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}
