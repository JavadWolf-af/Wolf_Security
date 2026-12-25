package entertainment

// Persian text used by the entertainment subpackage.
// Keep package-local strings here because this package cannot import package main.
const (
	// entertainment/font.go:14 (ParseFontCommand)
	msgCentralized2843FD806E33525A = "فونت"
	// entertainment/font.go:35 (RenderFontVariants)
	msgCentralized9C60B20BB49C7E58 = "╭─ ۱. ساده و رسمی ─╮\n"
	// entertainment/font.go:36 (RenderFontVariants)
	msgCentralized191719BD1C6E4465 = "╭─ ۲. بولد ─╮\n<b>"
	// entertainment/font.go:37 (RenderFontVariants)
	msgCentralized2FE0446762B5424B = "╭─ ۳. کشیده‌نویسی ─╮\n"
	// entertainment/font.go:38 (RenderFontVariants)
	msgCentralized8F0160B75C594FE4 = "╭─ ۴. قاب‌دار ─╮\n【"
	// entertainment/font.go:39 (RenderFontVariants)
	msgCentralized88F29B85A4102C5C = "╭─ ۵. تزئینی ─╮\n꧁ "
	// entertainment/font.go:40 (RenderFontVariants)
	msgCentralized1929500BFDEB3615 = "╭─ ۶. ستاره‌ای ─╮\n✦ "
	// entertainment/font.go:41 (RenderFontVariants)
	msgCentralized8CCE54C08F3F0498 = "╭─ ۷. جداکننده ─╮\n『 "
	// entertainment/font.go:71 (canJoinFollowingArabicLetter)
	msgCentralized130B8EED57899F57 = "ءاآأإٱدذرزژوؤة"
	// entertainment/meaning.go:32 (Meaning)
	msgCentralizedD4A085B5D2F61192 = "کلمه را بعد از دستور معنی بنویسید"
	// entertainment/meaning.go:35 (Meaning)
	msgCentralizedF37149C137B7BCFC = "کلمه برای جستجو بیش از حد طولانی است"
	// entertainment/meaning.go:56 (Meaning)
	msgCentralized3496CD0040D6BCFC = "برای «%s» در واژه‌نامهٔ فارسی مدخل معتبری پیدا نشد"
	// entertainment/meaning.go:62 (Meaning)
	msgCentralized4454CE753CDBF159 = "واژه‌نامهٔ انگلیسی برای «%s» نتیجه‌ای نداشت: %w"
	// entertainment/meaning.go:87 (Meaning)
	msgCentralizedC551725850B22622 = "معنایی برای این واژه پیدا نشد"
	// entertainment/media.go:19 (FFmpegAvailable)
	msgCentralized51BE431A88C3F842 = "برای تبدیل رسانه، FFmpeg باید روی سرور نصب باشد"
	// entertainment/media.go:39 (runFFmpeg)
	msgCentralized8FA3C40CB3135E3E = "تبدیل رسانه انجام نشد: %s"
	// entertainment/media.go:81 (ConvertVideoToVideoSticker)
	msgCentralized0027F2A46191E666 = "حجم ویدیوی تبدیل‌شده %d کیلوبایت است؛ سقف تلگرام ۲۵۶ کیلوبایت است"
	// entertainment/media.go:84 (ConvertVideoToVideoSticker)
	msgCentralized61FFEF9CB69CBBB2 = "ساخت ویدیواستیکر ناموفق بود"
	// entertainment/media.go:104 (ensureFileSize)
	msgCentralizedE42D60D6BC3D3B73 = "حجم فایل خروجی بیش از حد مجاز است (%d کیلوبایت)"
	// entertainment/services.go:49 (getJSON)
	msgCentralizedDE0ED5AB1A936C27 = "فارسی"
	// entertainment/services.go:50 (getJSON)
	msgCentralized4445C2273CB50448 = "انگلیسی"
	// entertainment/services.go:51 (getJSON)
	msgCentralized47F728BA1200C09B = "عربی"
	// entertainment/services.go:52 (getJSON)
	msgCentralized4AFBFAF98BC381F3 = "روسی"
	// entertainment/services.go:53 (getJSON)
	msgCentralizedD674C4DC51D196B3 = "اسپانیایی"
	// entertainment/services.go:54 (getJSON)
	msgCentralizedE497D2FBA6B62659 = "ترکی"
	// entertainment/services.go:55 (getJSON)
	msgCentralized18269782AFB67520 = "آذری"
	// entertainment/services.go:55 (getJSON)
	msgCentralized2538988E500869FC = "آذربایجانی"
	// entertainment/services.go:56 (getJSON)
	msgCentralized4FF474022E984432 = "کردی"
	// entertainment/services.go:57 (getJSON)
	msgCentralizedF8607754156AAA38 = "ارمنی"
	// entertainment/services.go:76 (Translate)
	msgCentralizedFB6A68F4A9973254 = "متن برای ترجمه خالی است"
	// entertainment/services.go:77 (Translate)
	msgCentralized6AFF6D6ACCBA8A94 = "متن ترجمه حداکثر می‌تواند ۴۵۰ بایت باشد"
	// entertainment/services.go:79 (Translate)
	msgCentralized3EAA056954AF3C4C = "زبان مقصد پشتیبانی نمی‌شود"
	// entertainment/services.go:87 (Translate)
	msgCentralized4A0724C040EA7F17 = "موتور ترجمه در دسترس نیست: %w"
	// entertainment/services.go:92 (Translate)
	msgCentralized148D12236CAFA012 = "برای این زبان یا عبارت، ترجمه‌ای پیدا نشد"
	// entertainment/services.go:128 (Weather)
	msgCentralizedC08B65C7A66A4FDF = "نام شهر را بعد از دستور هواشناسی بنویسید"
	// entertainment/services.go:134 (Weather)
	msgCentralized1963FA7623F814D2 = "جستجوی شهر ناموفق بود: %w"
	// entertainment/services.go:136 (Weather)
	msgCentralizedE2607396C50DA448 = "شهر «%s» پیدا نشد"
	// entertainment/services.go:146 (Weather)
	msgCentralizedDA62F195F20370DC = "دریافت وضعیت هوا ناموفق بود: %w"
	// entertainment/services.go:158 (WeatherConditionFA)
	msgCentralizedA845C9F67785777B = "آسمان صاف"
	// entertainment/services.go:159 (WeatherConditionFA)
	msgCentralizedD774811BC95FA555 = "کمی ابری"
	// entertainment/services.go:160 (WeatherConditionFA)
	msgCentralized48D9796240877BCF = "ابری"
	// entertainment/services.go:161 (WeatherConditionFA)
	msgCentralized4AA0B156DD1BA386 = "مه‌آلود"
	// entertainment/services.go:162 (WeatherConditionFA)
	msgCentralized5F1C188252A6E2BE = "نم‌نم باران"
	// entertainment/services.go:163 (WeatherConditionFA)
	msgCentralized5AB8946098221CEC = "بارانی"
	// entertainment/services.go:164 (WeatherConditionFA)
	msgCentralized964E44519767AD87 = "برفی"
	// entertainment/services.go:165 (WeatherConditionFA)
	msgCentralizedBBF0B3DFF1F75BE3 = "رعدوبرق"
	// entertainment/services.go:166 (WeatherConditionFA)
	msgCentralized5893CA9A5451880B = "وضعیت نامشخص"
	// entertainment/services.go:183 (PrayerTimes)
	msgCentralized800D4B6889D2C79D = "نام شهر را بعد از دستور اذان بنویسید"
	// entertainment/services.go:213 (PrayerTimes)
	msgCentralizedD0E0D928B82B6A55 = "دریافت اوقات شرعی ناموفق بود: %w"
	// entertainment/services.go:216 (PrayerTimes)
	msgCentralizedC6E51C2EEC1E2E21 = "اوقات شرعی برای این شهر دریافت نشد"
	// entertainment/services.go:219 (PrayerTimes)
	msgCentralizedF06B72096E1D0B53 = "فجر"
	// entertainment/services.go:219 (PrayerTimes)
	msgCentralized3B324FC257005C9B = "طلوع آفتاب"
	// entertainment/services.go:219 (PrayerTimes)
	msgCentralizedFA1946E68F9B8113 = "ظهر"
	// entertainment/services.go:219 (PrayerTimes)
	msgCentralized900DEAF10CAB23AC = "عصر"
	// entertainment/services.go:220 (PrayerTimes)
	msgCentralized7BE171A29B3A5F34 = "غروب آفتاب"
	// entertainment/services.go:220 (PrayerTimes)
	msgCentralized65074FBF0894DE47 = "مغرب"
	// entertainment/services.go:220 (PrayerTimes)
	msgCentralized947443F112DBE4A5 = "عشا"
	// entertainment/services.go:226 (PrayerTimes)
	msgCentralized5D085B7BC6C80789 = "، "
	// entertainment/services.go:245 (CurrentTimeText)
	msgCentralizedACF91D03C361C930 = "🕒 ساعت تهران: %s\n📅 تاریخ: %s"
	// entertainment/services.go:281 (PersianCalendarText)
	msgCentralized38BAAD90EE3EB2C3 = "فروردین"
	// entertainment/services.go:281 (PersianCalendarText)
	msgCentralized168C338C05EA5A11 = "اردیبهشت"
	// entertainment/services.go:281 (PersianCalendarText)
	msgCentralized6B4C953E8EA28F43 = "خرداد"
	// entertainment/services.go:281 (PersianCalendarText)
	msgCentralizedE317EB6F6EC39B3C = "تیر"
	// entertainment/services.go:281 (PersianCalendarText)
	msgCentralized745FDF6E21D7DF60 = "مرداد"
	// entertainment/services.go:281 (PersianCalendarText)
	msgCentralizedB173E9D4F55FB074 = "شهریور"
	// entertainment/services.go:281 (PersianCalendarText)
	msgCentralized0D76BAE7E1050EDA = "مهر"
	// entertainment/services.go:281 (PersianCalendarText)
	msgCentralizedDDB1216817B6C780 = "آبان"
	// entertainment/services.go:281 (PersianCalendarText)
	msgCentralized1AC9DF550B98AC88 = "آذر"
	// entertainment/services.go:281 (PersianCalendarText)
	msgCentralized4C86EA7B2B4DF5FC = "دی"
	// entertainment/services.go:281 (PersianCalendarText)
	msgCentralized772E594C5EABFAEB = "بهمن"
	// entertainment/services.go:281 (PersianCalendarText)
	msgCentralizedEB9FDC520504B7E9 = "اسفند"
	// entertainment/services.go:282 (PersianCalendarText)
	msgCentralizedCE608E17D2DF0CB3 = "ش"
	// entertainment/services.go:282 (PersianCalendarText)
	msgCentralizedCC259E17D0F9F9CB = "ی"
	// entertainment/services.go:282 (PersianCalendarText)
	msgCentralizedCE48C417D2CAD694 = "د"
	// entertainment/services.go:282 (PersianCalendarText)
	msgCentralizedCE718C17D2ED7C80 = "س"
	// entertainment/services.go:282 (PersianCalendarText)
	msgCentralizedCCEABE17D1A177E1 = "چ"
	// entertainment/services.go:282 (PersianCalendarText)
	msgCentralizedCDA90E17D24328D9 = "پ"
	// entertainment/services.go:282 (PersianCalendarText)
	msgCentralizedCE459E17D2C8602B = "ج"
	// entertainment/services.go:303 (PersianCalendarText)
	msgCentralized98E3CD7FDEFB28EB = "📅 تقویم %s %s\n\n"
	// entertainment/services.go:370 (PersianCalendarWithEvents)
	msgCentralized205365B1A68DDC30 = "\n\n🌐 منبع مناسبت‌ها: Persian-Calendar.com"
	// entertainment/services.go:391 (calendarMonthOccasions)
	msgCentralized73727E83C941A5BF = "دریافت مناسبت‌های تقویم ناموفق بود: %w"
	// entertainment/services.go:414 (calendarMonthOccasions)
	msgCentralized57E8F0C88B1153F4 = "تعطیل رسمی"
	// entertainment/services.go:435 (FormatCalendarOccasions)
	msgCentralized0BB632318B199ECB = "🎉 برای این ماه مناسبتی در داده‌های تقویم ثبت نشده است."
	// entertainment/services.go:470 (FormatCalendarOccasions)
	msgCentralizedD60812AEABDD5ABB = "🎉 مناسبت‌ها و تعطیلات ماه:\n"
	// entertainment/services.go:474 (FormatCalendarOccasions)
	msgCentralized982E730838F6FA36 = "جمعه؛ تعطیل هفتگی"
	// entertainment/services.go:482 (FormatCalendarOccasions)
	msgCentralized13C92E7C2E891BC4 = "؛ "
	// entertainment/services.go:497 (containsString)
	msgCentralizedEE198D0C14DF812D = "آرامش، زیباترین انتخاب من است."
	// entertainment/services.go:497 (containsString)
	msgCentralized431CD69D0773E4DF = "کم‌حرف، پر از فکرهای رنگی."
	// entertainment/services.go:498 (containsString)
	msgCentralized0380F695153C7724 = "در مسیر خودم؛ بی‌رقیب و بی‌عجله."
	// entertainment/services.go:498 (containsString)
	msgCentralized350F386FE7894943 = "لبخند می‌زنم، حتی وقتی مسیر سخت است."
	// entertainment/services.go:499 (containsString)
	msgCentralizedEC06264BB3AE3900 = "هر روز، فرصتی تازه برای بهتر شدن."
	// entertainment/services.go:499 (containsString)
	msgCentralizedAF8E3A3008453A0A = "ساده زندگی کن؛ عمیق دوست بدار."
	// entertainment/services.go:499 (containsString)
	msgCentralizedEA49929C8DD3FD27 = "از جنس امید و کمی خیال."
	// entertainment/services.go:502 (containsString)
	msgCentralizedC9B357458DE4C96B = "🌱 یک شروع کوچک می‌تواند اتفاق بزرگی بسازد؛ امروز قدم اول را بردار."
	// entertainment/services.go:503 (containsString)
	msgCentralized708843B8A089F7BB = "✨ خبر خوب همیشه ناگهانی نیست؛ گاهی نتیجه صبر و تلاش توست."
	// entertainment/services.go:504 (containsString)
	msgCentralized51BC10B5F6C6FCBA = "🍃 کمی آرام‌تر پیش برو؛ جواب بعضی سؤال‌ها با زمان روشن می‌شود."
	// entertainment/services.go:505 (containsString)
	msgCentralized99756BB777B9E336 = "🌟 فرصت تازه‌ای در راه است؛ با ذهنی باز به استقبالش برو."
	// entertainment/services.go:506 (containsString)
	msgCentralized0350ECE1ACBAA8D7 = "💙 امروز مهربانی کوچکی انجام بده؛ حال خوب به خودت برمی‌گردد."
	// entertainment/services.go:509 (containsString)
	msgCentralized6100421DBA172D13 = "به کامپیوتر گفتم استراحت کن؛ گفت اول همه پنجره‌هامو ببند! 😄"
	// entertainment/services.go:510 (containsString)
	msgCentralizedF0A0E696BF2F134D = "معلم گفت چرا دیر آمدی؟ گفت ساعت زنگ زد، من هم جواب ندادم! 😂"
	// entertainment/services.go:511 (containsString)
	msgCentralizedD7671BC162782B0C = "به وای‌فای گفتم چرا قطع و وصل می‌شی؟ گفت رابطه‌مون بی‌ثباته! 📶"
	// entertainment/services.go:512 (containsString)
	msgCentralized8DB14AEC00C32948 = "گفتم از فردا ورزش می‌کنم؛ فردا گفت منو وارد این ماجرا نکن! 😅"
	// entertainment/services.go:515 (containsString)
	msgCentralized112D84C05A836853 = "بهار از پنجره آرام می‌رسد\nدل از هوای تازه خبر می‌رسد"
	// entertainment/services.go:516 (containsString)
	msgCentralized3D69F5A23C10AAA2 = "چراغ امید اگر در دل روشن است\nشب هرچقدر بلند، رفتنی است"
	// entertainment/services.go:517 (containsString)
	msgCentralizedC8DF5E8B965EC0DC = "به راه خویش برو با قدم‌های استوار\nکه مقصد از دل حرکت می‌شود آشکار"
	// entertainment/services.go:518 (containsString)
	msgCentralized037CC5DA57D73926 = "نسیم صبح به گوش دلم چنین می‌گفت\nبرای دیدن فردا، امید را دریاب"
	// entertainment/services.go:519 (containsString)
	msgCentralizedB997837151244F13 = "اگرچه راه پر از پیچ‌وخم و فاصله است\nرسیدن از دل یک قدم ساده شروع می‌شود"
)

// Messages used by the application package entertainment handlers.
const (
	MsgPersianDigits01             = "۰"                                                                                                                                  // migrated from messages.go:333
	MsgPersianDigits02             = "۱"                                                                                                                                  // migrated from messages.go:334
	MsgPersianDigits03             = "۲"                                                                                                                                  // migrated from messages.go:335
	MsgPersianDigits04             = "۳"                                                                                                                                  // migrated from messages.go:336
	MsgPersianDigits05             = "۴"                                                                                                                                  // migrated from messages.go:337
	MsgPersianDigits06             = "۵"                                                                                                                                  // migrated from messages.go:338
	MsgPersianDigits07             = "۶"                                                                                                                                  // migrated from messages.go:339
	MsgPersianDigits08             = "۷"                                                                                                                                  // migrated from messages.go:340
	MsgPersianDigits09             = "۸"                                                                                                                                  // migrated from messages.go:341
	MsgPersianDigits10             = "۹"                                                                                                                                  // migrated from messages.go:342
	MsgCentralized7705FBEDE5A64C77 = "اکو"                                                                                                                                // migrated from messages.go:1237
	MsgCentralized915CDA12A023006E = "بگوو"                                                                                                                               // migrated from messages.go:1239
	MsgCentralizedFCC9AE94E31D2777 = "⚠️ متن پیام را بعد از دستور بنویسید."                                                                                               // migrated from messages.go:1241
	MsgCentralized0368559A36E2D798 = "⚠️ متن بیش از حد طولانی است."                                                                                                       // migrated from messages.go:1243
	MsgCentralized7AC605F8FF2C73D8 = "⚠️ برای اجرای اکو، ربات باید اجازه حذف پیام‌ها را در گروه داشته باشد."                                                              // migrated from messages.go:1245
	MsgCentralizedD04FB27F5889A5DE = "ساعت"                                                                                                                               // migrated from messages.go:1247
	MsgCentralized704A57E7C3F31712 = "تقویم"                                                                                                                              // migrated from messages.go:1249
	MsgCentralized9A8C26B193BB140F = "\n\n⚠️ دریافت مناسبت‌ها فعلاً در دسترس نیست؛ فقط جدول تاریخ نمایش داده شد."                                                         // migrated from messages.go:1251
	MsgCentralized196DB975181C04CB = "بیو"                                                                                                                                // migrated from messages.go:1253
	MsgCentralizedE30668EF03B5ECCD = "برای این عبارت، متن بیویی پیدا نشد."                                                                                                // migrated from messages.go:1255
	MsgCentralized6B244D09BB6520B7 = "فال"                                                                                                                                // migrated from messages.go:1257
	MsgCentralized3451035386BB4436 = "جوک"                                                                                                                                // migrated from messages.go:1259
	MsgCentralizedB26DC4A8A32915FD = "شعر"                                                                                                                                // migrated from messages.go:1261
	MsgCentralized16F7E12ACF02844F = "شعری با این کلمه پیدا نشد."                                                                                                         // migrated from messages.go:1263
	MsgCentralizedF33C5F36D4374A19 = "هواشناسی"                                                                                                                           // migrated from messages.go:1265
	MsgCentralized0A2333CAC8EEDADB = "اذان"                                                                                                                               // migrated from messages.go:1267
	MsgCentralized72D249A03D18E546 = "ترجمه"                                                                                                                              // migrated from messages.go:1269
	MsgCentralized1909DACBD289DDA9 = "معنی"                                                                                                                               // migrated from messages.go:1271
	MsgCentralizedC92C50699E149886 = "آیدی"                                                                                                                               // migrated from messages.go:1273
	MsgCentralizedE510A02F5861C7DA = "اطلاعات"                                                                                                                            // migrated from messages.go:1275
	MsgCentralizedF9F0D0B77F08121E = "تاریخ عضویت"                                                                                                                        // migrated from messages.go:1277
	MsgCentralizedDB8BE74B0BE4B78E = "به تخمم دست نزن"                                                                                                                    // migrated from messages.go:1279
	MsgCentralized555EC0B01E6B82C2 = "پاکسازی لیست لقب"                                                                                                                   // migrated from messages.go:1281
	MsgCentralized517468EE8080ED9D = "ثبت قوانین"                                                                                                                         // migrated from messages.go:1283
	MsgCentralized7CDEA29D27E7DD76 = "حذف قوانین"                                                                                                                         // migrated from messages.go:1285
	MsgCentralized24139474FB529365 = "ثبت لینک"                                                                                                                           // migrated from messages.go:1287
	MsgCentralized69E0652674F7269A = "حذف لینک"                                                                                                                           // migrated from messages.go:1289
	MsgCentralizedEF268F89FE10BB8A = "ساخت لینک"                                                                                                                          // migrated from messages.go:1291
	MsgCentralized5266976D970A7949 = "حذف سنجاق"                                                                                                                          // migrated from messages.go:1293
	MsgCentralizedC22D9FDBC0EDC037 = "تنظیم عکس"                                                                                                                          // migrated from messages.go:1295
	MsgCentralizedEE198D0C14DF812D = "آرامش، زیباترین انتخاب من است."                                                                                                     // migrated from messages.go:1297
	MsgCentralized431CD69D0773E4DF = "کم‌حرف، پر از فکرهای رنگی."                                                                                                         // migrated from messages.go:1299
	MsgCentralized0380F695153C7724 = "در مسیر خودم؛ بی‌رقیب و بی‌عجله."                                                                                                   // migrated from messages.go:1301
	MsgCentralized350F386FE7894943 = "لبخند می‌زنم، حتی وقتی مسیر سخت است."                                                                                               // migrated from messages.go:1303
	MsgCentralizedEC06264BB3AE3900 = "هر روز، فرصتی تازه برای بهتر شدن."                                                                                                  // migrated from messages.go:1305
	MsgCentralizedAF8E3A3008453A0A = "ساده زندگی کن؛ عمیق دوست بدار."                                                                                                     // migrated from messages.go:1307
	MsgCentralizedEA49929C8DD3FD27 = "از جنس امید و کمی خیال."                                                                                                            // migrated from messages.go:1309
	MsgCentralizedF27B03841C87F94D = "⚠️ نام شهر را بنویسید؛ مثال: هواشناسی تهران"                                                                                        // migrated from messages.go:1311
	MsgCentralized477AEA57F2097702 = "🌤 <b>وضعیت هوای %s</b>\n\n☁️ وضعیت: %s\n🌡 دما: %s°C\n🤔 دمای احساسی: %s°C\n💧 رطوبت: %s%%\n💨 سرعت باد: %s km/h\n\n🌐 منبع: Open-Meteo" // migrated from messages.go:1313
	MsgCentralized3BB65BFD04F5D99B = "⚠️ نام شهر را بنویسید؛ مثال: اذان تهران"                                                                                            // migrated from messages.go:1315
	MsgCentralizedF06B72096E1D0B53 = "فجر"                                                                                                                                // migrated from messages.go:1317
	MsgCentralized3B324FC257005C9B = "طلوع آفتاب"                                                                                                                         // migrated from messages.go:1319
	MsgCentralizedFA1946E68F9B8113 = "ظهر"                                                                                                                                // migrated from messages.go:1321
	MsgCentralized900DEAF10CAB23AC = "عصر"                                                                                                                                // migrated from messages.go:1323
	MsgCentralized7BE171A29B3A5F34 = "غروب آفتاب"                                                                                                                         // migrated from messages.go:1325
	MsgCentralized65074FBF0894DE47 = "مغرب"                                                                                                                               // migrated from messages.go:1327
	MsgCentralized947443F112DBE4A5 = "عشا"                                                                                                                                // migrated from messages.go:1329
	MsgCentralized500BCBC66536C9C7 = "🕌 <b>اوقات شرعی %s</b>\n📅 %s\n\n"                                                                                                   // migrated from messages.go:1331
	MsgCentralized602F3B7F5A090494 = "\n\n🌐 منبع: AlAdhan"                                                                                                                // migrated from messages.go:1333
	MsgCentralized06C004DB2BFC87AB = "⚠️ برای ترجمه، روی پیام موردنظر ریپلای کنید و سپس «ترجمه فارسی» یا «tr en» را بفرستید."                                             // migrated from messages.go:1335
	MsgCentralized18B72BAC77BC35E5 = "⚠️ پیام ریپلای‌شده متن قابل ترجمه ندارد."                                                                                           // migrated from messages.go:1337
	MsgCentralizedC9418BB9D008B3B1 = "⚠️ زبان مقصد را بنویسید؛ مانند fa، en، ar، ru، es، tr، az، ku یا hy."                                                               // migrated from messages.go:1339
	MsgCentralized7F26F5438ADE67A4 = "❌ ترجمه انجام نشد: "                                                                                                                // migrated from messages.go:1341
	MsgCentralized468E530060FF2897 = "🌐 <b>ترجمه</b>\n\n"                                                                                                                 // migrated from messages.go:1343
	MsgCentralizedE7D592A20220F84D = "⚠️ کلمه را بنویسید؛ مثال: معنی فسقلی"                                                                                               // migrated from messages.go:1345
	MsgCentralizedEC9E0DED2C421A37 = "📖 <b>معنی "                                                                                                                         // migrated from messages.go:1347
	MsgCentralizedFB7919BCAAD71B47 = "❌ دریافت اطلاعات گروه ناموفق بود."                                                                                                  // migrated from messages.go:1349
	MsgCentralized02EB7F4DC24B7471 = "⚠️ کاربر موردنظر پیدا نشد."                                                                                                         // migrated from messages.go:1351
	MsgCentralized5A727402A3FD4E59 = "بدون نام ثبت‌شده"                                                                                                                   // migrated from messages.go:1353
	MsgCentralized0DA843BF38504D3E = "👤 <b>اطلاعات کاربر</b>\n\n• نام: %s\n• نام کاربری: %s\n• شناسه: <code>%d</code>"                                                    // migrated from messages.go:1355
	MsgCentralized9DB317AACABE3176 = "مدیر تلگرام"                                                                                                                        // migrated from messages.go:1357
	MsgCentralized8BE11BF106AB1278 = "عضو"                                                                                                                                // migrated from messages.go:1359
	MsgCentralized898CECD1E7A502A9 = "محدودشده"                                                                                                                           // migrated from messages.go:1361
	MsgCentralized0B5BBF8421BBBBFD = "خارج‌شده"                                                                                                                           // migrated from messages.go:1363
	MsgCentralized35DCDD25ECFAFF9B = "مسدودشده"                                                                                                                           // migrated from messages.go:1365
	MsgCentralizedBB8269742EAC3A4C = "\n• وضعیت: %s"                                                                                                                      // migrated from messages.go:1367
	MsgCentralized5384252501E007A0 = "❌ دریافت تاریخ عضویت ناموفق بود."                                                                                                   // migrated from messages.go:1369
	MsgCentralizedF602911DA9FB1268 = "❌ اطلاعات عضویت در دسترس نیست."                                                                                                     // migrated from messages.go:1371
	MsgCentralizedA584B45ED4A86C21 = "ℹ️ تاریخ عضویت این کاربر از زمان فعال‌شدن ثبت رویدادهای گروه در دسترس نیست."                                                        // migrated from messages.go:1373
	MsgCentralized5D2172324200EE40 = "❌ خواندن تاریخ عضویت ناموفق بود."                                                                                                   // migrated from messages.go:1375
	MsgCentralized5DD42AAAE23E1D42 = "📅 تاریخ عضویت ثبت‌شده: "                                                                                                            // migrated from messages.go:1377
	MsgCentralized61C58254C077341C = "تنظیم لقب"                                                                                                                          // migrated from messages.go:1379
	MsgCentralized85F40AAFC82E1694 = "⚠️ لقب موردنظر را بعد از دستور بنویسید."                                                                                            // migrated from messages.go:1381
	MsgCentralized02A62C8A28C3F9CD = "⚠️ لقب حداکثر ۳۲ نویسه باشد."                                                                                                       // migrated from messages.go:1383
	MsgCentralized13F26E0C7447B5C5 = "❌ ذخیره لقب ناموفق بود."                                                                                                            // migrated from messages.go:1385
	MsgCentralized6590612F95A44BBF = "❌ آماده‌سازی بخش لقب ناموفق بود."                                                                                                   // migrated from messages.go:1387
	MsgCentralized7C35774B7FE75ED2 = "✅ لقب شما تنظیم شد: "                                                                                                               // migrated from messages.go:1389
	MsgCentralized1965B7C902A1CF6D = "حذف لقب"                                                                                                                            // migrated from messages.go:1391
	MsgCentralized4BBFC79F1ADB4C87 = "❌ حذف لقب ناموفق بود."                                                                                                              // migrated from messages.go:1393
	MsgCentralized94E1A768914391B7 = "✅ لقب شما حذف شد."                                                                                                                  // migrated from messages.go:1395
	MsgCentralizedFFC409DED2BD6FC9 = "لقب"                                                                                                                                // migrated from messages.go:1397
	MsgCentralized6F19043B3CE29EB3 = "❌ دریافت لقب ناموفق بود."                                                                                                           // migrated from messages.go:1399
	MsgCentralizedFD04D66A48DFDFB3 = "ℹ️ هنوز لقبی برای شما ثبت نشده است."                                                                                                // migrated from messages.go:1401
	MsgCentralized9F9011D3C681105C = "🏷 لقب شما: "                                                                                                                        // migrated from messages.go:1403
	MsgCentralized98C536DBFAD6CFDC = "لیست لقب"                                                                                                                           // migrated from messages.go:1405
	MsgCentralizedDC3BFC7ED191471D = "❌ دریافت فهرست لقب‌ها ناموفق بود."                                                                                                  // migrated from messages.go:1407
	MsgCentralized5C175D4C9D4966A5 = "🏷 <b>فهرست لقب‌ها</b>\n\n"                                                                                                          // migrated from messages.go:1409
	MsgCentralized720F03099A03858C = "ℹ️ هنوز لقبی در گروه ثبت نشده است."                                                                                                 // migrated from messages.go:1411
	MsgCentralized5A261AFAD3EDBB5D = "⛔ فقط مقام‌های مجاز ربات می‌توانند فهرست لقب‌ها را پاکسازی کنند."                                                                   // migrated from messages.go:1413
	MsgCentralizedD80AF21B71B94E53 = "❌ پاکسازی فهرست لقب‌ها ناموفق بود."                                                                                                 // migrated from messages.go:1415
	MsgCentralizedB2545DE2A591AC15 = "✅ لقب‌های ثبت‌شده پاک شدند؛ %s مورد."                                                                                               // migrated from messages.go:1417
	MsgCentralized2AD0861BD4065D37 = "ثبت اصل سراسری"                                                                                                                     // migrated from messages.go:1419
	MsgCentralized31A2D938706E5D55 = "❌ ثبت اصل سراسری ناموفق بود."                                                                                                       // migrated from messages.go:1421
	MsgCentralizedDD869F2E13A45375 = "⚠️ ابتدا با دستور «ثبت اصل متن» اصل خود را ثبت کنید."                                                                               // migrated from messages.go:1423
	MsgCentralized2B60CDFD3570CFF1 = "❌ پایگاه داده سراسری در دسترس نیست."                                                                                                // migrated from messages.go:1425
	MsgCentralizedD807EA7AEE29328C = "❌ ذخیره اصل سراسری ناموفق بود."                                                                                                     // migrated from messages.go:1427
	MsgCentralized46A99997D0A620CF = "✅ اصل شما در همه گروه‌های متصل به ربات ثبت شد."                                                                                     // migrated from messages.go:1429
	MsgCentralized520390D01375600E = "ثبت اصل"                                                                                                                            // migrated from messages.go:1431
	MsgCentralized7276ACC216B27B8F = "⚠️ متن اصل را بعد از دستور بنویسید."                                                                                                // migrated from messages.go:1433
	MsgCentralizedA8102F48FE885F20 = "⚠️ متن اصل بیش از حد طولانی است."                                                                                                   // migrated from messages.go:1435
	MsgCentralizedFE5F73FEAD6C0DB0 = "❌ ثبت اصل ناموفق بود."                                                                                                              // migrated from messages.go:1437
	MsgCentralized2AE94CABC048A744 = "✅ اصل شما در این گروه ثبت شد."                                                                                                      // migrated from messages.go:1439
	MsgCentralized6BD727CC245F9D23 = "حذف اصل"                                                                                                                            // migrated from messages.go:1441
	MsgCentralized127B72FAADB9A1E9 = "❌ حذف اصل ناموفق بود."                                                                                                              // migrated from messages.go:1443
	MsgCentralizedE7C9800330207F49 = "✅ اصل شما حذف شد."                                                                                                                  // migrated from messages.go:1445
	MsgCentralized7CB3944A56A16800 = "اصل من"                                                                                                                             // migrated from messages.go:1447
	MsgCentralizedEE922FF06D68428F = "اصل"                                                                                                                                // migrated from messages.go:1449
	MsgCentralized6C3EECE6F60489B5 = "❌ دریافت اصل ناموفق بود."                                                                                                           // migrated from messages.go:1451
	MsgCentralizedECE85DA3D2468B4F = "⚠️ کاربر پیدا نشد."                                                                                                                 // migrated from messages.go:1453
	MsgCentralizedF98B7965B6BDCE31 = "ℹ️ برای این کاربر اصلی ثبت نشده است."                                                                                               // migrated from messages.go:1455
	MsgCentralizedB0449F83757D2799 = "📝 <b>اصل کاربر</b>\n\n"                                                                                                             // migrated from messages.go:1457
	MsgCentralized672AB6841248BD78 = "⛔ فقط مقام‌های مجاز ربات می‌توانند قوانین گروه را ثبت کنند."                                                                        // migrated from messages.go:1459
	MsgCentralizedBA70DAF3F2EDAE3F = "⚠️ متن قوانین را بعد از دستور بنویسید یا روی پیام قوانین ریپلای کنید."                                                              // migrated from messages.go:1461
	MsgCentralized5DB674CC5CFCF9A1 = "⚠️ متن قوانین بیش از حد طولانی است."                                                                                                // migrated from messages.go:1463
	MsgCentralizedDCCC6AADBE2CAFBE = "❌ ذخیره قوانین ناموفق بود."                                                                                                         // migrated from messages.go:1465
	MsgCentralizedC04DF94644490BAE = "✅ قوانین گروه ثبت شد."                                                                                                              // migrated from messages.go:1467
	MsgCentralized4ED2ACE25B2579A5 = "⛔ فقط مقام‌های مجاز ربات می‌توانند قوانین گروه را حذف کنند."                                                                        // migrated from messages.go:1469
	MsgCentralized93D0EDCA2CE977E0 = "❌ حذف قوانین ناموفق بود."                                                                                                           // migrated from messages.go:1471
	MsgCentralized48A850E9B5B2AA97 = "✅ قوانین گروه حذف شد."                                                                                                              // migrated from messages.go:1473
	MsgCentralized34BD73CDDEC97DD2 = "قوانین"                                                                                                                             // migrated from messages.go:1475
	MsgCentralizedC14F9F6B7D1E03FC = "❌ دریافت قوانین ناموفق بود."                                                                                                        // migrated from messages.go:1477
	MsgCentralizedE0389E79D4B2B28C = "ℹ️ هنوز قوانینی برای این گروه ثبت نشده است."                                                                                        // migrated from messages.go:1479
	MsgCentralized05038E17F2CEBD00 = "📜 <b>قوانین گروه</b>\n\n"                                                                                                           // migrated from messages.go:1481
	MsgCentralized732DB77B3FE0E6DC = "تگ"                                                                                                                                 // migrated from messages.go:1483
	MsgCentralizedF4314460DCAD445A = "⚠️ شماره صفحه باید یک عدد مثبت باشد؛ نمونه: تگ ۲"                                                                                   // migrated from messages.go:1485
	MsgCentralized852029EEE4071AD2 = "❌ دریافت فهرست اعضای شناخته‌شده ناموفق بود."                                                                                        // migrated from messages.go:1487
	MsgCentralized8036386EA6EB879F = "ℹ️ عضوی برای تگ‌کردن در فهرست در دسترس پیدا نشد."                                                                                   // migrated from messages.go:1489
	MsgCentralized80A422CBDDB639C8 = "ℹ️ این فهرست %s صفحه دارد."                                                                                                         // migrated from messages.go:1491
	MsgCentralizedD32BBF9F6C3B7A07 = "📢 <b>تگ اعضای گروه</b>\n"                                                                                                           // migrated from messages.go:1493
	MsgCentralized93E0E990B344795A = "صفحهٔ %s از %s\n\n"                                                                                                                 // migrated from messages.go:1495
	MsgCentralizedD01AC69C425464AB = "⚠️ فهرست کامل تلگرام در دسترس نبود؛ فقط اعضای شناخته‌شدهٔ ثبت‌شده در ربات نمایش داده می‌شوند.\n\n"                                  // migrated from messages.go:1497
	MsgCentralized37485374F671213C = "⛔ فقط مقام‌های مجاز ربات می‌توانند لینک گروه را ثبت کنند."                                                                          // migrated from messages.go:1499
	MsgCentralizedB37F9F1DC1B2230B = "⚠️ لینک باید از نوع https://t.me/... باشد."                                                                                         // migrated from messages.go:1501
	MsgCentralizedF2BDD86376BCC56D = "⚠️ لینک معتبر نیست."                                                                                                                // migrated from messages.go:1503
	MsgCentralizedEAA571842FD9BC4E = "❌ ذخیره لینک ناموفق بود."                                                                                                           // migrated from messages.go:1505
	MsgCentralizedE2DF1B636E6BC3A5 = "✅ لینک گروه ذخیره شد."                                                                                                              // migrated from messages.go:1507
	MsgCentralizedB93D2FB88C269664 = "⛔ فقط مقام‌های مجاز ربات می‌توانند لینک ذخیره‌شده را حذف کنند."                                                                     // migrated from messages.go:1509
	MsgCentralizedF44886ADC30D01E4 = "❌ حذف لینک ناموفق بود."                                                                                                             // migrated from messages.go:1511
	MsgCentralizedFFD337B7F1B3D6DA = "✅ لینک ذخیره‌شده حذف شد."                                                                                                           // migrated from messages.go:1513
	MsgCentralizedCC21365ACB7EADC5 = "⛔ فقط مقام‌های مجاز ربات می‌توانند لینک دعوت بسازند."                                                                               // migrated from messages.go:1515
	MsgCentralized0916122F19559702 = "❌ ساخت لینک ناموفق بود؛ ربات باید اجازه دعوت اعضا داشته باشد."                                                                      // migrated from messages.go:1517
	MsgCentralizedB8086C2F9B6BC906 = "🔗 لینک دعوت گروه:\n"                                                                                                                // migrated from messages.go:1519
	MsgCentralized0F630B575468F4E8 = "❌ دریافت لینک ناموفق بود."                                                                                                          // migrated from messages.go:1521
	MsgCentralized3EB1415549EEE461 = "ℹ️ لینک دعوت در دسترس نیست؛ ربات باید اجازه دعوت اعضا داشته باشد."                                                                  // migrated from messages.go:1523
	MsgCentralized82A199B73A853626 = "🔗 لینک گروه:\n"                                                                                                                     // migrated from messages.go:1525
	MsgCentralized454FF1CAFDF8D52D = "⚠️ برای سنجاق، روی پیام موردنظر ریپلای کنید."                                                                                       // migrated from messages.go:1527
	MsgCentralized53EB1B27570779AB = "⚠️ زمان سنجاق باید بین ۱ تا ۱۰۰۸۰ دقیقه باشد."                                                                                      // migrated from messages.go:1529
	MsgCentralized82CB85A63A812DBF = "⛔ فقط مقام‌های مجاز ربات می‌توانند پیام سنجاق کنند."                                                                                // migrated from messages.go:1531
	MsgCentralized9763547D78D8E774 = "❌ سنجاق پیام ناموفق بود؛ ربات باید اجازه سنجاق پیام داشته باشد."                                                                    // migrated from messages.go:1533
	MsgCentralized6612D02D63F3E416 = "❌ زمان‌بندی حذف سنجاق ذخیره نشد؛ پیام سنجاق‌شده بازگردانده شد."                                                                     // migrated from messages.go:1535
	MsgCentralized743D294646354A56 = "📌 پیام سنجاق شد."                                                                                                                   // migrated from messages.go:1537
	MsgCentralizedCDEB3DC399591FD1 = "⚠️ برای حذف سنجاق، روی پیام موردنظر ریپلای کنید."                                                                                   // migrated from messages.go:1539
	MsgCentralizedAFBD2ED34C50C734 = "⛔ فقط مقام‌های مجاز ربات می‌توانند سنجاق پیام را بردارند."                                                                          // migrated from messages.go:1541
	MsgCentralized1C47CDB9DC9EB077 = "❌ حذف سنجاق پیام ناموفق بود."                                                                                                       // migrated from messages.go:1543
	MsgCentralized0A0605F36D53EAB1 = "✅ سنجاق پیام برداشته شد."                                                                                                           // migrated from messages.go:1545
	MsgCentralized4184D0CEC4288B6C = "⚠️ برای حذف سنجاق فقط دستور «حذف سنجاق» را روی پیام موردنظر ریپلای کنید."                                                           // migrated from messages.go:1547
	MsgCentralized00C2EB9FDACD1B06 = "⚠️ روی عکس دلخواه ریپلای کنید و سپس دستور تنظیم عکس را بفرستید."                                                                    // migrated from messages.go:1549
	MsgCentralizedA54B5CFC41931C95 = "⛔ فقط مقام‌های مجاز ربات می‌توانند عکس گروه را تغییر دهند."                                                                         // migrated from messages.go:1551
	MsgCentralizedB8CC85A92BD8D54C = "❌ تغییر عکس گروه ناموفق بود؛ ربات باید اجازه تغییر اطلاعات گروه را داشته باشد."                                                     // migrated from messages.go:1553
	MsgCentralized31E3D8D6EAD2ACF0 = "✅ عکس گروه تغییر کرد."                                                                                                              // migrated from messages.go:1555
	MsgCentralizedA66555CE68B7292E = "پروفایل کاربر"                                                                                                                      // migrated from messages.go:1557
	MsgCentralizedD85AE106A5E89FC5 = "⚠️ شماره تصویر باید بین ۱ تا ۱۰۰ باشد."                                                                                             // migrated from messages.go:1559
	MsgCentralized3D2AC144A9847914 = "❌ دریافت پروفایل ناموفق بود."                                                                                                       // migrated from messages.go:1561
	MsgCentralizedE6C254164D0D996C = "❌ دریافت تصویر پروفایل ناموفق بود."                                                                                                 // migrated from messages.go:1563
	MsgCentralizedB0AECC75D961DBBE = "ℹ️ این کاربر تصویر پروفایل عمومی در دسترس ندارد."                                                                                   // migrated from messages.go:1565
	MsgCentralized6AEB559EF5783183 = "🖼 تصویر شماره %s از پروفایل %s"                                                                                                     // migrated from messages.go:1567
	MsgCentralized8867E6AFFACBA6D1 = "لیست پک ها"                                                                                                                         // migrated from messages.go:1569
	MsgCentralizedED071A5DA874EB5D = "لیست پک‌ها"                                                                                                                         // migrated from messages.go:1571
	MsgCentralized97B87B9523C00670 = "پک استیکر"                                                                                                                          // migrated from messages.go:1573
	MsgCentralizedCCDC41C20B122C78 = "❌ دریافت فهرست پک‌ها ناموفق بود."                                                                                                   // migrated from messages.go:1575
	MsgCentralized1448EDFE1A460F6B = "🎨 <b>پک‌های استیکر شما</b>\n\n"                                                                                                     // migrated from messages.go:1577
	MsgCentralizedD745DD634D8A7556 = "ℹ️ هنوز پک استیکری برای شما ساخته نشده است."                                                                                        // migrated from messages.go:1579
	MsgCentralized8C67A6BD32EFBD87 = "حذف استیکر"                                                                                                                         // migrated from messages.go:1581
	MsgCentralized054DD48356EFB4FF = "⚠️ روی استیکری که می‌خواهید حذف کنید ریپلای کنید."                                                                                  // migrated from messages.go:1583
	MsgCentralized0B7759E09776F290 = "❌ حذف استیکر ناموفق بود؛ فقط استیکرهای پک‌هایی که همین ربات ساخته قابل حذف هستند."                                                  // migrated from messages.go:1585
	MsgCentralized3C39359A565C33E5 = "✅ استیکر از پک حذف شد."                                                                                                             // migrated from messages.go:1587
	MsgCentralized1207462A37733394 = "حذف پک استیکر"                                                                                                                      // migrated from messages.go:1589
	MsgCentralized302518D5207F2B94 = "❌ حذف پک ناموفق بود."                                                                                                               // migrated from messages.go:1591
	MsgCentralizedBA7C8FFB13E5BF58 = "❌ خواندن فهرست پک‌ها ناموفق بود."                                                                                                   // migrated from messages.go:1593
	MsgCentralized1E8E581CAFF7B965 = "ℹ️ پک استیکری برای حذف ثبت نشده است."                                                                                               // migrated from messages.go:1595
	MsgCentralized2AC43B16486FED95 = "❌ حذف پک‌ها از تلگرام ناموفق بود."                                                                                                  // migrated from messages.go:1597
	MsgCentralized6F9A792C7C511B3A = "✅ %s پک استیکر حذف شد."                                                                                                             // migrated from messages.go:1599
	MsgCentralized2B0BFFE395D40804 = "ساخت پک استیکر"                                                                                                                     // migrated from messages.go:1601
	MsgCentralizedF1F08C32D668CA2A = "افزودن استیکر"                                                                                                                      // migrated from messages.go:1603
	MsgCentralized9944B161AFC561FB = "⚠️ روی عکس یا استیکر دلخواه ریپلای کنید و سپس دستور را بفرستید."                                                                    // migrated from messages.go:1605
	MsgCentralized1C64CE40AFA6D7BB = "استیکر به عکس"                                                                                                                      // migrated from messages.go:1607
	MsgCentralized9648015CF24E2233 = "⚠️ روی استیکر یا ویدیوی موردنظر ریپلای کنید."                                                                                       // migrated from messages.go:1609
	MsgCentralized69ED20BB69A7C5D0 = "استیکر به گیف"                                                                                                                      // migrated from messages.go:1611
	MsgCentralized73239829B28FBD6F = "ویدیو به استیکر"                                                                                                                    // migrated from messages.go:1613
	MsgCentralized7897D47E5A25F23D = "⚠️ روی ویدیو یا گیف موردنظر ریپلای کنید."                                                                                           // migrated from messages.go:1615
	MsgCentralized407C9C2A285DD9A4 = "🖼 نوع: استیکر ثابت"                                                                                                                 // migrated from messages.go:1617
	MsgCentralized9B743D78748ACBC2 = "✨ نوع: استیکر متحرک TGS"                                                                                                            // migrated from messages.go:1619
	MsgCentralizedD891C98A8903EDA1 = "🎞 نوع: استیکر ویدیویی"                                                                                                              // migrated from messages.go:1621
	MsgCentralized4F7BB4DAF15FEDE3 = "نوع: نامشخص"                                                                                                                        // migrated from messages.go:1623
	MsgCentralized88292948AC915CC4 = "❌ آماده‌سازی پک استیکر ناموفق بود."                                                                                                 // migrated from messages.go:1625
	MsgCentralizedFC132C5017FBE246 = "❌ شناسه ربات برای ساخت پک در دسترس نیست."                                                                                           // migrated from messages.go:1627
	MsgCentralized877A67BF10C9B94E = "❌ ساخت پک استیکر ناموفق بود: "                                                                                                      // migrated from messages.go:1629
	MsgCentralizedA4BBF688AF8151AD = "⚠️ پک در تلگرام ساخته شد، اما ثبت آن در ربات ناموفق بود."                                                                           // migrated from messages.go:1631
	MsgCentralized66562853EE4418AB = "✅ پک استیکر ساخته شد: https://t.me/addstickers/"                                                                                    // migrated from messages.go:1633
	MsgCentralized761D567C20B454BA = "❌ افزودن استیکر به پک ناموفق بود: "                                                                                                 // migrated from messages.go:1635
	MsgCentralized791CEFFD4348EBEB = "✅ استیکر به پک شما اضافه شد."                                                                                                       // migrated from messages.go:1637
	MsgCentralizedB70D8592FD93087A = "⚠️ برای ساخت پک، روی عکس یا استیکر ثابت ریپلای کنید."                                                                               // migrated from messages.go:1639
	MsgCentralizedACB31F3FB7D7E637 = "⚠️ برای ساخت پک از تصویر، عکس ثابت ارسال کنید؛ برای ویدیو از دستور «ویدیو به استیکر» استفاده کنید."                                 // migrated from messages.go:1641
	MsgCentralizedD42021160318537D = "❌ آماده‌سازی فایل استیکر ناموفق بود."                                                                                               // migrated from messages.go:1643
	MsgCentralized1B75778A8F8B4828 = "⚠️ حجم فایل برای دریافت از تلگرام بیش از حد مجاز است."                                                                              // migrated from messages.go:1645
	MsgCentralizedCE7698B8294E244B = "❌ دریافت عکس از تلگرام ناموفق بود."                                                                                                 // migrated from messages.go:1647
	MsgCentralizedEE573B6619AAF222 = "❌ تبدیل عکس به استیکر ناموفق بود: "                                                                                                 // migrated from messages.go:1649
	MsgCentralizedCAA85015589BA486 = "پیام ریپلای‌شده وجود ندارد"                                                                                                         // migrated from messages.go:1651
	MsgCentralizedD14C4E538526EDE7 = "نوع فایل پشتیبانی نمی‌شود"                                                                                                          // migrated from messages.go:1653
	MsgCentralized7A0473967C3B8BDA = "رسانهٔ قابل تبدیل پیدا نشد"                                                                                                         // migrated from messages.go:1655
	MsgCentralized6DEB1665B3496DCF = "⚠️ رسانهٔ ریپلای‌شده قابل تبدیل نیست."                                                                                              // migrated from messages.go:1657
	MsgCentralized40FC2E28EE17FBF4 = "⚠️ استیکرهای TGS از نوع Lottie هستند و برای تبدیل آن‌ها به مبدل Lottie جداگانه نیاز است؛ این تبدیل در نسخهٔ فعلی فعال نیست."        // migrated from messages.go:1659
	MsgCentralizedFE658195454F9084 = "❌ آماده‌سازی فایل تبدیل ناموفق بود."                                                                                                // migrated from messages.go:1661
	MsgCentralized0334347736479E80 = "❌ دریافت رسانه از تلگرام ناموفق بود."                                                                                               // migrated from messages.go:1663
	MsgCentralizedE16F5F4E39A340C6 = "❌ تبدیل به عکس ناموفق بود: "                                                                                                        // migrated from messages.go:1665
	MsgCentralized0708F03E00B8CF40 = "🖼 تصویر تبدیل‌شده"                                                                                                                  // migrated from messages.go:1667
	MsgCentralizedA4A30D3C9CB5BC1B = "❌ تبدیل به GIF ناموفق بود: "                                                                                                        // migrated from messages.go:1669
	MsgCentralized0BF4FFB6FF6C60BA = "🎞 فایل GIF تبدیل‌شده"                                                                                                               // migrated from messages.go:1671
	MsgCentralized21CC9FD715C0F6AE = "⚠️ برای ساخت استیکر ویدیویی، روی ویدیو یا GIF ریپلای کنید."                                                                         // migrated from messages.go:1673
	MsgCentralized06C70FFC9DB56858 = "❌ تبدیل ویدیو به استیکر ناموفق بود: "                                                                                               // migrated from messages.go:1675
	MsgCentralized20EF7BEDF95F8109 = "⚠️ نوع تبدیل ناشناخته است."                                                                                                         // migrated from messages.go:1677
	MsgCentralizedDF4DEBDFECC387D7 = "برای ساخت حالت‌های نمایشی، متن را بعد از دستور بنویسید.\nنمونه: فونت سلام دوستان"                                                   // migrated from messages.go:1962
	MsgCentralizedB0D9B15471193ADF = "⚠️ متن ارسالی طولانی است. حداکثر %s نویسه ارسال کنید."                                                                              // migrated from messages.go:1964
	MsgCentralizedF5B1B7FF694359B0 = "⚠️ خروجی فونت طولانی است؛ لطفاً متن کوتاه‌تری ارسال کنید."                                                                          // migrated from messages.go:1966
)
