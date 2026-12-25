# هسته و زیرساخت

متن‌های مربوط به این بخش در `messages.go` همین پوشه نگهداری می‌شوند. مقدار متن‌ها در این مرحله عمداً تغییر نکرده است.

## محل کد اجرایی

- `../internal/app/app_runtime.go`
- `../internal/app/core_database.go`
- `../internal/app/core_systems.go`
- `../internal/app/core_utils.go`

برای حفظ سازگاری و دسترسی‌های خصوصی فعلی، handlerهای اجرایی در پکیج مشترک `internal/app` هستند؛ این پوشه کاتالوگ پیام اختصاصی همین حوزه را نگهداری می‌کند.
