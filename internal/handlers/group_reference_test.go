package handlers

import (
	"strings"
	"testing"

	"github.com/JavadWolf-af/Wolf_Security/internal/owner"
)

func TestParseGroupReference(t *testing.T) {
	tests := []struct {
		name          string
		input         string
		wantID        int64
		wantUsername  string
		wantPrivate   bool
		wantInviteURL string
		wantErr       bool
	}{
		{name: "numeric id", input: "-1001234567890", wantID: -1001234567890},
		{name: "at username", input: "@my_public_group", wantUsername: "@my_public_group"},
		{name: "bare username", input: "my_public_group", wantUsername: "@my_public_group"},
		{name: "public t.me link", input: "https://t.me/my_public_group", wantUsername: "@my_public_group"},
		{name: "telegram.me link", input: "https://telegram.me/my_public_group/45", wantUsername: "@my_public_group"},
		{name: "public preview link", input: "https://t.me/s/my_public_group", wantUsername: "@my_public_group"},
		{name: "private message link", input: "https://t.me/c/1234567890/45", wantID: -1001234567890},
		{name: "private plus invite", input: "https://t.me/+AbCdEf123", wantPrivate: true, wantInviteURL: "https://t.me/+AbCdEf123"},
		{name: "legacy private invite", input: "https://t.me/joinchat/AbCdEf123", wantPrivate: true, wantInviteURL: "https://t.me/joinchat/AbCdEf123"},
		{name: "tg invite URI", input: "tg://join?invite=AbCdEf123", wantPrivate: true, wantInviteURL: "https://t.me/+AbCdEf123"},
		{name: "invalid positive ID", input: "123456", wantErr: true},
		{name: "unsupported host", input: "https://example.com/group", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseGroupReference(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %#v", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got.ChatID != tt.wantID {
				t.Errorf("ChatID = %d, want %d", got.ChatID, tt.wantID)
			}
			if got.Username != tt.wantUsername {
				t.Errorf("Username = %q, want %q", got.Username, tt.wantUsername)
			}
			if got.PrivateInvite != tt.wantPrivate {
				t.Errorf("PrivateInvite = %v, want %v", got.PrivateInvite, tt.wantPrivate)
			}
			if got.InviteURL != tt.wantInviteURL {
				t.Errorf("InviteURL = %q, want %q", got.InviteURL, tt.wantInviteURL)
			}
		})
	}
}

func TestFormatOwnersUsesUsernameWhenProfileNameIsMissing(t *testing.T) {
	formatted := formatOwners([]owner.Owner{{
		TelegramID:  123456,
		Username:    "group_owner",
		GroupChatID: -1001234567890,
		GroupTitle:  "Wolf Test Group",
		Active:      true,
	}}, "فهرست")

	if !strings.Contains(formatted, "@group_owner") {
		t.Fatalf("expected the username to be displayed as the fallback name, got %q", formatted)
	}
	if !strings.Contains(formatted, "\u200F<b>👤 نام مالک:") {
		t.Fatalf("expected owner name line to start with an RTL mark and Persian label, got %q", formatted)
	}
	if strings.Contains(formatted, "بدون نام") {
		t.Fatalf("owner list must not show the old 'بدون نام' placeholder, got %q", formatted)
	}
}
