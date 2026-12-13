package keyboards

import (
	"strings"
	"testing"

	tele "gopkg.in/telebot.v4"
)

func assertStyledRows(t *testing.T, markup *tele.ReplyMarkup) {
	t.Helper()
	if len(markup.InlineKeyboard) != 0 {
		t.Fatal("panel keyboard must use Reply Keyboard, not Inline Keyboard")
	}
	for rowIndex, row := range markup.ReplyKeyboard {
		if len(row) == 0 || len(row) > 2 {
			t.Fatalf("row %d must contain one or two buttons, got %d", rowIndex+1, len(row))
		}
		for _, button := range row {
			if button.Style == "" {
				t.Fatalf("button %q has no visual style", button.Text)
			}
			if strings.Contains(button.Text, "راهنما") {
				t.Fatalf("separate help button %q must not be visible", button.Text)
			}
		}
	}
}

func TestCreatorPanelHasNineFeatureButtonsWithoutHelp(t *testing.T) {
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

func TestCreatorSubmenusHaveBackAndNoHelp(t *testing.T) {
	for name, markup := range map[string]*tele.ReplyMarkup{
		"groups": CreatorGroupsMenu(), "mandatory": CreatorMandatoryMenu(),
	} {
		assertStyledRows(t, markup)
		if len(markup.ReplyKeyboard) != 4 {
			t.Fatalf("%s menu should have three action rows and one Back row", name)
		}
		last := markup.ReplyKeyboard[len(markup.ReplyKeyboard)-1]
		if len(last) != 1 || last[0].Text != CreatorBackToPanel {
			t.Fatalf("%s menu must end with creator Back button", name)
		}
	}
}

func TestFlowKeyboardsContainOnlyBack(t *testing.T) {
	for name, markup := range map[string]*tele.ReplyMarkup{
		"creator": CreatorFlowKeyboard(), "owner": OwnerFlowKeyboard(),
	} {
		assertStyledRows(t, markup)
		if len(markup.ReplyKeyboard) != 1 || len(markup.ReplyKeyboard[0]) != 1 {
			t.Fatalf("%s flow keyboard must contain only one Back button", name)
		}
	}
}

func TestOwnerPanelHasFourButtonsWithoutHelp(t *testing.T) {
	m := GroupOwnerPanel()
	assertStyledRows(t, m)
	if len(m.ReplyKeyboard) != 2 || len(m.ReplyKeyboard[0]) != 2 || len(m.ReplyKeyboard[1]) != 2 {
		t.Fatal("group-owner panel must show exactly four buttons in two rows")
	}
}

func TestSectionMenusHaveNoHelpButtons(t *testing.T) {
	menus := map[string]*tele.ReplyMarkup{
		"owner section back": GroupOwnerSectionBack(),
		"admins":             OwnerAdminsMenu(),
		"special":            OwnerSpecialMenu(),
		"members":            OwnerMembersMenu(),
		"backup":             CreatorBackupMenu(),
		"settings":           CreatorSettingsKeyboard(false),
		"broadcast":          CreatorBroadcastKeyboard(),
	}
	for name, markup := range menus {
		assertStyledRows(t, markup)
		for _, row := range markup.ReplyKeyboard {
			for _, button := range row {
				if strings.Contains(button.Text, "راهنما") {
					t.Fatalf("%s menu contains a help button", name)
				}
			}
		}
	}
}

func TestMandatoryJoinConfirmIsGreenReplyButton(t *testing.T) {
	m := MandatoryJoinConfirmKeyboard()
	assertStyledRows(t, m)
	if len(m.ReplyKeyboard) != 1 || len(m.ReplyKeyboard[0]) != 1 {
		t.Fatal("mandatory confirmation keyboard must contain one button")
	}
	button := m.ReplyKeyboard[0][0]
	if button.Text != MandatoryJoinConfirm || button.Style != tele.ButtonStyleSuccess {
		t.Fatal("mandatory confirmation must be a green success button")
	}
}
