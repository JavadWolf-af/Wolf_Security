package keyboards

import tele "gopkg.in/telebot.v4"

const (
	CreatorGroups          = "👥 مدیریت گروه‌ها"
	CreatorMandatory       = "📢 مدیریت کانال و گروه اجباری"
	CreatorStats           = "📊 گزارش و آمار"
	CreatorBroadcast       = "📣 پیام همگانی"
	CreatorSecurity        = "🛡️ مدیریت امنیت و دسترسی"
	CreatorServer          = "🖥️ مدیریت سرور"
	CreatorAudit           = "📜 گزارش رخدادها"
	CreatorBackup          = "💾 پشتیبان‌گیری و بازیابی"
	CreatorSettings        = "⚙️ تنظیمات عمومی ربات"
	CreatorHelp            = "📖 راهنمای پنل سازنده"
	CreatorGroupsHelp      = "📖 راهنمای مدیریت گروه‌ها"
	CreatorMandatoryHelp   = "📖 راهنمای جوین اجباری"
	CreatorFeatureHelp     = "📖 راهنمای این بخش"
	CreatorBackupHelp      = "📖 راهنمای پشتیبان‌گیری"
	CreatorSettingsHelp    = "📖 راهنمای تنظیمات"
	CreatorBroadcastHelp   = "📖 راهنمای پیام همگانی"
	CreatorFlowHelp        = "📖 راهنمای این مرحله"
	CreatorBackToPanel     = "🔙 بازگشت به پنل سازنده"
	CreatorBackStep        = "🔙 بازگشت به مرحله قبل"
	CreatorBroadcastSend   = "✅ ارسال همگانی"
	CreatorBroadcastCancel = "❌ لغو ارسال"
	CreatorMaintenanceOn   = "🟢 فعال‌سازی تعمیرات"
	CreatorMaintenanceOff  = "🔴 غیرفعال‌سازی تعمیرات"
	CreatorBackupNow       = "📦 ساخت و ارسال پشتیبان"
	CreatorRestoreHelp     = "♻️ دریافت فایل بازیابی"

	CreatorAddOwner     = "➕ ثبت مالک جدید"
	CreatorListOwners   = "📋 فهرست مالکان"
	CreatorSearchOwner  = "🔍 جستجوی مالک"
	CreatorEnableOwner  = "✅ فعال‌سازی مالک"
	CreatorDisableOwner = "⛔ غیرفعال‌سازی مالک"
	CreatorDeleteOwner  = "🗑 حذف مالک"

	MandatoryAddChannel = "📣 افزودن کانال"
	MandatoryAddGroup   = "👥 افزودن گروه"
	MandatoryEdit       = "✏️ تغییر مقصد عضویت"
	MandatoryDelete     = "🗑 حذف مقصد"
	MandatoryCheck      = "🔎 بررسی عضویت"
	MandatoryStatus     = "🔔 وضعیت جوین اجباری"

	OwnerGroup       = "⚙️ مدیریت گروه"
	OwnerAdmins      = "🛡️ مدیریت مدیران"
	OwnerSpecial     = "⭐ مدیریت ویژه"
	OwnerMembers     = "👥 مدیریت اعضا"
	OwnerHelp        = "📖 راهنمای پنل مالک گروه"
	OwnerGroupHelp   = "📖 راهنمای مدیریت گروه"
	OwnerAdminHelp   = "📖 راهنمای مدیریت مدیران"
	OwnerSpecialHelp = "📖 راهنمای کاربران ویژه"
	OwnerMembersHelp = "📖 راهنمای دستورات اعضا"
	OwnerFlowHelp    = "📖 راهنمای ورودی این مرحله"
	OwnerBackToPanel = "🔙 بازگشت به پنل مالک گروه"
	OwnerBackStep    = "🔙 بازگشت به مرحله قبل"

	OwnerAdminAdd      = "➕ تنظیم مدیر"
	OwnerAdminList     = "📋 فهرست مدیران"
	OwnerAdminRemove   = "🗑 حذف مدیر"
	OwnerSpecialAdd    = "➕ تنظیم ویژه"
	OwnerSpecialTimed  = "⏳ تنظیم ویژه زمان‌دار"
	OwnerSpecialList   = "📋 فهرست ویژه"
	OwnerSpecialRemove = "🗑 حذف ویژه"
	OwnerBan           = "🚫 بن دائمی"
	OwnerBanTimed      = "⏱ بن موقت"
	OwnerMute          = "🔇 سکوت دائمی"
	OwnerMuteTimed     = "⏱ سکوت موقت"
	OwnerWarn          = "⚠️ اخطار"
)

func styled(m *tele.ReplyMarkup, text string, style tele.ButtonStyle) tele.Btn {
	button := m.Text(text)
	button.Style = style
	return button
}

func CreatorPanel() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, CreatorGroups, tele.ButtonStylePrimary), styled(m, CreatorMandatory, tele.ButtonStyleSuccess)),
		m.Row(styled(m, CreatorStats, tele.ButtonStylePrimary), styled(m, CreatorBroadcast, tele.ButtonStyleSuccess)),
		m.Row(styled(m, CreatorSecurity, tele.ButtonStylePrimary), styled(m, CreatorServer, tele.ButtonStyleSuccess)),
		m.Row(styled(m, CreatorAudit, tele.ButtonStylePrimary), styled(m, CreatorBackup, tele.ButtonStyleSuccess)),
		m.Row(styled(m, CreatorSettings, tele.ButtonStylePrimary)),
		m.Row(styled(m, CreatorHelp, tele.ButtonStyleSuccess)),
	)
	return m
}

func CreatorGroupsMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, CreatorAddOwner, tele.ButtonStyleSuccess), styled(m, CreatorListOwners, tele.ButtonStylePrimary)),
		m.Row(styled(m, CreatorSearchOwner, tele.ButtonStylePrimary), styled(m, CreatorEnableOwner, tele.ButtonStyleSuccess)),
		m.Row(styled(m, CreatorDisableOwner, tele.ButtonStyleDanger), styled(m, CreatorDeleteOwner, tele.ButtonStyleDanger)),
		m.Row(styled(m, CreatorGroupsHelp, tele.ButtonStyleSuccess)),
		m.Row(styled(m, CreatorBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

func CreatorMandatoryMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, MandatoryAddChannel, tele.ButtonStyleSuccess), styled(m, MandatoryAddGroup, tele.ButtonStylePrimary)),
		m.Row(styled(m, MandatoryEdit, tele.ButtonStylePrimary), styled(m, MandatoryDelete, tele.ButtonStyleDanger)),
		m.Row(styled(m, MandatoryCheck, tele.ButtonStyleSuccess), styled(m, MandatoryStatus, tele.ButtonStylePrimary)),
		m.Row(styled(m, CreatorMandatoryHelp, tele.ButtonStyleSuccess)),
		m.Row(styled(m, CreatorBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

func CreatorFlowKeyboard() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(styled(m, CreatorFlowHelp, tele.ButtonStyleSuccess), styled(m, CreatorBackStep, tele.ButtonStylePrimary)))
	return m
}

func CreatorBroadcastKeyboard() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, CreatorBroadcastSend, tele.ButtonStyleSuccess), styled(m, CreatorBroadcastCancel, tele.ButtonStyleDanger)),
		m.Row(styled(m, CreatorBroadcastHelp, tele.ButtonStylePrimary)),
		m.Row(styled(m, CreatorBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

func CreatorSettingsKeyboard(maintenance bool) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	if maintenance {
		m.Reply(m.Row(styled(m, CreatorMaintenanceOff, tele.ButtonStyleSuccess)), m.Row(styled(m, CreatorSettingsHelp, tele.ButtonStylePrimary)), m.Row(styled(m, CreatorBackToPanel, tele.ButtonStylePrimary)))
	} else {
		m.Reply(m.Row(styled(m, CreatorMaintenanceOn, tele.ButtonStyleDanger)), m.Row(styled(m, CreatorSettingsHelp, tele.ButtonStylePrimary)), m.Row(styled(m, CreatorBackToPanel, tele.ButtonStylePrimary)))
	}
	return m
}

func CreatorFeatureBack() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(styled(m, CreatorFeatureHelp, tele.ButtonStyleSuccess)), m.Row(styled(m, CreatorBackToPanel, tele.ButtonStylePrimary)))
	return m
}

func GroupOwnerPanel() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, OwnerGroup, tele.ButtonStylePrimary), styled(m, OwnerAdmins, tele.ButtonStyleSuccess)),
		m.Row(styled(m, OwnerSpecial, tele.ButtonStyleSuccess), styled(m, OwnerMembers, tele.ButtonStylePrimary)),
		m.Row(styled(m, OwnerHelp, tele.ButtonStyleSuccess)),
	)
	return m
}

func GroupOwnerSectionBack() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(styled(m, OwnerGroupHelp, tele.ButtonStyleSuccess)), m.Row(styled(m, OwnerBackToPanel, tele.ButtonStylePrimary)))
	return m
}

func OwnerAdminsMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, OwnerAdminAdd, tele.ButtonStyleSuccess), styled(m, OwnerAdminList, tele.ButtonStylePrimary)),
		m.Row(styled(m, OwnerAdminRemove, tele.ButtonStyleDanger), styled(m, OwnerAdminHelp, tele.ButtonStyleSuccess)),
		m.Row(styled(m, OwnerBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

func OwnerSpecialMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, OwnerSpecialAdd, tele.ButtonStyleSuccess), styled(m, OwnerSpecialTimed, tele.ButtonStylePrimary)),
		m.Row(styled(m, OwnerSpecialList, tele.ButtonStylePrimary), styled(m, OwnerSpecialRemove, tele.ButtonStyleDanger)),
		m.Row(styled(m, OwnerSpecialHelp, tele.ButtonStyleSuccess)),
		m.Row(styled(m, OwnerBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

func OwnerMembersMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, OwnerBan, tele.ButtonStyleDanger), styled(m, OwnerBanTimed, tele.ButtonStylePrimary)),
		m.Row(styled(m, OwnerMute, tele.ButtonStyleDanger), styled(m, OwnerMuteTimed, tele.ButtonStylePrimary)),
		m.Row(styled(m, OwnerWarn, tele.ButtonStyleSuccess), styled(m, OwnerMembersHelp, tele.ButtonStyleSuccess)),
		m.Row(styled(m, OwnerBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

func OwnerFlowKeyboard() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(styled(m, OwnerFlowHelp, tele.ButtonStyleSuccess), styled(m, OwnerBackStep, tele.ButtonStylePrimary)))
	return m
}

func CreatorBackupMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, CreatorBackupNow, tele.ButtonStyleSuccess), styled(m, CreatorRestoreHelp, tele.ButtonStylePrimary)),
		m.Row(styled(m, CreatorBackupHelp, tele.ButtonStyleSuccess)),
		m.Row(styled(m, CreatorBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

func CreatorRestoreConfirmKeyboard() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(styled(m, "تأیید بازیابی", tele.ButtonStyleDanger), styled(m, "لغو بازیابی", tele.ButtonStylePrimary)))
	return m
}
