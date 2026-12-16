package main

// messages.go centralizes Persian user-facing text, panel copy, command labels, and prompts.
// Edit wording here; keep message flow and business logic in their respective files.

const (
	msgPublicCommandsLockDisabled = "🔓 قفل دستورات عمومی غیرفعال شد."
	msgPublicCommandsLockEnabled  = "🔒 قفل دستورات عمومی فعال شد."
	msgSlashCommandLockDisabled   = "🔓 قفل دستورات اسلش غیرفعال شد."
	msgSlashCommandLockEnabled    = "🔒 قفل دستورات اسلش فعال شد."
	// ReadServerInfo: پیام‌ها و متن‌های مربوط به این بخش
	msgReadServerInfo01 = "نامشخص"
	msgReadServerInfo02 = "%d هسته در دسترس"
	// DiskInfo: پیام‌ها و متن‌های مربوط به این بخش
	msgDiskInfo01 = "%s آزاد از %s"
	// Global: پیام‌ها و متن‌های مربوط به این بخش
	msgGlobal01 = "<b>🐺 WOLF SECURITY</b>\n\nبرای اضافه کردن ربات به گروه خود، لطفاً به سازنده ربات پیام بدهید:\n<a href=\"https://t.me/javadwolf\">@javadwolf</a>\n\n<i>سازنده ربات</i>"
	// Start: پیام‌ها و متن‌های مربوط به این بخش
	msgStart01 = "🚧 ربات موقتاً در حالت تعمیرات است. لطفاً بعداً دوباره تلاش کنید."
	msgStart02 = "⚠️ در حال حاضر بررسی عضویت در مقصد پشتیبانی امکان\u200cپذیر نیست. چند لحظه بعد دوباره /start را بزنید."
	// SendStartDestination: پیام‌ها و متن‌های مربوط به این بخش
	msgSendStartDestination01 = "⚠️ دریافت اطلاعات حساب شما با خطا مواجه شد. لطفاً چند لحظه بعد دوباره /start را ارسال کنید."
	msgSendStartDestination02 = "⛔️ دسترسی مالک گروه شما در حال حاضر غیرفعال است."
	msgSendStartDestination03 = "⚠️ ربات در گروه ثبت\u200cشده ادمین نیست یا مجوزهای لازم را ندارد.\n\nمالک گروه باید ربات را با دسترسی حذف پیام و مسدودسازی اعضا ادمین کند. سپس دوباره /start را ارسال کنید."
	msgSendStartDestination04 = "❌ آماده\u200cسازی پایگاه داده اختصاصی گروه ناموفق بود. لطفاً با سازنده ربات تماس بگیرید."
	// CreatorDashboard: پیام‌ها و متن‌های مربوط به این بخش
	msgCreatorDashboard01 = "ثبت نشده"
	msgCreatorDashboard02 = "ندارد"
	msgCreatorDashboard03 = "<b>🐺 WOLF SECURITY | پنل سازنده</b>\n\n<b>👑 اطلاعات سازنده</b>\n👤 نام: <b>%s</b>\n🔗 نام کاربری: <code>%s</code>\n🆔 شناسه: <code>%d</code>\n\n<b>🖥️ مشخصات سرور</b>\n🏷️ نام میزبان: <code>%s</code>\n⚙️ سیستم: <code>%s</code>\n🧠 پردازنده: <code>%s</code>\n💾 حافظه مصرفی / کل: <code>%s</code>\n💿 فضای آزاد / کل: <code>%s</code>\n\n<b>📊 آمار سامانه</b>\n👑 مالکان فعال: <code>%d</code>\n🛡️ گروه\u200cهای فعال: <code>%d</code>\n\n<i>سامانه مدیریت و امنیت گروه\u200cهای تلگرام</i>"
	// GroupDashboard: پیام‌ها و متن‌های مربوط به این بخش
	// PanelButton: پیام‌ها و متن‌های مربوط به این بخش
	msgPanelButton01 = "🚧 ربات موقتاً در حالت تعمیرات است. لطفاً بعداً تلاش کنید."
	msgPanelButton02 = "تأیید بازیابی"
	msgPanelButton03 = "لغو بازیابی"
	msgPanelButton04 = "عملیات بازیابی لغو شد."
	msgPanelButton05 = "به منوی پشتیبان\u200cگیری بازگشتید."
	msgPanelButton06 = "عملیات پیام همگانی لغو شد."
	msgPanelButton07 = "لغو"
	msgPanelButton08 = "انصراف"
	msgPanelButton09 = "عملیات لغو شد."
	msgPanelButton10 = "عملیات فعالی وجود ندارد."
	// HandleCreatorFeatureButton: پیام‌ها و متن‌های مربوط به این بخش
	msgHandleCreatorFeatureButton01 = "❌ دریافت آمار سامانه ناموفق بود."
	msgHandleCreatorFeatureButton02 = "❌ دریافت فهرست گروه\u200cها برای محاسبه آمار ناموفق بود."
	msgHandleCreatorFeatureButton03 = "<b>📊 گزارش و آمار Wolf Security</b>\n\n👑 مالکان فعال: <code>%d</code>\n⛔ مالکان غیرفعال: <code>%d</code>\n🛡 گروه\u200cهای فعال: <code>%d</code>\n👤 کاربران شناخته\u200cشده: <code>%d</code>\n📢 مقصدهای جوین اجباری فعال: <code>%d</code>\n\n<b>آمار تجمیعی گروه\u200cها</b>\n👥 اعضای ثبت\u200cشده: <code>%d</code>\n🛡 مدیران ربات: <code>%d</code>\n⭐ کاربران ویژه فعال: <code>%d</code>\n⚠️ اخطارهای ثبت\u200cشده: <code>%d</code>"
	msgHandleCreatorFeatureButton04 = "📣 پیام همگانی را ارسال کنید. متن، عکس، ویدئو و فایل پشتیبانی می\u200cشود. پیام برای مالکان فعال ثبت\u200cشده ارسال خواهد شد."
	msgHandleCreatorFeatureButton05 = "❌ دریافت وضعیت دسترسی\u200cها ناموفق بود."
	msgHandleCreatorFeatureButton06 = "❌ دریافت فهرست مالکان ناموفق بود."
	msgHandleCreatorFeatureButton07 = "<b>🛡️ مدیریت امنیت و دسترسی</b>\n\n✅ مالکان فعال: <code>%d</code>\n⛔ مالکان غیرفعال: <code>%d</code>\n🛡 گروه\u200cهای فعال: <code>%d</code>\n\n<b>وضعیت مالکان اخیر</b>"
	msgHandleCreatorFeatureButton08 = "⛔ غیرفعال"
	msgHandleCreatorFeatureButton09 = "✅ فعال"
	msgHandleCreatorFeatureButton10 = "بدون نام"
	msgHandleCreatorFeatureButton11 = "\n\nبرای تغییر وضعیت هر مالک از بخش «مدیریت گروه\u200cها» و دکمه\u200cهای فعال\u200cسازی/غیرفعال\u200cسازی استفاده کنید."
	msgHandleCreatorFeatureButton12 = "<b>🖥️ مدیریت سرور</b>\n\n🏷 میزبان: <code>%s</code>\n⚙️ سیستم: <code>%s</code>\n🧠 CPU: <code>%s</code>\n💾 RAM: <code>%s</code>\n💿 دیسک: <code>%s</code>\n🧵 Goroutine: <code>%d</code>\n🗄 MySQL: ⛔ %s"
	msgHandleCreatorFeatureButton13 = "<b>🖥️ مدیریت سرور</b>\n\n🏷 میزبان: <code>%s</code>\n⚙️ سیستم: <code>%s</code>\n🧠 CPU: <code>%s</code>\n💾 RAM: <code>%s</code>\n💿 دیسک: <code>%s</code>\n🧵 Goroutine: <code>%d</code>\n🗄 MySQL: ✅ متصل"
	msgHandleCreatorFeatureButton14 = "❌ دریافت گزارش رخدادها ناموفق بود."
	msgHandleCreatorFeatureButton15 = "<b>📜 آخرین رخدادهای سامانه و گروه\u200cها</b>"
	msgHandleCreatorFeatureButton16 = "\n\nهنوز رخدادی ثبت نشده است."
	msgHandleCreatorFeatureButton17 = "💾 یکی از عملیات پشتیبان\u200cگیری یا بازیابی را انتخاب کنید."
	msgHandleCreatorFeatureButton18 = "❌ ساخت پشتیبان ناموفق بود: "
	msgHandleCreatorFeatureButton19 = "⚠️ فایل پشتیبان از محدودیت ارسال تلگرام بزرگ\u200cتر است؛ فایل روی سرور ذخیره شد."
	msgHandleCreatorFeatureButton20 = "🐺 پشتیبان Wolf Security (دیتابیس مرکزی و گروه\u200cها)"
	msgHandleCreatorFeatureButton21 = "❌ ارسال فایل پشتیبان ناموفق بود؛ نسخه روی سرور ساخته شد."
	msgHandleCreatorFeatureButton22 = "✅ فایل پشتیبان برای شما ارسال شد."
	msgHandleCreatorFeatureButton23 = "♻️ فایل پشتیبان .sql یا .sql.gz را به همین گفتگوی خصوصی ارسال کنید. فقط فایل\u200cهای حداکثر ۱۹ مگابایت پذیرفته می\u200cشوند. پس از دریافت، قبل از اجرای بازیابی تأیید جداگانه گرفته می\u200cشود."
	msgHandleCreatorFeatureButton24 = "خاموش"
	msgHandleCreatorFeatureButton25 = "روشن"
	msgHandleCreatorFeatureButton26 = "<b>⚙️ تنظیمات عمومی ربات</b>\n\n🚧 حالت تعمیرات: <b>"
	msgHandleCreatorFeatureButton27 = "</b>\n\nدر حالت تعمیرات، کاربران و مالکان گروه امکان استفاده از ربات را ندارند؛ مالک سازنده همچنان دسترسی خواهد داشت."
	msgHandleCreatorFeatureButton28 = "فعال شد"
	msgHandleCreatorFeatureButton29 = "غیرفعال شد"
	msgHandleCreatorFeatureButton30 = "❌ ذخیره تنظیمات ناموفق بود."
	msgHandleCreatorFeatureButton31 = "✅ حالت تعمیرات "
	// HandleCreatorFeatureInput: پیام‌ها و متن‌های مربوط به این بخش
	msgHandleCreatorFeatureInput01 = "دریافت فایل پشتیبان لغو شد."
	msgHandleCreatorFeatureInput02 = "لطفاً فایل پشتیبان با پسوند .sql یا .sql.gz را ارسال کنید؛ برای بازگشت دکمه بازگشت را بزنید."
	msgHandleCreatorFeatureInput03 = "متن پیام نمی\u200cتواند خالی باشد."
	msgHandleCreatorFeatureInput04 = "<b>پیش\u200cنمایش پیام همگانی</b>\n\n"
	msgHandleCreatorFeatureInput05 = "\n\nبرای ارسال نهایی، دکمه تأیید ارسال را بزنید."
	// HandleCreatorFeatureFlowButton: پیام‌ها و متن‌های مربوط به این بخش
	msgHandleCreatorFeatureFlowButton01 = "ارسال پیام همگانی لغو شد."
	msgHandleCreatorFeatureFlowButton02 = "✅ ارسال همگانی پایان یافت.\n\n📨 موفق: %d\n⚠️ ناموفق: %d"
	// HandleCreatorBroadcastMedia: پیام‌ها و متن‌های مربوط به این بخش
	msgHandleCreatorBroadcastMedia01 = "<b>پیش\u200cنمایش پیام همگانی</b>\n\nرسانه انتخاب شد. "
	msgHandleCreatorBroadcastMedia02 = "\nکپشن ندارد؛ رسانه بدون تغییر ارسال می\u200cشود."
	msgHandleCreatorBroadcastMedia03 = "\n\nبرای ارسال به همه مالکان فعال، دکمه تأیید ارسال را بزنید."
	// ReceiveRestoreDocument: پیام‌ها و متن‌های مربوط به این بخش
	msgReceiveRestoreDocument01 = "❌ فقط فایل .sql یا .sql.gz پذیرفته می\u200cشود."
	msgReceiveRestoreDocument02 = "❌ حجم فایل باید کمتر از ۱۹ مگابایت باشد."
	msgReceiveRestoreDocument03 = "❌ دریافت اطلاعات فایل از تلگرام ناموفق بود."
	msgReceiveRestoreDocument04 = "❌ دانلود فایل پشتیبان ناموفق بود."
	msgReceiveRestoreDocument05 = "⚠️ فایل دریافت شد. بازیابی ممکن است داده\u200cهای دیتابیس\u200cهای فعلی را جایگزین کند. فقط اگر از منبع فایل مطمئن هستید، «تأیید بازیابی» را ارسال کنید. برای لغو «لغو بازیابی» را بفرستید."
	// RestoreBackup: پیام‌ها و متن‌های مربوط به این بخش
	msgRestoreBackup01 = "❌ تنظیمات MySQL قابل خواندن نیست."
	msgRestoreBackup02 = "❌ فایل پشتیبان پیدا نشد."
	msgRestoreBackup03 = "❌ فایل فشرده معتبر نیست."
	msgRestoreBackup04 = "❌ بازیابی ناموفق بود: "
	msgRestoreBackup05 = "✅ عملیات بازیابی دیتابیس پایان یافت. اتصال\u200cهای دیتابیس گروه\u200cها در درخواست بعدی دوباره ساخته می\u200cشوند."
	// CreatorFeatureGuide: پیام‌ها و متن‌های مربوط به این بخش
	msgCreatorFeatureGuide01 = "<b>📊 راهنمای گزارش و آمار</b>\n\nاین بخش تعداد مالکان فعال و غیرفعال، گروه\u200cهای ثبت\u200cشده، کاربران شناخته\u200cشده و مقصدهای جوین اجباری را از دیتابیس مرکزی می\u200cخواند. سپس آمار تجمیعی اعضا، مدیران، کاربران ویژه و اخطارهای گروه\u200cها را نمایش می\u200cدهد. این صفحه فقط گزارش است و اطلاعات گروه\u200cها را تغییر نمی\u200cدهد."
	msgCreatorFeatureGuide02 = "<b>🛡️ راهنمای مدیریت امنیت و دسترسی</b>\n\nاین بخش وضعیت فعال یا غیرفعال بودن مالکان و گروه\u200cهای ثبت\u200cشده را نمایش می\u200cدهد. برای فعال\u200cسازی، غیرفعال\u200cسازی یا حذف یک مالک، به «مدیریت گروه\u200cها» بروید. تغییر وضعیت در گزارش رخدادها ثبت می\u200cشود."
	msgCreatorFeatureGuide03 = "<b>🖥️ راهنمای مدیریت سرور</b>\n\nاین بخش نام میزبان، سیستم\u200cعامل و معماری، مصرف CPU و RAM، فضای دیسک، تعداد Goroutine و وضعیت اتصال MySQL را نمایش می\u200cدهد. این بخش وضعیت را گزارش می\u200cکند و دستور خاموش\u200cکردن یا تغییر سرویس اجرا نمی\u200cکند."
	msgCreatorFeatureGuide04 = "<b>📜 راهنمای گزارش رخدادها</b>\n\nاین بخش آخرین عملیات ثبت\u200cشده در سامانه مرکزی و دیتابیس گروه\u200cها را نشان می\u200cدهد؛ از جمله ثبت/حذف مالک، تغییر دسترسی\u200cها، پشتیبان\u200cگیری و اقدامات مدیریتی اعضا. برای بررسی دقیق\u200cتر، شناسه عامل، زمان، گروه و شرح رخداد را بررسی کنید."
	// ShowCreatorMenu: پیام‌ها و متن‌های مربوط به این بخش
	msgShowCreatorMenu01 = "<b>👥 مدیریت گروه\u200cها</b>\n\nعملیات موردنظر را انتخاب کنید:"
	msgShowCreatorMenu02 = "<b>📢 مدیریت کانال و گروه اجباری</b>\n\nعملیات موردنظر را انتخاب کنید:"
	// PromptCreatorFlow: پیام‌ها و متن‌های مربوط به این بخش
	msgPromptCreatorFlow01 = "🆔 شناسه عددی مالک جدید یا یوزرنیم او (مانند @username) را ارسال کنید.\n\nبرای ثبت با یوزرنیم، مالک باید قبلاً حداقل یک\u200cبار ربات را /start کرده باشد تا ربات بتواند شناسه عددی او را از اطلاعات شناخته\u200cشده بازیابی کند."
	msgPromptCreatorFlow02 = "🏷 گروه مربوط به مالک <code>%s</code> را معرفی کنید.\n\nمی\u200cتوانید یکی از این موارد را بفرستید:\n• شناسه عددی گروه\n• @username عمومی\n• لینک عمومی مثل https://t.me/groupname\n• لینک پیام خصوصی مثل https://t.me/c/...\n• لینک دعوت خصوصی مثل https://t.me/+...\n\nربات باید در گروه ادمین و دارای مجوز حذف پیام و مسدودسازی اعضا باشد."
	msgPromptCreatorFlow03 = "🔒 لینک دعوت خصوصی دریافت شد. تلگرام از طریق Bot API شناسه گروه را مستقیماً از لینک دعوت برنمی\u200cگرداند.\n\nحالا مالک موردنظر باید ربات را به همان گروه اضافه کند، آن را با دسترسی حذف پیام و مسدودسازی اعضا ادمین کند و سپس دستور /wolf_register را داخل همان گروه ارسال کند.\n\nپس از دریافت دستور از مالک ثبت\u200cشونده، شناسه گروه شناسایی و ثبت می\u200cشود."
	msgPromptCreatorFlow04 = "🔍 شناسه عددی، نام کاربری یا نام گروه را برای جستجو ارسال کنید."
	msgPromptCreatorFlow05 = "🆔 شناسه عددی مالک یا یوزرنیم او (مانند @username) را برای فعال\u200cسازی ارسال کنید."
	msgPromptCreatorFlow06 = "🆔 شناسه عددی مالک یا یوزرنیم او (مانند @username) را برای غیرفعال\u200cسازی ارسال کنید."
	msgPromptCreatorFlow07 = "🗑 شناسه عددی یا یوزرنیم مالک (مانند @username) را برای حذف ارسال کنید. حذف فقط دسترسی مالک را پاک می\u200cکند و دیتابیس گروه را نگه می\u200cدارد."
	msgPromptCreatorFlow08 = "⚠️ آیا از حذف رکورد مالک <code>%s</code> مطمئن هستید؟\nبرای تأیید فقط کلمه «حذف» را ارسال کنید."
	msgPromptCreatorFlow09 = "🔎 شناسه عددی، @username یا لینک عمومی/پیام مقصد فعلی را ارسال کنید؛ سپس مقصد جدید را معرفی می\u200cکنید."
	msgPromptCreatorFlow10 = "🔗 شناسه عددی، @username یا لینک تلگرام مقصد جدید را ارسال کنید. لینک عمومی و لینک پیام خصوصی از نوع t.me/c نیز پشتیبانی می\u200cشود."
	msgPromptCreatorFlow11 = "📣 شناسه عددی، @username یا لینک عمومی/پیام خصوصی کانال را ارسال کنید.\n\nربات باید در کانال ادمین باشد تا عضویت کاربران را بررسی کند. لینک دعوت خصوصی به\u200cتنهایی شناسه کانال را مشخص نمی\u200cکند."
	msgPromptCreatorFlow12 = "👥 شناسه عددی، @username یا لینک عمومی/پیام خصوصی گروه را ارسال کنید.\n\nربات باید در گروه ادمین باشد تا عضویت کاربران را بررسی کند. لینک دعوت خصوصی به\u200cتنهایی شناسه گروه را مشخص نمی\u200cکند."
	msgPromptCreatorFlow13 = "🔗 لینک دعوت معتبر این مقصد را با قالب https://t.me/ ارسال کنید."
	msgPromptCreatorFlow14 = "🗑 شناسه عددی، @username یا لینک کانال/گروهی را که باید از جوین اجباری حذف شود ارسال کنید."
	msgPromptCreatorFlow15 = "🆔 شناسه عددی یا یوزرنیم کاربری (مانند @username) را که می\u200cخواهید عضویتش بررسی شود ارسال کنید. کاربر باید قبلاً ربات را /start کرده باشد تا از روی یوزرنیم قابل شناسایی باشد."
	msgPromptCreatorFlow16 = "برای فعال\u200cکردن جوین اجباری «فعال» و برای غیرفعال\u200cکردن آن «غیرفعال» را ارسال کنید."
	msgPromptCreatorFlow17 = "\n\nبرای برگشت به مرحله قبل، دکمه بازگشت را بزنید؛ برای لغو کامل عملیات /cancel را ارسال کنید."
	// SendOwnerList: پیام‌ها و متن‌های مربوط به این بخش
	msgSendOwnerList01 = "📋 <b>فهرست مالکان گروه</b>"
	// FormatOwners: پیام‌ها و متن‌های مربوط به این بخش
	msgFormatOwners01 = "\n\nموردی ثبت نشده است."
	msgFormatOwners02 = "نام پس از اولین /start ثبت می\u200cشود"
	msgFormatOwners03 = "\n\n\u200f<b>👤 نام مالک: %s</b> — %s\n\u200f🔢 ردیف: <code>%d</code>\n\u200f🆔 شناسه مالک: <code>%d</code>\n\u200f🔗 نام کاربری: <code>%s</code>\n\u200f🏷 نام گروه: <b>%s</b>\n\u200f🆔 شناسه گروه: <code>%d</code>"
	msgFormatOwners04 = "\n\n<i>حداکثر ۱۰ مورد اخیر نمایش داده شده است.</i>"
	// OwnerRegistrationError: پیام‌ها و متن‌های مربوط به این بخش
	msgOwnerRegistrationError01 = "⚠️ این مالک یا گروه قبلاً ثبت شده است. فهرست مالکان را بررسی کنید."
	msgOwnerRegistrationError02 = "⛔ ثبت گروه انجام نشد. ابتدا ربات را در گروه ادمین کنید و مجوز حذف پیام و مسدودسازی اعضا را بدهید."
	msgOwnerRegistrationError03 = "❌ ثبت مالک یا ایجاد دیتابیس اختصاصی گروه ناموفق بود. گزارش سرور را بررسی کنید."
	// ShowMandatoryStatus: پیام‌ها و متن‌های مربوط به این بخش
	msgShowMandatoryStatus01 = "❌ دریافت وضعیت جوین اجباری ناموفق بود."
	msgShowMandatoryStatus02 = "<b>🔔 وضعیت جوین اجباری</b>"
	msgShowMandatoryStatus03 = "\n\nهیچ کانال یا گروهی ثبت نشده است."
	msgShowMandatoryStatus04 = "\n\n%d. <b>%s</b>\n🆔 <code>%d</code>\nنوع: %s\nوضعیت: %s"
	msgShowMandatoryStatus05 = "\n\nبرای تغییر وضعیت همه مقصدها، «فعال» یا «غیرفعال» را ارسال کنید. برای برگشت، دکمه بازگشت را بزنید."
	// HandleCreatorFlow: پیام‌ها و متن‌های مربوط به این بخش
	msgHandleCreatorFlow01 = "❌ شناسه عددی مالک باید مثبت باشد."
	msgHandleCreatorFlow02 = "❌ دریافت اطلاعات مالک از دیتابیس ناموفق بود."
	msgHandleCreatorFlow03 = "❌ شناسه عددی یا یوزرنیم معتبر مانند @username ارسال کنید."
	msgHandleCreatorFlow04 = "❌ این یوزرنیم در کاربران شناخته\u200cشده ربات پیدا نشد. مالک باید ابتدا ربات را /start کند؛ سپس دوباره یوزرنیم را ارسال کنید. تلگرام اجازه جستجوی عمومی شناسه کاربران فقط با یوزرنیم را به ربات نمی\u200cدهد."
	msgHandleCreatorFlow05 = "❌ جستجوی مالک در دیتابیس ناموفق بود."
	msgHandleCreatorFlow06 = "این شناسه متعلق به مالک سازنده است و نمی\u200cتواند به\u200cعنوان مالک گروه ثبت شود."
	msgHandleCreatorFlow07 = "❌ ورودی گروه معتبر نیست. شناسه عددی، @username یا لینک معتبر تلگرام ارسال کنید."
	msgHandleCreatorFlow08 = "❌ گروه از تلگرام دریافت نشد. شناسه یا لینک را بررسی کنید و مطمئن شوید ربات به گروه دسترسی دارد و از قبل به آن اضافه شده است."
	msgHandleCreatorFlow09 = "❌ لینک یا شناسه واردشده متعلق به گروه یا سوپرگروه نیست."
	msgHandleCreatorFlow10 = "✅ مالک گروه با موفقیت ثبت شد.\n\n👤 شناسه مالک: <code>%d</code>\n🏷 نام گروه: <b>%s</b>\n🆔 شناسه گروه: <code>%d</code>\n\nدیتابیس و پوشه اختصاصی گروه ساخته شد."
	msgHandleCreatorFlow11 = "⏳ منتظر هستیم مالک ثبت\u200cشونده دستور /wolf_register را داخل همان گروه ارسال کند. ابتدا ربات باید در آن گروه ادمین شده باشد."
	msgHandleCreatorFlow12 = "❌ جستجو با خطا مواجه شد."
	msgHandleCreatorFlow13 = "🔍 <b>نتیجه جستجوی مالکان</b>"
	msgHandleCreatorFlow14 = "❌ مالک با این شناسه یا یوزرنیم پیدا نشد. شناسه عددی یا @username ثبت\u200cشده را ارسال کنید."
	msgHandleCreatorFlow15 = "❌ مالک پیدا نشد یا تغییر وضعیت انجام نشد."
	msgHandleCreatorFlow16 = "✅ دسترسی مالک با شناسه <code>%d</code> %s."
	msgHandleCreatorFlow17 = "حذف"
	msgHandleCreatorFlow18 = "حذف لغو شد."
	msgHandleCreatorFlow19 = "❌ مالک پیدا نشد یا حذف انجام نشد."
	msgHandleCreatorFlow20 = "✅ رکورد مالک <code>%d</code> حذف شد. دیتابیس گروه برای جلوگیری از حذف ناخواسته اطلاعات، باقی می\u200cماند."
	msgHandleCreatorFlow21 = "❌ این کانال یا گروه در فهرست جوین اجباری پیدا نشد. شناسه، یوزرنیم یا لینک مقصد ثبت\u200cشده را بررسی کنید."
	msgHandleCreatorFlow22 = "❌ لینک دعوت خصوصی معتبر مانند https://t.me/+... یا https://t.me/joinchat/... ارسال کنید."
	msgHandleCreatorFlow23 = "❌ مقصد پیدا نشد یا حذف آن ناموفق بود."
	msgHandleCreatorFlow24 = "✅ مقصد از فهرست جوین اجباری حذف شد."
	msgHandleCreatorFlow25 = "❌ کاربر پیدا نشد. شناسه عددی یا @username کاربری را بفرستید که قبلاً ربات را /start کرده باشد."
	msgHandleCreatorFlow26 = "❌ دریافت مقصدهای فعال ناموفق بود."
	msgHandleCreatorFlow27 = "هیچ مقصد فعالی برای جوین اجباری ثبت نشده است."
	msgHandleCreatorFlow28 = "<b>🔎 نتیجه بررسی عضویت کاربر %d</b>"
	msgHandleCreatorFlow29 = "\n\n%s: ⚠️ بررسی ناموفق"
	msgHandleCreatorFlow30 = "⛔ عضو نیست"
	msgHandleCreatorFlow31 = "✅ عضو است"
	msgHandleCreatorFlow32 = "فعال"
	msgHandleCreatorFlow33 = "غیرفعال"
	msgHandleCreatorFlow34 = "برای فعال\u200cکردن «فعال» و برای غیرفعال\u200cکردن «غیرفعال» را ارسال کنید."
	msgHandleCreatorFlow35 = "❌ تغییر وضعیت جوین اجباری ناموفق بود."
	msgHandleCreatorFlow36 = "✅ جوین اجباری برای تمام مقصدهای ثبت\u200cشده "
	// ChatInputErrorMessage: پیام‌ها و متن‌های مربوط به این بخش
	msgChatInputErrorMessage01 = "🔒 لینک دعوت خصوصی به\u200cتنهایی شناسه مقصد را در اختیار Bot API قرار نمی\u200cدهد. برای مقصد خصوصی، ربات را ادمین کنید و شناسه عددی یا لینک پیام خصوصی آن به\u200cشکل https://t.me/c/... را بفرستید."
	msgChatInputErrorMessage02 = "❌ مقصد از تلگرام شناسایی نشد. شناسه عددی، @username، لینک عمومی یا لینک پیام خصوصی https://t.me/c/... را بررسی کنید و مطمئن شوید ربات به مقصد دسترسی دارد."
	// ResolveAndSaveMandatoryChat: پیام‌ها و متن‌های مربوط به این بخش
	msgResolveAndSaveMandatoryChat01 = "❌ مقصد باید کانال، گروه یا سوپرگروه باشد."
	msgResolveAndSaveMandatoryChat02 = "❌ این مقصد کانال نیست. یک کانال وارد کنید."
	msgResolveAndSaveMandatoryChat03 = "❌ این مقصد گروه یا سوپرگروه نیست. یک گروه وارد کنید."
	msgResolveAndSaveMandatoryChat04 = "⛔ برای بررسی قابل\u200cاعتماد عضویت، ربات باید در کانال یا گروه ادمین باشد."
	// PersistMandatoryChat: پیام‌ها و متن‌های مربوط به این بخش
	msgPersistMandatoryChat01 = "❌ ذخیره مقصد ناموفق بود. ممکن است این مقصد قبلاً ثبت شده باشد یا شناسه قبلی وجود نداشته باشد."
	msgPersistMandatoryChat02 = "به فهرست جوین اجباری اضافه شد"
	msgPersistMandatoryChat03 = "با مقصد جدید جایگزین شد"
	msgPersistMandatoryChat04 = "✅ مقصد %s.\n\n🏷 عنوان: <b>%s</b>\n🆔 شناسه: <code>%d</code>\nنوع: %s"
	// RegisterPrivateGroupFromGroup: پیام‌ها و متن‌های مربوط به این بخش
	msgRegisterPrivateGroupFromGroup01 = "این دستور باید داخل گروه خصوصی موردنظر ارسال شود."
	msgRegisterPrivateGroupFromGroup02 = "در حال حاضر ثبت گروه خصوصی در انتظار تکمیل نیست."
	msgRegisterPrivateGroupFromGroup03 = "❌ اطلاعات مالک در فرایند ثبت معتبر نیست. سازنده باید عملیات ثبت را دوباره آغاز کند."
	msgRegisterPrivateGroupFromGroup04 = "⛔ فقط همان مالک گروهی که برای ثبت انتخاب شده است می\u200cتواند این دستور را اجرا کند."
	msgRegisterPrivateGroupFromGroup05 = "✅ این گروه با موفقیت برای شما در Wolf Security ثبت شد.\n\n🏷 نام گروه: <b>%s</b>\n🆔 شناسه گروه: <code>%d</code>\n👤 شناسه مالک: <code>%d</code>"
	// HandleGroupOwnerButton: پیام‌ها و متن‌های مربوط به این بخش
	// SendOwnerSection: پیام‌ها و متن‌های مربوط به این بخش
	// OwnerActionPrompt: پیام‌ها و متن‌های مربوط به این بخش
	// HandleOwnerActionInput: پیام‌ها و متن‌های مربوط به این بخش
	// CompleteOwnerAction: پیام‌ها و متن‌های مربوط به این بخش
	msgCompleteOwnerAction02 = "❌ ثبت مدیر ناموفق بود: "
	msgCompleteOwnerAction08 = "❌ ثبت کاربر ویژه ناموفق بود."
	msgCompleteOwnerAction11 = "❌ این کاربر در فهرست ویژه وجود ندارد."
	msgCompleteOwnerAction19 = "❌ ثبت اخطار ناموفق بود."
	// ResolveGroupMember: پیام‌ها و متن‌های مربوط به این بخش
	// SendOwnerModerationList: پیام‌ها و متن‌های مربوط به این بخش
	msgSendOwnerModerationList01 = "❌ دریافت فهرست مدیران ناموفق بود."
	// BuildCommandGuideMessage: پیام‌ها و متن‌های مربوط به این بخش
			// SendGroupCommandGuide: پیام‌ها و متن‌های مربوط به این بخش
		// Global: پیام‌ها و متن‌های مربوط به این بخش
	msgGlobal02 = "<b>📖 راهنمای پنل سازنده Wolf Security</b>\n\n👥 <b>مدیریت گروه\u200cها:</b> ثبت مالک، فهرست، جستجو، فعال\u200cسازی، غیرفعال\u200cسازی و حذف مالک.\n📢 <b>جوین اجباری:</b> افزودن/ویرایش/حذف کانال یا گروه و بررسی عضویت.\n📊 <b>گزارش و آمار:</b> آمار مالکان، گروه\u200cها و اطلاعات تجمیعی گروه\u200cها.\n📣 <b>پیام همگانی:</b> ارسال متن یا رسانه برای مالکان فعال؛ قبل از ارسال پیش\u200cنمایش و تأیید نمایش داده می\u200cشود.\n🛡️ <b>امنیت و دسترسی:</b> مشاهده وضعیت مالکان و وضعیت دسترسی آن\u200cها.\n🖥️ <b>مدیریت سرور:</b> مشاهده CPU، RAM، دیسک، Goroutine و اتصال MySQL.\n📜 <b>گزارش رخدادها:</b> مشاهده آخرین تغییرات و عملیات ثبت\u200cشده.\n💾 <b>پشتیبان\u200cگیری:</b> ساخت نسخه پشتیبان و بازیابی پس از تأیید.\n⚙️ <b>تنظیمات عمومی:</b> فعال یا غیرفعال کردن حالت تعمیرات.\n\nدر تمام فرم\u200cها از دکمه «بازگشت به مرحله قبل» استفاده کنید. برای لغو کامل فرم می\u200cتوانید /cancel بفرستید."
	msgGlobal03 = "<b>📖 راهنمای مدیریت گروه\u200cها</b>\n\n➕ <b>ثبت مالک جدید:</b> شناسه عددی یا @username مالک را وارد کنید؛ سپس گروه را با شناسه، یوزرنیم عمومی یا لینک عمومی معرفی کنید. برای لینک دعوت خصوصی، مالک باید ربات را به گروه اضافه کند، ادمین کند و /wolf_register را در همان گروه بفرستد.\n📋 <b>فهرست مالکان:</b> نمایش اطلاعات مالک، گروه و وضعیت فعال\u200cبودن.\n🔍 <b>جستجوی مالک:</b> جستجو با شناسه، یوزرنیم، نام یا عنوان گروه.\n✅ <b>فعال\u200cسازی / غیرفعال\u200cسازی:</b> تغییر دسترسی مالک به پنل.\n🗑 <b>حذف مالک:</b> حذف رکورد مالک؛ دیتابیس گروه برای نگهداری اطلاعات باقی می\u200cماند.\n\nربات باید در گروه مالک، ادمین و دارای مجوزهای لازم باشد."
	msgGlobal04 = "<b>📖 راهنمای جوین اجباری</b>\n\n📣 افزودن کانال یا 👥 افزودن گروه: شناسه عددی، @username عمومی یا لینک عمومی/پیام را وارد کنید. سپس در صورت درخواست، لینک دعوت مقصد را ثبت کنید.\n✏️ تغییر مقصد: ابتدا مقصد فعلی و سپس مقصد جدید را معرفی کنید.\n🗑 حذف مقصد: شناسه، یوزرنیم یا لینک مقصد را ارسال کنید.\n🔎 بررسی عضویت: شناسه عددی یا یوزرنیم کاربری که قبلاً با ربات تعامل داشته است.\n🔔 وضعیت جوین اجباری: مشاهده وضعیت فعال/غیرفعال.\n\nبرای بررسی عضویت، ربات باید در کانال یا گروه مقصد دسترسی ادمین داشته باشد. لینک دعوت خصوصی به\u200cتنهایی شناسه مقصد را مشخص نمی\u200cکند."
	msgGlobal05 = "<b>📖 راهنمای ابزارهای سازنده</b>\n\n📊 گزارش و آمار: اعداد از دیتابیس مرکزی و دیتابیس گروه\u200cهای ثبت\u200cشده محاسبه می\u200cشوند.\n🛡️ امنیت و دسترسی: فهرست مالکان فعال و غیرفعال را نشان می\u200cدهد؛ تغییر وضعیت از مدیریت گروه\u200cها انجام می\u200cشود.\n🖥️ مدیریت سرور: اطلاعات منابع سرور و وضعیت اتصال MySQL را نمایش می\u200cدهد.\n📜 گزارش رخدادها: رویدادهای مرکزی و آخرین عملیات ثبت\u200cشده در گروه\u200cها را نشان می\u200cدهد.\n\nاین بخش\u200cها فقط اطلاعات را نمایش می\u200cدهند و دکمه بازگشت شما را به پنل سازنده برمی\u200cگرداند."
	msgGlobal06 = "<b>📖 راهنمای پیام همگانی</b>\n\n۱. متن، عکس، ویدئو یا فایل را ارسال کنید.\n۲. ربات پیش\u200cنمایش می\u200cسازد.\n۳. با «ارسال همگانی» پیام برای مالکان فعال ارسال می\u200cشود.\n۴. با «لغو ارسال» عملیات لغو می\u200cشود.\n\nارسال با محدودیت سرعت انجام می\u200cشود. کاربرانی که ربات را مسدود کرده\u200cاند یا امکان دریافت پیام ندارند در شمار ناموفق\u200cها قرار می\u200cگیرند."
	msgGlobal07 = "<b>📖 راهنمای پشتیبان\u200cگیری و بازیابی</b>\n\n📦 ساخت و ارسال پشتیبان: از دیتابیس مرکزی و دیتابیس گروه\u200cهای ثبت\u200cشده خروجی فشرده می\u200cگیرد.\n♻️ دریافت فایل بازیابی: فایل .sql یا .sql.gz را ارسال کنید. قبل از جایگزینی داده\u200cهای فعلی، تأیید جداگانه گرفته می\u200cشود.\n\nفایل پشتیبان را محرمانه نگه دارید؛ ممکن است شامل شناسه\u200cها و اطلاعات مدیریتی گروه\u200cها باشد."
	msgGlobal08 = "<b>📖 راهنمای تنظیمات عمومی</b>\n\n🚧 فعال\u200cسازی تعمیرات: استفاده مالکان و کاربران از پنل را موقتاً متوقف می\u200cکند؛ سازنده همچنان دسترسی دارد.\n🟢 غیرفعال\u200cسازی تعمیرات: دسترسی عادی را دوباره فعال می\u200cکند.\n\nپیش از فعال\u200cسازی تعمیرات مطمئن شوید عملیات مدیریتی ضروری در حال اجرا نیست."
	msgGlobal09 = "<b>📖 راهنمای ورود اطلاعات</b>\n\n• شناسه عددی را بدون فاصله وارد کنید.\n• برای کاربر یا مالک از @username استفاده کنید، اگر قبلاً برای ربات شناخته شده باشد.\n• برای گروه/کانال، شناسه عددی، @username عمومی یا لینک عمومی تلگرام پذیرفته می\u200cشود.\n• لینک دعوت خصوصی به\u200cتنهایی برای استخراج شناسه کافی نیست.\n• برای لغو فرم /cancel و برای برگشت یک مرحله دکمه بازگشت را بزنید."
	// HandleGroupText: پیام‌ها و متن‌های مربوط به این بخش
		// ParseCommandTarget: پیام‌ها و متن‌های مربوط به این بخش
	// ApplyBan: پیام‌ها و متن‌های مربوط به این بخش
	msgApplyBan01 = "مدت بن خارج از محدوده قابل ذخیره است"
	msgApplyBan02 = "خواندن زمان\u200cبندی قبلی بن ناموفق بود: %w"
	msgApplyBan03 = "حذف زمان\u200cبندی قبلی بن ناموفق بود: %w"
	msgApplyBan04 = "تلگرام درخواست بن را نپذیرفت: %w"
	msgApplyBan05 = "ذخیره زمان رفع بن ناموفق بود؛ برای جلوگیری از بن دائمی ناخواسته، کاربر از بن خارج شد: %w"
	// ApplyMute: پیام‌ها و متن‌های مربوط به این بخش
	msgApplyMute01 = "مدت سکوت خارج از محدوده قابل ذخیره است"
	msgApplyMute02 = "خواندن دسترسی\u200cهای قبلی کاربر ناموفق بود: %w"
	msgApplyMute03 = "دریافت دسترسی\u200cهای فعلی کاربر ناموفق بود: %w"
	msgApplyMute04 = "ذخیره دسترسی\u200cهای قبل از سکوت ناموفق بود: %w"
	msgApplyMute05 = "تأیید ذخیره دسترسی\u200cهای قبلی ناموفق بود: %w"
	msgApplyMute06 = "خواندن زمان\u200cبندی قبلی سکوت ناموفق بود: %w"
	msgApplyMute07 = "حذف زمان\u200cبندی قبلی سکوت ناموفق بود: %w"
	msgApplyMute08 = "تلگرام درخواست سکوت را نپذیرفت: %w"
	msgApplyMute09 = "ذخیره زمان رفع سکوت ناموفق بود؛ دسترسی\u200cهای قبلی کاربر بازیابی شدند: %w"
	msgApplyMute10 = "ذخیره زمان رفع سکوت ناموفق بود و بازیابی دسترسی\u200cها نیز شکست خورد؛ snapshot برای بازیابی نگه داشته شد: save=%v; restore=%w"
	// ApplyUnban: پیام‌ها و متن‌های مربوط به این بخش
	// ApplyUnmute: پیام‌ها و متن‌های مربوط به این بخش
	// EnsureTargetCanBeModerated: پیام‌ها و متن‌های مربوط به این بخش
	msgEnsureTargetCanBeModerated01 = "شناسه کاربر معتبر نیست"
	msgEnsureTargetCanBeModerated02 = "امکان بن یا سکوت مالک و مدیر تلگرامی گروه وجود ندارد؛ ابتدا سطح مدیر تلگرامی را تغییر دهید"
	// FormatModerationMembers: پیام‌ها و متن‌های مربوط به این بخش
	// MemberDisplay: پیام‌ها و متن‌های مربوط به این بخش
	msgMemberDisplay01 = "کاربر %d"
	// Global: پیام‌ها و متن‌های مربوط به این بخش
	msgGlobal16 = "⛔ کاربر در گروه حضور ندارد؛ ابتدا باید عضو گروه شود تا امکان اجرای این دستور فراهم شود."
	msgGlobal17 = "⚠️ وضعیت عضویت کاربر در گروه قابل بررسی نیست. لطفاً دسترسی\u200cهای ربات را بررسی کنید."
	msgGlobal18 = "❌ اجرای مسدودسازی ناموفق بود: "
	msgGlobal19 = "❌ رفع مسدودسازی ناموفق بود: "
	msgGlobal20 = "❌ اعمال محدودیت سکوت ناموفق بود: "
	msgGlobal21 = "❌ رفع محدودیت سکوت ناموفق بود: "
	msgGlobal22 = "❌ بررسی اطلاعات گروه ناموفق بود: "
	msgGlobal23 = "❌ آماده\u200cسازی پایگاه داده گروه ناموفق بود: "
	msgGlobal24 = "❌ اتصال به پایگاه داده اختصاصی گروه ناموفق بود: "
	msgGlobal25 = "⚠️ بررسی مجوز اجرای دستور ناموفق بود."
	msgGlobal26 = "⛔ شما مجوز اجرای دستورات مدیریتی Wolf Security را ندارید."
	msgGlobal27 = "❌ دریافت فهرست کاربران ویژه ناموفق بود."
	msgGlobal28 = "⛔ این حساب محافظت\u200cشده است و این عملیات روی آن اجرا نمی\u200cشود."
	msgGlobal29 = "⚠️ بررسی سطح دسترسی کاربر هدف ناموفق بود."
	msgGlobal30 = "⛔ مدیران هم\u200cسطح نمی\u200cتوانند یکدیگر را بن، سکوت یا اخطار کنند."
	msgGlobal31 = "❌ این کاربر در فهرست مدیران ربات وجود ندارد."
	msgGlobal32 = "❌ مدت اعتبار واردشده بیش از محدوده قابل ذخیره است."
	msgGlobal33 = "❌ حذف اخطارها ناموفق بود: "
	msgGlobal34 = "ℹ️ برای این کاربر اخطاری ثبت نشده است."
	// MessageUserBanned: پیام‌ها و متن‌های مربوط به این بخش
	msgMessageUserBanned01 = "🚫 کاربر «%s» با موفقیت از گروه مسدود شد."
	// MessageUserUnbanned: پیام‌ها و متن‌های مربوط به این بخش
	msgMessageUserUnbanned01 = "✅ کاربر «%s» با موفقیت رفع مسدودی شد."
	// MessageUserMuted: پیام‌ها و متن‌های مربوط به این بخش
	msgMessageUserMuted01 = "🔇 محدودیت ارسال پیام برای کاربر «%s» با موفقیت اعمال شد."
	// MessageUserUnmuted: پیام‌ها و متن‌های مربوط به این بخش
	msgMessageUserUnmuted01 = "✅ محدودیت سکوت کاربر «%s» با موفقیت لغو شد و دسترسی\u200cهای پیشین او بازیابی شدند."
	// MessageTemporaryBan: پیام‌ها و متن‌های مربوط به این بخش
	msgMessageTemporaryBan01 = "🚫 کاربر «%s» به مدت %s دقیقه از گروه مسدود شد.\n⏰ زمان رفع خودکار مسدودی: <code>%s</code>"
	// MessageTemporaryMute: پیام‌ها و متن‌های مربوط به این بخش
	msgMessageTemporaryMute01 = "🔇 محدودیت ارسال پیام برای کاربر «%s» به مدت %s دقیقه اعمال شد.\n⏰ زمان رفع خودکار سکوت: <code>%s</code>"
	// MessageAdminAdded: پیام‌ها و متن‌های مربوط به این بخش
	msgMessageAdminAdded01 = "✅ کاربر «%s» با شناسه <code>%s</code> به مدیران ربات این گروه افزوده شد."
	// MessageAdminRemoved: پیام‌ها و متن‌های مربوط به این بخش
	msgMessageAdminRemoved01 = "✅ دسترسی مدیریتی ربات برای کاربر «%s» با موفقیت لغو شد."
	// MessageSpecialAdded: پیام‌ها و متن‌های مربوط به این بخش
	msgMessageSpecialAdded01 = "⭐ کاربر «%s» به فهرست کاربران ویژه افزوده شد.\n⏳ اعتبار: %s"
	// MessageSpecialRemoved: پیام‌ها و متن‌های مربوط به این بخش
	msgMessageSpecialRemoved01 = "✅ وضعیت ویژه کاربر «%s» با موفقیت لغو شد."
	// MessageWarningsCleared: پیام‌ها و متن‌های مربوط به این بخش
	msgMessageWarningsCleared01 = "✅ تعداد %s اخطار از سوابق کاربر «%s» حذف شد."
	// MessageWarningAdded: پیام‌ها و متن‌های مربوط به این بخش
	msgMessageWarningAdded01 = "⚠️ برای کاربر «%s» یک اخطار ثبت شد.\n📝 علت: %s\n🔢 تعداد اخطارهای ثبت\u200cشده: %s"
	// Global: پیام‌ها و متن‌های مربوط به این بخش
	msgGlobal35 = "👥 مدیریت گروه\u200cها"
	msgGlobal36 = "📢 مدیریت کانال و گروه اجباری"
	msgGlobal37 = "📊 گزارش و آمار"
	msgGlobal38 = "📣 پیام همگانی"
	msgGlobal39 = "🛡️ مدیریت امنیت و دسترسی"
	msgGlobal40 = "🖥️ مدیریت سرور"
	msgGlobal41 = "📜 گزارش رخدادها"
	msgGlobal42 = "💾 پشتیبان\u200cگیری و بازیابی"
	msgGlobal43 = "⚙️ تنظیمات عمومی ربات"
	msgGlobal44 = "🔙 بازگشت به پنل سازنده"
	msgGlobal45 = "🔙 بازگشت به مرحله قبل"
	msgGlobal46 = "✅ ارسال همگانی"
	msgGlobal47 = "❌ لغو ارسال"
	msgGlobal48 = "🟢 فعال\u200cسازی تعمیرات"
	msgGlobal49 = "🔴 غیرفعال\u200cسازی تعمیرات"
	msgGlobal50 = "📦 ساخت و ارسال پشتیبان"
	msgGlobal51 = "♻️ دریافت فایل بازیابی"
	msgGlobal52 = "➕ ثبت مالک جدید"
	msgGlobal53 = "📋 فهرست مالکان"
	msgGlobal54 = "🔍 جستجوی مالک"
	msgGlobal55 = "✅ فعال\u200cسازی مالک"
	msgGlobal56 = "⛔ غیرفعال\u200cسازی مالک"
	msgGlobal57 = "🗑 حذف مالک"
	msgGlobal58 = "📣 افزودن کانال"
	msgGlobal59 = "👥 افزودن گروه"
	msgGlobal60 = "✏️ تغییر مقصد عضویت"
	msgGlobal61 = "🗑 حذف مقصد"
	msgGlobal62 = "🔎 بررسی عضویت"
	msgGlobal63 = "🔔 وضعیت جوین اجباری"
	msgGlobal64 = "✅ تایید عضویت"
	msgGlobal80 = "📖 راهنمای پنل سازنده"
	msgGlobal81 = "📖 راهنمای مدیریت گروه\u200cها"
	msgGlobal82 = "📖 راهنمای عضویت اجباری"
	msgGlobal83 = "📖 راهنمای مراحل سازنده"
	// DecodeDefaultMemberRights: پیام‌ها و متن‌های مربوط به این بخش
	msgDecodeDefaultMemberRights01 = "خواندن پاسخ getChat ناموفق بود: %w"
	msgDecodeDefaultMemberRights02 = "پاسخ getChat فاقد result است"
	// DefaultMemberRights: پیام‌ها و متن‌های مربوط به این بخش
	msgDefaultMemberRights01 = "دریافت دسترسی\u200cهای پیش\u200cفرض گروه ناموفق بود: %w"
	// PersianDigits: پیام‌ها و متن‌های مربوط به این بخش
	msgPersianDigits01 = "۰"
	msgPersianDigits02 = "۱"
	msgPersianDigits03 = "۲"
	msgPersianDigits04 = "۳"
	msgPersianDigits05 = "۴"
	msgPersianDigits06 = "۵"
	msgPersianDigits07 = "۶"
	msgPersianDigits08 = "۷"
	msgPersianDigits09 = "۸"
	msgPersianDigits10 = "۹"
	// MandatoryJoinTitle: پیام‌ها و متن‌های مربوط به این بخش
	msgMandatoryJoinTitle01 = "کانال یا گروه پشتیبانی"
	// MandatoryJoinMarkup: پیام‌ها و متن‌های مربوط به این بخش
	msgMandatoryJoinMarkup01 = "🔗 عضویت در "
	// MandatoryJoinPromptText: پیام‌ها و متن‌های مربوط به این بخش
	msgMandatoryJoinPromptText01 = "🔒 <b>عضویت اجباری در کانال\u200cها و گروه\u200cهای پشتیبانی</b>\n\n"
	msgMandatoryJoinPromptText02 = "برای استفاده از Wolf Security، ابتدا باید عضو تمام مقصدهای زیر شوید:\n"
	msgMandatoryJoinPromptText03 = " — <i>لینک عضویت ثبت نشده است؛ با سازنده ربات تماس بگیرید.</i>"
	msgMandatoryJoinPromptText04 = "\n\nپس از عضویت در همه مقصدها، دکمه سبز «تأیید عضویت» را بزنید."
	// SendMandatoryJoinPrompt: پیام‌ها و متن‌های مربوط به این بخش
	msgSendMandatoryJoinPrompt01 = "⚡ پس از عضویت در تمام کانال\u200cها و گروه\u200cهای بالا، عضویت خود را بررسی کنید."
	// HandleMandatoryJoinConfirm: پیام‌ها و متن‌های مربوط به این بخش
	msgHandleMandatoryJoinConfirm01 = "⚠️ بررسی عضویت ناموفق بود. لطفاً چند لحظه بعد دوباره تلاش کنید."
	msgHandleMandatoryJoinConfirm02 = "✅ عضویت شما در تمام مقصدهای اجباری تأیید شد."
)

const (
	msgGreetingSettingsFailed = "❌ خواندن یا ذخیره تنظیمات پیام گروه ناموفق بود."
)
