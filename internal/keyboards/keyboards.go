package keyboards

import tele "gopkg.in/telebot.v4"

const (
	CreatorGroups    = "👥 مدیریت گروه‌ها"
	CreatorMandatory = "📢 مدیریت کانال و گروه اجباری"

	CreatorBackToPanel = "🔙 بازگشت به پنل سازنده"
	CreatorBackStep    = "🔙 بازگشت به مرحله قبل"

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
	OwnerBackToPanel = "🔙 بازگشت به پنل مالک گروه"
)

func styled(m *tele.ReplyMarkup, text string, style tele.ButtonStyle) tele.Btn {
	button := m.Text(text)
	button.Style = style
	return button
}

// CreatorPanel intentionally keeps only the two approved top-level buttons.
func CreatorPanel() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(
		styled(m, CreatorGroups, tele.ButtonStylePrimary),
		styled(m, CreatorMandatory, tele.ButtonStyleSuccess),
	))
	return m
}

func CreatorGroupsMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, CreatorAddOwner, tele.ButtonStyleSuccess), styled(m, CreatorListOwners, tele.ButtonStylePrimary)),
		m.Row(styled(m, CreatorSearchOwner, tele.ButtonStylePrimary), styled(m, CreatorEnableOwner, tele.ButtonStyleSuccess)),
		m.Row(styled(m, CreatorDisableOwner, tele.ButtonStyleDanger), styled(m, CreatorDeleteOwner, tele.ButtonStyleDanger)),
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
		m.Row(styled(m, CreatorBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

// CreatorFlowKeyboard exposes a real Reply Keyboard back action while the creator is entering data.
func CreatorFlowKeyboard() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(styled(m, CreatorBackStep, tele.ButtonStylePrimary)))
	return m
}

// GroupOwnerPanel contains exactly the four approved buttons for group owners.
func GroupOwnerPanel() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, OwnerGroup, tele.ButtonStylePrimary), styled(m, OwnerAdmins, tele.ButtonStyleSuccess)),
		m.Row(styled(m, OwnerSpecial, tele.ButtonStyleSuccess), styled(m, OwnerMembers, tele.ButtonStylePrimary)),
	)
	return m
}

// GroupOwnerSectionBack is shown inside a group-owner section and returns to its dashboard.
func GroupOwnerSectionBack() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(styled(m, OwnerBackToPanel, tele.ButtonStylePrimary)))
	return m
}
