package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tele "gopkg.in/telebot.v4"
)

const (
	textLengthMinEnabledKey = "text_length_min_enabled"
	textLengthMinCountKey   = "text_length_min_count"
	textLengthMaxEnabledKey = "text_length_max_enabled"
	textLengthMaxCountKey   = "text_length_max_count"

	defaultTextLengthMin = 5
	defaultTextLengthMax = 500
	maximumTextLength    = 1000000
)

type textLengthSettings struct {
	MinEnabled bool
	MinCount   int
	MaxEnabled bool
	MaxCount   int
}

func readTextLengthSettings(ctx context.Context, repo *ModerationRepository) textLengthSettings {
	settings := textLengthSettings{
		MinCount: defaultTextLengthMin,
		MaxCount: defaultTextLengthMax,
		MinEnabled: advancedSettingOn(ctx, repo, textLengthMinEnabledKey),
		MaxEnabled: advancedSettingOn(ctx, repo, textLengthMaxEnabledKey),
	}
	if n, err := strconv.Atoi(advancedSetting(ctx, repo, textLengthMinCountKey, strconv.Itoa(defaultTextLengthMin))); err == nil && n >= 1 && n <= maximumTextLength {
		settings.MinCount = n
	}
	if n, err := strconv.Atoi(advancedSetting(ctx, repo, textLengthMaxCountKey, strconv.Itoa(defaultTextLengthMax))); err == nil && n >= 1 && n <= maximumTextLength {
		settings.MaxCount = n
	}
	return settings
}

func textLengthSettingsMarkup(settings textLengthSettings) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	maxLabel := "حداکثر کاراکتر : ✘"
	if settings.MaxEnabled {
		maxLabel = "حداکثر کاراکتر : ✅"
	}
	maxToggle := m.Data(maxLabel, "ga:text-length:max:toggle", "")
	maxToggle.Style = tele.ButtonStylePrimary
	rows := []tele.Row{m.Row(maxToggle)}
	if settings.MaxEnabled {
		count := m.Data(fmt.Sprintf("تعداد : %s کاراکتر", persianDigits(strconv.Itoa(settings.MaxCount))), "ga:text-length:noop", "")
		count.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(count), textLengthAdjustRow(m, "max"))
	}

	minLabel := "حداقل کاراکتر : ✘"
	if settings.MinEnabled {
		minLabel = "حداقل کاراکتر : ✅"
	}
	minToggle := m.Data(minLabel, "ga:text-length:min:toggle", "")
	minToggle.Style = tele.ButtonStylePrimary
	rows = append(rows, m.Row(minToggle))
	if settings.MinEnabled {
		count := m.Data(fmt.Sprintf("تعداد : %s کاراکتر", persianDigits(strconv.Itoa(settings.MinCount))), "ga:text-length:noop", "")
		count.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(count), textLengthAdjustRow(m, "min"))
	}
	back := m.Data("◀ بازگشت", "ga:text-length:back", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func textLengthAdjustRow(m *tele.ReplyMarkup, kind string) tele.Row {
	minus20 := m.Data("−20", "ga:text-length:"+kind+":delta:-20", "")
	minus5 := m.Data("−5", "ga:text-length:"+kind+":delta:-5", "")
	plus5 := m.Data("+5", "ga:text-length:"+kind+":delta:5", "")
	plus20 := m.Data("+20", "ga:text-length:"+kind+":delta:20", "")
	return m.Row(minus20, minus5, plus5, plus20)
}

func textLengthPanelText() string {
	return "🔠 <b>مدیریت طول پیام‌ها (کاراکتر)</b>\n\n" +
		"در این بخش می‌توانید محدودیت‌هایی برای طول متن پیام‌های ارسالی کاربران تعیین کنید.\n\n" +
		"<b>• حداکثر کاراکتر:</b>\n" +
		"اگر فعال باشد، پیام‌هایی که طول آن‌ها <b>بیشتر</b> از عدد تعیین شده باشد، حذف می‌شوند.\n" +
		"<i>(مناسب برای جلوگیری از ارسال متون طولانی و اسپم)</i>\n\n" +
		"<b>• حداقل کاراکتر:</b>\n" +
		"اگر فعال باشد، پیام‌هایی که طول آن‌ها <b>کمتر</b> از عدد تعیین شده باشد، حذف می‌شوند.\n" +
		"<i>(مناسب برای جلوگیری از ارسال پیام‌های خیلی کوتاه مثل &quot;س&quot;، &quot;خوبی&quot; و...)</i>\n\n" +
		"⚠️ <b>هشدار:</b> فعال‌سازی &quot;حداقل کاراکتر&quot; در گروه‌های عمومی و چت ممکن است باعث نارضایتی کاربران شود. با آگاهی فعال کنید."
}

func (h *Handler) textLengthRepository(c tele.Context) (context.Context, context.CancelFunc, *ModerationRepository, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	if c.Chat() == nil || c.Sender() == nil {
		cancel()
		return nil, nil, nil, fmt.Errorf("اطلاعات گروه یا کاربر در دسترس نیست.")
	}
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		cancel()
		return nil, nil, nil, fmt.Errorf("دسترسی ندارید.")
	}
	if isSuperOwnerID(c.Sender().ID, h.cfg.SuperOwnerID) {
		if err := h.groups.Provision(ctx, c.Chat().ID); err != nil {
			cancel()
			return nil, nil, nil, fmt.Errorf("آماده‌سازی تنظیمات گروه ناموفق بود.")
		}
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		cancel()
		return nil, nil, nil, fmt.Errorf("خطا در دریافت تنظیمات گروه.")
	}
	return ctx, cancel, NewModerationRepository(db), nil
}

func (h *Handler) showTextLengthSettings(c tele.Context) error {
	ctx, cancel, repo, err := h.textLengthRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	settings := readTextLengthSettings(ctx, repo)
	return c.Edit(textLengthPanelText(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: textLengthSettingsMarkup(settings)})
}

func (h *Handler) toggleTextLengthSetting(c tele.Context, kind string) error {
	ctx, cancel, repo, err := h.textLengthRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	settings := readTextLengthSettings(ctx, repo)
	var key string
	var enabled bool
	var alert string
	switch kind {
	case "min":
		key, enabled = textLengthMinEnabledKey, settings.MinEnabled
		if !enabled && settings.MaxEnabled && settings.MinCount > settings.MaxCount {
			return c.Respond(&tele.CallbackResponse{Text: textLengthRangeError, ShowAlert: true})
		}
		alert = "⚠️ توجه: با فعال‌سازی حداقل کاراکتر، پیام‌های کوتاه معمولی مانند سلام و احوالپرسی نیز ممکن است حذف شوند. این قابلیت را با آگاهی فعال کنید."
	case "max":
		key, enabled = textLengthMaxEnabledKey, settings.MaxEnabled
		if !enabled && settings.MinEnabled && settings.MinCount > settings.MaxCount {
			return c.Respond(&tele.CallbackResponse{Text: textLengthRangeError, ShowAlert: true})
		}
	default:
		return c.Respond(&tele.CallbackResponse{Text: "گزینه انتخاب‌شده معتبر نیست.", ShowAlert: true})
	}
	value := "on"
	if enabled {
		value = "off"
	}
	if err := repo.setGroupSetting(ctx, key, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات ناموفق بود.", ShowAlert: true})
	}
	if alert != "" && value == "on" {
		if err := c.Respond(&tele.CallbackResponse{Text: alert, ShowAlert: true}); err != nil {
			return err
		}
	} else if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showTextLengthSettings(c)
}

const textLengthRangeError = "⚠️ خطا در تنظیم محدودیت\n\nحداقل تعداد کاراکتر نمی‌تواند بیشتر از حداکثر تعداد کاراکتر باشد.\n\nلطفاً ابتدا مقدار حداکثر را افزایش دهید یا مقدار حداقل را کاهش دهید."

func (h *Handler) adjustTextLength(c tele.Context, kind string, delta int) error {
	if delta != -20 && delta != -5 && delta != 5 && delta != 20 {
		return c.Respond(&tele.CallbackResponse{Text: "مقدار تغییر معتبر نیست.", ShowAlert: true})
	}
	ctx, cancel, repo, err := h.textLengthRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	settings := readTextLengthSettings(ctx, repo)
	var key string
	var current int
	switch kind {
	case "min":
		if !settings.MinEnabled {
			return c.Respond(&tele.CallbackResponse{Text: "ابتدا حداقل کاراکتر را فعال کنید.", ShowAlert: true})
		}
		key, current = textLengthMinCountKey, settings.MinCount
	case "max":
		if !settings.MaxEnabled {
			return c.Respond(&tele.CallbackResponse{Text: "ابتدا حداکثر کاراکتر را فعال کنید.", ShowAlert: true})
		}
		key, current = textLengthMaxCountKey, settings.MaxCount
	default:
		return c.Respond(&tele.CallbackResponse{Text: "گزینه انتخاب‌شده معتبر نیست.", ShowAlert: true})
	}
	next := current + delta
	if next < 1 || next > maximumTextLength {
		return c.Respond(&tele.CallbackResponse{Text: "مقدار کاراکتر باید بین ۱ تا ۱٬۰۰۰٬۰۰۰ باشد.", ShowAlert: true})
	}
	if kind == "min" && settings.MaxEnabled && next > settings.MaxCount {
		return c.Respond(&tele.CallbackResponse{Text: textLengthRangeError, ShowAlert: true})
	}
	if kind == "max" && settings.MinEnabled && next < settings.MinCount {
		return c.Respond(&tele.CallbackResponse{Text: textLengthRangeError, ShowAlert: true})
	}
	if err := repo.setGroupSetting(ctx, key, strconv.Itoa(next)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات ناموفق بود.", ShowAlert: true})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showTextLengthSettings(c)
}

// enforceTextLengthLock is called only after the common group-lock bypass checks,
// so the bot creator, group owner, registered admins and Telegram admins remain exempt.
func (h *Handler) enforceTextLengthLock(ctx context.Context, repo *ModerationRepository, c tele.Context) (bool, error) {
	msg := c.Message()
	if msg == nil || msg.Text == "" {
		return false, nil
	}
	settings := readTextLengthSettings(ctx, repo)
	if !settings.MinEnabled && !settings.MaxEnabled {
		return false, nil
	}
	length := utf8.RuneCountInString(msg.Text)
	if (settings.MinEnabled && length < settings.MinCount) || (settings.MaxEnabled && length > settings.MaxCount) {
		if err := c.Delete(); err != nil && h.log != nil {
			h.log.Warn("delete message outside configured text length", "group_id", c.Chat().ID, "message_id", msg.ID, "characters", length, "error", err)
		}
		return true, nil
	}
	return false, nil
}

func textLengthViolation(text string, settings textLengthSettings) bool {
	length := utf8.RuneCountInString(text)
	return (settings.MinEnabled && length < settings.MinCount) || (settings.MaxEnabled && length > settings.MaxCount)
}
