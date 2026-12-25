# قابلیت‌های ربات

متن‌های مربوط به این بخش در `messages.go` همین پوشه نگهداری می‌شوند. مقدار متن‌ها در این مرحله عمداً تغییر نکرده است.

## محل کد اجرایی

- `../internal/app/features_auto_answer_filters.go`
- `../internal/app/features_identity.go`
- `../internal/app/features_membership.go`
- `../internal/app/features_reports.go`
- `../internal/app/features_welcome_media.go`

برای حفظ سازگاری و دسترسی‌های خصوصی فعلی، handlerهای اجرایی در پکیج مشترک `internal/app` هستند؛ این پوشه کاتالوگ پیام اختصاصی همین حوزه را نگهداری می‌کند.
