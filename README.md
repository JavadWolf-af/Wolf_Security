# 🐺 WOLF SECURITY

ربات مدیریت و امنیت گروه‌های تلگرام با Go، کتابخانه `gopkg.in/telebot.v4` و MySQL.

## وضعیت نسخه اول

این نسخه زیرساخت و رابط اولیه مورد تأیید را پیاده‌سازی می‌کند:

- نقش مالک سازنده با شناسه `SUPER_OWNER_ID` در `.env`.
- نقش مالک گروه با ثبت مرکزی در MySQL.
- پیام خوش‌آمدگویی فارسی برای کاربران عادی.
- پنل سازنده با آمار مالکان/گروه‌ها و اطلاعات میزبان.
- پنل مالک گروه با اطلاعات مالک و آمار گروه.
- فقط دو دکمه پنل سازنده و چهار دکمه پنل مالک گروه؛ هیچ زیرمنو یا دکمه اضافی ساخته نشده است.
- Reply Keyboard رنگی واقعی با `ButtonStylePrimary` و `ButtonStyleSuccess` در Telebot v4 (Bot API 9.4+).
- بررسی ادمین بودن ربات و دو مجوز ضروری `can_delete_messages` و `can_restrict_members`.
- بررسی عضویت مالک گروه در مقصدهای جوین اجباری که در جدول مرکزی ثبت شده‌اند.
- ساخت دیتابیس MySQL و پوشه مستقل هر گروه پس از احراز دسترسی مالک و تأیید دسترسی ربات.
- GitHub Actions برای vet/test/build و ساخت GitHub Release روی تگ‌های `v*`.
- اسکریپت نصب و دستور آپدیت `update wolf_security` بدون نگهداری نسخه قبلی.

> در این مرحله دکمه‌های پنل فقط به پیام «این بخش در مرحله بعد توسعه داده می‌شود» پاسخ می‌دهند. CRUD مالک‌ها و تنظیم مقصد جوین اجباری عمداً پیاده‌سازی نشده‌اند تا زیرمنوهای تأییدنشده اضافه نشوند. ثبت اولیه مالک از طریق SQL نمونه انجام می‌شود.

## ساختار

```text
cmd/wolf-security/       نقطه ورود برنامه
internal/config/         تنظیمات محیطی
internal/database/       اتصال و migration دیتابیس مرکزی
internal/owner/          مخزن اطلاعات مالکان
internal/groupstore/     دیتابیس و فضای فایل مستقل هر گروه
internal/keyboards/      Reply Keyboardهای رنگی
internal/handlers/       هندلرهای تلگرام و داشبوردها
internal/serverinfo/     اطلاعات میزبان
scripts/                 نصب، آپدیت و SQLهای راه‌اندازی
.github/workflows/       CI و Release
storage/groups/          داده‌های فایل هر گروه
```

## نیازمندی‌ها

- Go 1.23 یا بالاتر برای build از سورس
- MySQL 8.0+ (یا نسخه سازگار با InnoDB)
- Telegram Bot API 9.4+ و کلاینت تلگرام به‌روز برای نمایش رنگ دکمه‌ها
- Linux systemd برای اسکریپت نصب/آپدیت

## راه‌اندازی MySQL

1. یک حساب MySQL اختصاصی بساز.
2. دستورات `scripts/mysql_init.sql` را با رمز قوی و نام کاربری دلخواه اصلاح و به‌عنوان مدیر MySQL اجرا کن.
3. حساب برنامه باید به دیتابیس مرکزی `wolf_security` دسترسی داشته باشد و اجازه ساخت دیتابیس‌های `wolf_group_*` را داشته باشد. دیتابیس‌های گروهی به‌صورت lazy در اولین `/start` مالک ساخته می‌شوند.

## تنظیمات

```bash
cp .env.example .env
chmod 600 .env
```

مقادیر زیر را تکمیل کن:

- `BOT_TOKEN`: توکن ربات از BotFather
- `SUPER_OWNER_ID`: شناسه عددی مالک سازنده
- `MYSQL_DSN`: DSN اتصال MySQL با دیتابیس مرکزی `wolf_security`
- `GROUP_STORAGE_DIR`: مسیر ذخیره پوشه‌های گروه
- `GITHUB_TOKEN`: فقط برای مخزن خصوصی و اسکریپت دریافت Release لازم است.

نمونه DSN:

```text
wolf_security:STRONG_PASSWORD@tcp(127.0.0.1:3306)/wolf_security?charset=utf8mb4&parseTime=True&loc=Local
```

اگر رمز شامل `#`، فاصله یا نویسه‌هایی است که در فایل Environment ممکن است تفسیر شوند، مقدار DSN را در `.env` داخل کوتیشن قرار بده.

## ثبت مالک گروه در نسخه اول

تا زمان طراحی زیرمنوی مدیریت گروه‌ها، ثبت اولیه با SQL انجام می‌شود. نمونه در `scripts/example_register_owner.sql` است.

هر ردیف مالک شامل شناسه تلگرام مالک، شناسه عددی گروه و نام گروه است. پس از درج رکورد:

1. ربات را در گروه موردنظر ادمین کن.
2. مجوز حذف پیام و محدود/مسدود کردن اعضا را فعال کن.
3. مالک گروه در گفتگوی خصوصی با ربات `/start` بزند.
4. ربات عضویت اجباری مالک را بررسی و سپس دیتابیس و پوشه اختصاصی گروه را ایجاد می‌کند.

برای بررسی عضویت کاربران در کانال/گروه اجباری، خود ربات نیز باید در مقصد اجباری دسترسی لازم برای دریافت وضعیت عضویت را داشته باشد؛ معمولاً ادمین کردن ربات در کانال/گروه مقصد لازم است.
برای ثبت موقت مقصد جوین اجباری تا زمان ساخت زیرمنوی مدیریتی، یک ردیف در جدول `mandatory_chats` درج کن:

```sql
INSERT INTO mandatory_chats (chat_id, chat_title, chat_username, invite_url, chat_type, active)
VALUES (-1001234567890, 'کانال پشتیبانی', 'wolf_support', 'https://t.me/wolf_support', 'channel', TRUE);
```

برای مقصد خصوصی، `chat_username` را خالی بگذار و لینک دعوت معتبر را در `invite_url` ثبت کن.

## اجرای محلی

```bash
go mod tidy
go test ./...
go run ./cmd/wolf-security
```

## نصب روی سرور

پس از انتشار یک تگ مانند `v1.0.0`، برای مخزن عمومی:

```bash
curl -fsSL https://raw.githubusercontent.com/JavadWolf-af/Wolf_Security/main/scripts/install.sh | sudo bash
```

برای مخزن خصوصی، اسکریپت نصب را از clone احراز هویت‌شده اجرا کن و `GITHUB_TOKEN` را در محیط اجرا قرار بده. پس از نصب، `.env` را در `/opt/wolf_security/.env` کامل کن و سرویس را اجرا کن:

```bash
sudo nano /opt/wolf_security/.env
sudo systemctl start wolf_security.service
sudo systemctl status wolf_security.service
```

## آپدیت

اسکریپت `scripts/update.sh` در مسیر `/usr/local/bin/update` نصب می‌شود. دستور موردنظر:

```bash
sudo update wolf_security
```

این دستور آخرین GitHub Release را دریافت و SHA256 را بررسی می‌کند، سرویس را متوقف می‌کند، فایل اجرایی قبلی را حذف می‌کند، فایل جدید را نصب می‌کند و سرویس را راه‌اندازی می‌کند. نسخه قبلی نگهداری یا بازیابی نمی‌شود. فایل `.env` و دیتابیس‌ها دست‌نخورده باقی می‌مانند.

> برای اجرای واقعی دستور `update wolf_security` باید اسکریپت نصب‌کننده، `scripts/update.sh` را در `/usr/local/bin/update` کپی کند. نسخه نصب‌کننده در این بسته این کپی را انجام می‌دهد.

## انتشار GitHub

- Push و Pull Request: اجرای `go vet`, `go test` و build.
- Push تگ `v*`: بعد از سبز شدن job تست، ساخت فایل `wolf_security_linux_amd64.tar.gz` و `checksums.txt` و انتشار GitHub Release.
- سبز شدن build عادی روی branch به‌تنهایی Release ایجاد نمی‌کند؛ برای انتشار باید تگ نسخه ارسال شود.

## مجوزهای ربات در گروه

حداقل مجوزهای موردنیاز در نسخه فعلی:

- `can_delete_messages`
- `can_restrict_members`

در مراحل بعد، با اضافه شدن ارتقای مدیران یا مدیریت تنظیمات، مجوزهای بیشتری در صورت نیاز تعریف خواهند شد.
