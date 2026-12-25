package entertainment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Source: entertainment/services.go
const maxAPIResponseBytes = 1 << 20

type Client struct{ HTTP *http.Client }

func NewClient() *Client { return &Client{HTTP: &http.Client{Timeout: 10 * time.Second}} }

func (c *Client) httpClient() *http.Client {
	if c != nil && c.HTTP != nil {
		return c.HTTP
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func getJSON(ctx context.Context, client *http.Client, target string, output any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Wolf-Security/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("request service: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("service returned HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxAPIResponseBytes+1))
	if err != nil {
		return err
	}
	if len(body) > maxAPIResponseBytes {
		return errors.New("service response is too large")
	}
	if err := json.Unmarshal(body, output); err != nil {
		return fmt.Errorf("decode service response: %w", err)
	}
	return nil
}

var languageCodes = map[string]string{
	"fa": "fa", msgCentralizedDE0ED5AB1A936C27: "fa", "persian": "fa",
	"en": "en", msgCentralized4445C2273CB50448: "en", "english": "en",
	"ar": "ar", msgCentralized47F728BA1200C09B: "ar", "arabic": "ar",
	"ru": "ru", msgCentralized4AFBFAF98BC381F3: "ru", "russian": "ru",
	"es": "es", msgCentralizedD674C4DC51D196B3: "es", "spanish": "es",
	"tr": "tr", msgCentralizedE497D2FBA6B62659: "tr", "turkish": "tr",
	"az": "az", msgCentralized18269782AFB67520: "az", msgCentralized2538988E500869FC: "az", "azerbaijani": "az",
	"ku": "ku", msgCentralized4FF474022E984432: "ku", "kurdish": "ku",
	"hy": "hy", msgCentralizedF8607754156AAA38: "hy", "armenian": "hy",
}

func NormalizeLanguage(value string) (string, bool) {
	code, ok := languageCodes[strings.ToLower(strings.TrimSpace(value))]
	return code, ok
}

type translationResponse struct {
	ResponseStatus int `json:"responseStatus"`
	ResponseData   struct {
		TranslatedText string  `json:"translatedText"`
		Match          float64 `json:"match"`
	} `json:"responseData"`
	ResponseDetails string `json:"responseDetails"`
}

func (c *Client) Translate(ctx context.Context, text, target string) (string, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New(msgCentralizedFB6A68F4A9973254)
	}
	if len([]byte(text)) > 450 {
		return "", errors.New(msgCentralized6AFF6D6ACCBA8A94)
	}
	lang, ok := NormalizeLanguage(target)
	if !ok {
		return "", errors.New(msgCentralized3EAA056954AF3C4C)
	}
	values := url.Values{}
	values.Set("q", text)
	values.Set("langpair", "autodetect|"+lang)
	values.Set("mt", "1")
	endpoint := "https://api.mymemory.translated.net/get?" + values.Encode()
	var response translationResponse
	if err := getJSON(ctx, c.httpClient(), endpoint, &response); err != nil {
		return "", fmt.Errorf(msgCentralized4A0724C040EA7F17, err)
	}
	translated := strings.TrimSpace(response.ResponseData.TranslatedText)
	if response.ResponseStatus >= 400 || translated == "" {
		detail := strings.TrimSpace(response.ResponseDetails)
		if detail == "" {
			detail = msgCentralized148D12236CAFA012
		}
		return "", errors.New(detail)
	}
	return translated, nil
}

type geocodingResponse struct {
	Results []struct {
		Name        string  `json:"name"`
		Country     string  `json:"country"`
		CountryCode string  `json:"country_code"`
		Timezone    string  `json:"timezone"`
		Latitude    float64 `json:"latitude"`
		Longitude   float64 `json:"longitude"`
	} `json:"results"`
}

type weatherResponse struct {
	Current struct {
		Temperature         float64 `json:"temperature_2m"`
		ApparentTemperature float64 `json:"apparent_temperature"`
		RelativeHumidity    int     `json:"relative_humidity_2m"`
		WindSpeed           float64 `json:"wind_speed_10m"`
		WeatherCode         int     `json:"weather_code"`
	} `json:"current"`
}

type WeatherResult struct {
	City, Country, Condition string
	Temperature, FeelsLike   float64
	Humidity                 int
	WindSpeed                float64
}

func (c *Client) Weather(ctx context.Context, city string) (WeatherResult, error) {
	city = strings.TrimSpace(city)
	if city == "" {
		return WeatherResult{}, errors.New(msgCentralizedC08B65C7A66A4FDF)
	}
	geoURL := "https://geocoding-api.open-meteo.com/v1/search?" + url.Values{
		"name": {city}, "count": {"1"}, "language": {"fa"}, "format": {"json"},
	}.Encode()
	var geo geocodingResponse
	if err := getJSON(ctx, c.httpClient(), geoURL, &geo); err != nil {
		return WeatherResult{}, fmt.Errorf(msgCentralized1963FA7623F814D2, err)
	}
	if len(geo.Results) == 0 {
		return WeatherResult{}, fmt.Errorf(msgCentralizedE2607396C50DA448, city)
	}
	location := geo.Results[0]
	values := url.Values{}
	values.Set("latitude", fmt.Sprintf("%.6f", location.Latitude))
	values.Set("longitude", fmt.Sprintf("%.6f", location.Longitude))
	values.Set("current", "temperature_2m,relative_humidity_2m,apparent_temperature,weather_code,wind_speed_10m")
	values.Set("timezone", "auto")
	endpoint := "https://api.open-meteo.com/v1/forecast?" + values.Encode()
	var current weatherResponse
	if err := getJSON(ctx, c.httpClient(), endpoint, &current); err != nil {
		return WeatherResult{}, fmt.Errorf(msgCentralizedDA62F195F20370DC, err)
	}
	return WeatherResult{
		City: location.Name, Country: location.Country,
		Condition:   WeatherConditionFA(current.Current.WeatherCode),
		Temperature: current.Current.Temperature, FeelsLike: current.Current.ApparentTemperature,
		Humidity: current.Current.RelativeHumidity, WindSpeed: current.Current.WindSpeed,
	}, nil
}

func WeatherConditionFA(code int) string {
	switch code {
	case 0:
		return msgCentralizedA845C9F67785777B
	case 1, 2:
		return msgCentralizedD774811BC95FA555
	case 3:
		return msgCentralized48D9796240877BCF
	case 45, 48:
		return msgCentralized4AA0B156DD1BA386
	case 51, 53, 55, 56, 57:
		return msgCentralized5F1C188252A6E2BE
	case 61, 63, 65, 66, 67, 80, 81, 82:
		return msgCentralized5AB8946098221CEC
	case 71, 73, 75, 77, 85, 86:
		return msgCentralized964E44519767AD87
	case 95, 96, 99:
		return msgCentralizedBBF0B3DFF1F75BE3
	default:
		return msgCentralized5893CA9A5451880B
	}
}

type prayerResponse struct {
	Code int `json:"code"`
	Data struct {
		Date struct {
			Readable string `json:"readable"`
		} `json:"date"`
		Timings map[string]string `json:"timings"`
		Meta    struct {
			Timezone string `json:"timezone"`
		} `json:"meta"`
	} `json:"data"`
}

type PrayerResult struct {
	City, Date, Timezone string
	Timings              map[string]string
}

func (c *Client) PrayerTimes(ctx context.Context, city string, now time.Time) (PrayerResult, error) {
	city = strings.TrimSpace(city)
	if city == "" {
		return PrayerResult{}, errors.New(msgCentralized800D4B6889D2C79D)
	}
	now = now.In(tehranLocation())
	geoURL := "https://geocoding-api.open-meteo.com/v1/search?" + url.Values{
		"name": {city}, "count": {"1"}, "language": {"fa"}, "format": {"json"},
	}.Encode()
	var geo geocodingResponse
	if err := getJSON(ctx, c.httpClient(), geoURL, &geo); err != nil {
		return PrayerResult{}, fmt.Errorf(msgCentralized1963FA7623F814D2, err)
	}
	if len(geo.Results) == 0 {
		return PrayerResult{}, fmt.Errorf(msgCentralizedE2607396C50DA448, city)
	}
	location := geo.Results[0]
	if location.Timezone != "" {
		if cityLocation, loadErr := time.LoadLocation(location.Timezone); loadErr == nil {
			now = now.In(cityLocation)
		}
	}
	values := url.Values{}
	values.Set("latitude", fmt.Sprintf("%.6f", location.Latitude))
	values.Set("longitude", fmt.Sprintf("%.6f", location.Longitude))
	method := "3"
	if strings.EqualFold(location.CountryCode, "IR") {
		method = "7"
	}
	values.Set("method", method)
	date := now.Format("02-01-2006")
	endpoint := "https://api.aladhan.com/v1/timings/" + date + "?" + values.Encode()
	var response prayerResponse
	if err := getJSON(ctx, c.httpClient(), endpoint, &response); err != nil {
		return PrayerResult{}, fmt.Errorf(msgCentralizedD0E0D928B82B6A55, err)
	}
	if response.Code != 200 || len(response.Data.Timings) == 0 {
		return PrayerResult{}, errors.New(msgCentralizedC6E51C2EEC1E2E21)
	}
	wanted := map[string]string{
		msgCentralizedF06B72096E1D0B53: "Fajr", msgCentralized3B324FC257005C9B: "Sunrise", msgCentralizedFA1946E68F9B8113: "Dhuhr", msgCentralized900DEAF10CAB23AC: "Asr",
		msgCentralized7BE171A29B3A5F34: "Sunset", msgCentralized65074FBF0894DE47: "Maghrib", msgCentralized947443F112DBE4A5: "Isha",
	}
	timings := make(map[string]string, len(wanted))
	for label, key := range wanted {
		if value := strings.TrimSpace(strings.Split(response.Data.Timings[key], " ")[0]); value != "" {
			timings[label] = value
		}
	}
	return PrayerResult{City: location.Name + msgCentralized5D085B7BC6C80789 + location.Country, Date: PersianDateInLocation(now, now.Location()), Timezone: response.Data.Meta.Timezone, Timings: timings}, nil
}

func tehranLocation() *time.Location {
	loc, err := time.LoadLocation("Asia/Tehran")
	if err == nil {
		return loc
	}
	return time.FixedZone("Asia/Tehran", 3*60*60+30*60)
}

func PersianDigits(value string) string {
	var out strings.Builder
	for _, r := range value {
		if r >= '0' && r <= '9' {
			out.WriteRune('۰' + r - '0')
		} else {
			out.WriteRune(r)
		}
	}
	return out.String()
}

func CurrentTimeText(now time.Time) string {
	now = now.In(tehranLocation())
	return fmt.Sprintf(msgCentralizedACF91D03C361C930, PersianDigits(now.Format("15:04:05")), PersianDate(now))
}

func PersianDate(now time.Time) string {
	return PersianDateInLocation(now, tehranLocation())
}

func PersianDateInLocation(now time.Time, location *time.Location) string {
	if location != nil {
		now = now.In(location)
	}
	y, m, d := GregorianToJalali(now.Year(), int(now.Month()), now.Day())
	return fmt.Sprintf("%s/%s/%s", PersianDigits(fmt.Sprint(y)), PersianDigits(fmt.Sprintf("%02d", m)), PersianDigits(fmt.Sprintf("%02d", d)))
}

func GregorianToJalali(gy, gm, gd int) (int, int, int) {
	gDaysInMonth := [...]int{0, 31, 59, 90, 120, 151, 181, 212, 243, 273, 304, 334}
	gy2 := gy
	if gm > 2 {
		gy2++
	}
	days := 355666 + 365*gy + (gy2+3)/4 - (gy2+99)/100 + (gy2+399)/400 + gd + gDaysInMonth[gm-1]
	jy := -1595 + 33*(days/12053)
	days %= 12053
	jy += 4 * (days / 1461)
	days %= 1461
	if days > 365 {
		jy += (days - 1) / 365
		days = (days - 1) % 365
	}
	jm := 1
	if days < 186 {
		jm += days / 31
		days %= 31
		return jy, jm, days + 1
	}
	days -= 186
	jm = 7 + days/30
	days %= 30
	return jy, jm, days + 1
}

func PersianCalendarText(now time.Time) string {
	now = now.In(tehranLocation())
	jy, jm, currentDay := GregorianToJalali(now.Year(), int(now.Month()), now.Day())
	months := [...]string{msgCentralized38BAAD90EE3EB2C3, msgCentralized168C338C05EA5A11, msgCentralized6B4C953E8EA28F43, msgCentralizedE317EB6F6EC39B3C, msgCentralized745FDF6E21D7DF60, msgCentralizedB173E9D4F55FB074, msgCentralized0D76BAE7E1050EDA, msgCentralizedDDB1216817B6C780, msgCentralized1AC9DF550B98AC88, msgCentralized4C86EA7B2B4DF5FC, msgCentralized772E594C5EABFAEB, msgCentralizedEB9FDC520504B7E9}
	weekdays := [...]string{msgCentralizedCE608E17D2DF0CB3, msgCentralizedCC259E17D0F9F9CB, msgCentralizedCE48C417D2CAD694, msgCentralizedCE718C17D2ED7C80, msgCentralizedCCEABE17D1A177E1, msgCentralizedCDA90E17D24328D9, msgCentralizedCE459E17D2C8602B}
	start := now
	for i := 0; i < 32; i++ {
		_, m, d := GregorianToJalali(start.Year(), int(start.Month()), start.Day())
		if m == jm && d == 1 {
			break
		}
		start = start.AddDate(0, 0, -1)
	}
	daysInMonth := 0
	for offset := 0; offset < 32; offset++ {
		check := start.AddDate(0, 0, offset)
		y, m, _ := GregorianToJalali(check.Year(), int(check.Month()), check.Day())
		if y != jy || m != jm {
			break
		}
		daysInMonth++
	}
	if daysInMonth == 0 {
		daysInMonth = 30
	}
	weekdayIndex := (int(start.Weekday()) + 1) % 7
	var b strings.Builder
	fmt.Fprintf(&b, msgCentralized98E3CD7FDEFB28EB, months[jm-1], PersianDigits(fmt.Sprint(jy)))
	for _, day := range weekdays {
		fmt.Fprintf(&b, "%s  ", day)
	}
	b.WriteString("\n")
	for i := 0; i < weekdayIndex; i++ {
		b.WriteString("    ")
	}
	for day := 1; day <= daysInMonth; day++ {
		if day == currentDay {
			fmt.Fprintf(&b, "【%s】", PersianDigits(fmt.Sprintf("%02d", day)))
		} else {
			fmt.Fprintf(&b, "%s  ", PersianDigits(fmt.Sprintf("%02d", day)))
		}
		if (weekdayIndex+day)%7 == 0 {
			b.WriteString("\n")
		}
	}
	return strings.TrimRight(b.String(), " \n")
}

func isJalaliLeapYear(year int) bool {
	remainder := year % 33
	for _, candidate := range [...]int{1, 5, 9, 13, 17, 22, 26, 30} {
		if remainder == candidate {
			return true
		}
	}
	return false
}

type calendarMonthResponse struct {
	MonthName string                `json:"month_name_fa"`
	Calendar  [][]calendarMonthCell `json:"calendar"`
}

type calendarMonthCell struct {
	Day       int  `json:"day"`
	Month     int  `json:"month"`
	Year      int  `json:"year"`
	IsHoliday bool `json:"is_holiday"`
	IsFriday  bool `json:"is_friday"`
	Events    []struct {
		Title     string `json:"title_fa"`
		IsHoliday bool   `json:"is_holiday"`
	} `json:"events"`
}

type CalendarOccasion struct {
	Day       int
	Title     string
	IsHoliday bool
	IsFriday  bool
}

type calendarCacheItem struct {
	Occasions []CalendarOccasion
	ExpiresAt time.Time
}

var calendarMonthCache = struct {
	sync.Mutex
	Items map[string]calendarCacheItem
}{Items: make(map[string]calendarCacheItem)}

const calendarMonthCacheTTL = 6 * time.Hour

// PersianCalendarWithEvents renders the Jalali month and its public/cultural
// occasions. The external source is cached to avoid repeated requests.
func (c *Client) PersianCalendarWithEvents(ctx context.Context, now time.Time) (string, error) {
	now = now.In(tehranLocation())
	year, month, _ := GregorianToJalali(now.Year(), int(now.Month()), now.Day())
	occasions, err := c.calendarMonthOccasions(ctx, year, month)
	if err != nil {
		return "", err
	}
	base := PersianCalendarText(now)
	events := FormatCalendarOccasions(occasions)
	return base + "\n\n" + events + msgCentralized205365B1A68DDC30, nil
}

func (c *Client) calendarMonthOccasions(ctx context.Context, year, month int) ([]CalendarOccasion, error) {
	key := fmt.Sprintf("%04d-%02d", year, month)
	now := time.Now()

	calendarMonthCache.Lock()
	if cached, ok := calendarMonthCache.Items[key]; ok && now.Before(cached.ExpiresAt) {
		result := append([]CalendarOccasion(nil), cached.Occasions...)
		calendarMonthCache.Unlock()
		return result, nil
	}
	calendarMonthCache.Unlock()

	values := url.Values{}
	values.Set("year", strconv.Itoa(year))
	values.Set("month", strconv.Itoa(month))
	endpoint := "https://www.persian-calendar.com/api/calendar?" + values.Encode()
	var response calendarMonthResponse
	if err := getJSON(ctx, c.httpClient(), endpoint, &response); err != nil {
		return nil, fmt.Errorf(msgCentralized73727E83C941A5BF, err)
	}

	occasions := make([]CalendarOccasion, 0)
	for _, week := range response.Calendar {
		for _, day := range week {
			if day.Year != year || day.Month != month || day.Day < 1 {
				continue
			}
			for _, event := range day.Events {
				title := strings.TrimSpace(event.Title)
				if title == "" {
					continue
				}
				occasions = append(occasions, CalendarOccasion{
					Day: day.Day, Title: title,
					IsHoliday: event.IsHoliday || day.IsHoliday,
					IsFriday:  day.IsFriday,
				})
			}
			if len(day.Events) == 0 && (day.IsHoliday || day.IsFriday) {
				title := ""
				if day.IsHoliday {
					title = msgCentralized57E8F0C88B1153F4
				}
				occasions = append(occasions, CalendarOccasion{
					Day: day.Day, Title: title,
					IsHoliday: day.IsHoliday, IsFriday: day.IsFriday,
				})
			}
		}
	}

	calendarMonthCache.Lock()
	calendarMonthCache.Items[key] = calendarCacheItem{
		Occasions: append([]CalendarOccasion(nil), occasions...),
		ExpiresAt: now.Add(calendarMonthCacheTTL),
	}
	calendarMonthCache.Unlock()
	return occasions, nil
}

func FormatCalendarOccasions(occasions []CalendarOccasion) string {
	if len(occasions) == 0 {
		return msgCentralized0BB632318B199ECB
	}
	sort.SliceStable(occasions, func(i, j int) bool {
		if occasions[i].Day == occasions[j].Day {
			return occasions[i].Title < occasions[j].Title
		}
		return occasions[i].Day < occasions[j].Day
	})

	type daySummary struct {
		Titles  []string
		Holiday bool
		Friday  bool
	}
	byDay := make(map[int]*daySummary)
	days := make([]int, 0)
	for _, item := range occasions {
		if item.Day < 1 || item.Day > 31 {
			continue
		}
		summary := byDay[item.Day]
		if summary == nil {
			summary = &daySummary{}
			byDay[item.Day] = summary
			days = append(days, item.Day)
		}
		if item.Title != "" && !containsString(summary.Titles, item.Title) {
			summary.Titles = append(summary.Titles, item.Title)
		}
		summary.Holiday = summary.Holiday || item.IsHoliday
		summary.Friday = summary.Friday || item.IsFriday
	}
	sort.Ints(days)

	var b strings.Builder
	b.WriteString(msgCentralizedD60812AEABDD5ABB)
	for _, day := range days {
		summary := byDay[day]
		labels := append([]string(nil), summary.Titles...)
		if summary.Friday && !containsString(labels, msgCentralized982E730838F6FA36) {
			labels = append(labels, msgCentralized982E730838F6FA36)
		}
		if summary.Holiday && !containsString(labels, msgCentralized57E8F0C88B1153F4) {
			labels = append(labels, msgCentralized57E8F0C88B1153F4)
		}
		fmt.Fprintf(&b, "• %s: %s\n",
			PersianDigits(fmt.Sprintf("%02d", day)),
			strings.Join(labels, msgCentralized13C92E7C2E891BC4))
	}
	return strings.TrimRight(b.String(), "\n")
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

var bios = []string{
	msgCentralizedEE198D0C14DF812D, msgCentralized431CD69D0773E4DF,
	msgCentralized0380F695153C7724, msgCentralized350F386FE7894943,
	msgCentralizedEC06264BB3AE3900, msgCentralizedAF8E3A3008453A0A, msgCentralizedEA49929C8DD3FD27,
}
var fortunes = []string{
	msgCentralizedC9B357458DE4C96B,
	msgCentralized708843B8A089F7BB,
	msgCentralized51BC10B5F6C6FCBA,
	msgCentralized99756BB777B9E336,
	msgCentralized0350ECE1ACBAA8D7,
}
var jokes = []string{
	msgCentralized6100421DBA172D13,
	msgCentralizedF0A0E696BF2F134D,
	msgCentralizedD7671BC162782B0C,
	msgCentralized8DB14AEC00C32948,
}
var poems = []string{
	msgCentralized112D84C05A836853,
	msgCentralized3D69F5A23C10AAA2,
	msgCentralizedC8DF5E8B965EC0DC,
	msgCentralized037CC5DA57D73926,
	msgCentralizedB997837151244F13,
}

func RandomBio() string     { return bios[rand.Intn(len(bios))] }
func RandomFortune() string { return fortunes[rand.Intn(len(fortunes))] }
func RandomJoke() string    { return jokes[rand.Intn(len(jokes))] }
func RandomPoem(keyword string) string {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return poems[rand.Intn(len(poems))]
	}
	matches := make([]string, 0)
	for _, poem := range poems {
		if strings.Contains(poem, keyword) {
			matches = append(matches, poem)
		}
	}
	if len(matches) == 0 {
		return ""
	}
	return matches[rand.Intn(len(matches))]
}

// Source: entertainment/meaning.go
type wiktionaryResponse struct {
	Query struct {
		Pages map[string]struct {
			Extract string `json:"extract"`
		} `json:"pages"`
	} `json:"query"`
}

type dictionaryResponse []struct {
	Meanings []struct {
		PartOfSpeech string `json:"partOfSpeech"`
		Definitions  []struct {
			Definition string `json:"definition"`
		} `json:"definitions"`
	} `json:"meanings"`
}

func (c *Client) Meaning(ctx context.Context, word string) (string, error) {
	word = strings.TrimSpace(word)
	if word == "" {
		return "", errors.New(msgCentralizedD4A085B5D2F61192)
	}
	if len([]rune(word)) > 60 {
		return "", errors.New(msgCentralizedF37149C137B7BCFC)
	}

	if containsPersianLetters(word) {
		values := url.Values{}
		values.Set("action", "query")
		values.Set("prop", "extracts")
		values.Set("explaintext", "1")
		values.Set("redirects", "1")
		values.Set("format", "json")
		values.Set("titles", word)
		endpoint := "https://fa.wiktionary.org/w/api.php?" + values.Encode()
		var response wiktionaryResponse
		if err := getJSON(ctx, c.httpClient(), endpoint, &response); err == nil {
			for _, page := range response.Query.Pages {
				extract := strings.TrimSpace(page.Extract)
				if extract != "" {
					return trimDefinition(extract, 2800), nil
				}
			}
		}
		return "", fmt.Errorf(msgCentralized3496CD0040D6BCFC, word)
	}

	endpoint := "https://api.dictionaryapi.dev/api/v2/entries/en/" + url.PathEscape(word)
	var response dictionaryResponse
	if err := getJSON(ctx, c.httpClient(), endpoint, &response); err != nil {
		return "", fmt.Errorf(msgCentralized4454CE753CDBF159, word, err)
	}
	var b strings.Builder
	for _, entry := range response {
		for _, meaning := range entry.Meanings {
			for _, definition := range meaning.Definitions {
				if strings.TrimSpace(definition.Definition) == "" {
					continue
				}
				if b.Len() > 0 {
					b.WriteString("\n")
				}
				if meaning.PartOfSpeech != "" {
					fmt.Fprintf(&b, "• %s: ", meaning.PartOfSpeech)
				} else {
					b.WriteString("• ")
				}
				b.WriteString(strings.TrimSpace(definition.Definition))
				if b.Len() > 2400 {
					return b.String(), nil
				}
			}
		}
	}
	if b.Len() == 0 {
		return "", errors.New(msgCentralizedC551725850B22622)
	}
	return b.String(), nil
}

func containsPersianLetters(value string) bool {
	for _, r := range value {
		if unicode.IsLetter(r) && ((r >= 0x0600 && r <= 0x06FF) || (r >= 0x0750 && r <= 0x077F)) {
			return true
		}
	}
	return false
}

func trimDefinition(value string, maxRunes int) string {
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	return strings.TrimSpace(string(runes[:maxRunes])) + "…"
}
