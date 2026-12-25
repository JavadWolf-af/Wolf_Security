package app

import (
	"context"
	"errors"
	"testing"

	"github.com/gotd/td/tg"
	tele "gopkg.in/telebot.v4"
)

func TestParseGroupCleanupTextCommand(t *testing.T) {
	tests := []struct {
		input  string
		action string
		count  int
		want   bool
	}{
		{"حذف ۱۰۰", "delete_messages", 100, true},
		{"حذف ۰", "delete_messages", 0, true},
		{"حذف ۱۰۰۱", "delete_messages", 1001, true},
		{"تنظیم پاکسازی خودکار", "auto_enable", 0, true},
		{"SetAutoClean", "auto_enable", 0, true},
		{"حذف پاکسازی خودکار", "auto_remove", 0, true},
		{"RemAutoClean", "auto_remove", 0, true},
		{"وضعیت پاکسازی خودکار", "auto_status", 0, true},
		{"AutoClean Stats", "auto_status", 0, true},
		{"پاکسازی لیست محدود", "restricted", 0, true},
		{"Clean RestrictList", "restricted", 0, true},
		{"پاکسازی لیست بن", "banned", 0, true},
		{"پاکسازی لیست مسدود", "blocklist", 0, true},
		{"\u200e❯ پاکسازی لیست مسدود", "blocklist", 0, true},
		{"\u200fپاکسازی لیست مسدود\u200e", "blocklist", 0, true},
		{"‎❯ Clean BlockList", "blocklist", 0, true},
		{"❯› پاکسازی لیست بن", "banned", 0, true},
		{"Clean BlockList", "blocklist", 0, true},
		{"پاکسازی لیست فیک", "fake", 0, true},
		{"Clean Fake", "fake", 0, true},
		{"پاکسازی لیست لقب", "nicknames", 0, true},
		{"Clean Nicknames", "nicknames", 0, true},
		{"Clean BanList", "banned", 0, true},
		{"پاکسازی رباتها", "bots", 0, true},
		{"پاکسازی ربات ها", "bots", 0, true},
		{"پاکسازی ربات‌ها", "bots", 0, true},
		{"پاکسازی روبات‌ها", "bots", 0, true},
		{"پاکسازی روبات ها", "bots", 0, true},
		{"Clean Bots", "bots", 0, true},
		{"پاکسازی دلیت اکانتها", "deleted", 0, true},
		{"پاکسازی لیست دیلیت", "deleted", 0, true},
		{"Clean DeleteList", "deleted", 0, true},
		{"Del 50", "delete_messages", 50, true},
		{"حذف مدیر @user", "", 0, false},
		{"حذف 200 پیام", "", 0, false},
		{"پاکسازی ربات‌", "", 0, false},
		{"Clean Delete List", "", 0, false},
		{"حذف ویژه @user", "", 0, false},
		{"حذف abc", "", 0, false},
		{"سلام", "", 0, false},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, matched := parseGroupCleanupTextCommand(tt.input)
			if matched != tt.want {
				t.Fatalf("matched = %v, want %v", matched, tt.want)
			}
			if !matched {
				return
			}
			if got.Action != tt.action || got.Count != tt.count {
				t.Fatalf("parseGroupCleanupTextCommand(%q) = %+v, want action=%q count=%d", tt.input, got, tt.action, tt.count)
			}
			if tt.count > groupCleanupDeleteMaxMessages && got.ParseErr == "" {
				t.Fatalf("oversized delete command should be rejected")
			}
		})
	}
}

func TestNextTelegramParticipantPageOffset(t *testing.T) {
	tests := []struct {
		name      string
		offset    int
		total     int
		pageCount int
		wantNext  int
		wantDone  bool
		wantErr   bool
	}{
		{name: "empty first page", offset: 0, total: 0, pageCount: 0, wantNext: 0, wantDone: true},
		{name: "continue full page", offset: 0, total: 450, pageCount: 200, wantNext: 200},
		{name: "finish final partial page", offset: 200, total: 250, pageCount: 50, wantNext: 250, wantDone: true},
		{name: "reject nonempty page with zero total", offset: 0, total: 0, pageCount: 10, wantErr: true},
		{name: "reject short page before reported end", offset: 0, total: 500, pageCount: 100, wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			next, done, err := nextTelegramParticipantPageOffset(tc.offset, tc.total, tc.pageCount)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, wantErr %v", err, tc.wantErr)
			}
			if err != nil {
				return
			}
			if next != tc.wantNext || done != tc.wantDone {
				t.Fatalf("nextTelegramParticipantPageOffset() = (%d, %v), want (%d, %v)", next, done, tc.wantNext, tc.wantDone)
			}
		})
	}
}

func TestRunTelegramCleanupTargets(t *testing.T) {
	targets := []int64{1, 2, 3, 4, 5, 6, 7}
	succeeded, failed := runTelegramCleanupTargets(context.Background(), targets, 3, func(_ context.Context, userID int64) error {
		if userID <= 0 {
			t.Errorf("unexpected user ID: %d", userID)
		}
		return nil
	})
	if succeeded != len(targets) || failed != 0 {
		t.Fatalf("runTelegramCleanupTargets() = (%d, %d), want (%d, 0)", succeeded, failed, len(targets))
	}
}

func TestGroupCleanupSuccessMessage(t *testing.T) {
	tests := []struct {
		action string
		want   string
	}{
		{action: "restricted", want: "✅ تعداد <b>۳</b> کاربر از فهرست محدودشده‌ها خارج شد."},
		{action: "banned", want: "✅ تعداد <b>۳</b> کاربر از فهرست مسدودیت‌ها آزاد شد."},
		{action: "bots", want: "✅ پاکسازی ربات‌های غیرمدیر با موفقیت انجام شد. تعداد ربات‌های حذف‌شده: <b>۳</b>"},
	}
	for _, tc := range tests {
		if got := groupCleanupSuccessMessage(tc.action, 3); got != tc.want {
			t.Errorf("groupCleanupSuccessMessage(%q) = %q, want %q", tc.action, got, tc.want)
		}
	}
}

func TestGroupCleanupRestoreRightsEnableEveryTelegramMemberPermission(t *testing.T) {
	groupDefaults := tele.Rights{
		CanSendMessages: false,
		CanSendOther:    false,
		CanAddPreviews:  false,
		CanSendPolls:    false,
		CanChangeInfo:   false,
		CanInviteUsers:  false,
		CanPinMessages:  false,
		CanManageTopics: false,
		Independent:     false,
	}
	restored := groupCleanupRestoreRights(groupDefaults)
	if want := allAllowedMemberRights(); restored != want {
		t.Fatalf("groupCleanupRestoreRights() = %#v, want all Telegram member permissions enabled: %#v", restored, want)
	}
	if groupDefaults.CanSendMessages || groupDefaults.Independent {
		t.Fatal("cleanup must not mutate the supplied group defaults")
	}
}

func TestIsTelegramRestrictedMemberUnchangeable(t *testing.T) {
	for _, tc := range []struct {
		message string
		want    bool
	}{
		{message: "telegram: can't remove chat owner (400)", want: true},
		{message: "CHAT_ADMIN_REQUIRED", want: true},
		{message: "not enough rights to restrict this user", want: true},
		{message: "network timeout", want: false},
	} {
		if got := isTelegramParticipantUnchangeable(errors.New(tc.message)); got != tc.want {
			t.Errorf("isTelegramParticipantUnchangeable(%q) = %v, want %v", tc.message, got, tc.want)
		}
	}
}

func TestGroupCleanupEmptyListMessage(t *testing.T) {
	tests := []struct {
		action string
		want   string
	}{
		{"restricted", "ℹ️ هیچ کاربری در فهرست کاربران محدودشدهٔ گروه وجود ندارد."},
		{"banned", "ℹ️ هیچ کاربری در فهرست بن‌های گروه وجود ندارد."},
		{"blocklist", "ℹ️ هیچ کاربری در فهرست بن‌های گروه وجود ندارد."},
	}
	for _, tc := range tests {
		t.Run(tc.action, func(t *testing.T) {
			if got := groupCleanupEmptyListMessage(tc.action); got != tc.want {
				t.Fatalf("groupCleanupEmptyListMessage(%q) = %q, want %q", tc.action, got, tc.want)
			}
		})
	}
}

func TestMTProtoGroupParticipantIsFake(t *testing.T) {
	cases := []struct {
		name string
		item mtprotoGroupParticipant
		want bool
	}{
		{name: "telegram fake flag", item: mtprotoGroupParticipant{Fake: true}, want: true},
		{name: "telegram scam flag", item: mtprotoGroupParticipant{Scam: true}, want: true},
		{name: "ordinary account", item: mtprotoGroupParticipant{}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mtprotoGroupParticipantIsFake(tc.item); got != tc.want {
				t.Fatalf("mtprotoGroupParticipantIsFake() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTelegramSupergroupChannelID(t *testing.T) {
	got, err := telegramSupergroupChannelID(-1001234567890)
	if err != nil {
		t.Fatalf("telegramSupergroupChannelID() error = %v", err)
	}
	if got != 1234567890 {
		t.Fatalf("telegramSupergroupChannelID() = %d, want 1234567890", got)
	}
	for _, groupID := range []int64{123, -123456, -999999999999} {
		if _, err := telegramSupergroupChannelID(groupID); err == nil {
			t.Errorf("telegramSupergroupChannelID(%d) expected error", groupID)
		}
	}
}

func TestMTProtoParticipantUserID(t *testing.T) {
	tests := []struct {
		name string
		item tg.ChannelParticipantClass
		want int64
	}{
		{"member", &tg.ChannelParticipant{UserID: 11}, 11},
		{"self", &tg.ChannelParticipantSelf{UserID: 12}, 12},
		{"admin", &tg.ChannelParticipantAdmin{UserID: 13}, 13},
		{"creator", &tg.ChannelParticipantCreator{UserID: 14}, 14},
		{"banned", &tg.ChannelParticipantBanned{Peer: &tg.PeerUser{UserID: 15}}, 15},
		{"left", &tg.ChannelParticipantLeft{Peer: &tg.PeerUser{UserID: 16}}, 16},
		{"unknown peer", &tg.ChannelParticipantBanned{Peer: &tg.PeerChat{ChatID: 17}}, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mtprotoParticipantUserID(tt.item); got != tt.want {
				t.Fatalf("mtprotoParticipantUserID() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestGroupCleanupCommandIsManagementAndUsesCleanupCapability(t *testing.T) {
	for _, command := range []string{
		"حذف ۱۰۰",
		"تنظیم پاکسازی خودکار",
		"حذف پاکسازی خودکار",
		"وضعیت پاکسازی خودکار",
		"پاکسازی لیست محدود",
		"پاکسازی لیست بن",
		"پاکسازی لیست مسدود",
		"پاکسازی لیست فیک",
		"پاکسازی لیست لقب",
		"پاکسازی رباتها",
		"پاکسازی لیست دیلیت",
		"Clean BlockList",
		"Clean Fake",
		"Clean Nicknames",
	} {
		if !isGuideModerationCommandText(command) {
			t.Errorf("isGuideModerationCommandText(%q) = false", command)
		}
		if got := botAdminCapabilityForText(command); got != botCommandCapabilityCleanup {
			t.Errorf("botAdminCapabilityForText(%q) = %q, want %q", command, got, botCommandCapabilityCleanup)
		}
	}
}

func TestGuideCleanupSectionCommandsAreRecognized(t *testing.T) {
	commands := []string{
		"حذف ۱۰۰",
		"Del 100",
		"تنظیم پاکسازی خودکار",
		"SetAutoClean",
		"حذف پاکسازی خودکار",
		"RemAutoClean",
		"وضعیت پاکسازی خودکار",
		"AutoClean Stats",
		"پاکسازی لیست اخطار",
		"Clean WarnList",
		"پاکسازی لیست بن",
		"Clean BanList",
		"پاکسازی لیست سکوت",
		"Clean SilentList",
		"پاکسازی لیست فیلتر",
		"Clean FilterList",
		"پاکسازی لیست مدیران",
		"Clean ModList",
		"پاکسازی لیست معاف",
		"Clean ExemptList",
		"پاکسازی لیست ویژه",
		"Clean VipList",
		"پاکسازی لیست لقب",
		"Clean Nicknames",
		"پاکسازی لیست محدود",
		"Clean RestrictList",
		"پاکسازی لیست مسدود",
		"Clean BlockList",
		"پاکسازی لیست فیک",
		"Clean Fake",
		"پاکسازی رباتها",
		"پاکسازی ربات ها",
		"Clean Bots",
		"پاکسازی دلیت اکانتها",
		"پاکسازی لیست دیلیت",
		"Clean DeleteList",
	}
	for _, command := range commands {
		t.Run(command, func(t *testing.T) {
			if !isGuideModerationCommandText(command) {
				t.Fatalf("cleanup guide command %q was not recognized by the guide dispatcher", command)
			}
			if !isWolfManagementCommandText(command) {
				t.Fatalf("cleanup guide command %q was not classified as a management command", command)
			}
		})
	}
}

func TestBuildMTProtoInputChannel(t *testing.T) {
	channel, err := buildMTProtoInputChannel(12345, -987654321)
	if err != nil {
		t.Fatalf("buildMTProtoInputChannel() error = %v", err)
	}
	if channel.ChannelID != 12345 || channel.AccessHash != -987654321 {
		t.Fatalf("buildMTProtoInputChannel() = %+v, want channel ID 12345 and nonzero access hash", channel)
	}
	if _, err := buildMTProtoInputChannel(12345, 0); err == nil {
		t.Fatal("buildMTProtoInputChannel() accepted a missing access hash")
	}
	if _, err := buildMTProtoInputChannel(0, 123); err == nil {
		t.Fatal("buildMTProtoInputChannel() accepted an invalid channel ID")
	}
}
