# مدیریت کاربران و مقام‌ها

متن‌های مربوط به این بخش در `messages.go` همین پوشه نگهداری می‌شوند. مقدار متن‌ها در این مرحله عمداً تغییر نکرده است.

## محل کد اجرایی

- `../internal/app/management_owners_access.go`
- `../internal/app/management_exempt_admins.go`
- `../internal/app/management_group_lifecycle.go`
- `../internal/app/management_user_panel.go`
- `../internal/app/management_panels.go`

برای حفظ سازگاری و دسترسی‌های خصوصی فعلی، handlerهای اجرایی در پکیج مشترک `internal/app` هستند؛ این پوشه کاتالوگ پیام اختصاصی همین حوزه را نگهداری می‌کند.
