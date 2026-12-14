package handlers

import (
	"fmt"
	"html"
)

const (
	msgTargetNotInGroup        = "⛔ کاربر در گروه حضور ندارد؛ ابتدا باید عضو گروه شود تا امکان اجرای این دستور فراهم شود."
	msgTargetMembershipUnknown = "⚠️ وضعیت عضویت کاربر در گروه قابل بررسی نیست. لطفاً دسترسی‌های ربات را بررسی کنید."
	msgBanFailed               = "❌ اجرای مسدودسازی ناموفق بود: "
	msgUnbanFailed             = "❌ رفع مسدودسازی ناموفق بود: "
	msgMuteFailed              = "❌ اعمال محدودیت سکوت ناموفق بود: "
	msgUnmuteFailed            = "❌ رفع محدودیت سکوت ناموفق بود: "

	msgGroupLookupFailed      = "❌ بررسی اطلاعات گروه ناموفق بود: "
	msgGroupProvisionFailed   = "❌ آماده‌سازی پایگاه داده گروه ناموفق بود: "
	msgGroupDatabaseFailed    = "❌ اتصال به پایگاه داده اختصاصی گروه ناموفق بود: "
	msgPermissionCheckFailed  = "⚠️ بررسی مجوز اجرای دستور ناموفق بود."
	msgNoModerationPermission = "⛔ شما مجوز اجرای دستورات مدیریتی Wolf Security را ندارید."
	msgAdminsListFailed       = "❌ دریافت فهرست مدیران ناموفق بود."
	msgSpecialListFailed      = "❌ دریافت فهرست کاربران ویژه ناموفق بود."
	msgProtectedAccount       = "⛔ این حساب محافظت‌شده است و این عملیات روی آن اجرا نمی‌شود."
	msgTargetRoleCheckFailed  = "⚠️ بررسی سطح دسترسی کاربر هدف ناموفق بود."
	msgPeerAdminActionDenied  = "⛔ مدیران هم‌سطح نمی‌توانند یکدیگر را بن، سکوت یا اخطار کنند."
	msgAddAdminFailed         = "❌ ثبت مدیر ناموفق بود: "
	msgAdminNotFound          = "❌ این کاربر در فهرست مدیران ربات وجود ندارد."
	msgSpecialAddFailed       = "❌ ثبت کاربر ویژه ناموفق بود."
	msgSpecialDurationInvalid = "❌ مدت اعتبار واردشده بیش از محدوده قابل ذخیره است."
	msgSpecialNotFound        = "❌ این کاربر در فهرست ویژه وجود ندارد."
	msgWarningsClearFailed    = "❌ حذف اخطارها ناموفق بود: "
	msgNoWarnings             = "ℹ️ برای این کاربر اخطاری ثبت نشده است."
	msgWarningAddFailed       = "❌ ثبت اخطار ناموفق بود."
)

func messageUserBanned(target string) string {
	return fmt.Sprintf("🚫 کاربر «%s» با موفقیت از گروه مسدود شد.", html.EscapeString(target))
}

func messageUserUnbanned(target string) string {
	return fmt.Sprintf("✅ کاربر «%s» با موفقیت رفع مسدودی شد.", html.EscapeString(target))
}

func messageUserMuted(target string) string {
	return fmt.Sprintf("🔇 محدودیت ارسال پیام برای کاربر «%s» با موفقیت اعمال شد.", html.EscapeString(target))
}

func messageUserUnmuted(target string) string {
	return fmt.Sprintf("✅ محدودیت سکوت کاربر «%s» با موفقیت لغو شد و دسترسی‌های پیشین او بازیابی شدند.", html.EscapeString(target))
}

func messageTemporaryBan(target string, minutes int64, until string) string {
	return fmt.Sprintf("🚫 کاربر «%s» به مدت %s دقیقه از گروه مسدود شد.\n⏰ زمان رفع خودکار مسدودی: <code>%s</code>", html.EscapeString(target), persianDigits(fmt.Sprintf("%d", minutes)), until)
}

func messageTemporaryMute(target string, minutes int64, until string) string {
	return fmt.Sprintf("🔇 محدودیت ارسال پیام برای کاربر «%s» به مدت %s دقیقه اعمال شد.\n⏰ زمان رفع خودکار سکوت: <code>%s</code>", html.EscapeString(target), persianDigits(fmt.Sprintf("%d", minutes)), until)
}

func messageAdminAdded(target string, userID int64) string {
	return fmt.Sprintf("✅ کاربر «%s» با شناسه <code>%s</code> به مدیران ربات این گروه افزوده شد.", html.EscapeString(target), persianDigits(fmt.Sprintf("%d", userID)))
}

func messageAdminRemoved(target string) string {
	return fmt.Sprintf("✅ دسترسی مدیریتی ربات برای کاربر «%s» با موفقیت لغو شد.", html.EscapeString(target))
}

func messageSpecialAdded(target, detail string) string {
	return fmt.Sprintf("⭐ کاربر «%s» به فهرست کاربران ویژه افزوده شد.\n⏳ اعتبار: %s", html.EscapeString(target), html.EscapeString(detail))
}

func messageSpecialRemoved(target string) string {
	return fmt.Sprintf("✅ وضعیت ویژه کاربر «%s» با موفقیت لغو شد.", html.EscapeString(target))
}

func messageWarningsCleared(count int64, target string) string {
	return fmt.Sprintf("✅ تعداد %s اخطار از سوابق کاربر «%s» حذف شد.", persianDigits(fmt.Sprintf("%d", count)), html.EscapeString(target))
}

func messageWarningAdded(target, reason string, count int64) string {
	return fmt.Sprintf("⚠️ برای کاربر «%s» یک اخطار ثبت شد.\n📝 علت: %s\n🔢 تعداد اخطارهای ثبت‌شده: %s", html.EscapeString(target), html.EscapeString(reason), persianDigits(fmt.Sprintf("%d", count)))
}
