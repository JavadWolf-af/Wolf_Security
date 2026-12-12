package keyboards

import (
	"testing"

	tele "gopkg.in/telebot.v4"
)

func assertStyledRows(t *testing.T, markup *tele.ReplyMarkup) {
	t.Helper()
	if len(markup.InlineKeyboard) != 0 {
		t.Fatal("keyboard must use Reply Keyboard, not Inline Keyboard")
	}
	for rowIndex, row := range markup.ReplyKeyboard {
		if len(row) == 0 || len(row) > 2 {
			t.Fatalf("row %d must contain one or two buttons, got %d", rowIndex+1, len(row))
		}
		for _, button := range row {
			if button.Style == "" {
				t.Fatalf("button %q has no visual style", button.Text)
			}
		}
	}
}

func assertTwoButtonsPerRow(t *testing.T, markup *tele.ReplyMarkup, rows int) {
	t.Helper()
	assertStyledRows(t, markup)
	if len(markup.ReplyKeyboard) != rows {
		t.Fatalf("expected %d reply keyboard rows, got %d", rows, len(markup.ReplyKeyboard))
	}
	for rowIndex, row := range markup.ReplyKeyboard {
		if len(row) != 2 {
			t.Fatalf("row %d must contain exactly two buttons, got %d", rowIndex+1, len(row))
		}
	}
}

func TestCreatorPanelHasNineFeatureButtons(t *testing.T) {
	m := CreatorPanel()
	assertStyledRows(t, m)
	if len(m.ReplyKeyboard) != 5 {
		t.Fatalf("expected five rows, got %d", len(m.ReplyKeyboard))
	}
	expected := [][]string{
		{CreatorGroups, CreatorMandatory},
		{CreatorStats, CreatorBroadcast},
		{CreatorSecurity, CreatorServer},
		{CreatorAudit, CreatorBackup},
		{CreatorSettings},
	}
	for i, row := range expected {
		if len(m.ReplyKeyboard[i]) != len(row) {
			t.Fatalf("row %d expected %d buttons, got %d", i+1, len(row), len(m.ReplyKeyboard[i]))
		}
		for j, label := range row {
			if m.ReplyKeyboard[i][j].Text != label {
				t.Fatalf("unexpected creator button at row %d col %d", i+1, j+1)
			}
		}
	}
}

func TestCreatorGroupsMenuHasSixButtonsAndBack(t *testing.T) {
	m := CreatorGroupsMenu()
	assertStyledRows(t, m)
	if len(m.ReplyKeyboard) != 4 {
		t.Fatalf("expected four rows including Back, got %d", len(m.ReplyKeyboard))
	}
	for i := 0; i < 3; i++ {
		if len(m.ReplyKeyboard[i]) != 2 {
			t.Fatalf("data row %d must contain two buttons", i+1)
		}
	}
	if len(m.ReplyKeyboard[3]) != 1 || m.ReplyKeyboard[3][0].Text != CreatorBackToPanel {
		t.Fatalf("last row must be the creator-panel Back button")
	}
}

func TestCreatorMandatoryMenuHasSixButtonsAndBack(t *testing.T) {
	m := CreatorMandatoryMenu()
	assertStyledRows(t, m)
	if len(m.ReplyKeyboard) != 4 {
		t.Fatalf("expected four rows including Back, got %d", len(m.ReplyKeyboard))
	}
	for i := 0; i < 3; i++ {
		if len(m.ReplyKeyboard[i]) != 2 {
			t.Fatalf("data row %d must contain two buttons", i+1)
		}
	}
	if len(m.ReplyKeyboard[3]) != 1 || m.ReplyKeyboard[3][0].Text != CreatorBackToPanel {
		t.Fatalf("last row must be the creator-panel Back button")
	}
}

func TestCreatorFlowKeyboardHasBackButton(t *testing.T) {
	m := CreatorFlowKeyboard()
	if len(m.ReplyKeyboard) != 1 || len(m.ReplyKeyboard[0]) != 1 {
		t.Fatal("creator flow keyboard must contain one Back button")
	}
	if m.ReplyKeyboard[0][0].Text != CreatorBackStep {
		t.Fatal("creator flow keyboard has an incorrect Back button")
	}
	assertStyledRows(t, m)
}

func TestGroupOwnerPanelHasFourStyledButtons(t *testing.T) {
	m := GroupOwnerPanel()
	assertTwoButtonsPerRow(t, m, 2)
}

func TestGroupOwnerSectionHasBackButton(t *testing.T) {
	m := GroupOwnerSectionBack()
	if len(m.ReplyKeyboard) != 1 || len(m.ReplyKeyboard[0]) != 1 {
		t.Fatal("group-owner section keyboard must contain one Back button")
	}
	if m.ReplyKeyboard[0][0].Text != OwnerBackToPanel {
		t.Fatal("group-owner section keyboard has an incorrect Back button")
	}
	assertStyledRows(t, m)
}
