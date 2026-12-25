package app

import "testing"

func TestBotCommandRoleAccess(t *testing.T) {
	capabilities := []botCommandCapability{
		botCommandCapabilityModeration,
		botCommandCapabilityGroupLock,
		botCommandCapabilityAdvancedSettings,
		botCommandCapabilityRoleManagement,
		botCommandCapabilityBotOwnerManagement,
	}
	owners := []string{groupRoleSuperOwner, groupRoleGroupOwner, groupRoleBotOwner}
	for _, role := range owners {
		for _, capability := range capabilities {
			if capability == botCommandCapabilityBotOwnerManagement && role == groupRoleBotOwner {
				if botCommandRoleAllowed(role, capability) {
					t.Errorf("bot owner must not appoint or remove another bot owner")
				}
				continue
			}
			if !botCommandRoleAllowed(role, capability) {
				t.Errorf("owner role %q must have capability %q", role, capability)
			}
		}
	}

	nonOwnerRoles := []string{groupRoleAdmin, groupRoleSpecial, groupRoleMember, ""}
	for _, role := range nonOwnerRoles {
		for _, capability := range capabilities {
			if botCommandRoleAllowed(role, capability) {
				t.Errorf("non-owner role %q must not have capability %q before an explicit grant", role, capability)
			}
		}
	}
}

func TestWolfManagementCommandClassification(t *testing.T) {
	management := []string{
		"پنل", "/panel", "/wolf_register", "تنظیمات", "Settings",
		"فهرست مدیران", "لیست ادمین ها",
		"بن", "mute", "banlist", "تنظیم مدیر 123456",
		"قفل گروه", "Lock Group", "قفل لینک",
		"قفل رسانه", "lock media 10",
		"قفل سختگیرانه", "strict on",
		"قفل تبچی", "lock advertiser",
		"قفل لیمیت", "limit on",
		"حداکثر کاراکتر ۱۰۰", "setminchar 10",
		"قفل رگبار", "بازکردن رگبار", "تنظیم رگبار سکوت",
		"تنظیم رگبار سکوت موقت", "تعداد رگبار ۱۰",
		"Flood On", "Flood Off", "FloodMode Mute", "FloodMode TMute", "FloodCount 10",
		"تنظیم مالک 123456", "حذف مالک 123456",
		"تنظیم پاسخ قیمت", "لیست پاسخ", "پاکسازی لیست پاسخ", "پنل پاسخ‌ها", "پنل پاسخ", "پنل پاسخها", "پنل پاسخ ها", "حذف پاسخ قیمت",
		"SetAnswer price", "AnswerList", "Clean AnswerList", "AnswerPanel", "DelAnswer price",
	}
	for _, command := range management {
		if !isWolfManagementCommandText(command) {
			t.Errorf("management command %q was not classified", command)
		}
	}

	publicOrUnknown := []string{"/start", "بازی", "سلام", "گزارش", "این یک پیام عادی است"}
	for _, command := range publicOrUnknown {
		if isWolfManagementCommandText(command) {
			t.Errorf("public/general or ordinary text %q was incorrectly classified as management", command)
		}
	}
}

func TestSpecialMemberCommandsUseAddSpecialCapability(t *testing.T) {
	commands := []string{
		"تنظیم ویژه @user",
		"حذف ویژه @user",
		"تنظیم ویژه موقت سی دقیقه @user",
		"لیست ویژه",
		"پاکسازی لیست ویژه",
		"SetVIP @user",
		"RemVIP @user",
		"SetTempVIP 30 m @user",
		"VIPList",
		"Clean VIPList",
	}
	for _, command := range commands {
		if got := botAdminCapabilityForText(command); got != botCommandCapabilityAddSpecial {
			t.Errorf("botAdminCapabilityForText(%q) = %q, want %q", command, got, botCommandCapabilityAddSpecial)
		}
	}
}

func TestFilterCommandsUsePanelAndCleanupCapabilities(t *testing.T) {
	settingsCommands := []string{
		"فیلتر کردن چت جی پی تی",
		"حذف فیلتر دلار",
		"لیست فیلتر",
		"AddFilter chat gpt",
		"RemFilter dollar",
		"FilterList",
	}
	for _, command := range settingsCommands {
		if got := botAdminCapabilityForText(command); got != botCommandCapabilitySettings {
			t.Errorf("botAdminCapabilityForText(%q) = %q, want %q", command, got, botCommandCapabilitySettings)
		}
		if !isWolfManagementCommandText(command) {
			t.Errorf("filter management command %q was not classified as management", command)
		}
	}
	for _, command := range []string{"پاکسازی لیست فیلتر", "Clean FilterList"} {
		if got := botAdminCapabilityForText(command); got != botCommandCapabilityCleanup {
			t.Errorf("botAdminCapabilityForText(%q) = %q, want %q", command, got, botCommandCapabilityCleanup)
		}
		if !isWolfManagementCommandText(command) {
			t.Errorf("filter cleanup command %q was not classified as management", command)
		}
	}
}

func TestRemovedFilterPunishmentCommandsAreNotManagementCommands(t *testing.T) {
	for _, command := range []string{
		"فیلتر اخطار دلار", "فیلتر بن دلار", "فیلتر سکوت دلار",
		"FilterWarn dollar", "FilterBan dollar", "FilterMute dollar", "Filter",
	} {
		if got := botAdminCapabilityForText(command); got != "" {
			t.Errorf("removed command %q unexpectedly maps to capability %q", command, got)
		}
		if isWolfManagementCommandText(command) {
			t.Errorf("removed command %q is still classified as a management command", command)
		}
	}
}

func TestNormalizeGuideCopiedCommand(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{name: "Persian guide marker and left-to-right mark", input: "\u200e❯ لیست پاسخ ", want: "لیست پاسخ"},
		{name: "English guide marker", input: "❯ AnswerList", want: "AnswerList"},
		{name: "double guide marker", input: "❯❯ پاکسازی لیست پاسخ", want: "پاکسازی لیست پاسخ"},
		{name: "right-to-left marks around command", input: "\u200f\u061c❯\u200e پنل پاسخ‌ها\u200f", want: "پنل پاسخ‌ها"},
		{name: "preserve Persian ZWNJ inside command", input: "❯ خوش‌آمد خاموش", want: "خوش‌آمد خاموش"},
		{name: "preserve command arguments", input: "❯ تنظیم پاسخ قیمت محصولات", want: "تنظیم پاسخ قیمت محصولات"},
		{name: "ordinary text unchanged", input: "سلام به همه", want: "سلام به همه"},
		{name: "ordinary text with directional mark is unchanged", input: "\u200eاین یک پیام عادی است", want: "\u200eاین یک پیام عادی است"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := normalizeGuideCopiedCommand(test.input); got != test.want {
				t.Errorf("normalizeGuideCopiedCommand(%q) = %q, want %q", test.input, got, test.want)
			}
		})
	}
}

func TestCopiedGuideCommandsAreRecognizedAfterNormalization(t *testing.T) {
	commands := []string{
		"\u200e❯ لیست پاسخ",
		"‎❯ پاکسازی لیست پاسخ",
		"❯ پنل پاسخ‌ها",
		"‎❯ حذف پاسخ قیمت",
		"❯ تنظیم پاسخ قیمت",
		"❯ AnswerPanel",
		"❯ AnswerList",
		"❯ Clean AnswerList",
		"❯ SetAnswer price",
		"❯ DelAnswer price",
	}
	for _, raw := range commands {
		command := normalizeGuideCopiedCommand(raw)
		if !isWolfManagementCommandText(command) {
			t.Errorf("copied guide command %q normalized to %q but was not recognized", raw, command)
		}
	}
}

func TestEntertainmentCommandsArePublic(t *testing.T) {
	commands := []string{
		"فونت سلام", "font hello",
		"ساعت", "time", "تقویم", "date",
		"بیو", "bio", "فال", "fal", "جوک", "joke",
		"شعر بهار", "poem spring",
		"اذان تهران", "azan London",
		"آیدی", "id", "ترجمه فارسی", "tr en",
		"اطلاعات", "info", "تاریخ عضویت", "JoinDate",
		"تنظیم لقب فسقلی", "SetNickname cute",
		"لیست لقب", "NicknameList", "Clean Nicknames",
		"اصل @user", "Asl @user", "ثبت اصل مشخصات", "SetAsl details",
		"ثبت اصل سراسری", "SetGlobalAsl", "اصل من", "MyAsl",
		"قوانین", "Rules", "ثبت قوانین متن", "SetRules rules",
		"تگ", "تگ ۲", "Tag 2",
		"ثبت لینک https://t.me/example", "SetLink https://t.me/example",
		"حذف لینک", "DelLink", "ساخت لینک", "CreateLink",
		"سنجاق ۵", "Pin 5", "حذف سنجاق", "Unpin",
		"هواشناسی تهران", "Weather Paris",
		"معنی فسقلی", "getmeans hello",
		"پروفایل کاربر ۳", "getpro 3",
		"تنظیم عکس", "SetPhoto",
		"افزودن استیکر", "AddSticker", "حذف استیکر", "DelSticker",
		"ساخت پک استیکر", "CreatePack", "حذف پک استیکر", "DelPack",
		"لیست پک ها", "لیست پک‌ها", "PackList",
		"استیکر به عکس", "ToPhoto", "استیکر به گیف", "ToGif",
		"ویدیو به استیکر", "ToSticker",
	}
	for _, command := range commands {
		if !isPublicEntertainmentCommand(command) {
			t.Errorf("entertainment command %q is not classified as public", command)
		}
	}
}

func TestRemovedNewsAndCurrencyCommandsAreNotPublic(t *testing.T) {
	for _, command := range []string{"خبر", "اخبار", "news", "نرخ ارز", "currency"} {
		if isPublicEntertainmentCommand(command) {
			t.Errorf("removed entertainment command %q is still public", command)
		}
	}
}

func TestEchoCommandsAreRestrictedToFourBotRoles(t *testing.T) {
	commands := []string{"اکو سلام", "بگو سلام", "بگوو سلام", "echo hello"}
	for _, command := range commands {
		if isPublicEntertainmentCommand(command) {
			t.Errorf("echo command %q must not be public", command)
		}
		if got := botAdminCapabilityForText(command); got != botCommandCapabilityEcho {
			t.Errorf("botAdminCapabilityForText(%q) = %q, want %q", command, got, botCommandCapabilityEcho)
		}
	}

	ownerRoles := []string{groupRoleSuperOwner, groupRoleGroupOwner, groupRoleBotOwner}
	for _, role := range ownerRoles {
		if !botCommandRoleAllowed(role, botCommandCapabilityEcho) {
			t.Errorf("owner role %q must be allowed to use echo", role)
		}
	}

	blockedRoles := []string{groupRoleMember, groupRoleSpecial, ""}
	for _, role := range blockedRoles {
		if botCommandRoleAllowed(role, botCommandCapabilityEcho) {
			t.Errorf("non-office role %q must not have built-in echo access", role)
		}
	}
	if botCommandRoleAllowed(groupRoleAdmin, botCommandCapabilityEcho) {
		t.Fatal("bot managers must use the dedicated per-group echo capability, not a built-in role grant")
	}
	if !botAdminCapabilityAllowsBroadCommand(botCommandCapabilityEcho, botCommandCapabilityEcho) {
		t.Fatal("the dedicated echo capability must authorize the echo command")
	}
	if botAdminCapabilityAllowsBroadCommand(botCommandCapabilityEcho, botCommandCapabilityEntertainment) {
		t.Fatal("the general entertainment capability must not grant echo")
	}
}
