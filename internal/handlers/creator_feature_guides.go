package handlers

import (
	"fmt"

	tele "gopkg.in/telebot.v4"
)

func creatorFeatureGuide(feature string) (string, bool) {
	switch feature {
	case "stats":
		return "<b>📊 راهنمای گزارش و آمار</b>\n\nاین بخش تعداد مالکان فعال و غیرفعال، گروه‌های ثبت‌شده، کاربران شناخته‌شده و مقصدهای جوین اجباری را از دیتابیس مرکزی می‌خواند. سپس آمار تجمیعی اعضا، مدیران، کاربران ویژه و اخطارهای گروه‌ها را نمایش می‌دهد. این صفحه فقط گزارش است و اطلاعات گروه‌ها را تغییر نمی‌دهد.", true
	case "security":
		return "<b>🛡️ راهنمای مدیریت امنیت و دسترسی</b>\n\nاین بخش وضعیت فعال یا غیرفعال بودن مالکان و گروه‌های ثبت‌شده را نمایش می‌دهد. برای فعال‌سازی، غیرفعال‌سازی یا حذف یک مالک، به «مدیریت گروه‌ها» بروید. تغییر وضعیت در گزارش رخدادها ثبت می‌شود.", true
	case "server":
		return "<b>🖥️ راهنمای مدیریت سرور</b>\n\nاین بخش نام میزبان، سیستم‌عامل و معماری، مصرف CPU و RAM، فضای دیسک، تعداد Goroutine و وضعیت اتصال MySQL را نمایش می‌دهد. این بخش وضعیت را گزارش می‌کند و دستور خاموش‌کردن یا تغییر سرویس اجرا نمی‌کند.", true
	case "audit":
		return "<b>📜 راهنمای گزارش رخدادها</b>\n\nاین بخش آخرین عملیات ثبت‌شده در سامانه مرکزی و دیتابیس گروه‌ها را نشان می‌دهد؛ از جمله ثبت/حذف مالک، تغییر دسترسی‌ها، پشتیبان‌گیری و اقدامات مدیریتی اعضا. برای بررسی دقیق‌تر، شناسه عامل، زمان، گروه و شرح رخداد را بررسی کنید.", true
	default:
		return "", false
	}
}

func (h *Handler) sendCreatorFeatureGuide(c tele.Context, feature string) error {
	message, ok := creatorFeatureGuide(feature)
	if !ok {
		return fmt.Errorf("unknown creator feature guide %q", feature)
	}
	return c.Send(message, &tele.SendOptions{ParseMode: tele.ModeHTML})
}
