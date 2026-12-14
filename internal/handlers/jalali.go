package handlers

import (
	"fmt"
	"strings"
	"time"
)

// Iran uses UTC+03:30 year-round. All user-facing moderation timestamps are
// rendered in this timezone and in the Solar Hijri calendar.
var tehranLocation = time.FixedZone("Asia/Tehran", 3*60*60+30*60)

func formatJalaliDateTime(unix int64) string {
	t := time.Unix(unix, 0).In(tehranLocation)
	jy, jm, jd := gregorianToJalali(t.Year(), int(t.Month()), t.Day())
	value := fmt.Sprintf("%04d/%02d/%02d - %02d:%02d", jy, jm, jd, t.Hour(), t.Minute())
	return persianDigits(value)
}

func gregorianToJalali(gy, gm, gd int) (jy, jm, jd int) {
	gMonthDays := [...]int{0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334}
	gy2 := gy - 1600
	gDayNo := 365*gy2 + (gy2+3)/4 - (gy2+99)/100 + (gy2+399)/400
	gDayNo += gMonthDays[gm-1]
	if gm > 2 && isGregorianLeapYear(gy) {
		gDayNo++
	}
	gDayNo += gd - 1

	jDayNo := gDayNo - 79
	jNp := jDayNo / 12053
	jDayNo %= 12053
	jy = 979 + 33*jNp + 4*(jDayNo/1461)
	jDayNo %= 1461
	if jDayNo >= 366 {
		jy += (jDayNo - 1) / 365
		jDayNo = (jDayNo - 1) % 365
	}
	if jDayNo < 186 {
		jm = 1 + jDayNo/31
		jd = 1 + jDayNo%31
	} else {
		jm = 7 + (jDayNo-186)/30
		jd = 1 + (jDayNo-186)%30
	}
	return
}

func isGregorianLeapYear(year int) bool {
	return year%4 == 0 && (year%100 != 0 || year%400 == 0)
}

func persianDigits(value string) string {
	return strings.NewReplacer(
		"0", "۰", "1", "۱", "2", "۲", "3", "۳", "4", "۴",
		"5", "۵", "6", "۶", "7", "۷", "8", "۸", "9", "۹",
	).Replace(value)
}
