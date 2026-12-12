package keyboards

import tele "gopkg.in/telebot.v4"

const (
	CreatorGroups    = "👥 مدیریت گروه‌ها"
	CreatorMandatory = "📢 مدیریت کانال و گروه اجباری"
	OwnerGroup       = "⚙️ مدیریت گروه"
	OwnerAdmins      = "🛡️ مدیریت مدیران"
	OwnerSpecial     = "⭐ مدیریت ویژه"
	OwnerMembers     = "👥 مدیریت اعضا"
)

// CreatorPanel contains only the two buttons explicitly approved for phase one.
func CreatorPanel() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	groups := m.Text(CreatorGroups)
	groups.Style = tele.ButtonStylePrimary
	mandatory := m.Text(CreatorMandatory)
	mandatory.Style = tele.ButtonStyleSuccess
	m.Reply(m.Row(groups, mandatory))
	return m
}

// GroupOwnerPanel contains only the four buttons explicitly approved for phase one.
func GroupOwnerPanel() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	group := m.Text(OwnerGroup)
	group.Style = tele.ButtonStylePrimary
	admins := m.Text(OwnerAdmins)
	admins.Style = tele.ButtonStyleSuccess
	special := m.Text(OwnerSpecial)
	special.Style = tele.ButtonStyleSuccess
	members := m.Text(OwnerMembers)
	members.Style = tele.ButtonStylePrimary
	m.Reply(m.Row(group, admins), m.Row(special, members))
	return m
}
