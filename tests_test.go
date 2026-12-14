package main

import (
	tele "gopkg.in/telebot.v4"
	"math"
	"reflect"
	"strings"
	"testing"
	"time"
)

// ---- creator_feature_guides_test.go ----
func TestCreatorFeatureGuidesExistForEveryReadOnlyFeature(t *testing.T) {
	for _, feature := range []string{"stats", "security", "server", "audit"} {
		t.Run(feature, func(t *testing.T) {
			message, ok := creatorFeatureGuide(feature)
			if !ok || message == "" {
				t.Fatalf("guide for %q is missing", feature)
			}
		})
	}
}

func TestOwnerSectionGuidesHaveCommands(t *testing.T) {
	for _, section := range []string{"admins", "special", "members"} {
		t.Run(section, func(t *testing.T) {
			title, description, commands, ok := ownerSectionGuideData(section)
			if !ok || title == "" || description == "" || len(commands) == 0 {
				t.Fatalf("guide for %q is incomplete", section)
			}
		})
	}
}

func TestUnknownOwnerSectionGuideIsRejected(t *testing.T) {
	if _, _, _, ok := ownerSectionGuideData("unknown"); ok {
		t.Fatal("unknown section must not return a guide")
	}
}

// ---- flow_navigation_test.go ----
func TestCreatorFlowBackStackReturnsOneStageAtATime(t *testing.T) {
	h := &Handler{flows: make(map[int64]creatorFlow)}
	const userID int64 = 12345

	h.beginCreatorFlow(userID, flowOwnerAddTelegramID, nil, creatorMenuGroups)
	h.setCreatorFlow(userID, flowOwnerAddGroupID, map[string]string{"telegram_id": "67890"})

	current, ok := h.creatorFlowFor(userID)
	if !ok || current.Step != flowOwnerAddGroupID {
		t.Fatalf("expected group-ID stage, got %#v (ok=%v)", current, ok)
	}
	if current.Previous == nil || current.Previous.Step != flowOwnerAddTelegramID {
		t.Fatalf("expected previous Telegram-ID stage, got %#v", current.Previous)
	}

	h.restoreCreatorFlow(userID, current.Previous)
	previous, ok := h.creatorFlowFor(userID)
	if !ok || previous.Step != flowOwnerAddTelegramID {
		t.Fatalf("expected to return to Telegram-ID stage, got %#v (ok=%v)", previous, ok)
	}
	if previous.Menu != creatorMenuGroups {
		t.Fatalf("expected to preserve the groups menu, got %q", previous.Menu)
	}
	if previous.Previous != nil {
		t.Fatalf("first flow stage should return to its menu on the next Back, got %#v", previous.Previous)
	}
}

func TestCreatorFlowBackStackPreservesMultiplePreviousStages(t *testing.T) {
	h := &Handler{flows: make(map[int64]creatorFlow)}
	const userID int64 = 54321

	h.beginCreatorFlow(userID, flowMandatoryChatID, map[string]string{"action": "select_old"}, creatorMenuMandatory)
	h.setCreatorFlow(userID, flowMandatoryChatID, map[string]string{"action": "update", "old_id": "-100123"})
	h.setCreatorFlow(userID, flowMandatoryInvite, map[string]string{"chat_id": "-100456"})

	current, _ := h.creatorFlowFor(userID)
	if current.Step != flowMandatoryInvite {
		t.Fatalf("expected invite stage, got %q", current.Step)
	}
	h.restoreCreatorFlow(userID, current.Previous)
	previous, _ := h.creatorFlowFor(userID)
	if previous.Step != flowMandatoryChatID || previous.Values["action"] != "update" {
		t.Fatalf("first Back should return to choosing the new destination, got %#v", previous)
	}

	h.restoreCreatorFlow(userID, previous.Previous)
	first, _ := h.creatorFlowFor(userID)
	if first.Step != flowMandatoryChatID || first.Values["action"] != "select_old" {
		t.Fatalf("second Back should return to entering the old destination, got %#v", first)
	}
	if first.Menu != creatorMenuMandatory || first.Previous != nil {
		t.Fatalf("expected the original mandatory-menu context with no prior form stage, got %#v", first)
	}
}

// ---- group_commands_test.go ----
func TestParseGroupModerationCommand(t *testing.T) {
	tests := []struct {
		input   string
		command string
		args    []string
	}{
		{input: "تنظیم مدیر @example_user", command: "تنظیم مدیر", args: []string{"@example_user"}},
		{input: "فهرست مدیران", command: "فهرست مدیران", args: nil},
		{input: "تنظیم ویژه ۶۰", command: "تنظیم ویژه", args: []string{"۶۰"}},
		{input: "بن 24 123456789", command: "بن", args: []string{"24", "123456789"}},
		{input: "سیک ١٢ @example_user", command: "سیک", args: []string{"١٢", "@example_user"}},
		{input: "کیک @example_user", command: "کیک", args: []string{"@example_user"}},
		{input: "اخطار ارسال تبلیغ @example_user", command: "اخطار", args: []string{"ارسال", "تبلیغ", "@example_user"}},
		{input: "اخطار @example_user ارسال تبلیغ", command: "اخطار", args: []string{"@example_user", "ارسال", "تبلیغ"}},
		{input: "اخطار ارسال تبلیغ 123456789", command: "اخطار", args: []string{"ارسال", "تبلیغ", "123456789"}},
		{input: "اخطار", command: "اخطار", args: nil},
		{input: "بن", command: "بن", args: nil},
		{input: "بن ۲۴", command: "بن", args: []string{"۲۴"}},
		{input: "سکوت ۶۰", command: "سکوت", args: []string{"۶۰"}},
		{input: "تنظیم ویژه 1", command: "تنظیم ویژه", args: []string{"1"}},
		{input: "حذف ویژه @example_user", command: "حذف ویژه", args: []string{"@example_user"}},
		{input: "رفع بن @example_user", command: "رفع بن", args: []string{"@example_user"}},
		{input: "حذف بن 123456789", command: "رفع بن", args: []string{"123456789"}},
		{input: "رفع سیک @example_user", command: "رفع بن", args: []string{"@example_user"}},
		{input: "حذف سیک @example_user", command: "رفع بن", args: []string{"@example_user"}},
		{input: "رفع کیک @example_user", command: "رفع بن", args: []string{"@example_user"}},
		{input: "حذف کیک @example_user", command: "رفع بن", args: []string{"@example_user"}},
		{input: "رفع اخراج @example_user", command: "رفع بن", args: []string{"@example_user"}},
		{input: "رفع بن @example_user", command: "رفع بن", args: []string{"@example_user"}},
		{input: "حذف اخراج @example_user", command: "رفع بن", args: []string{"@example_user"}},
		{input: "رفع سکوت @example_user", command: "رفع سکوت", args: []string{"@example_user"}},
		{input: "حذف سکوت 123456789", command: "رفع سکوت", args: []string{"123456789"}},
		{input: "حذف اخطار @example_user", command: "حذف اخطار", args: []string{"@example_user"}},
		{input: "حذف اخطارها @example_user", command: "حذف اخطار", args: []string{"@example_user"}},
		{input: "دستورات", command: "دستورات", args: nil},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			command, args, ok := parseGroupModerationCommand(tt.input)
			if !ok {
				t.Fatal("expected command to be recognized")
			}
			if command != tt.command {
				t.Fatalf("command = %q, want %q", command, tt.command)
			}
			if !reflect.DeepEqual(args, tt.args) {
				t.Fatalf("args = %#v, want %#v", args, tt.args)
			}
		})
	}
}

func TestParsePositiveMinutesSupportsPersianAndArabicDigits(t *testing.T) {
	cases := map[string]int64{
		"1":   1,
		"۶۰":  60,
		"١٢٣": 123,
	}
	for input, want := range cases {
		got, ok := parsePositiveMinutes(input)
		if !ok || got != want {
			t.Fatalf("parsePositiveMinutes(%q) = %d, %v; want %d, true", input, got, ok, want)
		}
	}
	if _, ok := parsePositiveMinutes("۰"); ok {
		t.Fatal("zero must not be accepted as a positive duration")
	}
	if _, ok := parsePositiveMinutes("abc"); ok {
		t.Fatal("non-numeric duration must be rejected")
	}
}

func TestMinutesFromNowRejectsInvalidAndOverflowDurations(t *testing.T) {
	if _, err := minutesFromNow(0); err == nil {
		t.Fatal("zero minutes must be rejected")
	}
	if _, err := minutesFromNow(-1); err == nil {
		t.Fatal("negative minutes must be rejected")
	}
	if _, err := minutesFromNow(math.MaxInt64); err == nil {
		t.Fatal("overflowing minutes must be rejected")
	}
	if _, err := minutesFromNow(60); err != nil {
		t.Fatalf("valid duration should be accepted: %v", err)
	}
}

func TestSuperOwnerIsRecognizedWithoutGroupRegistrationOrTelegramRole(t *testing.T) {
	const superOwnerID int64 = 123456789
	if !isSuperOwnerID(superOwnerID, superOwnerID) {
		t.Fatal("configured super owner must be authorized independently of group registration and Telegram role")
	}
	if isSuperOwnerID(superOwnerID+1, superOwnerID) {
		t.Fatal("a different Telegram user must not receive super-owner access")
	}
	if isSuperOwnerID(0, superOwnerID) || isSuperOwnerID(superOwnerID, 0) {
		t.Fatal("zero IDs must never grant super-owner access")
	}
}

func TestMergeUniqueGroupIDsIncludesCreatorManagedGroups(t *testing.T) {
	got := mergeUniqueGroupIDs([]int64{-1001, -1002}, []int64{-1002, -1003, 0})
	want := []int64{-1001, -1002, -1003}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("mergeUniqueGroupIDs() = %#v, want %#v", got, want)
	}
}

// ---- group_reference_test.go ----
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
	formatted := formatOwners([]Owner{{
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

// ---- jalali_test.go ----
func TestGregorianToJalali(t *testing.T) {
	tests := []struct {
		date time.Time
		want [3]int
	}{
		{time.Date(2026, time.December, 14, 0, 0, 0, 0, time.UTC), [3]int{1405, 9, 23}},
		{time.Date(2024, time.March, 20, 0, 0, 0, 0, time.UTC), [3]int{1403, 1, 1}},
		{time.Date(2025, time.March, 20, 0, 0, 0, 0, time.UTC), [3]int{1403, 12, 30}},
	}
	for _, tt := range tests {
		gotY, gotM, gotD := gregorianToJalali(tt.date.Year(), int(tt.date.Month()), tt.date.Day())
		if got := [3]int{gotY, gotM, gotD}; got != tt.want {
			t.Errorf("gregorianToJalali(%s) = %v, want %v", tt.date.Format("2006-01-02"), got, tt.want)
		}
	}
}

func TestPersianDigits(t *testing.T) {
	if got, want := persianDigits("1405/09/23 - 21:05"), "۱۴۰۵/۰۹/۲۳ - ۲۱:۰۵"; got != want {
		t.Fatalf("persianDigits() = %q, want %q", got, want)
	}
}

func TestFormatJalaliDateTimeUsesTehranTime(t *testing.T) {
	// 2024-03-19 20:30 UTC is 2024-03-20 00:00 in Tehran (1403/01/01).
	got := formatJalaliDateTime(time.Date(2024, time.March, 19, 20, 30, 0, 0, time.UTC).Unix())
	if got != "۱۴۰۳/۰۱/۰۱ - ۰۰:۰۰" {
		t.Fatalf("formatJalaliDateTime() = %q", got)
	}
}

// ---- keyboards_test.go ----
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

func TestOwnerPanelHasFiveInlineButtonsWithoutHelp(t *testing.T) {
	m := GroupOwnerPanel()
	if len(m.ReplyKeyboard) != 0 {
		t.Fatal("group-owner panel must use Inline Keyboard, not Reply Keyboard")
	}
	if len(m.InlineKeyboard) != 3 || len(m.InlineKeyboard[0]) != 2 || len(m.InlineKeyboard[1]) != 2 || len(m.InlineKeyboard[2]) != 1 {
		t.Fatalf("group-owner panel must show five inline buttons in a 2+2+1 layout, got %#v", m.InlineKeyboard)
	}
	want := [][]string{
		{"📋 لیست‌ها", "🔒 قفل‌ها"},
		{"⚙️ تنظیمات پیشرفته", "📖 راهنما"},
		{"✖️ بستن"},
	}
	for i, row := range want {
		for j, label := range row {
			if m.InlineKeyboard[i][j].Text != label {
				t.Fatalf("unexpected owner panel button at row %d column %d: got %q, want %q", i+1, j+1, m.InlineKeyboard[i][j].Text, label)
			}
		}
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

// ---- mandatory_join_test.go ----
func TestMandatoryChatURLPrefersConfiguredInvite(t *testing.T) {
	chat := MandatoryChat{InviteURL: "https://t.me/+privateHash", Username: "publicname"}
	if got := mandatoryChatURL(chat); got != "https://t.me/+privateHash" {
		t.Fatalf("expected configured invite URL, got %q", got)
	}
}

func TestMandatoryChatURLBuildsPublicUsernameURL(t *testing.T) {
	chat := MandatoryChat{Username: "@WolfSelf"}
	if got := mandatoryChatURL(chat); got != "https://t.me/WolfSelf" {
		t.Fatalf("unexpected public URL: %q", got)
	}
}

func TestMandatoryJoinPromptListsDestinationTitles(t *testing.T) {
	message := mandatoryJoinPromptText([]MandatoryChat{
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
	markup := mandatoryJoinMarkup([]MandatoryChat{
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

// ---- mute_permissions_test.go ----
func TestMutePermissionSnapshotRoundTripPreservesAllChatPermissions(t *testing.T) {
	original := tele.Rights{
		CanSendMessages: true, CanSendAudios: false, CanSendDocuments: true,
		CanSendPhotos: false, CanSendVideos: true, CanSendVideoNotes: false,
		CanSendVoiceNotes: true, CanSendPolls: false, CanSendOther: true,
		CanAddPreviews: false, CanReactToMessages: true, CanEditTag: false,
		CanChangeInfo: true, CanInviteUsers: false, CanPinMessages: true,
		CanManageTopics: false, Independent: false,
	}

	snapshot := muteSnapshotFromRights(original)
	restored := rightsFromMuteSnapshot(snapshot)

	if muteSnapshotFromRights(restored) != snapshot {
		t.Fatalf("restored permissions differ from original snapshot:\n got: %#v\nwant: %#v", muteSnapshotFromRights(restored), snapshot)
	}
	if !restored.Independent {
		t.Fatal("restored permissions must be independent to preserve each saved permission exactly")
	}
}

func TestMutedMemberRightsDisableEveryMemberPermission(t *testing.T) {
	snapshot := muteSnapshotFromRights(mutedMemberRights())
	if !snapshot.AllDenied() {
		t.Fatalf("mute rights must disable all member permissions; got %#v", snapshot)
	}
}

func TestAllDeniedSnapshotRecognizesLegacyMute(t *testing.T) {
	var snapshot MutePermissionSnapshot
	if !snapshot.AllDenied() {
		t.Fatal("zero-value permission snapshot should be recognized as all denied")
	}
	snapshot.CanEditTag = true
	if snapshot.AllDenied() {
		t.Fatal("snapshot with any allowed permission must not be treated as legacy full mute")
	}
}

func TestRestrictedMemberAllDeniedRightsArePreservedExactly(t *testing.T) {
	member := &tele.ChatMember{Role: tele.Restricted, Rights: tele.Rights{Independent: true}}
	defaults := allAllowedMemberRights()
	snapshot, err := originalMemberRightsSnapshot(member, defaults)
	if err != nil {
		t.Fatalf("originalMemberRightsSnapshot returned error: %v", err)
	}
	if !snapshot.AllDenied() {
		t.Fatalf("restricted member's all-denied rights were replaced by group defaults: %#v", snapshot)
	}
}

func TestOrdinaryMemberUsesGroupDefaultRights(t *testing.T) {
	member := &tele.ChatMember{Role: tele.Member}
	defaults := tele.Rights{CanSendMessages: true, CanSendPhotos: true, Independent: true}
	snapshot, err := originalMemberRightsSnapshot(member, defaults)
	if err != nil {
		t.Fatalf("originalMemberRightsSnapshot returned error: %v", err)
	}
	if snapshot.CanSendMessages != defaults.CanSendMessages || snapshot.CanSendPhotos != defaults.CanSendPhotos || snapshot.CanSendPolls != defaults.CanSendPolls {
		t.Fatalf("ordinary member snapshot does not match group defaults: %#v", snapshot)
	}
}

func TestReplyTargetTakesPriorityOverCommandArguments(t *testing.T) {
	msg := &tele.Message{
		ReplyTo: &tele.Message{Sender: &tele.User{ID: 7654321, Username: "replied_user", FirstName: "Replied"}},
	}
	target, minutes, reason, err := (&Handler{}).parseCommandTarget(nil, nil, msg, msgOwnerActionGuide54, nil)
	if err != nil {
		t.Fatalf("reply target was not recognized: %v", err)
	}
	if target.TelegramID != 7654321 || target.Username != "replied_user" || minutes != 0 || reason != "" {
		t.Fatalf("unexpected reply target parse result: target=%#v minutes=%d reason=%q", target, minutes, reason)
	}
}

func TestDecodeDefaultMemberRightsUsesTelegramOptionalFieldDefaults(t *testing.T) {
	rights, err := decodeDefaultMemberRights([]byte(`{"ok":true,"result":{"permissions":{"can_send_messages":true,"can_pin_messages":true}}}`))
	if err != nil {
		t.Fatalf("decodeDefaultMemberRights returned error: %v", err)
	}
	if !rights.CanReactToMessages {
		t.Fatal("omitted can_react_to_messages must default to can_send_messages")
	}
	if !rights.CanEditTag {
		t.Fatal("omitted can_edit_tag must default to can_pin_messages")
	}
	if !rights.CanManageTopics {
		t.Fatal("omitted can_manage_topics must default to can_pin_messages")
	}
}

func TestDecodeDefaultMemberRightsPreservesExplicitFalse(t *testing.T) {
	rights, err := decodeDefaultMemberRights([]byte(`{"ok":true,"result":{"permissions":{"can_send_messages":true,"can_pin_messages":true,"can_react_to_messages":false,"can_edit_tag":false,"can_manage_topics":false}}}`))
	if err != nil {
		t.Fatalf("decodeDefaultMemberRights returned error: %v", err)
	}
	if rights.CanReactToMessages || rights.CanEditTag || rights.CanManageTopics {
		t.Fatalf("explicit false permissions must remain false: %#v", rights)
	}
}

func TestDecodeDefaultMemberRightsTreatsMissingPermissionsAsUnrestricted(t *testing.T) {
	rights, err := decodeDefaultMemberRights([]byte(`{"ok":true,"result":{"id":-100123,"type":"supergroup"}}`))
	if err != nil {
		t.Fatalf("decodeDefaultMemberRights returned error: %v", err)
	}
	if !rights.CanSendMessages || !rights.CanChangeInfo || !rights.CanInviteUsers || !rights.CanPinMessages || !rights.CanManageTopics || !rights.CanEditTag || !rights.CanReactToMessages {
		t.Fatalf("expected all member permissions to be enabled when group permissions are absent: %#v", rights)
	}
}

func TestDecodeDefaultMemberRightsUsesTelegramRawResultEnvelope(t *testing.T) {
	rights, err := decodeDefaultMemberRights([]byte(`{"ok":true,"result":{"id":-100123,"permissions":{"can_send_messages":true,"can_send_audios":false,"can_send_documents":true,"can_send_photos":false,"can_send_videos":true,"can_send_video_notes":false,"can_send_voice_notes":true,"can_send_polls":false,"can_send_other_messages":true,"can_add_web_page_previews":false,"can_change_info":false,"can_invite_users":true,"can_pin_messages":false}}}`))
	if err != nil {
		t.Fatalf("decodeDefaultMemberRights returned error: %v", err)
	}
	if !rights.CanSendMessages || rights.CanSendAudios || !rights.CanSendDocuments || rights.CanSendPhotos ||
		!rights.CanSendVideos || rights.CanSendVideoNotes || !rights.CanSendVoiceNotes || rights.CanSendPolls ||
		!rights.CanSendOther || rights.CanAddPreviews || rights.CanChangeInfo || !rights.CanInviteUsers || rights.CanPinMessages {
		t.Fatalf("decoded group defaults do not preserve explicit permission values: %#v", rights)
	}
	if !rights.CanReactToMessages || rights.CanEditTag || rights.CanManageTopics {
		t.Fatalf("documented defaults for omitted newer permissions were not applied: %#v", rights)
	}
}

func TestDecodeDefaultMemberRightsRejectsMissingRawResultEnvelope(t *testing.T) {
	if _, err := decodeDefaultMemberRights([]byte(`{"permissions":{"can_send_messages":true}}`)); err == nil {
		t.Fatal("expected missing Bot API result envelope to be rejected")
	}
}

// ---- owner_guides_test.go ----
func hasCopyCommand(commands []copyCommand, value string) bool {
	for _, command := range commands {
		if command.value == value {
			return true
		}
	}
	return false
}

func TestOwnerActionGuidesContainPairedCommands(t *testing.T) {
	tests := []struct {
		action   string
		commands []string
	}{
		{"add_admin", []string{"تنظیم مدیر @username", "حذف مدیر @username", "فهرست مدیران"}},
		{"remove_admin", []string{"تنظیم مدیر @username", "حذف مدیر @username"}},
		{"add_special", []string{"تنظیم ویژه @username", "تنظیم ویژه 60 @username", "حذف ویژه @username"}},
		{"add_special_timed", []string{"تنظیم ویژه @username", "تنظیم ویژه 60 @username", "حذف ویژه @username"}},
		{"remove_special", []string{"تنظیم ویژه @username", "تنظیم ویژه 60 @username", "حذف ویژه @username"}},
		{"ban", []string{"بن @username", "بن 60 @username", "حذف بن @username", "حذف سیک @username", "حذف اخراج @username", "حذف کیک @username"}},
		{"ban_timed", []string{"بن @username", "بن 60 @username", "رفع بن @username"}},
		{"unban", []string{"بن @username", "بن 60 @username", "رفع بن @username", "حذف بن @username"}},
		{"mute", []string{"سکوت @username", "سکوت 60 @username", "رفع سکوت @username", "حذف سکوت @username"}},
		{"mute_timed", []string{"سکوت @username", "سکوت 60 @username", "رفع سکوت @username"}},
		{"unmute", []string{"سکوت @username", "سکوت 60 @username", "رفع سکوت @username", "حذف سکوت @username"}},
		{"warn", []string{"اخطار @username تبلیغ", "حذف اخطار @username", "حذف اخطارها @username"}},
		{"clear_warnings", []string{"اخطار @username تبلیغ", "حذف اخطار @username", "حذف اخطارها @username"}},
	}

	for _, tt := range tests {
		t.Run(tt.action, func(t *testing.T) {
			_, description, commands, ok := ownerActionGuide(tt.action)
			if !ok || description == "" {
				t.Fatal("guide must exist and include a description")
			}
			for _, want := range tt.commands {
				if !hasCopyCommand(commands, want) {
					t.Errorf("guide %q is missing copy command %q", tt.action, want)
				}
			}
		})
	}
}

func TestGroupCommandGuideContainsAllInverseActions(t *testing.T) {
	commands := groupCommandGuide()
	for _, want := range []string{
		"تنظیم مدیر @username", "حذف مدیر @username",
		"تنظیم ویژه @username", "تنظیم ویژه 60 @username", "حذف ویژه @username",
		"بن @username", "بن 60 @username", "حذف بن @username",
		"سیک @username", "حذف سیک @username", "اخراج @username", "حذف اخراج @username", "حذف کیک @username",
		"سکوت @username", "سکوت 60 @username", "رفع سکوت @username", "حذف سکوت @username",
		"اخطار @username علت", "حذف اخطار @username", "حذف اخطارها @username",
	} {
		if !hasCopyCommand(commands, want) {
			t.Errorf("group guide is missing %q", want)
		}
	}
}

func TestGuideMessageShowsCommandsAsTextWithoutButtonInstructions(t *testing.T) {
	commands := []copyCommand{{label: "📋 افزودن مدیر", value: "تنظیم مدیر @username"}}
	message := buildCommandGuideMessage("<b>مدیریت مدیران</b>", "توضیح بخش", commands)
	if !strings.Contains(message, "<code>تنظیم مدیر @username</code>") {
		t.Fatal("guide must render the command as copyable monospace text")
	}
	if strings.Contains(message, "روی دکمه") || strings.Contains(message, "دکمه زیر") {
		t.Fatal("guide must not instruct users to press command-copy buttons")
	}
	if !strings.Contains(message, "ریپلای") || !strings.Contains(message, "شناسه عددی") || !strings.Contains(message, "یوزرنیم شناخته‌شده") {
		t.Fatal("guide must explain all supported target input methods")
	}
}

func TestRenderGroupGreetingReplacesPlaceholders(t *testing.T) {
	user := &tele.User{FirstName: "Ali", LastName: "Wolf", Username: "aliwolf"}
	got := renderGroupGreeting("سلام {name} / {username} / {group}", "Wolf Group", user)
	want := "\u200fسلام Ali Wolf / @aliwolf / Wolf Group"
	if got != want {
		t.Fatalf("renderGroupGreeting() = %q, want %q", got, want)
	}
}

func TestRenderGroupGreetingFallbackValues(t *testing.T) {
	got := renderGroupGreeting("{name}|{username}|{group}", "", &tele.User{})
	want := "\u200fدوست جدید|نامشخص|گروه ما"
	if got != want {
		t.Fatalf("renderGroupGreeting() = %q, want %q", got, want)
	}
}

func TestEnsureRTLAddsDirectionMarkOnce(t *testing.T) {
	got := ensureRTL("  سلام گروه  ")
	if got != "\u200fسلام گروه" {
		t.Fatalf("ensureRTL() = %q", got)
	}
}

func TestWelcomeTemplateContainsDigiStyleFields(t *testing.T) {
	for _, token := range []string{"{name}", "{group}", "{time}", "{date}"} {
		if !strings.Contains(msgWelcomeDefaultText, token) {
			t.Fatalf("welcome template missing %s", token)
		}
	}
}

func TestGreetingSettingKeys(t *testing.T) {
	welcomeEnabled, welcomeText, welcomePhoto, welcomeDefault, ok := greetingSettingKeys("welcome")
	if !ok || welcomeEnabled != "welcome_enabled" || welcomeText != "welcome_text" || welcomePhoto != "welcome_photo_file_id" || welcomeDefault != msgWelcomeDefaultText {
		t.Fatalf("unexpected welcome setting keys: %q %q %q %q, ok=%v", welcomeEnabled, welcomeText, welcomePhoto, welcomeDefault, ok)
	}
	goodbyeEnabled, goodbyeText, goodbyePhoto, goodbyeDefault, ok := greetingSettingKeys("goodbye")
	if !ok || goodbyeEnabled != "goodbye_enabled" || goodbyeText != "goodbye_text" || goodbyePhoto != "goodbye_photo_file_id" || goodbyeDefault != msgGoodbyeDefaultText {
		t.Fatalf("unexpected goodbye setting keys: %q %q %q %q, ok=%v", goodbyeEnabled, goodbyeText, goodbyePhoto, goodbyeDefault, ok)
	}
	if _, _, _, _, ok := greetingSettingKeys("unknown"); ok {
		t.Fatal("unknown greeting kind should be rejected")
	}
}

func TestIsGroupGreetingAction(t *testing.T) {
	for _, action := range []string{"group_welcome_text", "group_welcome_photo", "group_goodbye_text", "group_goodbye_photo"} {
		if !isGroupGreetingAction(action) {
			t.Errorf("isGroupGreetingAction(%q) = false", action)
		}
	}
	for _, action := range []string{"mute", "ban", "broadcast", ""} {
		if isGroupGreetingAction(action) {
			t.Errorf("isGroupGreetingAction(%q) = true", action)
		}
	}
}

func TestWolfSecurityLogoEmbedded(t *testing.T) {
	if len(wolfSecurityLogo) == 0 {
		t.Fatal("embedded Wolf Security logo is empty")
	}
	if len(wolfSecurityLogo) < 3 || string(wolfSecurityLogo[:3]) != "\xff\xd8\xff" {
		t.Fatal("embedded Wolf Security logo is not a JPEG")
	}
}

func TestGroupManagementMenuHasGreetingSectionsAndBack(t *testing.T) {
	m := GroupManagementMenu()
	assertStyledRows(t, m)
	if len(m.ReplyKeyboard) != 2 || len(m.ReplyKeyboard[0]) != 2 || len(m.ReplyKeyboard[1]) != 1 {
		t.Fatalf("group management menu has unexpected layout: %#v", m.ReplyKeyboard)
	}
	if m.ReplyKeyboard[0][0].Text != OwnerWelcomeSettings || m.ReplyKeyboard[0][1].Text != OwnerGoodbyeSettings {
		t.Fatal("group management menu must expose welcome and goodbye settings")
	}
	if m.ReplyKeyboard[1][0].Text != OwnerBackToPanel {
		t.Fatal("group management menu must have a back-to-owner-panel button")
	}
}

func TestGreetingSettingsMenusHaveBackButton(t *testing.T) {
	for _, kind := range []string{"welcome", "goodbye"} {
		m := GreetingSettingsMenu(kind)
		assertStyledRows(t, m)
		wantRows := 4
		if kind == "welcome" {
			wantRows = 5
		}
		if len(m.ReplyKeyboard) != wantRows {
			t.Fatalf("%s settings menu has %d rows; want %d", kind, len(m.ReplyKeyboard), wantRows)
		}
		last := m.ReplyKeyboard[len(m.ReplyKeyboard)-1]
		if len(last) != 1 || last[0].Text != OwnerGroupSettingsBack {
			t.Fatalf("%s settings menu must return to group management", kind)
		}
		if kind == "welcome" {
			photoToggle := m.ReplyKeyboard[3]
			if len(photoToggle) != 1 || photoToggle[0].Text != OwnerWelcomePhotoToggle {
				t.Fatal("welcome settings menu must expose the photo on/off toggle")
			}
		}
	}
}

func TestPublicEntertainmentCommandsAreSeparateFromSlashCommands(t *testing.T) {
	for _, input := range []string{"فعل حافظ", "فعل حافظ امروز", "ربات", "لقب"} {
		if !isPublicEntertainmentCommand(input) {
			t.Errorf("expected %q to be recognized as a public entertainment command", input)
		}
	}
	for _, input := range []string{"سلام، ربات خوبی؟", "ربات خوبی؟", "امروز لقب خوبی شنیدم", "لقب من چیست؟", "/start", "متن معمولی"} {
		if isPublicEntertainmentCommand(input) {
			t.Errorf("ordinary text %q must not be recognized as a public entertainment command", input)
		}
	}
}

func TestSlashCommandLockRecognizesAnySlashPrefixedText(t *testing.T) {
	for _, input := range []string{"/", "/start", "/anything", "/anything هر متنی بعدش باشد"} {
		msg := &tele.Message{Text: input}
		keys := groupMessageLockKeys(msg)
		found := false
		for _, key := range keys {
			if key.Key == "command" {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected slash-prefixed message %q to match command lock", input)
		}
	}
}

func TestLockCatalogueHasThreePagesAndUniqueKeys(t *testing.T) {
	if len(lockPages) != 3 {
		t.Fatalf("lock catalogue has %d pages; want 3", len(lockPages))
	}
	seen := map[string]bool{}
	for _, page := range lockPages {
		for _, item := range page {
			if seen[item.Key] {
				t.Errorf("duplicate lock key %q", item.Key)
			}
			seen[item.Key] = true
		}
	}
	for _, key := range []string{"command", "commands", "telegram_service", "add_bot", "glass_button", "animated_sticker", "external_reply", "story"} {
		if !seen[key] {
			t.Errorf("lock key %q is missing from the panel", key)
		}
	}
}
