# نصب امن نسخهٔ بازسازی‌شدهٔ Wolf Security از فایل ZIP

> **مهم:** پوشهٔ فعلی `/opt/wolf_security` را حذف نکنید. فایل `.env`، پوشهٔ `storage`، نشست MTProto و دیتابیس‌ها باید باقی بمانند.

## ۱. انتقال ZIP و استخراج در پوشه‌ای جدا

فرض شده فایل ZIP را در `/root/Wolf_Security-modular-35files.zip` آپلود کرده‌اید:

```bash
sudo mkdir -p /opt/wolf_security_refactor
sudo unzip -q /root/Wolf_Security-modular-35files.zip -d /opt/wolf_security_refactor
cd /opt/wolf_security_refactor/Wolf_Security-modular
```

## ۲. بررسی نسخه Go

پروژه به Go نسخهٔ 1.23.3 یا جدیدتر نیاز دارد:

```bash
go version
```

اگر نسخه قدیمی است، فعلاً اسکریپت ارتقا را اجرا نکنید؛ ابتدا Go را به نسخهٔ سازگار ارتقا دهید.

## ۳. اجرای ارتقای ایمن

```bash
sudo chmod +x deploy/upgrade_from_source.sh
sudo ./deploy/upgrade_from_source.sh
```

اسکریپت پیش از توقف سرویس، به‌ترتیب `go mod tidy`، `go mod verify`، `go vet ./...`، `go test -count=1 ./...` و ساخت باینری Linux AMD64 را انجام می‌دهد. اگر هرکدام شکست بخورد، سرویس و باینری فعلی دست‌نخورده می‌مانند.

پس از موفقیت همهٔ بررسی‌ها، از باینری قبلی و فایل تنظیمات نسخهٔ پشتیبان می‌گیرد؛ سپس فقط `/usr/local/bin/wolf_security` را جایگزین و سرویس را راه‌اندازی می‌کند. اگر سرویس جدید بالا نیاید، باینری قبلی را خودکار برمی‌گرداند.

## ۴. بررسی وضعیت

```bash
sudo systemctl status wolf_security.service --no-pager
sudo journalctl -u wolf_security.service -n 80 --no-pager
```

## ۵. بازگشت دستی در صورت نیاز

اسکریپت مسیر پشتیبان را در پایان یا هنگام خطا چاپ می‌کند. به‌جای `<BACKUP_DIR>` همان مسیر دقیق چاپ‌شده را قرار دهید:

```bash
sudo systemctl stop wolf_security.service
sudo install -m 0755 <BACKUP_DIR>/wolf_security.previous /usr/local/bin/wolf_security
sudo systemctl start wolf_security.service
sudo systemctl status wolf_security.service --no-pager
```

## چه چیزهایی تغییر نمی‌کنند؟

- `/opt/wolf_security/.env` و مقادیر محرمانه
- پوشهٔ داده‌ها و نشست MTProto در `/opt/wolf_security/storage`
- پایگاه‌داده‌های MySQL و اطلاعات گروه‌ها
- نام سرویس `wolf_security.service`
- مسیر اجرایی `/usr/local/bin/wolf_security`

این ZIP حاوی سورس است. برای نصب از همین سورس از اسکریپت `deploy/upgrade_from_source.sh` استفاده کنید؛ `install.sh` موجود در پروژه برای دریافت آخرین GitHub Release طراحی شده و جایگزین این اسکریپت نیست.
