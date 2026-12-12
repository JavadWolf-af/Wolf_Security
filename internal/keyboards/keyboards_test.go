package keyboards

import (
	"testing"

	tele "gopkg.in/telebot.v4"
)

func TestCreatorPanelHasOnlyTwoStyledReplyButtons(t *testing.T) {
	m := CreatorPanel()
	if len(m.ReplyKeyboard) != 1 || len(m.ReplyKeyboard[0]) != 2 {
		t.Fatalf("expected one row with two buttons, got %#v", m.ReplyKeyboard)
	}
	if len(m.InlineKeyboard) != 0 {
		t.Fatal("creator panel must not contain inline buttons")
	}
	if m.ReplyKeyboard[0][0].Style != tele.ButtonStylePrimary || m.ReplyKeyboard[0][1].Style != tele.ButtonStyleSuccess {
		t.Fatal("creator button styles are incorrect")
	}
}

func TestGroupOwnerPanelHasOnlyFourStyledReplyButtons(t *testing.T) {
	m := GroupOwnerPanel()
	if len(m.ReplyKeyboard) != 2 {
		t.Fatalf("expected two rows, got %d", len(m.ReplyKeyboard))
	}
	if len(m.ReplyKeyboard[0]) != 2 || len(m.ReplyKeyboard[1]) != 2 {
		t.Fatal("each owner panel row must contain exactly two buttons")
	}
	if len(m.InlineKeyboard) != 0 {
		t.Fatal("owner panel must not contain inline buttons")
	}
	for _, row := range m.ReplyKeyboard {
		for _, button := range row {
			if button.Style == "" {
				t.Fatalf("button %q has no style", button.Text)
			}
		}
	}
}
