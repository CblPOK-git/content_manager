package config

import "testing"

func TestLoad(t *testing.T) {
	tests := []struct {
		name        string
		token       string
		chatID      string
		databaseURL string
		contentRoot string
		wantErr     bool
		want        Config
	}{
		{
			name:        "all set",
			token:       "abc",
			chatID:      "-12345",
			databaseURL: "asdf",
			contentRoot: "/data/export",
			want:        Config{TelegramToken: "abc", TelegramChatID: -12345, DatabaseURL: "asdf", ContentRoot: "/data/export"},
		},
		{
			name:        "content root defaults when unset",
			token:       "abc",
			chatID:      "-12345",
			databaseURL: "asdf",
			want:        Config{TelegramToken: "abc", TelegramChatID: -12345, DatabaseURL: "asdf", ContentRoot: "content"},
		},
		{
			name:        "token missing",
			token:       "",
			chatID:      "-12345",
			databaseURL: "asdf",
			wantErr:     true,
		},
		{
			name:        "chatID missing",
			token:       "abc",
			chatID:      "",
			databaseURL: "asdf",
			wantErr:     true,
		},
		{
			name:        "dbURL missing",
			token:       "abc",
			chatID:      "-12345",
			databaseURL: "",
			wantErr:     true,
		},
		{
			name:    "chat id not a number",
			token:   "abc",
			chatID:  "asdf",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("TELEGRAM_BOT_TOKEN", tt.token)
			t.Setenv("TELEGRAM_CHAT_ID", tt.chatID)
			t.Setenv("DATABASE_URL", tt.databaseURL)
			t.Setenv("CONTENT_ROOT", tt.contentRoot)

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
