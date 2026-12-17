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
func TestWolfSecurityLogoEmbedded(t *testing.T) {
	if len(wolfSecurityLogo) == 0 {
		t.Fatal("embedded Wolf Security logo is empty")
	}
	if len(wolfSecurityLogo) < 3 || string(wolfSecurityLogo[:3]) != "\xff\xd8\xff" {
		t.Fatal("embedded Wolf Security logo is not a JPEG")
	}
}
func TestModerationFeedbackDoesNotExposeCodeTags(t *testing.T) {
	messages := []string{
		messageUserBanned("Ubuntu"),
		messageUserUnbanned("Ubuntu"),
		messageUserMuted("Ubuntu"),
		messageUserUnmuted("Ubuntu"),
		messageTemporaryBan("Ubuntu", 5, "۱۴۰۵/۰۹/۲۶ - ۱۷:۰۹"),
		messageTemporaryMute("Ubuntu", 5, "۱۴۰۵/۰۹/۲۶ - ۱۷:۰۹"),
		messageAdminAdded("Ubuntu", 12345),
		messageAdminRemoved("Ubuntu"),
		messageSpecialAdded("Ubuntu", "۳۰ روز"),
		messageSpecialRemoved("Ubuntu"),
		messageWarningsCleared(2, "Ubuntu"),
		messageWarningAdded("Ubuntu", "ارسال لینک", 1),
	}
	for i, message := range messages {
		if strings.Contains(message, "<code>") || strings.Contains(message, "</code>") {
			t.Errorf("moderation feedback %d exposes HTML code tags: %s", i, message)
		}
	}
}

func TestBurstNextCountResetsAfterThreeSecondGap(t *testing.T) {
	now := time.Unix(100, 0)
	if got := burstNextCount(0, time.Time{}, now); got != 1 {
		t.Fatalf("first message count = %d, want 1", got)
	}
	if got := burstNextCount(3, now, now.Add(3*time.Second)); got != 4 {
		t.Fatalf("message at exactly three seconds count = %d, want 4", got)
	}
	if got := burstNextCount(3, now, now.Add(3*time.Second+time.Nanosecond)); got != 1 {
		t.Fatalf("message after three seconds count = %d, want 1", got)
	}
	if got := burstNextCount(3, now, now.Add(-time.Second)); got != 1 {
		t.Fatalf("out-of-order message count = %d, want 1", got)
	}
}

func TestNextBurstWindowTriggersOnlyOnceAndTracksTrailingMessages(t *testing.T) {
	h := &Handler{}
	now := time.Unix(100, 0)
	if count, trigger := h.nextBurstWindow(-100, 42, 11, 3, now); count != 1 || trigger {
		t.Fatalf("first message = (%d, %v), want (1, false)", count, trigger)
	}
	if count, trigger := h.nextBurstWindow(-100, 42, 12, 3, now.Add(time.Second)); count != 2 || trigger {
		t.Fatalf("second message = (%d, %v), want (2, false)", count, trigger)
	}
	if count, trigger := h.nextBurstWindow(-100, 42, 13, 3, now.Add(2*time.Second)); count != 3 || !trigger {
		t.Fatalf("threshold message = (%d, %v), want (3, true)", count, trigger)
	}
	if count, trigger := h.nextBurstWindow(-100, 42, 14, 3, now.Add(2500*time.Millisecond)); count != 4 || trigger {
		t.Fatalf("trailing message = (%d, %v), want (4, false)", count, trigger)
	}
	if got := h.burstWindows["-100:42"].MessageIDs; len(got) != 4 || got[3] != 14 {
		t.Fatalf("tracked message IDs = %v, want [11 12 13 14]", got)
	}
	if count, trigger := h.nextBurstWindow(-100, 42, 15, 3, now.Add(6*time.Second)); count != 1 || trigger {
		t.Fatalf("new burst = (%d, %v), want (1, false)", count, trigger)
	}
}

func TestFormatBurstMuteDuration(t *testing.T) {
	tests := []struct {
		minutes int
		want    string
	}{
		{5, "5 دقیقه"},
		{23, "23 دقیقه"},
		{60, "1 ساعت"},
		{90, "1:30 ساعت"},
		{120, "2 ساعت"},
	}
	for _, tt := range tests {
		if got := formatBurstMuteDuration(tt.minutes); got != tt.want {
			t.Errorf("formatBurstMuteDuration(%d) = %q, want %q", tt.minutes, got, tt.want)
		}
	}
}

func TestBurstSettingsBoundsAndDefaults(t *testing.T) {
	if defaultBurstCount != 7 || minimumBurstCount != 2 || maximumBurstCount != 100 {
		t.Fatalf("unexpected burst count defaults or bounds")
	}
	if defaultBurstMuteMinutes != 5 || minimumBurstMuteMinutes != 1 || maximumBurstMuteMinutes != 60 {
		t.Fatalf("unexpected burst mute duration defaults or bounds")
	}
}


func TestBurstMuteDurationStep(t *testing.T) {
	tests := []struct { current, direction, want int }{
		{1, 1, 2}, {9, 1, 10}, {10, 1, 15}, {55, 1, 60}, {60, 1, 60},
		{60, -1, 55}, {15, -1, 10}, {10, -1, 9}, {2, -1, 1}, {1, -1, 1},
	}
	for _, tt := range tests {
		got := nextBurstMuteDuration(tt.current, tt.direction)
		if got != tt.want { t.Errorf("nextBurstMuteDuration(%d, %d) = %d, want %d", tt.current, tt.direction, got, tt.want) }
	}
}
