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

// guideCommandLines renders commands as plain, monospace text. Help messages
// intentionally have no inline keyboard: users copy a command from the message
// and send it in the target group chat.
func guideCommandLines(commands []copyCommand) []string {
	lines := make([]string, 0, len(commands))
	for _, command := range commands {
		label := strings.TrimSpace(strings.TrimPrefix(command.label, "📋"))
		lines = append(lines, "• <b>"+htmlEscape(label)+"</b>\n<code>"+htmlEscape(command.value)+"</code>")
	}
	return lines
}

func buildCommandGuideMessage(title, description string, commands []copyCommand) string {
	var b strings.Builder
	b.WriteString(title)
	b.WriteString("\n\n")
	b.WriteString(description)
	b.WriteString("\n\n<b>دستورهای قابل استفاده در گروه</b>\n")
	b.WriteString(strings.Join(guideCommandLines(commands), "\n"))
	b.WriteString("\n\n<b>روش انتخاب کاربر</b>\n")
	b.WriteString("• ریپلای روی پیام کاربر و ارسال دستور بدون شناسه.\n")
	b.WriteString("• نوشتن یوزرنیم شناخته‌شده برای ربات بعد از دستور؛ نمونه: <code>بن @username</code>.\n")
	b.WriteString("• نوشتن شناسه عددی بعد از دستور؛ نمونه: <code>بن 123456789</code>.\n")
	b.WriteString("• برای دستور زمان‌دار، عدد مدت بر حسب دقیقه است؛ نمونه: <code>بن 60 @username</code> یا با ریپلای <code>بن 60</code>.\n")
	b.WriteString("\nدستورها را در خود گروه ارسال کنید. برای کپی، متن داخل کادر کد را انتخاب و کپی کنید.")
	return b.String()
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
	body := buildCommandGuideMessage(title, description, commands)
	return c.Send(body, &tele.SendOptions{ParseMode: tele.ModeHTML})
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
	description := "این دستورها برای مدیریت اعضا، مدیران اختصاصی، کاربران ویژه و سوابق اخطار همین گروه هستند. دستورهای رفع بن و رفع سکوت، محدودیت و زمان‌بندی مربوط را لغو می‌کنند. مدت‌های زمان‌دار بر حسب دقیقه هستند؛ ۶۰ یعنی یک ساعت."
	body := buildCommandGuideMessage("<b>🐺 دستورات مدیریتی Wolf Security</b>", description, commands)
	return c.Send(body, &tele.SendOptions{ParseMode: tele.ModeHTML})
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

// sendOwnerSectionGuide sends a text-only guide. It does not attach an inline
// keyboard or a separate Help button; commands are displayed as code text.
func (h *Handler) sendOwnerSectionGuide(c tele.Context, section string) error {
	title, description, commands, ok := ownerSectionGuideData(section)
	if !ok {
		return fmt.Errorf("unknown owner section guide %q", section)
	}
	body := buildCommandGuideMessage(title, description, commands)
	return c.Send(body, &tele.SendOptions{ParseMode: tele.ModeHTML})
}
