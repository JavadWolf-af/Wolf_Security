# قابلیت‌های گروه

متن‌های مربوط به این بخش در `messages.go` همین پوشه نگهداری می‌شوند. مقدار متن‌ها در این مرحله عمداً تغییر نکرده است.

## محل کد اجرایی

- `../internal/app/group_locks.go`
- `../internal/app/group_media_locks.go`
- `../internal/app/group_lock_settings.go`
- `../internal/app/group_advanced_settings.go`
- `../internal/app/group_automatic_locks.go`
- `../internal/app/group_moderation.go`
- `../internal/app/group_cleanup.go`
- `../internal/app/group_statistics.go`
- `../internal/app/group_permissions.go`

برای حفظ سازگاری و دسترسی‌های خصوصی فعلی، handlerهای اجرایی در پکیج مشترک `internal/app` هستند؛ این پوشه کاتالوگ پیام اختصاصی همین حوزه را نگهداری می‌کند.
