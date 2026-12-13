package handlers

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/JavadWolf-af/Wolf_Security/internal/moderation"
	"github.com/JavadWolf-af/Wolf_Security/internal/owner"
	tele "gopkg.in/telebot.v4"
)

func (h *Handler) handleGroupText(c tele.Context) error {
	msg := c.Message()
	if msg == nil || c.Chat() == nil || c.Sender() == nil || c.Sender().IsBot {
		return nil
	}

	// Parse first so ordinary chat messages never create group databases.
	command, args, isCommand := parseGroupModerationCommand(msg.Text)
	if !isCommand {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	sender := c.Sender()
	isCreator := isSuperOwnerID(sender.ID, h.cfg.SuperOwnerID)

	registered, lookupErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID)
	groupNeedsProvision := false
	if errors.Is(lookupErr, sql.ErrNoRows) {
		// The super owner is intentionally allowed to operate in ANY group
		// where the bot is present, even when that group has no registered owner.
		if !isCreator {
			return nil
		}
		groupNeedsProvision = true
		registered = owner.Owner{GroupChatID: c.Chat().ID, Active: true}
	} else if lookupErr != nil {
		h.log.Error("lookup group owner before moderation command", "group_id", c.Chat().ID, "error", lookupErr)
		if isCreator {
			return h.replyGroup(c, "❌ بررسی اطلاعات گروه ناموفق بود: "+html.EscapeString(lookupErr.Error()))
		}
		return nil
	}

	// The super owner can use the bot in every group, registered or not.
	// Provision is idempotent and also repairs a missing database behind an
	// old storage directory. For other users, initialize only missing storage.
	if isCreator || groupNeedsProvision || !h.groups.IsProvisioned(c.Chat().ID) {
		if err := h.groups.Provision(ctx, c.Chat().ID); err != nil {
			h.log.Error("ensure group moderation storage", "group_id", c.Chat().ID, "error", err)
			if isCreator {
				return h.replyGroup(c, "❌ آماده‌سازی دیتابیس گروه ناموفق بود: "+html.EscapeString(err.Error()))
			}
			return nil
		}
	}

	if !isCreator {
		if maintenance, e := h.owners.Setting(ctx, "maintenance_mode"); e == nil && strings.EqualFold(maintenance, "on") {
			return nil
		}
	}

	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		h.log.Error("open group moderation database", "group_id", c.Chat().ID, "error", err)
		if isCreator {
			return h.replyGroup(c, "❌ اتصال به دیتابیس اختصاصی گروه ناموفق بود: "+html.EscapeString(err.Error()))
		}
		return nil
	}
	repo := moderation.NewRepository(db)
	_ = repo.UpsertMember(ctx, moderation.Member{
		TelegramID: sender.ID,
		Username:   sender.Username,
		Name:       strings.TrimSpace(sender.FirstName + " " + sender.LastName),
	})
	if command == "راهنما" || command == "دستورات" {
		return h.sendGroupCommandGuide(c)
	}
	role, allowed, err := h.groupActorRole(ctx, repo, registered, sender.ID)
	if err != nil {
		return c.Send("⚠️ بررسی مجوز اجرای دستور ناموفق بود.")
	}
	if !allowed {
		return h.replyGroup(c, "⛔ شما مجوز اجرای دستورات مدیریتی Wolf Security را ندارید.")
	}
	if command == "فهرست مدیران" {
		members, listErr := repo.ListAdmins(ctx, 50)
		if listErr != nil {
			return h.replyGroup(c, "❌ دریافت فهرست مدیران ناموفق بود.")
		}
		return h.replyGroup(c, formatModerationMembers("🛡️ فهرست مدیران ربات در این گروه", members))
	}
	if command == "فهرست ویژه" {
		members, listErr := repo.ListSpecial(ctx, 50)
		if listErr != nil {
			return h.replyGroup(c, "❌ دریافت فهرست کاربران ویژه ناموفق بود.")
		}
		return h.replyGroup(c, formatModerationMembers("⭐ فهرست کاربران ویژه", members))
	}

	target, durationMinutes, reason, err := h.parseCommandTarget(ctx, repo, msg, command, args)
	if err != nil {
		return h.replyGroup(c, "⚠️ "+err.Error())
	}
	if target.TelegramID == registered.TelegramID || target.TelegramID == h.cfg.SuperOwnerID || (h.bot.Me != nil && target.TelegramID == h.bot.Me.ID) {
		return h.replyGroup(c, "⛔ این حساب محافظت‌شده است و این عملیات روی آن اجرا نمی‌شود.")
	}
	if role == "admin" {
		isTargetAdmin, adminErr := repo.IsAdmin(ctx, target.TelegramID)
		if adminErr != nil {
			return h.replyGroup(c, "⚠️ بررسی سطح دسترسی کاربر هدف ناموفق بود.")
		}
		if isTargetAdmin && (command == "بن" || command == "سیک" || command == "کیک" || command == "اخراج" || command == "رفع بن" || command == "سکوت" || command == "رفع سکوت" || command == "اخطار" || command == "حذف اخطار") {
			return h.replyGroup(c, "⛔ مدیران هم‌سطح نمی‌توانند یکدیگر را بن، سکوت یا اخطار کنند.")
		}
	}

	switch command {
	case "تنظیم مدیر":
		if err := h.ensureTargetIsGroupMember(c.Chat().ID, target.TelegramID); err != nil {
			return h.replyGroup(c, "⛔ "+err.Error())
		}
		if err := repo.AddAdmin(ctx, target); err != nil {
			return h.replyGroup(c, "❌ ثبت مدیر ناموفق بود: "+html.EscapeString(err.Error()))
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "add_admin", target, "مدیر ربات ثبت شد")
		return h.replyGroup(c, fmt.Sprintf("✅ %s با شناسه <code>%d</code> به مدیران ربات این گروه اضافه شد.", html.EscapeString(memberDisplay(target)), target.TelegramID))
	case "حذف مدیر":
		if err := repo.RemoveAdmin(ctx, target.TelegramID); err != nil {
			return h.replyGroup(c, "❌ این کاربر در فهرست مدیران ربات وجود ندارد.")
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "remove_admin", target, "مدیر ربات حذف شد")
		return h.replyGroup(c, "✅ دسترسی مدیریتی ربات از "+html.EscapeString(memberDisplay(target))+" حذف شد.")
	case "تنظیم ویژه":
		if err := h.ensureTargetIsGroupMember(c.Chat().ID, target.TelegramID); err != nil {
			return h.replyGroup(c, "⛔ "+err.Error())
		}
		var expires *int64
		if durationMinutes > 0 {
			unix, e := minutesFromNow(durationMinutes)
			if e != nil {
				return h.replyGroup(c, "❌ مدت اعتبار واردشده بیش از محدوده قابل ذخیره است.")
			}
			expires = &unix
		}
		if err := repo.AddSpecial(ctx, target, expires); err != nil {
			return h.replyGroup(c, "❌ ثبت کاربر ویژه ناموفق بود.")
		}
		detail := "بدون انقضا"
		if expires != nil {
			detail = fmt.Sprintf("تا %s", time.Unix(*expires, 0).Format("2006-01-02 15:04:05"))
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "add_special", target, detail)
		return h.replyGroup(c, fmt.Sprintf("⭐ %s به کاربران ویژه اضافه شد.\n⏳ اعتبار: %s", html.EscapeString(memberDisplay(target)), html.EscapeString(detail)))
	case "حذف ویژه":
		if err := repo.RemoveSpecial(ctx, target.TelegramID); err != nil {
			return h.replyGroup(c, "❌ این کاربر در فهرست ویژه وجود ندارد.")
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "remove_special", target, "کاربر ویژه حذف شد")
		return h.replyGroup(c, "✅ امتیاز ویژه "+html.EscapeString(memberDisplay(target))+" حذف شد.")
	case "بن", "سیک", "کیک", "اخراج":
		notice, actionErr := h.applyBan(ctx, c.Chat().ID, repo, sender.ID, role, target, durationMinutes)
		if actionErr != nil {
			return h.replyGroup(c, "❌ اجرای بن ناموفق بود: "+html.EscapeString(actionErr.Error()))
		}
		return h.replyGroup(c, notice)
	case "رفع بن":
		notice, actionErr := h.applyUnban(ctx, c.Chat().ID, repo, sender.ID, role, target)
		if actionErr != nil {
			return h.replyGroup(c, "❌ رفع بن ناموفق بود: "+html.EscapeString(actionErr.Error()))
		}
		return h.replyGroup(c, notice)
	case "رفع سکوت":
		notice, actionErr := h.applyUnmute(ctx, c.Chat().ID, repo, sender.ID, role, target)
		if actionErr != nil {
			return h.replyGroup(c, "❌ رفع سکوت ناموفق بود: "+html.EscapeString(actionErr.Error()))
		}
		return h.replyGroup(c, notice)
	case "حذف اخطار":
		removed, clearErr := repo.ClearWarnings(ctx, target.TelegramID)
		if clearErr != nil {
			return h.replyGroup(c, "❌ حذف اخطارها ناموفق بود: "+html.EscapeString(clearErr.Error()))
		}
		if removed == 0 {
			return h.replyGroup(c, "ℹ️ برای این کاربر اخطاری ثبت نشده بود.")
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "clear_warnings", target, fmt.Sprintf("%d warnings removed", removed))
		return h.replyGroup(c, fmt.Sprintf("✅ %d اخطار از سوابق %s حذف شد.", removed, html.EscapeString(memberDisplay(target))))
	case "سکوت":
		notice, actionErr := h.applyMute(ctx, c.Chat().ID, repo, sender.ID, role, target, durationMinutes)
		if actionErr != nil {
			return h.replyGroup(c, "❌ اجرای سکوت ناموفق بود: "+html.EscapeString(actionErr.Error()))
		}
		return h.replyGroup(c, notice)
	case "اخطار":
		if err := h.ensureTargetIsGroupMember(c.Chat().ID, target.TelegramID); err != nil {
			return h.replyGroup(c, "⛔ "+err.Error())
		}
		if reason == "" {
			reason = "بدون علت مشخص"
		}
		count, e := repo.AddWarning(ctx, target, sender.ID, reason)
		if e != nil {
			return h.replyGroup(c, "❌ ثبت اخطار ناموفق بود.")
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "warning", target, reason)
		return h.replyGroup(c, fmt.Sprintf("⚠️ به %s اخطار داده شد.\n📝 علت: %s\n🔢 تعداد اخطار ثبت‌شده: %d", html.EscapeString(memberDisplay(target)), html.EscapeString(reason), count))
	}
	return nil
}

// isSuperOwnerID intentionally depends only on the configured numeric ID.
// Telegram administrator status and group-owner registration never gate the creator.
func isSuperOwnerID(actorID, superOwnerID int64) bool {
	return actorID > 0 && superOwnerID > 0 && actorID == superOwnerID
}

func mergeUniqueGroupIDs(groups ...[]int64) []int64 {
	seen := make(map[int64]struct{})
	result := make([]int64, 0)
	for _, ids := range groups {
		for _, id := range ids {
			if id == 0 {
				continue
			}
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
			result = append(result, id)
		}
	}
	return result
}

func parseGroupModerationCommand(raw string) (string, []string, bool) {
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) == 0 {
		return "", nil, false
	}
	joined := strings.Join(fields, " ")
	aliases := []struct {
		text      string
		canonical string
	}{
		{"فهرست مدیران", "فهرست مدیران"},
		{"فهرست ویژه", "فهرست ویژه"},
		{"رفع اخراج", "رفع بن"},
		{"حذف اخراج", "رفع بن"},
		{"رفع سیک", "رفع بن"},
		{"حذف سیک", "رفع بن"},
		{"رفع کیک", "رفع بن"},
		{"حذف کیک", "رفع بن"},
		{"رفع بن", "رفع بن"},
		{"حذف بن", "رفع بن"},
		{"رفع سکوت", "رفع سکوت"},
		{"حذف سکوت", "رفع سکوت"},
		{"حذف اخطارها", "حذف اخطار"},
		{"حذف اخطار", "حذف اخطار"},
		{"تنظیم مدیر", "تنظیم مدیر"},
		{"حذف مدیر", "حذف مدیر"},
		{"تنظیم ویژه", "تنظیم ویژه"},
		{"حذف ویژه", "حذف ویژه"},
		{"اخطار", "اخطار"},
		{"دستورات", "دستورات"},
		{"راهنما", "راهنما"},
		{"بن", "بن"},
		{"سیک", "سیک"},
		{"کیک", "کیک"},
		{"اخراج", "اخراج"},
		{"سکوت", "سکوت"},
	}
	for _, item := range aliases {
		if joined == item.text {
			return item.canonical, nil, true
		}
		if strings.HasPrefix(joined, item.text+" ") {
			args := strings.Fields(strings.TrimSpace(strings.TrimPrefix(joined, item.text)))
			return item.canonical, args, true
		}
	}
	return "", nil, false
}

func (h *Handler) groupActorRole(ctx context.Context, repo *moderation.Repository, registered owner.Owner, actorID int64) (string, bool, error) {
	// Super-owner authorization is based only on the configured numeric ID.
	// It does not depend on group-owner registration or Telegram administrator role.
	if isSuperOwnerID(actorID, h.cfg.SuperOwnerID) {
		return "creator", true, nil
	}
	if !registered.Active {
		return "", false, nil
	}
	if actorID == registered.TelegramID {
		return "owner", true, nil
	}
	isAdmin, err := repo.IsAdmin(ctx, actorID)
	if err != nil {
		return "", false, err
	}
	if isAdmin {
		return "admin", true, nil
	}
	return "", false, nil
}

func (h *Handler) parseCommandTarget(ctx context.Context, repo *moderation.Repository, msg *tele.Message, command string, args []string) (moderation.Member, int64, string, error) {
	isDurationCommand := command == "تنظیم ویژه" || command == "بن" || command == "سیک" || command == "کیک" || command == "اخراج" || command == "سکوت"
	var target moderation.Member
	var minutes int64
	var reason string

	if msg.ReplyTo != nil && msg.ReplyTo.Sender != nil {
		u := msg.ReplyTo.Sender
		target = moderation.Member{TelegramID: u.ID, Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName)}
		if isDurationCommand {
			for _, arg := range args {
				if n, ok := parsePositiveMinutes(arg); ok {
					minutes = n
					break
				}
			}
		}
		if command == "اخطار" {
			reason = strings.TrimSpace(strings.Join(args, " "))
		}
		return target, minutes, reason, nil
	}

	work := append([]string(nil), args...)
	if len(work) == 0 {
		return target, 0, "", errors.New("برای اجرای دستور، روی پیام کاربر ریپلای کنید یا شناسه عددی/@username را بعد از دستور بنویسید")
	}

	// For timed commands without a reply, the supported form is:
	// command <minutes> <target>. With a username, the duration may appear
	// before or after it. With two numeric values, the first is the duration.
	if isDurationCommand && len(work) >= 2 {
		usernameIndex := -1
		for i, token := range work {
			if strings.HasPrefix(token, "@") || (!isNumericToken(token) && validGroupUsername(token)) {
				usernameIndex = i
				break
			}
		}
		if usernameIndex >= 0 {
			for i, token := range work {
				if i == usernameIndex {
					continue
				}
				if n, ok := parsePositiveMinutes(token); ok {
					minutes = n
					work = append(work[:i], work[i+1:]...)
					break
				}
			}
		} else if n, ok := parsePositiveMinutes(work[0]); ok {
			minutes = n
			work = work[1:]
		}
	}

	var targetToken string
	if command == "اخطار" {
		// With a reply, every argument is the reason. Without a reply, accept
		// `اخطار <reason> @username` and `اخطار <numeric-id> <reason>`.
		if len(work) == 0 {
			return target, 0, "", errors.New("برای اخطار، روی پیام کاربر ریپلای کنید یا شناسه/@username را همراه علت بنویسید")
		}
		targetIndex := -1
		for i, token := range work {
			if strings.HasPrefix(token, "@") {
				targetIndex = i
				break
			}
		}
		if targetIndex < 0 {
			for i, token := range work {
				if isNumericToken(token) {
					targetIndex = i
					break
				}
			}
		}
		if targetIndex < 0 && len(work) == 1 && validGroupUsername(work[0]) {
			targetIndex = 0
		}
		if targetIndex < 0 {
			return target, 0, "", errors.New("هدف اخطار مشخص نیست؛ از ریپلای یا شناسه عددی/@username استفاده کنید")
		}
		targetToken = work[targetIndex]
		reasonParts := append([]string(nil), work[:targetIndex]...)
		reasonParts = append(reasonParts, work[targetIndex+1:]...)
		reason = strings.TrimSpace(strings.Join(reasonParts, " "))
	} else {
		if len(work) == 0 {
			return target, minutes, "", errors.New("کاربر هدف مشخص نشده است؛ روی پیام او ریپلای کنید یا @username/شناسه عددی را اضافه کنید")
		}
		targetToken = strings.TrimSpace(work[len(work)-1])
	}

	if strings.HasPrefix(targetToken, "@") || validGroupUsername(targetToken) && !isNumericToken(targetToken) {
		username := strings.TrimPrefix(targetToken, "@")
		m, err := repo.FindMemberByUsername(ctx, username)
		if err != nil {
			known, lookupErr := h.owners.FindBotUserByUsername(ctx, username)
			if lookupErr != nil {
				return target, 0, "", errors.New("این یوزرنیم هنوز برای ربات شناخته‌شده نیست؛ کاربر باید یک‌بار ربات را /start کند یا شناسه عددی بدهید")
			}
			m = moderation.Member{TelegramID: known.TelegramID, Username: known.Username, Name: strings.TrimSpace(known.FirstName + " " + known.LastName)}
			_ = repo.UpsertMember(ctx, m)
		}
		target = m
	} else {
		id, ok := parsePositiveMinutes(targetToken)
		if !ok {
			return target, 0, "", errors.New("شناسه کاربر معتبر نیست؛ از شناسه عددی یا @username استفاده کنید")
		}
		target = moderation.Member{TelegramID: id}
		if m, lookupErr := repo.FindMemberByID(ctx, id); lookupErr == nil {
			target = m
		}
	}
	return target, minutes, reason, nil
}

func normalizeTelegramDigits(value string) string {
	var b strings.Builder
	for _, r := range value {
		switch {
		case r >= '۰' && r <= '۹':
			b.WriteRune('0' + (r - '۰'))
		case r >= '٠' && r <= '٩':
			b.WriteRune('0' + (r - '٠'))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func parsePositiveMinutes(value string) (int64, bool) {
	value = strings.TrimSpace(normalizeTelegramDigits(value))
	n, err := strconv.ParseInt(value, 10, 64)
	return n, err == nil && n > 0
}

func isNumericToken(value string) bool {
	_, err := strconv.ParseInt(strings.TrimSpace(normalizeTelegramDigits(value)), 10, 64)
	return err == nil
}

func minutesFromNow(minutes int64) (int64, error) {
	now := time.Now().Unix()
	if minutes <= 0 || minutes > (math.MaxInt64-now)/60 {
		return 0, fmt.Errorf("invalid duration")
	}
	return now + minutes*60, nil
}

func (h *Handler) applyBan(ctx context.Context, groupID int64, repo *moderation.Repository, actorID int64, role string, target moderation.Member, minutes int64) (string, error) {
	var until int64
	if minutes > 0 {
		var err error
		until, err = minutesFromNow(minutes)
		if err != nil {
			return "", fmt.Errorf("مدت بن خارج از محدوده قابل ذخیره است")
		}
	}
	if err := h.ensureTargetCanBeModerated(groupID, target.TelegramID); err != nil {
		return "", err
	}

	// A permanent ban cancels a prior auto-unban. Restore the previous timer
	// if Telegram rejects the permanent ban request.
	var previous *moderation.ScheduledAction
	if minutes == 0 {
		var err error
		previous, err = repo.FindSchedule(ctx, "unban", target.TelegramID)
		if err != nil {
			return "", fmt.Errorf("خواندن زمان‌بندی قبلی بن ناموفق بود: %w", err)
		}
		if err := repo.CancelSchedule(ctx, "unban", target.TelegramID); err != nil {
			return "", fmt.Errorf("حذف زمان‌بندی قبلی بن ناموفق بود: %w", err)
		}
	}

	if err := h.bot.Ban(&tele.Chat{ID: groupID}, &tele.ChatMember{User: &tele.User{ID: target.TelegramID}, RestrictedUntil: tele.Forever()}); err != nil {
		if previous != nil {
			_ = repo.Schedule(ctx, previous.Type, previous.UserID, previous.ActorID, previous.ExecuteAtUnix)
		}
		return "", fmt.Errorf("تلگرام درخواست بن را نپذیرفت: %w", err)
	}

	if minutes > 0 {
		if err := repo.Schedule(ctx, "unban", target.TelegramID, actorID, until); err != nil {
			_ = h.bot.Unban(&tele.Chat{ID: groupID}, &tele.User{ID: target.TelegramID}, true)
			return "", fmt.Errorf("ذخیره زمان رفع بن ناموفق بود؛ برای جلوگیری از بن دائمی ناخواسته، کاربر از بن خارج شد: %w", err)
		}
		_ = repo.Log(ctx, moderation.LogEntry{ActorID: actorID, ActorRole: role, Action: "temporary_ban", TargetID: target.TelegramID, Username: target.Username, Details: fmt.Sprintf("%d minutes; until %s", minutes, time.Unix(until, 0).Format(time.RFC3339))})
		return fmt.Sprintf("🚫 %s به مدت %d دقیقه از گروه اخراج شد.\n⏰ رفع بن خودکار: <code>%s</code>", html.EscapeString(memberDisplay(target)), minutes, time.Unix(until, 0).Format("2006-01-02 15:04:05")), nil
	}

	_ = repo.Log(ctx, moderation.LogEntry{ActorID: actorID, ActorRole: role, Action: "permanent_ban", TargetID: target.TelegramID, Username: target.Username, Details: "permanent"})
	return "🚫 " + html.EscapeString(memberDisplay(target)) + " به‌صورت دائمی از گروه اخراج شد.", nil
}

func (h *Handler) applyMute(ctx context.Context, groupID int64, repo *moderation.Repository, actorID int64, role string, target moderation.Member, minutes int64) (string, error) {
	var until int64
	if minutes > 0 {
		var err error
		until, err = minutesFromNow(minutes)
		if err != nil {
			return "", fmt.Errorf("مدت سکوت خارج از محدوده قابل ذخیره است")
		}
	}
	if err := h.ensureTargetCanBeModerated(groupID, target.TelegramID); err != nil {
		return "", err
	}

	// Keep the first pre-mute permissions. Repeated mute commands must never
	// replace the original snapshot with the already-restricted permissions.
	snapshot, err := repo.FindMutePermissionSnapshot(ctx, target.TelegramID)
	if err != nil {
		return "", fmt.Errorf("خواندن دسترسی‌های قبلی کاربر ناموفق بود: %w", err)
	}
	createdSnapshot := false
	if snapshot == nil {
		member, memberErr := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, &tele.User{ID: target.TelegramID})
		if memberErr != nil {
			return "", fmt.Errorf("دریافت دسترسی‌های فعلی کاربر ناموفق بود: %w", memberErr)
		}
		original, captureErr := h.captureOriginalMemberRights(groupID, member)
		if captureErr != nil {
			return "", captureErr
		}
		if err := repo.SaveMutePermissionSnapshot(ctx, target.TelegramID, original); err != nil {
			return "", fmt.Errorf("ذخیره دسترسی‌های قبل از سکوت ناموفق بود: %w", err)
		}
		createdSnapshot = true
		// Re-read the canonical row in case two moderation commands raced.
		snapshot, err = repo.FindMutePermissionSnapshot(ctx, target.TelegramID)
		if err != nil || snapshot == nil {
			if err == nil {
				err = fmt.Errorf("snapshot was not available after saving")
			}
			return "", fmt.Errorf("تأیید ذخیره دسترسی‌های قبلی ناموفق بود: %w", err)
		}
	}

	var previous *moderation.ScheduledAction
	if minutes == 0 {
		previous, err = repo.FindSchedule(ctx, "unmute", target.TelegramID)
		if err != nil {
			if createdSnapshot {
				_ = repo.DeleteMutePermissionSnapshot(ctx, target.TelegramID)
			}
			return "", fmt.Errorf("خواندن زمان‌بندی قبلی سکوت ناموفق بود: %w", err)
		}
		if err := repo.CancelSchedule(ctx, "unmute", target.TelegramID); err != nil {
			if createdSnapshot {
				_ = repo.DeleteMutePermissionSnapshot(ctx, target.TelegramID)
			}
			return "", fmt.Errorf("حذف زمان‌بندی قبلی سکوت ناموفق بود: %w", err)
		}
	}

	if err := h.bot.Restrict(&tele.Chat{ID: groupID}, &tele.ChatMember{
		User: &tele.User{ID: target.TelegramID}, RestrictedUntil: tele.Forever(), Rights: mutedMemberRights(),
	}); err != nil {
		if previous != nil {
			_ = repo.Schedule(ctx, previous.Type, previous.UserID, previous.ActorID, previous.ExecuteAtUnix)
		}
		if createdSnapshot {
			_ = repo.DeleteMutePermissionSnapshot(ctx, target.TelegramID)
		}
		return "", fmt.Errorf("تلگرام درخواست سکوت را نپذیرفت: %w", err)
	}

	if minutes > 0 {
		if err := repo.Schedule(ctx, "unmute", target.TelegramID, actorID, until); err != nil {
			// If the timer cannot be persisted, immediately restore the exact
			// pre-mute rights instead of falling back to tele.NoRestrictions().
			restoreErr := h.bot.Restrict(&tele.Chat{ID: groupID}, &tele.ChatMember{
				User: &tele.User{ID: target.TelegramID}, Rights: rightsFromMuteSnapshot(*snapshot),
			})
			if restoreErr == nil {
				_ = repo.CancelSchedule(ctx, "unmute", target.TelegramID)
				_ = repo.DeleteMutePermissionSnapshot(ctx, target.TelegramID)
				return "", fmt.Errorf("ذخیره زمان رفع سکوت ناموفق بود؛ دسترسی‌های قبلی کاربر بازیابی شدند: %w", err)
			}
			return "", fmt.Errorf("ذخیره زمان رفع سکوت ناموفق بود و بازیابی دسترسی‌ها نیز شکست خورد؛ snapshot برای بازیابی نگه داشته شد: save=%v; restore=%w", err, restoreErr)
		}
		_ = repo.Log(ctx, moderation.LogEntry{ActorID: actorID, ActorRole: role, Action: "temporary_mute", TargetID: target.TelegramID, Username: target.Username, Details: fmt.Sprintf("%d minutes; until %s", minutes, time.Unix(until, 0).Format(time.RFC3339))})
		return fmt.Sprintf("🔇 %s به مدت %d دقیقه سکوت شد.\n⏰ رفع سکوت خودکار: <code>%s</code>", html.EscapeString(memberDisplay(target)), minutes, time.Unix(until, 0).Format("2006-01-02 15:04:05")), nil
	}

	_ = repo.Log(ctx, moderation.LogEntry{ActorID: actorID, ActorRole: role, Action: "permanent_mute", TargetID: target.TelegramID, Username: target.Username, Details: "permanent"})
	return "🔇 " + html.EscapeString(memberDisplay(target)) + " به‌صورت دائمی سکوت شد.", nil
}

func (h *Handler) applyUnban(ctx context.Context, groupID int64, repo *moderation.Repository, actorID int64, role string, target moderation.Member) (string, error) {
	previous, err := repo.FindSchedule(ctx, "unban", target.TelegramID)
	if err != nil {
		return "", fmt.Errorf("خواندن زمان‌بندی رفع بن ناموفق بود: %w", err)
	}
	if err := repo.CancelSchedule(ctx, "unban", target.TelegramID); err != nil {
		return "", fmt.Errorf("لغو زمان‌بندی قبلی بن ناموفق بود: %w", err)
	}
	if err := h.bot.Unban(&tele.Chat{ID: groupID}, &tele.User{ID: target.TelegramID}, true); err != nil {
		if previous != nil {
			_ = repo.Schedule(ctx, previous.Type, previous.UserID, previous.ActorID, previous.ExecuteAtUnix)
		}
		return "", fmt.Errorf("تلگرام درخواست رفع بن را نپذیرفت: %w", err)
	}
	_ = repo.Log(ctx, moderation.LogEntry{ActorID: actorID, ActorRole: role, Action: "unban", TargetID: target.TelegramID, Username: target.Username, Details: "manual unban"})
	return "✅ بنِ " + html.EscapeString(memberDisplay(target)) + " برداشته شد.", nil
}

func (h *Handler) applyUnmute(ctx context.Context, groupID int64, repo *moderation.Repository, actorID int64, role string, target moderation.Member) (string, error) {
	member, err := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, &tele.User{ID: target.TelegramID})
	if err != nil {
		return "", errors.New("وضعیت کاربر در گروه قابل دریافت نیست؛ اگر کاربر بن شده است ابتدا «رفع بن» را اجرا کنید")
	}
	if member.Role == tele.Left || member.Role == tele.Kicked || (member.Role == tele.Restricted && !member.Member) {
		return "", errors.New("کاربر عضو گروه نیست؛ ابتدا در صورت نیاز «رفع بن» را اجرا کنید")
	}
	if member.Role == tele.Creator || member.Role == tele.Administrator {
		return "", errors.New("برای رفع محدودیت مدیر تلگرامی، باید دسترسی مدیریتی او از طریق تلگرام تغییر کند")
	}

	snapshot, err := repo.FindMutePermissionSnapshot(ctx, target.TelegramID)
	if err != nil {
		return "", fmt.Errorf("خواندن دسترسی‌های ذخیره‌شده برای رفع سکوت ناموفق بود: %w", err)
	}
	var restoreRights tele.Rights
	if snapshot != nil {
		restoreRights = rightsFromMuteSnapshot(*snapshot)
	} else {
		// Compatibility path for users muted by older Wolf Security releases:
		// no original snapshot exists, so restore the current group defaults.
		restoreRights, err = h.defaultMemberRights(groupID)
		if err != nil {
			return "", fmt.Errorf("دسترسی‌های پیش‌فرض گروه برای بازیابی قابل دریافت نیست: %w", err)
		}
	}

	previous, err := repo.FindSchedule(ctx, "unmute", target.TelegramID)
	if err != nil {
		return "", fmt.Errorf("خواندن زمان‌بندی قبلی رفع سکوت ناموفق بود: %w", err)
	}
	if err := repo.CancelSchedule(ctx, "unmute", target.TelegramID); err != nil {
		return "", fmt.Errorf("لغو زمان‌بندی قبلی سکوت ناموفق بود: %w", err)
	}
	if err := h.bot.Restrict(&tele.Chat{ID: groupID}, &tele.ChatMember{User: &tele.User{ID: target.TelegramID}, Rights: restoreRights}); err != nil {
		if previous != nil {
			_ = repo.Schedule(ctx, previous.Type, previous.UserID, previous.ActorID, previous.ExecuteAtUnix)
		}
		return "", fmt.Errorf("تلگرام درخواست بازیابی کامل دسترسی‌های قبلی را نپذیرفت: %w", err)
	}
	if err := repo.DeleteMutePermissionSnapshot(ctx, target.TelegramID); err != nil {
		return "", fmt.Errorf("دسترسی‌ها بازیابی شدند، اما پاک‌کردن snapshot ناموفق بود: %w", err)
	}
	_ = repo.Log(ctx, moderation.LogEntry{ActorID: actorID, ActorRole: role, Action: "unmute", TargetID: target.TelegramID, Username: target.Username, Details: "restored saved pre-mute permissions"})
	return "✅ سکوتِ " + html.EscapeString(memberDisplay(target)) + " برداشته شد و دسترسی‌های قبلی او بازیابی شدند.", nil
}

func (h *Handler) ensureTargetCanBeModerated(groupID, targetID int64) error {
	if targetID <= 0 {
		return errors.New("شناسه کاربر معتبر نیست")
	}
	member, err := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, &tele.User{ID: targetID})
	if err != nil {
		return errors.New("کاربر در گروه پیدا نشد یا وضعیت او قابل دریافت نیست")
	}
	if member.Role == tele.Left || member.Role == tele.Kicked || (member.Role == tele.Restricted && !member.Member) {
		return errors.New("کاربر در حال حاضر عضو این گروه نیست")
	}
	if member.Role == tele.Creator || member.Role == tele.Administrator {
		return errors.New("امکان بن یا سکوت مالک و مدیر تلگرامی گروه وجود ندارد؛ ابتدا سطح مدیر تلگرامی را تغییر دهید")
	}
	return nil
}

func (h *Handler) ensureTargetIsGroupMember(groupID, targetID int64) error {
	member, err := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, &tele.User{ID: targetID})
	if err != nil {
		return errors.New("عضویت کاربر در گروه قابل تأیید نیست")
	}
	if member.Role == tele.Left || member.Role == tele.Kicked || (member.Role == tele.Restricted && !member.Member) {
		return errors.New("کاربر باید ابتدا عضو گروه باشد")
	}
	return nil
}

func (h *Handler) logGroupAction(ctx context.Context, repo *moderation.Repository, actorID int64, role, action string, target moderation.Member, details string) {
	_ = repo.Log(ctx, moderation.LogEntry{ActorID: actorID, ActorRole: role, Action: action, TargetID: target.TelegramID, Username: target.Username, Details: details})
}

func (h *Handler) replyGroup(c tele.Context, message string) error {
	_, err := h.bot.Send(c.Chat(), message, &tele.SendOptions{ReplyTo: c.Message(), ParseMode: tele.ModeHTML})
	return err
}

func formatModerationMembers(title string, members []moderation.Member) string {
	var b strings.Builder
	b.WriteString("<b>" + html.EscapeString(title) + "</b>")
	if len(members) == 0 {
		b.WriteString("\n\nفهرست خالی است.")
		return b.String()
	}
	for i, m := range members {
		fmt.Fprintf(&b, "\n\n%d. %s\n🆔 <code>%d</code>", i+1, html.EscapeString(memberDisplay(m)), m.TelegramID)
		if m.Username != "" {
			fmt.Fprintf(&b, "\n🔗 @%s", html.EscapeString(m.Username))
		}
		if m.ExpiresAtUnix != nil {
			fmt.Fprintf(&b, "\n⏳ انقضا: <code>%s</code>", time.Unix(*m.ExpiresAtUnix, 0).Format("2006-01-02 15:04:05"))
		} else if strings.Contains(title, "ویژه") {
			b.WriteString("\n♾ اعتبار: نامحدود")
		}
	}
	return b.String()
}

func memberDisplay(m moderation.Member) string {
	if strings.TrimSpace(m.Name) != "" {
		return strings.TrimSpace(m.Name)
	}
	if m.Username != "" {
		return "@" + strings.TrimPrefix(m.Username, "@")
	}
	return fmt.Sprintf("کاربر %d", m.TelegramID)
}

func (h *Handler) runScheduledModeration(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			runCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			registeredIDs, registeredErr := h.owners.GroupChatIDs(runCtx)
			if registeredErr != nil {
				h.log.Error("load registered groups for scheduled moderation", "error", registeredErr)
			}
			provisionedIDs, provisionedErr := h.groups.ProvisionedChatIDs()
			if provisionedErr != nil {
				h.log.Error("load provisioned groups for scheduled moderation", "error", provisionedErr)
			}
			ids := mergeUniqueGroupIDs(registeredIDs, provisionedIDs)
			if len(ids) == 0 && registeredErr != nil && provisionedErr != nil {
				cancel()
				continue
			}
			for _, groupID := range ids {
				db, openErr := h.groups.Open(runCtx, groupID)
				if openErr != nil {
					continue
				}
				repo := moderation.NewRepository(db)
				actions, listErr := repo.DueActions(runCtx, time.Now().Unix(), 100)
				if listErr != nil {
					continue
				}
				for _, action := range actions {
					var actionErr error
					switch action.Type {
					case "unban":
						actionErr = h.bot.Unban(&tele.Chat{ID: groupID}, &tele.User{ID: action.UserID}, true)
					case "unmute":
						snapshot, snapshotErr := repo.FindMutePermissionSnapshot(runCtx, action.UserID)
						if snapshotErr != nil {
							actionErr = snapshotErr
							break
						}
						var restoreRights tele.Rights
						if snapshot != nil {
							restoreRights = rightsFromMuteSnapshot(*snapshot)
						} else {
							restoreRights, actionErr = h.defaultMemberRights(groupID)
							if actionErr != nil {
								break
							}
						}
						actionErr = h.bot.Restrict(&tele.Chat{ID: groupID}, &tele.ChatMember{User: &tele.User{ID: action.UserID}, Rights: restoreRights})
						if actionErr == nil {
							actionErr = repo.DeleteMutePermissionSnapshot(runCtx, action.UserID)
						}
					}
					if actionErr == nil {
						_ = repo.DeleteScheduledByID(runCtx, action.ID)
						_ = repo.Log(runCtx, moderation.LogEntry{ActorID: action.ActorID, ActorRole: "scheduler", Action: action.Type, TargetID: action.UserID, Details: "automatic expiration"})
					} else {
						h.log.Warn("scheduled moderation action failed", "group_id", groupID, "action", action.Type, "user_id", action.UserID, "error", actionErr)
					}
				}
			}
			cancel()
		}
	}
}
