package handlers

import (
	"fmt"
	"strings"

	tele "gopkg.in/telebot.v4"
)

type copyCommand struct {
	label string
	value string
}

// copyCommandsMarkup uses Telegram's inline copy_text buttons. The owner panels
// themselves remain Reply Keyboards; only the explanatory message uses inline
// buttons so a command can be copied with one tap.
func copyCommandsMarkup(commands []copyCommand) *tele.ReplyMarkup {
	markup := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, (len(commands)+1)/2)
	for i := 0; i < len(commands); i += 2 {
		first := markup.CopyText(commands[i].label, commands[i].value)
		first.Style = tele.ButtonStylePrimary
		row := markup.Row(first)
		if i+1 < len(commands) {
			second := markup.CopyText(commands[i+1].label, commands[i+1].value)
			second.Style = tele.ButtonStylePrimary
			row = markup.Row(first, second)
		}
		rows = append(rows, row)
	}
	if len(rows) > 0 {
		markup.Inline(rows...)
	}
	return markup
}

func ownerActionGuide(action string) (string, string, []copyCommand, bool) {
	adminCommands := []copyCommand{
		{"📋 تنظیم با یوزرنیم", "تنظیم مدیر @username"},
		{"📋 تنظیم با ریپلای", "تنظیم مدیر"},
		{"📋 حذف با یوزرنیم", "حذف مدیر @username"},
		{"📋 حذف با ریپلای", "حذف مدیر"},
		{"📋 فهرست مدیران", "فهرست مدیران"},
	}
	specialCommands := []copyCommand{
		{"📋 ویژه دائمی با یوزرنیم", "تنظیم ویژه @username"},
		{"📋 ویژه دائمی با ریپلای", "تنظیم ویژه"},
		{"📋 ویژه ۶۰ دقیقه با یوزرنیم", "تنظیم ویژه 60 @username"},
		{"📋 ویژه ۶۰ دقیقه با ریپلای", "تنظیم ویژه 60"},
		{"📋 حذف ویژه با یوزرنیم", "حذف ویژه @username"},
		{"📋 حذف ویژه با ریپلای", "حذف ویژه"},
		{"📋 فهرست ویژه", "فهرست ویژه"},
	}
	banCommands := []copyCommand{
		{"📋 بن دائمی", "بن @username"},
		{"📋 بن موقت ۶۰ دقیقه", "بن 60 @username"},
		{"📋 سیک دائمی", "سیک @username"},
		{"📋 سیک موقت ۶۰ دقیقه", "سیک 60 @username"},
		{"📋 اخراج دائمی", "اخراج @username"},
		{"📋 اخراج موقت ۶۰ دقیقه", "اخراج 60 @username"},
		{"📋 رفع بن", "رفع بن @username"},
		{"📋 حذف بن", "حذف بن @username"},
		{"📋 رفع سیک", "رفع سیک @username"},
		{"📋 حذف سیک", "حذف سیک @username"},
		{"📋 رفع کیک", "رفع کیک @username"},
		{"📋 حذف کیک", "حذف کیک @username"},
		{"📋 رفع اخراج", "رفع اخراج @username"},
		{"📋 حذف اخراج", "حذف اخراج @username"},
		{"📋 بن با ریپلای", "بن"},
		{"📋 سیک با ریپلای", "سیک"},
		{"📋 اخراج با ریپلای", "اخراج"},
		{"📋 بن موقت با ریپلای", "بن 60"},
		{"📋 رفع بن با ریپلای", "رفع بن"},
	}
	muteCommands := []copyCommand{
		{"📋 سکوت دائمی", "سکوت @username"},
		{"📋 سکوت موقت ۶۰ دقیقه", "سکوت 60 @username"},
		{"📋 رفع سکوت", "رفع سکوت @username"},
		{"📋 حذف سکوت", "حذف سکوت @username"},
		{"📋 سکوت با ریپلای", "سکوت"},
		{"📋 سکوت موقت با ریپلای", "سکوت 60"},
		{"📋 رفع سکوت با ریپلای", "رفع سکوت"},
	}
	warningCommands := []copyCommand{
		{"📋 اخطار با علت", "اخطار @username تبلیغ"},
		{"📋 اخطار با ریپلای", "اخطار تبلیغ"},
		{"📋 حذف اخطار", "حذف اخطار @username"},
		{"📋 حذف اخطارها", "حذف اخطارها @username"},
		{"📋 حذف اخطار با ریپلای", "حذف اخطار"},
	}

	switch action {
	case "add_admin":
		return "🛡️ <b>راهنمای تنظیم مدیر</b>", "کاربر را به فهرست مدیران اختصاصی Wolf Security در همین گروه اضافه می‌کند؛ این کار او را ادمین تلگرام نمی‌کند. کاربر باید عضو گروه باشد. در همین صفحه دستور حذف و فهرست مدیران هم قرار دارد.", adminCommands, true
	case "remove_admin":
		return "🛡️ <b>راهنمای حذف مدیر</b>", "دسترسی اجرای دستورات مدیریتی Wolf Security از کاربر گرفته می‌شود؛ نقش ادمین تلگرام او تغییر نمی‌کند. دستور افزودن مجدد و مشاهده فهرست نیز در همین صفحه است.", adminCommands, true
	case "list_admin":
		return "📋 <b>راهنمای فهرست مدیران</b>", "فهرست مدیران اختصاصی ربات در همین گروه را همراه شناسه و یوزرنیم نمایش می‌دهد. دستورهای افزودن و حذف نیز در همین صفحه قابل کپی هستند.", adminCommands, true
	case "add_special":
		return "⭐ <b>راهنمای تنظیم ویژه</b>", "کاربر را بدون تاریخ انقضا به فهرست ویژه همین گروه اضافه می‌کند. در همین صفحه نسخه زمان‌دار، حذف و فهرست کاربران ویژه هم آمده است.", specialCommands, true
	case "add_special_timed":
		return "⏳ <b>راهنمای تنظیم ویژه زمان‌دار</b>", "مدت اعتبار بر حسب دقیقه است؛ ۶۰ یعنی یک ساعت و ۱۴۴۰ یعنی یک روز. بعد از انقضا، کاربر دیگر در فهرست ویژه فعال نمایش داده نمی‌شود. دستور حذف و تمدید نیز در همین صفحه است.", specialCommands, true
	case "remove_special":
		return "🗑 <b>راهنمای حذف ویژه</b>", "امتیاز ویژه کاربر را از فهرست همین گروه حذف می‌کند. برای افزودن دائمی یا زمان‌دار، از دستورهای همین صفحه استفاده کنید.", specialCommands, true
	case "list_special":
		return "📋 <b>راهنمای فهرست ویژه</b>", "کاربران ویژه فعال، شناسه‌ها و زمان انقضای آن‌ها را نمایش می‌دهد. دستورهای افزودن، تمدید و حذف نیز در همین صفحه قابل کپی هستند.", specialCommands, true
	case "ban":
		return "🚫 <b>راهنمای بن دائمی</b>", "کاربر را از گروه اخراج و دسترسی ورود مجدد او را مسدود می‌کند. برای برگشت دادن کاربر، یکی از دستورهای رفع بن را اجرا کنید. همه نام‌های معادل و نسخه زمان‌دار در همین صفحه هستند.", banCommands, true
	case "ban_timed":
		return "⏱ <b>راهنمای بن موقت</b>", "عدد بعد از دستور، مدت بن بر حسب دقیقه است. مثلاً ۶۰ یعنی یک ساعت. پس از پایان زمان، رفع بن خودکار انجام می‌شود. تمام دستورهای جایگزین و رفع بن در همین صفحه آمده‌اند.", banCommands, true
	case "unban":
		return "✅ <b>راهنمای رفع بن</b>", "مسدودیت ورود کاربر را برمی‌دارد و زمان‌بندی رفع بن قبلی او را لغو می‌کند. کاربر می‌تواند در حال حاضر بیرون گروه باشد. دستورهای بن دائمی و موقت نیز در همین صفحه هستند.", banCommands, true
	case "mute":
		return "🔇 <b>راهنمای سکوت دائمی</b>", "ارسال پیام و رسانه را برای عضو گروه محدود می‌کند. برای برداشتن محدودیت از «رفع سکوت» یا «حذف سکوت» استفاده کنید. نسخه موقت نیز در همین صفحه است.", muteCommands, true
	case "mute_timed":
		return "⏱ <b>راهنمای سکوت موقت</b>", "عدد مدت بر حسب دقیقه است؛ ۶۰ یعنی یک ساعت. پس از پایان زمان، محدودیت به‌صورت خودکار برداشته می‌شود. دستورهای سکوت دائمی و رفع سکوت هم در همین صفحه هستند.", muteCommands, true
	case "unmute":
		return "🔊 <b>راهنمای رفع سکوت</b>", "محدودیت ارسال پیام کاربر را برمی‌دارد و زمان‌بندی رفع سکوت قبلی او را لغو می‌کند. کاربر باید عضو گروه باشد؛ اگر بن است، ابتدا رفع بن را اجرا کنید.", muteCommands, true
	case "warn":
		return "⚠️ <b>راهنمای ثبت اخطار</b>", "برای کاربر اخطار با علت ثبت می‌کند. با ریپلای، علت را بعد از دستور بنویسید؛ بدون ریپلای شناسه یا یوزرنیم را همراه علت ارسال کنید. حذف تمام اخطارها نیز در همین صفحه است.", warningCommands, true
	case "clear_warnings":
		return "🧹 <b>راهنمای حذف اخطارها</b>", "تمام اخطارهای ثبت‌شده برای کاربر را از سوابق اخطار همین گروه پاک می‌کند؛ گزارش انجام عملیات در رخدادهای مدیریتی باقی می‌ماند. دستور ثبت اخطار هم در همین صفحه است.", warningCommands, true
	default:
		return "", "", nil, false
	}
}

func (h *Handler) sendOwnerActionGuide(c tele.Context, action string) error {
	title, description, commands, ok := ownerActionGuide(action)
	if !ok {
		return fmt.Errorf("unknown owner action guide %q", action)
	}
	body := title + "\n\n" + description + "\n\n<b>دستورهای قابل کپی</b>\nروی هر دکمه زیر بزنید تا متن دستور کپی شود؛ سپس آن را در گروه ارسال کنید. برای دستورهای بدون هدف، روی پیام کاربر ریپلای کنید.\n\n" + strings.Join(copyCommandLabels(commands), "\n")
	return c.Send(body, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: copyCommandsMarkup(commands)})
}

func copyCommandLabels(commands []copyCommand) []string {
	labels := make([]string, 0, len(commands))
	for _, command := range commands {
		labels = append(labels, "• "+command.label+": <code>"+htmlEscape(command.value)+"</code>")
	}
	return labels
}

func htmlEscape(value string) string {
	value = strings.ReplaceAll(value, "&", "&amp;")
	value = strings.ReplaceAll(value, "<", "&lt;")
	value = strings.ReplaceAll(value, ">", "&gt;")
	return value
}

func groupCommandGuide() []copyCommand {
	return []copyCommand{
		{"📋 تنظیم مدیر با یوزرنیم", "تنظیم مدیر @username"},
		{"📋 تنظیم مدیر با ریپلای", "تنظیم مدیر"},
		{"📋 فهرست مدیران", "فهرست مدیران"},
		{"📋 حذف مدیر با یوزرنیم", "حذف مدیر @username"},
		{"📋 حذف مدیر با ریپلای", "حذف مدیر"},
		{"📋 تنظیم ویژه دائمی", "تنظیم ویژه @username"},
		{"📋 تنظیم ویژه دائمی با ریپلای", "تنظیم ویژه"},
		{"📋 تنظیم ویژه ۶۰ دقیقه", "تنظیم ویژه 60 @username"},
		{"📋 تنظیم ویژه ۶۰ دقیقه با ریپلای", "تنظیم ویژه 60"},
		{"📋 فهرست ویژه", "فهرست ویژه"},
		{"📋 حذف ویژه با یوزرنیم", "حذف ویژه @username"},
		{"📋 حذف ویژه با ریپلای", "حذف ویژه"},
		{"📋 بن دائمی", "بن @username"},
		{"📋 بن دائمی با ریپلای", "بن"},
		{"📋 بن موقت ۶۰ دقیقه", "بن 60 @username"},
		{"📋 بن موقت ۶۰ دقیقه با ریپلای", "بن 60"},
		{"📋 سیک دائمی", "سیک @username"},
		{"📋 سیک موقت ۶۰ دقیقه", "سیک 60 @username"},
		{"📋 اخراج دائمی", "اخراج @username"},
		{"📋 اخراج موقت ۶۰ دقیقه", "اخراج 60 @username"},
		{"📋 رفع بن", "رفع بن @username"},
		{"📋 حذف بن", "حذف بن @username"},
		{"📋 رفع سیک", "رفع سیک @username"},
		{"📋 حذف سیک", "حذف سیک @username"},
		{"📋 رفع کیک", "رفع کیک @username"},
		{"📋 حذف کیک", "حذف کیک @username"},
		{"📋 رفع اخراج", "رفع اخراج @username"},
		{"📋 حذف اخراج", "حذف اخراج @username"},
		{"📋 رفع بن با ریپلای", "رفع بن"},
		{"📋 سکوت دائمی", "سکوت @username"},
		{"📋 سکوت دائمی با ریپلای", "سکوت"},
		{"📋 سکوت موقت ۶۰ دقیقه", "سکوت 60 @username"},
		{"📋 سکوت موقت ۶۰ دقیقه با ریپلای", "سکوت 60"},
		{"📋 رفع سکوت", "رفع سکوت @username"},
		{"📋 حذف سکوت", "حذف سکوت @username"},
		{"📋 رفع سکوت با ریپلای", "رفع سکوت"},
		{"📋 اخطار با علت", "اخطار @username علت"},
		{"📋 اخطار با ریپلای", "اخطار علت"},
		{"📋 حذف اخطار", "حذف اخطار @username"},
		{"📋 حذف اخطارها", "حذف اخطارها @username"},
		{"📋 حذف اخطار با ریپلای", "حذف اخطار"},
	}
}

func (h *Handler) sendGroupCommandGuide(c tele.Context) error {
	commands := groupCommandGuide()
	body := "<b>🐺 دستورات مدیریتی Wolf Security</b>\n\n" +
		"دستورها را در همین گروه بفرستید. می‌توانید روی پیام کاربر ریپلای کنید یا شناسه عددی/یوزرنیم شناخته‌شده او را بعد از دستور قرار دهید.\n\n" +
		strings.Join(copyCommandLabels(commands), "\n") +
		"\n\nبرای دستورهای زمان‌دار، عدد مدت بر حسب دقیقه است؛ مثلاً ۶۰ یعنی یک ساعت. دستورهای رفع بن و رفع سکوت زمان‌بندی قبلی را نیز لغو می‌کنند."
	return c.Send(body, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: copyCommandsMarkup(commands)})
}

// ownerSectionGuideData returns the help content and copyable commands for a
// section. It is intentionally separate from the sending function for testing.
func ownerSectionGuideData(section string) (string, string, []copyCommand, bool) {
	switch section {
	case "admins":
		return "🛡️ <b>راهنمای مدیریت مدیران اختصاصی</b>", "مدیر اختصاصی می‌تواند دستورهای مدیریتی Wolf Security را در همین گروه اجرا کند. این نقش، ادمین تلگرام ایجاد نمی‌کند و فقط در همین گروه اعتبار دارد.", []copyCommand{
			{"📋 افزودن مدیر با یوزرنیم", "تنظیم مدیر @username"},
			{"📋 افزودن مدیر با ریپلای", "تنظیم مدیر"},
			{"📋 فهرست مدیران", "فهرست مدیران"},
			{"📋 حذف مدیر با یوزرنیم", "حذف مدیر @username"},
			{"📋 حذف مدیر با ریپلای", "حذف مدیر"},
		}, true
	case "special":
		return "⭐ <b>راهنمای مدیریت کاربران ویژه</b>", "کاربر ویژه در فهرست اختصاصی همین گروه ثبت می‌شود. اعتبار می‌تواند نامحدود یا زمان‌دار باشد؛ مدت زمان بر حسب دقیقه است.", []copyCommand{
			{"📋 ویژه دائمی", "تنظیم ویژه @username"},
			{"📋 ویژه دائمی با ریپلای", "تنظیم ویژه"},
			{"📋 ویژه ۶۰ دقیقه‌ای", "تنظیم ویژه 60 @username"},
			{"📋 ویژه ۶۰ دقیقه‌ای با ریپلای", "تنظیم ویژه 60"},
			{"📋 فهرست کاربران ویژه", "فهرست ویژه"},
			{"📋 حذف ویژه", "حذف ویژه @username"},
			{"📋 حذف ویژه با ریپلای", "حذف ویژه"},
		}, true
	case "members":
		return "👥 <b>راهنمای مدیریت اعضای گروه</b>", "برای هدف‌گیری عضو می‌توانید روی پیام او ریپلای کنید یا شناسه عددی/یوزرنیم شناخته‌شده را بعد از دستور بنویسید. اعداد زمان‌دار بر حسب دقیقه هستند.", groupCommandGuide(), true
	default:
		return "", "", nil, false
	}
}

// sendOwnerSectionGuide sends help as a normal chat message. Copy-text buttons
// are attached to the guide message; the Reply Keyboard has no separate help button.
func (h *Handler) sendOwnerSectionGuide(c tele.Context, section string) error {
	title, description, commands, ok := ownerSectionGuideData(section)
	if !ok {
		return fmt.Errorf("unknown owner section guide %q", section)
	}
	body := title + "\n\n" + description + "\n\n<b>دستورهای این بخش</b>\nروی دکمه هر دستور بزنید تا متن آن کپی شود؛ سپس دستور را در گروه ارسال کنید.\n\n" + strings.Join(copyCommandLabels(commands), "\n")
	return c.Send(body, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: copyCommandsMarkup(commands)})
}
