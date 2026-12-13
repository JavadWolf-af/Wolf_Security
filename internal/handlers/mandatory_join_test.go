package handlers

import (
	"strings"
	"testing"

	"github.com/JavadWolf-af/Wolf_Security/internal/owner"
	tele "gopkg.in/telebot.v4"
)

func TestMandatoryChatURLPrefersConfiguredInvite(t *testing.T) {
	chat := owner.MandatoryChat{InviteURL: "https://t.me/+privateHash", Username: "publicname"}
	if got := mandatoryChatURL(chat); got != "https://t.me/+privateHash" {
		t.Fatalf("expected configured invite URL, got %q", got)
	}
}

func TestMandatoryChatURLBuildsPublicUsernameURL(t *testing.T) {
	chat := owner.MandatoryChat{Username: "@WolfSelf"}
	if got := mandatoryChatURL(chat); got != "https://t.me/WolfSelf" {
		t.Fatalf("unexpected public URL: %q", got)
	}
}

func TestMandatoryJoinPromptListsDestinationTitles(t *testing.T) {
	message := mandatoryJoinPromptText([]owner.MandatoryChat{
		{Title: "Wolf Self", Username: "wolfself"},
		{Title: "پشتیبانی Wolf", InviteURL: "https://t.me/+support"},
	})
	for _, title := range []string{"Wolf Self", "پشتیبانی Wolf", "تأیید عضویت"} {
		if !strings.Contains(message, title) {
			t.Errorf("mandatory join prompt does not contain %q", title)
		}
	}
}

func TestChatMemberPresenceStates(t *testing.T) {
	tests := []struct {
		name   string
		member *tele.ChatMember
		want   bool
	}{
		{"creator", &tele.ChatMember{Role: tele.Creator}, true},
		{"administrator", &tele.ChatMember{Role: tele.Administrator}, true},
		{"member", &tele.ChatMember{Role: tele.Member}, true},
		{"restricted member", &tele.ChatMember{Role: tele.Restricted, Member: true}, true},
		{"restricted non-member", &tele.ChatMember{Role: tele.Restricted, Member: false}, false},
		{"left", &tele.ChatMember{Role: tele.Left}, false},
		{"kicked", &tele.ChatMember{Role: tele.Kicked}, false},
		{"nil", nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := chatMemberIsPresent(tt.member); got != tt.want {
				t.Fatalf("chatMemberIsPresent() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMandatoryJoinMarkupShowsEachChatAsGreenInlineURLButton(t *testing.T) {
	markup := mandatoryJoinMarkup([]owner.MandatoryChat{
		{Title: "Wolf Self", Username: "wolfself"},
		{Title: "Wolf Support", InviteURL: "https://t.me/+support"},
	})
	if markup == nil || len(markup.InlineKeyboard) != 2 {
		t.Fatalf("expected one inline URL button per destination, got %#v", markup)
	}
	first := markup.InlineKeyboard[0][0]
	if !strings.Contains(first.Text, "Wolf Self") || first.URL != "https://t.me/wolfself" || first.Style != tele.ButtonStyleSuccess {
		t.Fatalf("unexpected first mandatory join button: %#v", first)
	}
	second := markup.InlineKeyboard[1][0]
	if !strings.Contains(second.Text, "Wolf Support") || second.URL != "https://t.me/+support" || second.Style != tele.ButtonStyleSuccess {
		t.Fatalf("unexpected second mandatory join button: %#v", second)
	}
}
