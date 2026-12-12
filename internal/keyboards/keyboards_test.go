package keyboards

import (
	"testing"

	tele "gopkg.in/telebot.v4"
)

func assertTwoButtonsPerRow(t *testing.T, markup *tele.ReplyMarkup, rows int) {
	t.Helper()
	if len(markup.ReplyKeyboard) != rows {
		t.Fatalf("expected %d reply keyboard rows, got %d", rows, len(markup.ReplyKeyboard))
	}
	if len(markup.InlineKeyboard) != 0 {
		t.Fatal("keyboard must use Reply Keyboard, not Inline Keyboard")
	}
	for rowIndex, row := range markup.ReplyKeyboard {
		if len(row) != 2 {
			t.Fatalf("row %d must contain exactly two buttons, got %d", rowIndex+1, len(row))
		}
		for _, button := range row {
			if button.Style == "" {
				t.Fatalf("button %q has no visual style", button.Text)
			}
		}
	}
}

func TestCreatorPanelHasOnlyTwoStyledReplyButtons(t *testing.T) {
	m := CreatorPanel()
	assertTwoButtonsPerRow(t, m, 1)
	if m.ReplyKeyboard[0][0].Text != CreatorGroups || m.ReplyKeyboard[0][1].Text != CreatorMandatory {
		t.Fatalf("unexpected creator root buttons: %#v", m.ReplyKeyboard[0])
	}
}

func TestCreatorGroupsMenuHasSixButtonsInTwoColumns(t *testing.T) {
	m := CreatorGroupsMenu()
	assertTwoButtonsPerRow(t, m, 3)
}

func TestCreatorMandatoryMenuHasSixButtonsInTwoColumns(t *testing.T) {
	m := CreatorMandatoryMenu()
	assertTwoButtonsPerRow(t, m, 3)
}

func TestGroupOwnerPanelHasFourStyledButtons(t *testing.T) {
	m := GroupOwnerPanel()
	assertTwoButtonsPerRow(t, m, 2)
}
