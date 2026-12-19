package main

import (
	"context"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	tele "gopkg.in/telebot.v4"
)

const guideCommandTimeout = 8 * time.Second

// handleGuideModerationCommand connects the documented group commands to the
// shared moderation engine and the same group_settings rows used by the panel.
func (h *Handler) handleGuideModerationCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || c.Message() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	raw := strings.TrimSpace(normalizeTelegramDigits(c.Message().Text))
	if raw == "" {
		return false, nil
	}
	fields := strings.Fields(raw)
	command := strings.ToLower(fields[0])

	isSettings := command == "تعداد" || command == "تنظیم" || command == "setwarn" || command == "setwarnban" || command == "setwarnmute"
	isRole := command == "تنظیم" || command == "افزودن" || command == "حذف" || command == "لیست" || command == "پاکسازی" ||
		command == "promote" || command == "demote" || command == "setvip" || command == "remvip" || command == "settempvip" ||
		command == "modlist" || command == "viplist" || command == "addadmin" || command == "remadmin" || command == "adminlist"
	isModeration := command == "بن" || command == "اخراج" || command == "سیک" ||
		command == "حذف" || command == "سکوت" || command == "mute" ||
		command == "unmute" || command == "silent" || command == "unsilent" ||
		command == "ban" || command == "unban" || command == "kick" || command == "unkick" || command == "ban+" || command == "بن+" ||
		command == "اخطار" || command == "warn" || command == "remwarn" || command == "remwarns" ||
		command == "banlist" || command == "silentlist" || command == "warnlist" || command == "clean"
	if !isSettings && !isRole && !isModeration {
		return false, nil
	}

	// Only claim commands that match an exact documented command prefix.
	matched := false
	if len(fields) >= 2 {
		switch {
		case fields[0] == "تنظیم" && (fields[1] == "مدیر" || fields[1] == "ویژه"):
			matched = true
		case fields[0] == "افزودن" && fields[1] == "ادمین":
			matched = true
		case fields[0] == "حذف" && (fields[1] == "مدیر" || fields[1] == "ادمین" || fields[1] == "ویژه" || fields[1] == "بن" || fields[1] == "اخراج" || fields[1] == "سیک" || fields[1] == "سکوت" || fields[1] == "اخطار" || fields[1] == "اخطارها"):
			matched = true
		case fields[0] == "لیست" && (fields[1] == "مدیران" || (fields[1] == "ادمین" && len(fields) >= 3 && fields[2] == "ها") || fields[1] == "ویژه" || fields[1] == "بن" || fields[1] == "سکوت" || fields[1] == "اخطار"):
			matched = true
		case strings.EqualFold(fields[0], "banlist") || strings.EqualFold(fields[0], "silentlist") || strings.EqualFold(fields[0], "warnlist") || strings.EqualFold(fields[0], "modlist") || strings.EqualFold(fields[0], "viplist") || strings.EqualFold(fields[0], "addadmin") || strings.EqualFold(fields[0], "remadmin") || strings.EqualFold(fields[0], "adminlist"):
			matched = true
		case fields[0] == "پاکسازی" && (fields[1] == "لیست"):
			matched = true
		case strings.EqualFold(fields[0], "clean") && len(fields) >= 2:
			matched = true
		case fields[0] == "تعداد" && len(fields) >= 3 && fields[1] == "اخطار":
			matched = true
		case fields[0] == "تنظیم" && len(fields) >= 3 && fields[1] == "اخطار":
			matched = true
		case strings.EqualFold(fields[0], "setwarn") || strings.EqualFold(fields[0], "setwarnban") || strings.EqualFold(fields[0], "setwarnmute") ||
			strings.EqualFold(fields[0], "promote") || strings.EqualFold(fields[0], "demote") || strings.EqualFold(fields[0], "addadmin") || strings.EqualFold(fields[0], "remadmin") || strings.EqualFold(fields[0], "setvip") || strings.EqualFold(fields[0], "remvip") || strings.EqualFold(fields[0], "settempvip"):
			matched = true
		case strings.EqualFold(fields[0], "warn") || strings.EqualFold(fields[0], "mute") || strings.EqualFold(fields[0], "unmute") || strings.EqualFold(fields[0], "silent") || strings.EqualFold(fields[0], "unsilent") || strings.EqualFold(fields[0], "ban") || strings.EqualFold(fields[0], "unban") || strings.EqualFold(fields[0], "kick") || strings.EqualFold(fields[0], "unkick") || strings.EqualFold(fields[0], "remwarn") || strings.EqualFold(fields[0], "remwarns") || strings.EqualFold(fields[0], "ban+") || fields[0] == "بن+":
			matched = true
		case fields[0] == "بن" || fields[0] == "اخراج" || fields[0] == "سیک" || fields[0] == "سکوت":
			matched = true
		}
	}
	switch command {
	case "بن", "اخراج", "سیک", "سکوت", "اخطار", "ban", "kick", "mute", "silent", "warn",
		"unban", "unkick", "unmute", "unsilent", "remwarn", "remwarns", "setwarnban", "setwarnmute", "ban+", "بن+", "banlist", "silentlist", "warnlist", "modlist", "viplist":
		matched = true
	}
	if !matched {
		return false, nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), guideCommandTimeout)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, "❌ دسترسی به پایگاه داده گروه ناموفق بود.")
	}
	repo := NewModerationRepository(db)

	// Configuration shortcuts never execute a punishment; they only update
	// the exact setting read by the advanced-settings panel.
	if (fields[0] == "تعداد" && len(fields) >= 3 && fields[1] == "اخطار") ||
		strings.EqualFold(fields[0], "setwarn") {
		if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return true, h.replyGroup(c, "⛔ فقط مالک گروه، مالک ربات و مالک سازنده می‌توانند تنظیمات اخطار را تغییر دهند.")
		}
		value := ""
		if fields[0] == "تعداد" && len(fields) == 3 && fields[1] == "اخطار" {
			value = fields[2]
		} else if strings.EqualFold(fields[0], "setwarn") && len(fields) == 2 {
			value = fields[1]
		}
		count, parseErr := strconv.Atoi(normalizeTelegramDigits(value))
		if parseErr != nil || count < 1 {
			return true, h.replyGroup(c, "⚠️ تعداد اخطار باید یک عدد مثبت باشد.")
		}
		if err := repo.setGroupSetting(ctx, warningCountSettingKey, strconv.Itoa(count)); err != nil {
			return true, h.replyGroup(c, "❌ ذخیره تعداد اخطار ناموفق بود.")
		}
		return true, h.replyGroup(c, fmt.Sprintf("✅ تعداد اخطار پیش‌فرض روی %s تنظیم شد.", persianDigits(strconv.Itoa(count))))
	}
	if strings.EqualFold(fields[0], "setwarnban") || strings.EqualFold(fields[0], "setwarnmute") {
		if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return true, h.replyGroup(c, "⛔ فقط مالک گروه، مالک ربات و مالک سازنده می‌توانند تنظیمات اخطار را تغییر دهند.")
		}
		mode := "kick"
		if strings.EqualFold(fields[0], "setwarnmute") { mode = "permanent_mute" }
		if err := repo.setGroupSetting(ctx, warningModeSettingKey, mode); err != nil {
			return true, h.replyGroup(c, "❌ ذخیره حالت اخطار ناموفق بود.")
		}
		return true, h.replyGroup(c, "✅ حالت مجازات اخطار با تنظیمات پنل هماهنگ شد.")
	}
	if fields[0] == "تنظیم" && len(fields) >= 3 && fields[1] == "اخطار" {
		if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return true, h.replyGroup(c, "⛔ فقط مالک گروه، مالک ربات و مالک سازنده می‌توانند تنظیمات اخطار را تغییر دهند.")
		}
		if len(fields) != 3 {
			return true, h.replyGroup(c, "⚠️ دستور تنظیم اخطار را به شکل «تنظیم اخطار بن» یا «تنظیم اخطار سکوت» وارد کنید.")
		}
		var mode string
		switch fields[2] {
		case "بن":
			mode = "kick"
		case "سکوت":
			mode = "permanent_mute"
		default:
			return true, h.replyGroup(c, "⚠️ حالت مجازات معتبر نیست.")
		}
		if err := repo.setGroupSetting(ctx, warningModeSettingKey, mode); err != nil {
			return true, h.replyGroup(c, "❌ ذخیره حالت اخطار ناموفق بود.")
		}
		return true, h.replyGroup(c, "✅ حالت مجازات اخطار با تنظیمات پنل هماهنگ شد.")
	}

	// Temporary special membership uses the same expiry field and core
	// special-member service as permanent special membership.
	if (fields[0] == "تنظیم" && len(fields) >= 3 && fields[1] == "ویژه" && fields[2] == "موقت") || strings.EqualFold(fields[0], "settempvip") {
		if err := h.authorizeRoleManagement(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return true, h.replyGroup(c, "⛔ دسترسی مدیریت مقام‌ها را ندارید.")
		}
		var durationFields []string
		var target Member
		if fields[0] == "تنظیم" {
			if len(fields) < 4 { return true, h.replyGroup(c, "⚠️ مدت زمان ویژه موقت را مشخص کنید.") }
			durationFields = fields[3:4]
			targetIndex := 4
			if len(fields) > 4 && isGuideTimeUnit(fields[4]) {
				durationFields = fields[3:5]
				targetIndex = 5
			}
			if c.Message().ReplyTo != nil && c.Message().ReplyTo.Sender != nil {
				target, err = h.resolveGuideTarget(ctx, repo, c)
			} else if targetIndex < len(fields) {
				target, err = h.resolveGuideTargetAt(ctx, repo, c, targetIndex)
			} else {
				return true, h.replyGroup(c, "⚠️ کاربر هدف را با ریپلای یا username/شناسه عددی وارد کنید.")
			}
		} else {
			if len(fields) < 2 { return true, h.replyGroup(c, "⚠️ مدت و کاربر هدف را مشخص کنید.") }
			durationFields = fields[1:]
			targetIndex := 2
			if len(fields) >= 3 && isGuideTimeUnit(fields[2]) { targetIndex = 3; durationFields = fields[1:3] } else { durationFields = fields[1:2] }
			if c.Message().ReplyTo != nil && c.Message().ReplyTo.Sender != nil {
				target, err = h.resolveGuideTarget(ctx, repo, c)
			} else if targetIndex < len(fields) {
				target, err = h.resolveGuideTargetAt(ctx, repo, c, targetIndex)
			} else {
				return true, h.replyGroup(c, "⚠️ کاربر هدف را با ریپلای یا username/شناسه عددی وارد کنید.")
			}
		}
		if err != nil { return true, h.replyGroup(c, err.Error()) }
		duration, durationErr := parseGuideDuration(durationFields)
		if durationErr != nil { return true, h.replyGroup(c, durationErr.Error()) }
		member, memberErr := h.bot.ChatMemberOf(c.Chat(), &tele.User{ID:target.TelegramID})
		if memberErr != nil || member == nil || member.Role == tele.Left || member.Role == tele.Kicked || (member.Role == tele.Restricted && !member.Member) {
			return true, h.replyGroup(c, "⚠️ کاربر باید ابتدا عضو گروه باشد.")
		}
		targetRole, roleErr := h.groupRole(ctx, c.Chat().ID, target.TelegramID)
		actorRole, actorErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
		if roleErr != nil || actorErr != nil || roleRank(actorRole) <= roleRank(targetRole) {
			return true, h.replyGroup(c, "⛔ امکان تغییر مقام کاربری با سطح دسترسی برابر یا بالاتر وجود ندارد.")
		}
		expires := time.Now().Add(duration)
		if err := h.CoreSystems().SpecialMembers.Add(ctx, c.Chat().ID, target, &expires); err != nil {
			return true, h.replyGroup(c, "❌ ثبت ویژه موقت ناموفق بود.")
		}
		return true, h.replyGroup(c, fmt.Sprintf("✅ %s تا %s به‌عنوان کاربر ویژه ثبت شد.", htmlEscapeMember(target), formatJalaliDateTime(expires.Unix())))
	}

	// Role management is deliberately separate from moderation permissions.
	roleAction, roleKind := "", ""
	if len(fields) >= 2 && (fields[0] == "تنظیم" || fields[0] == "حذف") && (fields[1] == "مدیر" || fields[1] == "ادمین" || fields[1] == "ویژه") {
		roleAction, roleKind = fields[0], fields[1]
		if roleKind == "ادمین" { roleKind = "مدیر" }
	} else if len(fields) >= 2 && fields[0] == "افزودن" && fields[1] == "ادمین" {
		roleAction, roleKind = "تنظیم", "مدیر"
	} else if strings.EqualFold(fields[0], "promote") || strings.EqualFold(fields[0], "demote") || strings.EqualFold(fields[0], "addadmin") || strings.EqualFold(fields[0], "remadmin") {
		roleKind = "مدیر"; roleAction = "تنظیم"; if strings.EqualFold(fields[0], "demote") || strings.EqualFold(fields[0], "remadmin") { roleAction = "حذف" }
	} else if strings.EqualFold(fields[0], "setvip") || strings.EqualFold(fields[0], "remvip") {
		roleKind = "ویژه"; roleAction = "تنظیم"; if strings.EqualFold(fields[0], "remvip") { roleAction = "حذف" }
	}
	if roleAction != "" {
		if err := h.authorizeRoleManagement(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return true, h.replyGroup(c, "⛔ دسترسی مدیریت مقام‌ها را ندارید.")
		}
		target, targetErr := h.resolveGuideTarget(ctx, repo, c)
		if targetErr != nil {
			return true, h.replyGroup(c, targetErr.Error())
		}
		if roleAction == "تنظیم" {
			member, memberErr := h.bot.ChatMemberOf(c.Chat(), &tele.User{ID: target.TelegramID})
			if memberErr != nil || member == nil || member.Role == tele.Left || member.Role == tele.Kicked || (member.Role == tele.Restricted && !member.Member) {
				return true, h.replyGroup(c, "⚠️ کاربر باید ابتدا عضو گروه باشد تا مقام برای او ثبت شود.")
			}
		}
		targetRole, roleErr := h.groupRole(ctx, c.Chat().ID, target.TelegramID)
		if roleErr != nil {
			return true, h.replyGroup(c, "❌ بررسی مقام کاربر ناموفق بود.")
		}
		actorRole, roleErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
		if roleErr != nil || roleRank(actorRole) <= roleRank(targetRole) {
			return true, h.replyGroup(c, "⛔ امکان تغییر مقام کاربری با سطح دسترسی برابر یا بالاتر وجود ندارد.")
		}
		if roleKind == "مدیر" {
			if roleAction == "تنظیم" {
				if err := repo.AddAdmin(ctx, target); err != nil {
					return true, h.replyGroup(c, "❌ ثبت مدیر ناموفق بود.")
				}
				return true, h.replyGroup(c, fmt.Sprintf("✅ %s به فهرست مدیران این گروه اضافه شد.", htmlEscapeMember(target)))
			}
			if err := repo.RemoveAdmin(ctx, target.TelegramID); err != nil {
				return true, h.replyGroup(c, "ℹ️ این کاربر در فهرست مدیران ثبت‌شده نبود.")
			}
			return true, h.replyGroup(c, fmt.Sprintf("✅ دسترسی مدیر ثبت‌شده از %s گرفته شد.", htmlEscapeMember(target)))
		}
		if roleAction == "تنظیم" {
			if err := h.CoreSystems().SpecialMembers.Add(ctx, c.Chat().ID, target, nil); err != nil {
				return true, h.replyGroup(c, "❌ ثبت کاربر ویژه ناموفق بود.")
			}
			return true, h.replyGroup(c, fmt.Sprintf("✅ %s به فهرست کاربران ویژه اضافه شد.", htmlEscapeMember(target)))
		}
		if err := h.CoreSystems().SpecialMembers.Remove(ctx, c.Chat().ID, target.TelegramID); err != nil {
			return true, h.replyGroup(c, "ℹ️ این کاربر در فهرست ویژه ثبت نشده است.")
		}
		return true, h.replyGroup(c, fmt.Sprintf("✅ دسترسی ویژه از %s گرفته شد.", htmlEscapeMember(target)))
	}

	// List and bulk-clear commands are restricted to the three owner roles.
	if len(fields) >= 2 && fields[0] == "لیست" {
		switch fields[1] {
		case "مدیران", "ادمین":
			if err := h.authorizeRoleManagement(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, "⛔ دسترسی مشاهده فهرست مدیران را ندارید.")
			}
			items, err := repo.ListAdmins(ctx, 100)
			if err != nil { return true, h.replyGroup(c, "❌ دریافت فهرست مدیران ناموفق بود.") }
			return true, h.replyGroup(c, formatMemberList("👮 فهرست مدیران", items))
		case "ویژه":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, "⛔ فقط مالک گروه، مالک ربات و مالک سازنده می‌توانند فهرست ویژه را ببینند.")
			}
			items, err := h.CoreSystems().SpecialMembers.List(ctx, c.Chat().ID, 100)
			if err != nil { return true, h.replyGroup(c, "❌ دریافت فهرست ویژه ناموفق بود.") }
			return true, h.replyGroup(c, formatMemberList("⭐ فهرست کاربران ویژه", items))
		case "اخطار":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, "⛔ فقط مالک گروه، مالک ربات و مالک سازنده می‌توانند فهرست اخطار را ببینند.")
			}
			return true, h.replyGroup(c, h.formatWarningList(ctx, c.Chat().ID))
		case "بن":
			if err := h.authorizeModerationListAccess(ctx, c.Chat().ID, c.Sender().ID); err != nil { return true, h.replyGroup(c, "⛔ دسترسی مشاهده فهرست بن را ندارید.") }
			return true, h.replyGroup(c, h.formatActiveBanList(ctx, repo))
		case "سکوت":
			if err := h.authorizeModerationListAccess(ctx, c.Chat().ID, c.Sender().ID); err != nil { return true, h.replyGroup(c, "⛔ دسترسی مشاهده فهرست سکوت را ندارید.") }
			return true, h.replyGroup(c, h.formatActiveMuteList(ctx, repo))
		}
	}
	if strings.EqualFold(fields[0], "banlist") || strings.EqualFold(fields[0], "silentlist") || strings.EqualFold(fields[0], "warnlist") || strings.EqualFold(fields[0], "modlist") || strings.EqualFold(fields[0], "viplist") || strings.EqualFold(fields[0], "adminlist") {
		switch strings.ToLower(fields[0]) {
		case "modlist", "adminlist":
			if err := h.authorizeRoleManagement(ctx, c.Chat().ID, c.Sender().ID); err != nil { return true, h.replyGroup(c, "⛔ دسترسی مشاهده فهرست مدیران را ندارید.") }
			items, err := repo.ListAdmins(ctx, 100); if err != nil { return true, h.replyGroup(c, "❌ دریافت فهرست مدیران ناموفق بود.") }
			return true, h.replyGroup(c, formatMemberList("👮 فهرست مدیران", items))
		case "viplist":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return true, h.replyGroup(c, "⛔ دسترسی مشاهده فهرست ویژه را ندارید.") }
			items, err := h.CoreSystems().SpecialMembers.List(ctx, c.Chat().ID, 100); if err != nil { return true, h.replyGroup(c, "❌ دریافت فهرست ویژه ناموفق بود.") }
			return true, h.replyGroup(c, formatMemberList("⭐ فهرست کاربران ویژه", items))
		case "warnlist":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return true, h.replyGroup(c, "⛔ دسترسی مشاهده فهرست اخطار را ندارید.") }
			return true, h.replyGroup(c, h.formatWarningList(ctx, c.Chat().ID))
		case "banlist":
			if err := h.authorizeModerationListAccess(ctx, c.Chat().ID, c.Sender().ID); err != nil { return true, h.replyGroup(c, "⛔ دسترسی مشاهده فهرست بن را ندارید.") }
			return true, h.replyGroup(c, h.formatActiveBanList(ctx, repo))
		case "silentlist":
			if err := h.authorizeModerationListAccess(ctx, c.Chat().ID, c.Sender().ID); err != nil { return true, h.replyGroup(c, "⛔ دسترسی مشاهده فهرست سکوت را ندارید.") }
			return true, h.replyGroup(c, h.formatActiveMuteList(ctx, repo))
		}
	}

	if len(fields) >= 3 && fields[0] == "پاکسازی" && fields[1] == "لیست" {
		listName := fields[2]
		switch listName {
		case "مدیران":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, "⛔ دسترسی پاکسازی فهرست مدیران را ندارید.")
			}
			result, err := db.ExecContext(ctx, "DELETE FROM admins")
			if err != nil { return true, h.replyGroup(c, "❌ پاکسازی فهرست مدیران ناموفق بود.") }
			n, _ := result.RowsAffected()
			return true, h.replyGroup(c, fmt.Sprintf("✅ فهرست مدیران پاکسازی شد؛ %s مورد حذف شد.", persianDigits(strconv.FormatInt(n, 10))))
		case "ویژه":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, "⛔ فقط مالک گروه، مالک ربات و مالک سازنده می‌توانند فهرست ویژه را پاکسازی کنند.")
			}
			n, err := h.CoreSystems().SpecialMembers.Clear(ctx, c.Chat().ID)
			if err != nil { return true, h.replyGroup(c, "❌ پاکسازی فهرست ویژه ناموفق بود.") }
			return true, h.replyGroup(c, fmt.Sprintf("✅ فهرست ویژه پاکسازی شد؛ %s مورد حذف شد.", persianDigits(strconv.FormatInt(n, 10))))
		case "اخطار":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
				return true, h.replyGroup(c, "⛔ فقط مالک گروه، مالک ربات و مالک سازنده می‌توانند فهرست اخطار را پاکسازی کنند.")
			}
			n, err := h.CoreSystems().Warnings.ClearAll(ctx, c.Chat().ID)
			if err != nil { return true, h.replyGroup(c, "❌ پاکسازی فهرست اخطار ناموفق بود.") }
			return true, h.replyGroup(c, fmt.Sprintf("✅ فهرست اخطار پاکسازی شد؛ %s مورد حذف شد.", persianDigits(strconv.FormatInt(n, 10))))
		case "بن":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return true, h.replyGroup(c, "⛔ دسترسی پاکسازی فهرست بن را ندارید.") }
			n, err := h.clearActiveBans(ctx, c, repo); if err != nil { return true, h.replyGroup(c, "❌ پاکسازی فهرست بن ناموفق بود: "+html.EscapeString(err.Error())) }
			return true, h.replyGroup(c, fmt.Sprintf("✅ فهرست بن پاکسازی شد؛ %s کاربر آزاد شد.", persianDigits(strconv.Itoa(n))))
		case "سکوت":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return true, h.replyGroup(c, "⛔ دسترسی پاکسازی فهرست سکوت را ندارید.") }
			n, err := h.clearActiveMutes(ctx, c, repo); if err != nil { return true, h.replyGroup(c, "❌ پاکسازی فهرست سکوت ناموفق بود: "+html.EscapeString(err.Error())) }
			return true, h.replyGroup(c, fmt.Sprintf("✅ فهرست سکوت پاکسازی شد؛ %s کاربر آزاد شد.", persianDigits(strconv.Itoa(n))))
		}
	}
	if strings.EqualFold(fields[0], "clean") && len(fields) >= 2 {
		switch strings.ToLower(fields[1]) {
		case "modlist":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return true, h.replyGroup(c, "⛔ دسترسی پاکسازی فهرست مدیران را ندارید.") }
			result, err := db.ExecContext(ctx, "DELETE FROM admins"); if err != nil { return true, h.replyGroup(c, "❌ پاکسازی فهرست مدیران ناموفق بود.") }
			n,_:=result.RowsAffected(); return true, h.replyGroup(c, fmt.Sprintf("✅ فهرست مدیران پاکسازی شد؛ %s مورد حذف شد.", persianDigits(strconv.FormatInt(n,10))))
		case "viplist":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return true, h.replyGroup(c, "⛔ دسترسی پاکسازی فهرست ویژه را ندارید.") }
			n, err := h.CoreSystems().SpecialMembers.Clear(ctx, c.Chat().ID); if err != nil { return true, h.replyGroup(c, "❌ پاکسازی فهرست ویژه ناموفق بود.") }; return true, h.replyGroup(c, fmt.Sprintf("✅ فهرست ویژه پاکسازی شد؛ %s مورد حذف شد.", persianDigits(strconv.FormatInt(n,10))))
		case "warnlist":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return true, h.replyGroup(c, "⛔ دسترسی پاکسازی فهرست اخطار را ندارید.") }
			n, err := h.CoreSystems().Warnings.ClearAll(ctx, c.Chat().ID); if err != nil { return true, h.replyGroup(c, "❌ پاکسازی فهرست اخطار ناموفق بود.") }; return true, h.replyGroup(c, fmt.Sprintf("✅ فهرست اخطار پاکسازی شد؛ %s مورد حذف شد.", persianDigits(strconv.FormatInt(n,10))))
		case "banlist":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return true, h.replyGroup(c, "⛔ دسترسی پاکسازی فهرست بن را ندارید.") }
			n, err := h.clearActiveBans(ctx, c, repo); if err != nil { return true, h.replyGroup(c, "❌ پاکسازی فهرست بن ناموفق بود: "+html.EscapeString(err.Error())) }
			return true, h.replyGroup(c, fmt.Sprintf("✅ فهرست بن پاکسازی شد؛ %s کاربر آزاد شد.", persianDigits(strconv.Itoa(n))))
		case "silentlist":
			if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil { return true, h.replyGroup(c, "⛔ دسترسی پاکسازی فهرست سکوت را ندارید.") }
			n, err := h.clearActiveMutes(ctx, c, repo); if err != nil { return true, h.replyGroup(c, "❌ پاکسازی فهرست سکوت ناموفق بود: "+html.EscapeString(err.Error())) }
			return true, h.replyGroup(c, fmt.Sprintf("✅ فهرست سکوت پاکسازی شد؛ %s کاربر آزاد شد.", persianDigits(strconv.Itoa(n))))
		}
	}

	// Direct moderation commands use CoreSystems, not independent Telegram
	// implementations. Target selection supports reply, numeric ID and known @username.
	switch command {
	case "بن", "اخراج", "سیک", "سکوت", "mute", "silent", "warn", "اخطار", "حذف", "ban", "kick", "unban", "unkick", "unmute", "unsilent", "ban+", "بن+":
		return h.runGuideDirectCommand(ctx, c, repo, fields)
	}
	return false, nil
}

func (h *Handler) resolveGuideTarget(ctx context.Context, repo *ModerationRepository, c tele.Context) (Member, error) {
	msg := c.Message()
	if msg != nil && msg.ReplyTo != nil && msg.ReplyTo.Sender != nil {
		u := msg.ReplyTo.Sender
		if u.IsBot || u.ID <= 0 {
			return Member{}, errors.New("⚠️ هدف انتخاب‌شده معتبر نیست.")
		}
		member := Member{TelegramID:u.ID, Username:u.Username, Name:strings.TrimSpace(u.FirstName+" "+u.LastName)}
		_ = repo.UpsertMember(ctx, member)
		return member, nil
	}
	fields := strings.Fields(strings.TrimSpace(normalizeTelegramDigits(msg.Text)))
	if len(fields) < 2 {
		return Member{}, errors.New("⚠️ روی پیام کاربر ریپلای کنید یا شناسه عددی/username او را پس از دستور بنویسید.")
	}
	// The first two tokens are command words for multi-word Persian commands.
	index := 1
	if len(fields) >= 2 && (fields[0] == "تنظیم" || fields[0] == "حذف" || fields[0] == "لیست" || fields[0] == "افزودن") {
		index = 2
	}
	if (strings.EqualFold(fields[0], "mute") || fields[0] == "سکوت") && len(fields) >= 2 {
		if _, err := strconv.Atoi(normalizeTelegramDigits(fields[1])); err == nil {
			index = 2
			if len(fields) >= 4 && isGuideTimeUnit(fields[2]) { index = 3 }
		}
	}
	if index >= len(fields) {
		return Member{}, errors.New("⚠️ هدف کاربر مشخص نشده است.")
	}
	token := strings.TrimSpace(fields[index])
	if strings.HasPrefix(token, "@") { token = strings.TrimPrefix(token, "@") }
	if id, err := strconv.ParseInt(token, 10, 64); err == nil && id > 0 {
		member, findErr := repo.FindMemberByID(ctx, id)
		if findErr != nil { member = Member{TelegramID:id} }
		return member, nil
	}
	member, err := h.resolveKnownGroupUsername(ctx, repo, c.Chat().ID, token)
	if err != nil {
		return Member{}, errors.New("⚠️ کاربر پیدا نشد؛ username فقط برای کاربری قابل شناسایی است که قبلاً در گروه دیده شده یا با ربات تعامل کرده باشد.")
	}
	return member, nil
}

func (h *Handler) resolveGuideTargetAt(ctx context.Context, repo *ModerationRepository, c tele.Context, index int) (Member, error) {
	fields := strings.Fields(strings.TrimSpace(normalizeTelegramDigits(c.Message().Text)))
	if index < 0 || index >= len(fields) { return Member{}, errors.New("⚠️ هدف کاربر مشخص نشده است.") }
	token := strings.TrimPrefix(strings.TrimSpace(fields[index]), "@")
	if id, err := strconv.ParseInt(token, 10, 64); err == nil && id > 0 {
		member, findErr := repo.FindMemberByID(ctx, id)
		if findErr != nil { member = Member{TelegramID:id} }
		return member, nil
	}
	member, err := h.resolveKnownGroupUsername(ctx, repo, c.Chat().ID, token)
	if err != nil { return Member{}, errors.New("⚠️ کاربر با این username در گروه قابل شناسایی نیست.") }
	return member, nil
}

func (h *Handler) runGuideDirectCommand(ctx context.Context, c tele.Context, repo *ModerationRepository, fields []string) (bool, error) {
	cmd := fields[0]
	if strings.EqualFold(cmd, "ban+") || cmd == "بن+" {
		if c.Message().ReplyTo == nil || c.Message().ReplyTo.Sender == nil {
			return true, h.replyGroup(c, "⚠️ دستور بن+ فقط با ریپلای روی پیام کاربر قابل اجراست.")
		}
		role, err := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
		if err != nil || role != groupRoleGroupOwner {
			return true, h.replyGroup(c, "⛔ دستور بن+ فقط در اختیار مالک گروه است.")
		}
		target, err := h.resolveGuideTarget(ctx, repo, c)
		if err != nil { return true, h.replyGroup(c, err.Error()) }
		_, err = h.CoreSystems().Ban.Ban(ctx, CoreRequest{GroupID:c.Chat().ID, ActorID:c.Sender().ID, ActorRole:role, Target:target})
		if err != nil { return true, h.replyGroup(c, "❌ اجرای بن+ ناموفق بود: "+html.EscapeString(err.Error())) }
		_ = h.bot.Delete(c.Message().ReplyTo)
		return true, c.Delete()
	}
	// Resolve multi-word removal commands separately so their action is not confused with "حذف اخطار".
	if strings.EqualFold(cmd, "unban") || strings.EqualFold(cmd, "unkick") || strings.EqualFold(cmd, "unmute") || strings.EqualFold(cmd, "unsilent") || strings.EqualFold(cmd, "remwarn") || strings.EqualFold(cmd, "remwarns") {
		target, err := h.resolveGuideTarget(ctx, repo, c)
		if err != nil { return true, h.replyGroup(c, err.Error()) }
		kind := "بن"
		if strings.EqualFold(cmd, "unkick") { kind = "اخراج" }
		if strings.EqualFold(cmd, "unmute") || strings.EqualFold(cmd, "unsilent") { kind = "سکوت" }
		if strings.EqualFold(cmd, "remwarn") || strings.EqualFold(cmd, "remwarns") {
			return true, h.removeGuideWarnings(ctx, c, repo, target, strings.EqualFold(cmd, "remwarns"))
		}
		return true, h.unapplyGuideModeration(ctx, c, repo, target, kind)
	}
	if cmd == "حذف" {
		if len(fields) < 2 { return false, nil }
		switch fields[1] {
		case "بن", "اخراج", "سیک", "سکوت", "اخطار", "اخطارها":
			target, err := h.resolveGuideTarget(ctx, repo, c)
			if err != nil { return true, h.replyGroup(c, err.Error()) }
			if fields[1] == "اخطار" || fields[1] == "اخطارها" {
				return true, h.removeGuideWarnings(ctx, c, repo, target, fields[1] == "اخطارها")
			}
			return true, h.unapplyGuideModeration(ctx, c, repo, target, fields[1])
		default:
			return false, nil
		}
	}
	if strings.EqualFold(cmd, "warn") || cmd == "اخطار" {
		target, err := h.resolveGuideTarget(ctx, repo, c)
		if err != nil { return true, h.replyGroup(c, err.Error()) }
		return true, h.applyGuideWarning(ctx, c, repo, target)
	}
	if cmd == "بن" || cmd == "اخراج" || cmd == "سیک" || strings.EqualFold(cmd, "ban") || strings.EqualFold(cmd, "kick") {
		target, err := h.resolveGuideTarget(ctx, repo, c)
		if err != nil { return true, h.replyGroup(c, err.Error()) }
		role, roleErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
		if roleErr != nil { return true, h.replyGroup(c, "❌ بررسی مجوز شما ناموفق بود.") }
		req := CoreRequest{GroupID:c.Chat().ID, ActorID:c.Sender().ID, ActorRole:role, Target:target}
		var response string
		if cmd == "سیک" || cmd == "اخراج" || strings.EqualFold(cmd, "kick") {
			if err := h.CoreSystems().Ban.Kick(ctx, req); err != nil { return true, h.replyGroup(c, "❌ اجرای اخراج ناموفق بود: "+html.EscapeString(err.Error())) }
			response = fmt.Sprintf("✅ %s از گروه اخراج شد.", htmlEscapeMember(target))
		} else {
			response, err = h.CoreSystems().Ban.Ban(ctx, req)
			if err != nil { return true, h.replyGroup(c, "❌ اجرای بن ناموفق بود: "+html.EscapeString(err.Error())) }
		}
		return true, h.replyGroup(c, response)
	}
	if cmd == "سکوت" || strings.EqualFold(cmd, "mute") || strings.EqualFold(cmd, "silent") {
		target, err := h.resolveGuideTarget(ctx, repo, c)
		if err != nil { return true, h.replyGroup(c, err.Error()) }
		role, roleErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
		if roleErr != nil { return true, h.replyGroup(c, "❌ بررسی مجوز شما ناموفق بود.") }
		req := CoreRequest{GroupID:c.Chat().ID, ActorID:c.Sender().ID, ActorRole:role, Target:target}
		var response string
		durationIndex := 1
		if len(fields) > 1 {
			if _, parseErr := strconv.Atoi(normalizeTelegramDigits(fields[1])); parseErr != nil { durationIndex = -1 }
		}
		if cmd == "سکوت" || strings.EqualFold(cmd, "silent") {
			response, err = h.CoreSystems().Mute.Mute(ctx, req)
		} else {
			if len(fields) == 1 || durationIndex == -1 {
				return true, h.replyGroup(c, "⚠️ دستور Mute به مدت زمان نیاز دارد؛ نمونه: Mute 5 یا Mute 5 h @username.")
			}
			durationFields := fields[1:]
			if len(durationFields) > 1 && !isGuideTimeUnit(durationFields[1]) { durationFields = durationFields[:1] }
			if len(durationFields) > 2 { durationFields = durationFields[:2] }
			duration, parseErr := parseGuideDuration(durationFields)
			if parseErr != nil { return true, h.replyGroup(c, parseErr.Error()) }
			req.Duration = duration
			response, err = h.CoreSystems().TemporaryMute.MuteFor(ctx, req)
		}
		if err != nil { return true, h.replyGroup(c, "❌ اجرای سکوت ناموفق بود: "+html.EscapeString(err.Error())) }
		return true, h.replyGroup(c, response)
	}
	return false, nil
}

func isGuideTimeUnit(value string) bool {
	switch strings.ToLower(value) {
	case "m", "h", "d", "w", "دقیقه", "ساعت", "روز", "هفته":
		return true
	default:
		return false
	}
}

func parseGuideDuration(fields []string) (time.Duration, error) {
	if len(fields) < 1 || len(fields) > 2 {
		return 0, errors.New("⚠️ مدت سکوت را به شکل «سکوت ۵» یا «سکوت ۵ h» وارد کنید.")
	}
	n, err := strconv.Atoi(normalizeTelegramDigits(fields[0]))
	if err != nil || n < 1 { return 0, errors.New("⚠️ مدت سکوت باید عددی مثبت باشد.") }
	unit := "m"
	if len(fields) == 2 { unit = strings.ToLower(fields[1]) }
	switch unit {
	case "m", "دقیقه": return time.Duration(n)*time.Minute, nil
	case "h", "ساعت": return time.Duration(n)*time.Hour, nil
	case "d", "روز": return time.Duration(n)*24*time.Hour, nil
	case "w", "هفته": return time.Duration(n)*7*24*time.Hour, nil
	default: return 0, errors.New("⚠️ واحد زمان باید m، h، d یا w باشد.")
	}
}

func (h *Handler) unapplyGuideModeration(ctx context.Context, c tele.Context, repo *ModerationRepository, target Member, kind string) error {
	actorRole, err := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if err != nil { return h.replyGroup(c, "❌ بررسی مجوز شما ناموفق بود.") }
	req := CoreRequest{GroupID:c.Chat().ID, ActorID:c.Sender().ID, ActorRole:actorRole, Target:target}
	if kind == "سکوت" {
		response, unmuteErr := h.CoreSystems().Mute.Unmute(ctx, req)
		if unmuteErr != nil { return h.replyGroup(c, "❌ رفع سکوت ناموفق بود: "+html.EscapeString(unmuteErr.Error())) }
		return h.replyGroup(c, response)
	}
	if kind == "اخراج" || kind == "سیک" { req.Reason = "unkick" }
	if err := h.CoreSystems().Ban.Unban(ctx, req); err != nil {
		return h.replyGroup(c, "❌ رفع مسدودی ناموفق بود: "+html.EscapeString(err.Error()))
	}
	return h.replyGroup(c, fmt.Sprintf("✅ %s رفع مسدودی شد.", htmlEscapeMember(target)))
}

func (h *Handler) applyGuideWarning(ctx context.Context, c tele.Context, repo *ModerationRepository, target Member) error {
	role, err := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if err != nil { return h.replyGroup(c, "❌ بررسی مجوز شما ناموفق بود.") }
	if err := h.ensureTargetCanBeModerated(c.Chat().ID, target.TelegramID); err != nil {
		return h.replyGroup(c, err.Error())
	}
	req := CoreRequest{GroupID:c.Chat().ID, ActorID:c.Sender().ID, ActorRole:role, Target:target, Reason:"اخطار دستی"}
	count, err := h.CoreSystems().Warnings.Add(ctx, req)
	if err != nil { return h.replyGroup(c, "❌ ثبت اخطار ناموفق بود: "+html.EscapeString(err.Error())) }
	limit, parseErr := strconv.Atoi(advancedSetting(ctx, repo, warningCountSettingKey, strconv.Itoa(defaultWarningCount)))
	if parseErr != nil || limit < 1 { limit = defaultWarningCount }

	muteAfterEach := advancedSettingOn(ctx, repo, warningMuteAfterEachEnabledKey)
	muteEach := func() string {
		if !muteAfterEach { return "" }
		minutes, e := strconv.Atoi(advancedSetting(ctx, repo, warningMuteAfterEachMinutesKey, strconv.Itoa(defaultWarningMuteAfterEachMinutes)))
		if e != nil || minutes < 1 || minutes > maxWarningMuteAfterEachMinutes { minutes = defaultWarningMuteAfterEachMinutes }
		muteReq := req
		muteReq.Duration = time.Duration(minutes)*time.Minute
		if _, muteErr := h.CoreSystems().TemporaryMute.MuteFor(ctx, muteReq); muteErr != nil {
			return "\n⚠️ سکوت موقت پس از اخطار اجرا نشد: " + html.EscapeString(muteErr.Error())
		}
		return "\n🔇 سکوت موقت پس از اخطار اعمال شد."
	}
	if count < limit {
		response := fmt.Sprintf("⚠️ به %s اخطار داده شد.\nتعداد اخطارها: %s از %s", htmlEscapeMember(target), persianDigits(strconv.Itoa(count)), persianDigits(strconv.Itoa(limit)))
		response += muteEach()
		return h.replyGroup(c, response)
	}

	mode := advancedSetting(ctx, repo, warningModeSettingKey, "")
	var punishment string
	switch mode {
	case "kick":
		punishment, err = h.CoreSystems().Ban.Ban(ctx, req)
	case "permanent_mute":
		punishment, err = h.CoreSystems().Mute.Mute(ctx, req)
	case "temporary_mute":
		minutes, e := strconv.Atoi(advancedSetting(ctx, repo, warningTemporaryMuteMinutesSettingKey, strconv.Itoa(defaultWarningTemporaryMuteMinutes)))
		if e != nil || minutes < 1 || minutes > maxWarningTemporaryMuteMinutes { minutes = defaultWarningTemporaryMuteMinutes }
		req.Duration = time.Duration(minutes)*time.Minute
		punishment, err = h.CoreSystems().TemporaryMute.MuteFor(ctx, req)
	default:
		punishment = "برای اجرای مجازات، حالت اخطار را در تنظیمات پنل انتخاب کنید."
	}
	if err != nil {
		return h.replyGroup(c, fmt.Sprintf("⚠️ سقف اخطارها تکمیل شد، اما مجازات اجرا نشد: %s", html.EscapeString(err.Error())))
	}
	if mode == "kick" || mode == "permanent_mute" || mode == "temporary_mute" {
		if _, clearErr := h.CoreSystems().Warnings.Clear(ctx, c.Chat().ID, target.TelegramID); clearErr != nil && h.log != nil {
			h.log.Error("clear warnings after threshold punishment", "group_id", c.Chat().ID, "user_id", target.TelegramID, "error", clearErr)
		}
	} else {
		punishment += muteEach()
	}
	return h.replyGroup(c, fmt.Sprintf("🚨 سقف %s اخطار برای %s تکمیل شد.\n%s", persianDigits(strconv.Itoa(limit)), htmlEscapeMember(target), punishment))
}

func (h *Handler) removeGuideWarnings(ctx context.Context, c tele.Context, repo *ModerationRepository, target Member, all bool) error {
	if err := h.authorizeModerationTarget(ctx, c.Chat().ID, c.Sender().ID, target.TelegramID); err != nil {
		return h.replyGroup(c, "⛔ اجازه حذف اخطار این کاربر را ندارید.")
	}
	var affected int64
	var err error
	if all {
		affected, err = h.CoreSystems().Warnings.Clear(ctx, c.Chat().ID, target.TelegramID)
	} else {
		affected, err = h.CoreSystems().Warnings.RemoveOne(ctx, c.Chat().ID, target.TelegramID)
	}
	if err != nil { return h.replyGroup(c, "❌ حذف اخطار ناموفق بود.") }
	if affected == 0 { return h.replyGroup(c, "ℹ️ این کاربر اخطاری برای حذف ندارد.") }
	return h.replyGroup(c, fmt.Sprintf("✅ %s اخطار از %s حذف شد.", persianDigits(strconv.FormatInt(affected,10)), htmlEscapeMember(target)))
}

func (h *Handler) formatWarningList(ctx context.Context, groupID int64) string {
	items, err := h.CoreSystems().Warnings.List(ctx, groupID)
	if err != nil { return "❌ دریافت فهرست اخطار ناموفق بود." }
	var b strings.Builder
	b.WriteString("⚠️ <b>فهرست اخطارها</b>")
	if len(items) == 0 { b.WriteString("\nهیچ اخطاری ثبت نشده است."); return b.String() }
	for i, item := range items {
		display := strings.TrimSpace(item.DisplayName)
		if display == "" && item.Username != "" { display = "@" + strings.TrimPrefix(item.Username, "@") }
		if display == "" { display = strconv.FormatInt(item.UserID, 10) }
		fmt.Fprintf(&b, "\n%s. %s — %s اخطار", persianDigits(strconv.Itoa(i+1)), html.EscapeString(display), persianDigits(strconv.Itoa(item.Count)))
	}
	return b.String()
}

func formatMemberList(title string, items []Member) string {
	var b strings.Builder
	b.WriteString("<b>"+html.EscapeString(title)+"</b>")
	if len(items) == 0 { b.WriteString("\nفهرست خالی است."); return b.String() }
	for i, member := range items {
		fmt.Fprintf(&b, "\n%s. %s", persianDigits(strconv.Itoa(i+1)), htmlEscapeMember(member))
	}
	return b.String()
}

func (h *Handler) authorizeModerationListAccess(ctx context.Context, groupID, actorID int64) error {
	role, err := h.groupRole(ctx, groupID, actorID)
	if err != nil { return err }
	if roleRank(role) < roleRank(groupRoleAdmin) { return errors.New("moderation list access denied") }
	return nil
}

func (h *Handler) formatActiveBanList(ctx context.Context, repo *ModerationRepository) string {
	rows, err := repo.db.QueryContext(ctx, `SELECT l.target_id, l.target_username,
		COALESCE((SELECT m.display_name FROM members m WHERE m.telegram_id=l.target_id LIMIT 1), ''),
		l.action
		FROM moderation_logs l
		WHERE l.action IN ('permanent_ban','temporary_ban')
		AND NOT EXISTS (SELECT 1 FROM moderation_logs x WHERE x.target_id=l.target_id AND x.action='unban' AND x.id>l.id)
		AND (l.action='permanent_ban' OR EXISTS (SELECT 1 FROM scheduled_actions s WHERE s.action_type='unban' AND s.user_id=l.target_id AND s.execute_at_unix>UNIX_TIMESTAMP()))
		AND NOT EXISTS (SELECT 1 FROM moderation_logs newer WHERE newer.target_id=l.target_id AND newer.action IN ('permanent_ban','temporary_ban') AND newer.id>l.id)
		ORDER BY l.id DESC LIMIT 100`)
	if err != nil { return "❌ دریافت فهرست بن ناموفق بود." }
	defer rows.Close()
	var b strings.Builder
	b.WriteString("<b>⛔ فهرست کاربران مسدود</b>")
	n:=0
	for rows.Next() {
		var id int64; var username, name, action string
		if rows.Scan(&id,&username,&name,&action)!=nil { return "❌ خواندن فهرست بن ناموفق بود." }
		n++; display:=strings.TrimSpace(name); if display=="" && username!="" {display="@"+strings.TrimPrefix(username,"@")}; if display=="" {display=strconv.FormatInt(id,10)}
		fmt.Fprintf(&b,"\n%s. %s",persianDigits(strconv.Itoa(n)),html.EscapeString(display))
	}
	if n==0 {b.WriteString("\nفهرست خالی است.")}
	return b.String()
}

func (h *Handler) formatActiveMuteList(ctx context.Context, repo *ModerationRepository) string {
	if err:=repo.ensureMutePermissionTable(ctx); err!=nil { return "❌ دریافت فهرست سکوت ناموفق بود." }
	rows,err:=repo.db.QueryContext(ctx,`SELECT s.user_id, COALESCE(m.username,''), COALESCE(m.display_name,'') FROM mute_permission_snapshots s LEFT JOIN members m ON m.telegram_id=s.user_id ORDER BY s.created_at DESC LIMIT 100`)
	if err!=nil {return "❌ دریافت فهرست سکوت ناموفق بود."}
	defer rows.Close()
	var b strings.Builder; b.WriteString("<b>🔇 فهرست کاربران ساکت</b>"); n:=0
	for rows.Next(){var id int64;var username,name string;if rows.Scan(&id,&username,&name)!=nil{return "❌ خواندن فهرست سکوت ناموفق بود."};n++;display:=strings.TrimSpace(name);if display==""&&username!=""{display="@"+strings.TrimPrefix(username,"@")};if display==""{display=strconv.FormatInt(id,10)};fmt.Fprintf(&b,"\n%s. %s",persianDigits(strconv.Itoa(n)),html.EscapeString(display))}
	if n==0{b.WriteString("\nفهرست خالی است.")}
	return b.String()
}

func (h *Handler) clearActiveBans(ctx context.Context, c tele.Context, repo *ModerationRepository) (int,error) {
	rows,err:=repo.db.QueryContext(ctx,`SELECT DISTINCT l.target_id FROM moderation_logs l
		WHERE l.action IN ('permanent_ban','temporary_ban')
		AND NOT EXISTS (SELECT 1 FROM moderation_logs x WHERE x.target_id=l.target_id AND x.action='unban' AND x.id>l.id)
		AND (l.action='permanent_ban' OR EXISTS (SELECT 1 FROM scheduled_actions s WHERE s.action_type='unban' AND s.user_id=l.target_id AND s.execute_at_unix>UNIX_TIMESTAMP()))`)
	if err!=nil{return 0,err}; ids:=make([]int64,0);for rows.Next(){var id int64;if err:=rows.Scan(&id);err!=nil{rows.Close();return 0,err};ids=append(ids,id)};if err:=rows.Err();err!=nil{rows.Close();return 0,err};rows.Close()
	role, roleErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if roleErr != nil { return 0, roleErr }
	count:=0
	for _,id:=range ids {
		target, findErr := repo.FindMemberByID(ctx,id)
		if findErr != nil { target = Member{TelegramID:id} }
		if err:=h.CoreSystems().Ban.Unban(ctx,CoreRequest{GroupID:c.Chat().ID,ActorID:c.Sender().ID,ActorRole:role,Target:target,Reason:"clean ban list"});err!=nil{continue}
		count++
	}
	return count,nil
}

func (h *Handler) clearActiveMutes(ctx context.Context, c tele.Context, repo *ModerationRepository) (int,error) {
	if err:=repo.ensureMutePermissionTable(ctx);err!=nil{return 0,err}
	rows,err:=repo.db.QueryContext(ctx,"SELECT user_id FROM mute_permission_snapshots");if err!=nil{return 0,err}
	ids:=make([]int64,0);for rows.Next(){var id int64;if err:=rows.Scan(&id);err!=nil{rows.Close();return 0,err};ids=append(ids,id)};if err:=rows.Err();err!=nil{rows.Close();return 0,err};rows.Close()
	role,err:=h.groupRole(ctx,c.Chat().ID,c.Sender().ID);if err!=nil{return 0,err}
	count:=0;for _,id:=range ids{target,findErr:=repo.FindMemberByID(ctx,id);if findErr!=nil{target=Member{TelegramID:id}};_,unmuteErr:=h.CoreSystems().Mute.Unmute(ctx,CoreRequest{GroupID:c.Chat().ID,ActorID:c.Sender().ID,ActorRole:role,Target:target});if unmuteErr==nil{count++}}
	if role==groupRoleSuperOwner {owner,ownerErr:=h.owners.FindByGroupChatID(ctx,c.Chat().ID);if ownerErr==nil&&owner.Active{if _,unmuteErr:=h.CoreSystems().Mute.Unmute(ctx,CoreRequest{GroupID:c.Chat().ID,ActorID:c.Sender().ID,ActorRole:role,Target:Member{TelegramID:owner.TelegramID,Username:owner.Username,Name:strings.TrimSpace(owner.FirstName+" "+owner.LastName)}});unmuteErr==nil{count++}}}
	return count,nil
}
