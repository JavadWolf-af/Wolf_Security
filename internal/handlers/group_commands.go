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

	command, args, isCommand := parseGroupModerationCommand(msg.Text)
	if !isCommand {
		// Store every ordinary text sender so later @username lookups work
		// without asking members to start the bot in private.
		return h.cacheGroupSender(c)
	}

	sender := c.Sender()
	isCreator := sender.ID == h.cfg.SuperOwnerID
	h.log.Info("group command received", "group_id", c.Chat().ID, "sender_id", sender.ID,
		"is_super_owner", isCreator, "command", command)

	if command == "راهنما" || command == "دستورات" {
		help := groupModerationHelpText()
		if isCreator {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			if err := h.groups.Provision(ctx, c.Chat().ID); err != nil {
				h.log.Error("provision creator group while opening help", "group_id", c.Chat().ID, "error", err)
				help += "\n\n⚠️ آماده‌سازی دیتابیس این گروه ناموفق بود؛ دسترسی CREATE در MySQL را بررسی کنید."
			}
			cancel()
		}
		return h.replyGroup(c, help)
	}
	if command == "شناسه من" {
		status := "⛔ شما با شناسه مالک سازنده در .env مطابقت ندارید."
		if isCreator {
			ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
			if err := h.groups.Provision(ctx, c.Chat().ID); err != nil {
				h.log.Error("provision creator group during identity check", "group_id", c.Chat().ID, "error", err)
				status = "✅ شناسه مالک سازنده درست است؛ اما ساخت دیتابیس اختصاصی گروه ناموفق بود."
			} else {
				status = "✅ شما به‌عنوان مالک سازنده شناسایی شدید؛ مقام مدیریتی تلگرام لازم نیست."
			}
			cancel()
		}
		return h.replyGroup(c, fmt.Sprintf("🆔 شناسه عددی تلگرام شما: <code>%d</code>\n%s", sender.ID, status))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	registered, registrationErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID)
	if registrationErr != nil {
		if !isCreator {
			return h.replyGroup(c, fmt.Sprintf("⛔ این گروه هنوز توسط سازنده در Wolf Security ثبت نشده است.\n\nشناسه حساب شما: <code>%d</code>\nاگر شما سازنده هستید، مقدار <code>SUPER_OWNER_ID</code> در فایل .env را با شناسه عددی خود بررسی کنید.", sender.ID))
		}
		if !errors.Is(registrationErr, sql.ErrNoRows) {
			h.log.Error("find group registration for creator command", "group_id", c.Chat().ID, "sender_id", sender.ID, "error", registrationErr)
			return h.replyGroup(c, "⚠️ خواندن اطلاعات ثبت گروه ناموفق بود. اتصال MySQL را بررسی کنید.")
		}
		// The configured creator may moderate a group even when it has not
		// been assigned to a group owner yet. Provision its isolated store now.
		if err := h.groups.Provision(ctx, c.Chat().ID); err != nil {
			h.log.Error("provision creator-managed group", "group_id", c.Chat().ID, "error", err)
			return h.replyGroup(c, "❌ ساخت دیتابیس اختصاصی این گروه ناموفق بود. مجوز CREATE در MySQL را بررسی کنید.")
		}
		registered = owner.Owner{}
	}

	if !isCreator {
		if maintenance, e := h.owners.Setting(ctx, "maintenance_mode"); e == nil && strings.EqualFold(maintenance, "on") {
			return h.replyGroup(c, "🚧 ربات در حالت تعمیرات است و دستورات مدیریتی موقتاً غیرفعال هستند.")
		}
	}

	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil && isCreator {
		if provisionErr := h.groups.Provision(ctx, c.Chat().ID); provisionErr == nil {
			db, err = h.groups.Open(ctx, c.Chat().ID)
		}
	}
	if err != nil {
		h.log.Error("open group moderation database", "group_id", c.Chat().ID, "sender_id", sender.ID, "error", err)
		return h.replyGroup(c, "❌ اتصال به دیتابیس اختصاصی گروه ناموفق بود.")
	}
	repo := moderation.NewRepository(db)
	_ = repo.UpsertMember(ctx, moderation.Member{
		TelegramID: sender.ID,
		Username:   sender.Username,
		Name:       strings.TrimSpace(sender.FirstName + " " + sender.LastName),
	})

	role, allowed, err := h.groupActorRole(ctx, repo, registered, sender.ID)
	if err != nil {
		h.log.Error("resolve group actor role", "group_id", c.Chat().ID, "sender_id", sender.ID, "configured_super_owner_id", h.cfg.SuperOwnerID, "error", err)
		return h.replyGroup(c, "⚠️ بررسی مجوز اجرای دستور ناموفق بود.")
	}
	if !allowed {
		h.log.Warn("unauthorized moderation command", "group_id", c.Chat().ID, "sender_id", sender.ID, "configured_super_owner_id", h.cfg.SuperOwnerID, "command", command)
		return h.replyGroup(c, fmt.Sprintf("⛔ شما مجوز اجرای دستورات مدیریتی Wolf Security را ندارید.\nشناسه عددی حساب شما: <code>%d</code>\nاگر باید مالک سازنده باشید، مقدار <code>SUPER_OWNER_ID</code> در .env را بررسی کنید.", sender.ID))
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
	if (registered.TelegramID > 0 && target.TelegramID == registered.TelegramID) || target.TelegramID == h.cfg.SuperOwnerID || (h.bot.Me != nil && target.TelegramID == h.bot.Me.ID) {
		return h.replyGroup(c, "⛔ این حساب محافظت‌شده است و این عملیات روی آن اجرا نمی‌شود.")
	}
	if role == "admin" {
		isTargetAdmin, adminErr := repo.IsAdmin(ctx, target.TelegramID)
		if adminErr != nil {
			return h.replyGroup(c, "⚠️ بررسی سطح دسترسی کاربر هدف ناموفق بود.")
		}
		if isTargetAdmin && (command == "بن" || command == "سیک" || command == "کیک" || command == "اخراج" || command == "سکوت" || command == "اخطار") {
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

func groupModerationHelpText() string {
	return "<b>🐺 راهنمای دستورات Wolf Security در گروه</b>\n\n" +
		"<b>مدیران ربات</b>\n<code>تنظیم مدیر</code> — ریپلای، یا <code>تنظیم مدیر @username</code> / شناسه عددی\n<code>فهرست مدیران</code>\n<code>حذف مدیر</code> — ریپلای یا هدف بعد از دستور\n\n" +
		"<b>کاربران ویژه</b>\n<code>تنظیم ویژه</code> — نامحدود؛ با ریپلای یا هدف بعد از دستور\n<code>تنظیم ویژه 60</code> — ۶۰ دقیقه با ریپلای؛ یا <code>تنظیم ویژه 60 @username</code>\n<code>فهرست ویژه</code>\n<code>حذف ویژه</code>\n\n" +
		"<b>مدیریت اعضا</b>\n<code>بن</code> / <code>سیک</code> / <code>اخراج</code> — دائمی\n<code>بن 60</code> / <code>سیک 60</code> / <code>اخراج 60</code> — ۶۰ دقیقه با ریپلای؛ یا <code>بن @username 60</code> / <code>بن 123456789 60</code>\n<code>سکوت</code> — دائمی\n<code>سکوت 60</code> — ۶۰ دقیقه با ریپلای یا همراه هدف\n<code>اخطار</code> — با ریپلای، بدون علت\n<code>اخطار تبلیغ</code> — با ریپلای و علت؛ یا <code>اخطار @username تبلیغ</code>\n\n" +
		"<b>تعیین هدف</b>\nمی‌توانید روی پیام کاربر ریپلای کنید یا شناسه عددی/@username را بعد از دستور بنویسید. نمونه: <code>بن @username 60</code>، <code>بن 123456789 60</code>، <code>سکوت @username</code>، <code>تنظیم مدیر @username</code>. نیازی به /start نیست؛ اما برای شناسایی یوزرنیم، ربات باید قبلاً آن شخص را در همین گروه دیده باشد (پیام متنی/رسانه‌ای یا ورود به گروه) یا او مدیر تلگرامی گروه باشد. برای یوزرنیم کاملاً ناشناخته، از ریپلای یا شناسه عددی استفاده کنید؛ Bot API جستجوی سراسری کاربران با یوزرنیم ندارد.\n\n<code>راهنما</code> / <code>دستورات</code> — نمایش این راهنما\n<code>شناسه من</code> — نمایش شناسه و بررسی شناسایی مالک سازنده"
}

func parseGroupModerationCommand(raw string) (string, []string, bool) {
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) == 0 {
		return "", nil, false
	}
	joined := strings.Join(fields, " ")
	commands := []string{
		"فهرست مدیران", "تنظیم مدیر", "حذف مدیر", "فهرست ویژه", "تنظیم ویژه", "حذف ویژه",
		"اخطار", "بن", "سیک", "کیک", "اخراج", "سکوت", "راهنما", "دستورات", "شناسه من",
	}
	for _, command := range commands {
		if joined == command {
			return command, nil, true
		}
		if strings.HasPrefix(joined, command+" ") {
			args := strings.Fields(strings.TrimSpace(strings.TrimPrefix(joined, command)))
			return command, args, true
		}
	}
	return "", nil, false
}

func (h *Handler) groupActorRole(ctx context.Context, repo *moderation.Repository, registered owner.Owner, actorID int64) (string, bool, error) {
	// The creator bypasses Telegram role checks in any group where their
	// account sends a command; the bot still needs Telegram rights to execute actions.
	if actorID == h.cfg.SuperOwnerID {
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
		_ = repo.UpsertMember(ctx, target)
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

	if isDurationCommand {
		usernameIndex := -1
		for i, token := range work {
			if strings.HasPrefix(token, "@") || (!isNumericToken(token) && validGroupUsername(token)) {
				usernameIndex = i
				break
			}
		}
		if usernameIndex >= 0 {
			// With a username, the other numeric token is unambiguously minutes.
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
		} else if len(work) == 1 {
			// A short single number is treated as minutes unless it is verifiably
			// a member ID in this group. This keeps "بن 60" from targeting a
			// nonexistent user while still accepting every numeric ID we can verify.
			digits := normalizeTelegramDigits(work[0])
			if numericID, ok := parsePositiveMinutes(work[0]); ok && len(digits) <= 6 && !h.isKnownGroupMemberID(ctx, repo, msg.Chat.ID, numericID) {
				return target, 0, "", errors.New("مدت وارد شده اما کاربر هدف مشخص نیست؛ روی پیام کاربر ریپلای کنید یا شناسه/@username را هم اضافه کنید")
			}
		} else if len(work) == 2 {
			// Accept both "بن 60 123456789" and "بن 123456789 60".
			// Telegram user IDs are normally longer than minute values; cached
			// members take precedence when both numeric values are long.
			firstID, firstOK := parsePositiveMinutes(work[0])
			secondID, secondOK := parsePositiveMinutes(work[1])
			if firstOK && secondOK {
				firstKnown := h.isKnownGroupMemberID(ctx, repo, msg.Chat.ID, firstID)
				secondKnown := h.isKnownGroupMemberID(ctx, repo, msg.Chat.ID, secondID)
				firstLen := len(normalizeTelegramDigits(work[0]))
				secondLen := len(normalizeTelegramDigits(work[1]))
				durationIndex := 1 // default: target first, duration second
				switch {
				case firstKnown && !secondKnown:
					durationIndex = 1
				case secondKnown && !firstKnown:
					durationIndex = 0
				case firstLen < 7 && secondLen >= 7:
					durationIndex = 0
				case secondLen < 7 && firstLen >= 7:
					durationIndex = 1
				}
				minutes = firstID
				if durationIndex == 1 {
					minutes = secondID
					work = work[:1]
				} else {
					work = work[1:]
				}
			}
		} else if len(work) > 2 {
			// For longer input, prefer a clearly named target and remove the
			// first other positive integer as the duration.
			for i, token := range work {
				if n, ok := parsePositiveMinutes(token); ok {
					minutes = n
					work = append(work[:i], work[i+1:]...)
					break
				}
			}
		}
	}

	mentioned, mentionText, hasTextMention := userFromTextMention(msg)
	var targetToken string
	if command == "اخطار" {
		if len(work) == 0 && !hasTextMention {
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
		if targetIndex >= 0 {
			targetToken = work[targetIndex]
			reasonParts := append([]string(nil), work[:targetIndex]...)
			reasonParts = append(reasonParts, work[targetIndex+1:]...)
			reason = strings.TrimSpace(strings.Join(reasonParts, " "))
		} else if hasTextMention {
			target = mentioned
			_ = repo.UpsertMember(ctx, target)
			reason = strings.TrimSpace(strings.Replace(strings.Join(work, " "), mentionText, "", 1))
			return target, minutes, reason, nil
		} else {
			return target, 0, "", errors.New("هدف اخطار مشخص نیست؛ از ریپلای یا شناسه عددی/@username استفاده کنید")
		}
	} else {
		if len(work) == 0 {
			if hasTextMention {
				_ = repo.UpsertMember(ctx, mentioned)
				return mentioned, minutes, "", nil
			}
			return target, minutes, "", errors.New("کاربر هدف مشخص نشده است؛ روی پیام او ریپلای کنید یا @username/شناسه عددی را اضافه کنید")
		}
		joinedWork := strings.Join(work, " ")
		if hasTextMention && mentionText != "" && strings.Contains(joinedWork, mentionText) {
			_ = repo.UpsertMember(ctx, mentioned)
			return mentioned, minutes, "", nil
		}
		targetToken = strings.TrimSpace(work[len(work)-1])
	}

	if strings.HasPrefix(targetToken, "@") || (validGroupUsername(targetToken) && !isNumericToken(targetToken)) {
		username := strings.TrimPrefix(targetToken, "@")
		m, err := h.resolveKnownGroupUsername(ctx, repo, msg.Chat.ID, username)
		if err != nil {
			return target, 0, "", errors.New("این یوزرنیم هنوز در اطلاعات گروه ثبت نشده است؛ کاربر نیازی به /start ندارد، فقط باید پس از فعال بودن ربات یک پیام در گروه بفرستد تا شناخته شود. راه فوری: روی پیام او ریپلای کنید یا شناسه عددی‌اش را وارد کنید. تلگرام جستجوی سراسری کاربر فقط با یوزرنیم را به ربات‌ها نمی‌دهد")
		}
		target = m
	} else {
		id, ok := parsePositiveMinutes(targetToken)
		if !ok {
			return target, 0, "", errors.New("شناسه کاربر معتبر نیست؛ از شناسه عددی یا @username شناخته‌شده استفاده کنید")
		}
		target = moderation.Member{TelegramID: id}
		if m, lookupErr := repo.FindMemberByID(ctx, id); lookupErr == nil {
			target = m
		}
	}
	_ = repo.UpsertMember(ctx, target)
	return target, minutes, reason, nil
}

func (h *Handler) isKnownGroupMemberID(ctx context.Context, repo *moderation.Repository, groupID, userID int64) bool {
	if userID <= 0 {
		return false
	}
	if _, err := repo.FindMemberByID(ctx, userID); err == nil {
		return true
	}
	member, err := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, &tele.User{ID: userID})
	if err != nil {
		return false
	}
	return member.Role != tele.Left && member.Role != tele.Kicked && !(member.Role == tele.Restricted && !member.Member)
}

func userFromTextMention(msg *tele.Message) (moderation.Member, string, bool) {
	if msg == nil {
		return moderation.Member{}, "", false
	}
	for _, entity := range msg.Entities {
		if entity.Type != tele.EntityTMention || entity.User == nil {
			continue
		}
		u := entity.User
		return moderation.Member{
			TelegramID: u.ID,
			Username:   u.Username,
			Name:       strings.TrimSpace(u.FirstName + " " + u.LastName),
		}, strings.TrimSpace(msg.EntityText(entity)), true
	}
	return moderation.Member{}, "", false
}

func (h *Handler) resolveKnownGroupUsername(ctx context.Context, repo *moderation.Repository, groupID int64, username string) (moderation.Member, error) {
	if member, err := repo.FindMemberByUsername(ctx, username); err == nil {
		return member, nil
	}
	// AdminsOf can identify a group administrator by username even if that
	// administrator has not posted a regular message since the bot joined.
	if admins, err := h.bot.AdminsOf(&tele.Chat{ID: groupID}); err == nil {
		for _, admin := range admins {
			if admin.User != nil && strings.EqualFold(admin.User.Username, strings.TrimPrefix(username, "@")) {
				u := admin.User
				member := moderation.Member{TelegramID: u.ID, Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName)}
				_ = repo.UpsertMember(ctx, member)
				return member, nil
			}
		}
	}
	if user, err := h.owners.FindBotUserByUsername(ctx, username); err == nil {
		member := moderation.Member{TelegramID: user.TelegramID, Username: user.Username, Name: strings.TrimSpace(user.FirstName + " " + user.LastName)}
		_ = repo.UpsertMember(ctx, member)
		return member, nil
	}
	return moderation.Member{}, moderation.ErrMemberNotFound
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
	rights := tele.Rights{
		CanSendMessages: false, CanSendAudios: false, CanSendDocuments: false,
		CanSendPhotos: false, CanSendVideos: false, CanSendVideoNotes: false,
		CanSendVoiceNotes: false, CanSendPolls: false, CanSendOther: false,
		CanAddPreviews: false, Independent: true,
	}
	var previous *moderation.ScheduledAction
	if minutes == 0 {
		var err error
		previous, err = repo.FindSchedule(ctx, "unmute", target.TelegramID)
		if err != nil {
			return "", fmt.Errorf("خواندن زمان‌بندی قبلی سکوت ناموفق بود: %w", err)
		}
		if err := repo.CancelSchedule(ctx, "unmute", target.TelegramID); err != nil {
			return "", fmt.Errorf("حذف زمان‌بندی قبلی سکوت ناموفق بود: %w", err)
		}
	}

	if err := h.bot.Restrict(&tele.Chat{ID: groupID}, &tele.ChatMember{User: &tele.User{ID: target.TelegramID}, RestrictedUntil: tele.Forever(), Rights: rights}); err != nil {
		if previous != nil {
			_ = repo.Schedule(ctx, previous.Type, previous.UserID, previous.ActorID, previous.ExecuteAtUnix)
		}
		return "", fmt.Errorf("تلگرام درخواست سکوت را نپذیرفت: %w", err)
	}

	if minutes > 0 {
		if err := repo.Schedule(ctx, "unmute", target.TelegramID, actorID, until); err != nil {
			_ = h.bot.Restrict(&tele.Chat{ID: groupID}, &tele.ChatMember{User: &tele.User{ID: target.TelegramID}, Rights: tele.NoRestrictions()})
			return "", fmt.Errorf("ذخیره زمان رفع سکوت ناموفق بود؛ برای جلوگیری از سکوت دائمی ناخواسته، محدودیت برداشته شد: %w", err)
		}
		_ = repo.Log(ctx, moderation.LogEntry{ActorID: actorID, ActorRole: role, Action: "temporary_mute", TargetID: target.TelegramID, Username: target.Username, Details: fmt.Sprintf("%d minutes; until %s", minutes, time.Unix(until, 0).Format(time.RFC3339))})
		return fmt.Sprintf("🔇 %s به مدت %d دقیقه سکوت شد.\n⏰ رفع سکوت خودکار: <code>%s</code>", html.EscapeString(memberDisplay(target)), minutes, time.Unix(until, 0).Format("2006-01-02 15:04:05")), nil
	}

	_ = repo.Log(ctx, moderation.LogEntry{ActorID: actorID, ActorRole: role, Action: "permanent_mute", TargetID: target.TelegramID, Username: target.Username, Details: "permanent"})
	return "🔇 " + html.EscapeString(memberDisplay(target)) + " به‌صورت دائمی سکوت شد.", nil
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
			ids, err := h.owners.GroupChatIDs(runCtx)
			if err != nil {
				h.log.Error("load groups for scheduled moderation", "error", err)
				cancel()
				continue
			}
			provisioned, provisionedErr := h.groups.ProvisionedChatIDs()
			if provisionedErr != nil {
				h.log.Warn("list provisioned group storage for scheduled moderation", "error", provisionedErr)
			}
			seenGroups := make(map[int64]struct{}, len(ids)+len(provisioned))
			allGroupIDs := make([]int64, 0, len(ids)+len(provisioned))
			for _, groupID := range append(ids, provisioned...) {
				if _, exists := seenGroups[groupID]; exists {
					continue
				}
				seenGroups[groupID] = struct{}{}
				allGroupIDs = append(allGroupIDs, groupID)
			}
			for _, groupID := range allGroupIDs {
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
						actionErr = h.bot.Restrict(&tele.Chat{ID: groupID}, &tele.ChatMember{User: &tele.User{ID: action.UserID}, Rights: tele.NoRestrictions()})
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
