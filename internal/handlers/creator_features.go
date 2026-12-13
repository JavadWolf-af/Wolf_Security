package handlers

import (
	"compress/gzip"
	"context"
	"fmt"
	"html"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/JavadWolf-af/Wolf_Security/internal/groupstore"
	"github.com/JavadWolf-af/Wolf_Security/internal/keyboards"
	"github.com/JavadWolf-af/Wolf_Security/internal/moderation"
	"github.com/JavadWolf-af/Wolf_Security/internal/serverinfo"
	"github.com/go-sql-driver/mysql"
	tele "gopkg.in/telebot.v4"
)

type creatorFeatureFlow struct {
	Action  string
	Body    string
	Message *tele.Message
}

func (h *Handler) setFeatureFlow(userID int64, flow creatorFeatureFlow) {
	h.featureMu.Lock()
	defer h.featureMu.Unlock()
	h.featureFlows[userID] = flow
}

func (h *Handler) featureFlowFor(userID int64) (creatorFeatureFlow, bool) {
	h.featureMu.Lock()
	defer h.featureMu.Unlock()
	flow, ok := h.featureFlows[userID]
	return flow, ok
}

func (h *Handler) clearFeatureFlow(userID int64) {
	h.featureMu.Lock()
	delete(h.featureFlows, userID)
	h.featureMu.Unlock()
}

func (h *Handler) setRestorePending(userID int64, path string) {
	h.featureMu.Lock()
	h.restorePending[userID] = path
	h.featureMu.Unlock()
}

func (h *Handler) restorePendingPath(userID int64) (string, bool) {
	h.featureMu.Lock()
	defer h.featureMu.Unlock()
	path, ok := h.restorePending[userID]
	return path, ok
}

func (h *Handler) clearRestorePending(userID int64) {
	h.featureMu.Lock()
	delete(h.restorePending, userID)
	h.featureMu.Unlock()
}

func (h *Handler) handleCreatorFeatureButton(c tele.Context, text string) (bool, error) {
	userID := c.Sender().ID
	switch text {
	case keyboards.CreatorStats, keyboards.CreatorBroadcast, keyboards.CreatorSecurity, keyboards.CreatorServer, keyboards.CreatorAudit, keyboards.CreatorBackup, keyboards.CreatorSettings:
		h.clearFeatureFlow(userID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	switch text {
	case keyboards.CreatorFeatureHelp:
		return true, c.Send(creatorFeaturesHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorFeatureBack()})
	case keyboards.CreatorBroadcastHelp:
		return true, c.Send(creatorBroadcastHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorBroadcastKeyboard()})
	case keyboards.CreatorBackupHelp:
		return true, c.Send(creatorBackupHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorBackupMenu()})
	case keyboards.CreatorSettingsHelp:
		maintenance, _ := h.owners.Setting(ctx, "maintenance_mode")
		return true, c.Send(creatorSettingsHelpText, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorSettingsKeyboard(strings.EqualFold(maintenance, "on"))})
	case keyboards.CreatorStats:
		active, inactive, groups, users, mandatory, err := h.owners.Overview(ctx)
		if err != nil {
			return true, c.Send("❌ دریافت آمار سامانه ناموفق بود.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorFeatureBack()})
		}
		ids, err := h.owners.GroupChatIDs(ctx)
		if err != nil {
			return true, c.Send("❌ دریافت فهرست گروه‌ها برای محاسبه آمار ناموفق بود.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorFeatureBack()})
		}
		var members, admins, special, warnings int64
		for _, groupID := range ids {
			db, openErr := h.groups.Open(ctx, groupID)
			if openErr != nil {
				h.log.Warn("open group database for creator statistics", "group_id", groupID, "error", openErr)
				continue
			}
			counts, countErr := moderation.NewRepository(db).Counts(ctx)
			if countErr != nil {
				h.log.Warn("count group records for creator statistics", "group_id", groupID, "error", countErr)
				continue
			}
			members += counts.Members
			admins += counts.Admins
			special += counts.Special
			warnings += counts.Warnings
		}
		msg := fmt.Sprintf("<b>📊 گزارش و آمار Wolf Security</b>\n\n👑 مالکان فعال: <code>%d</code>\n⛔ مالکان غیرفعال: <code>%d</code>\n🛡 گروه‌های فعال: <code>%d</code>\n👤 کاربران شناخته‌شده: <code>%d</code>\n📢 مقصدهای جوین اجباری فعال: <code>%d</code>\n\n<b>آمار تجمیعی گروه‌ها</b>\n👥 اعضای ثبت‌شده: <code>%d</code>\n🛡 مدیران ربات: <code>%d</code>\n⭐ کاربران ویژه فعال: <code>%d</code>\n⚠️ اخطارهای ثبت‌شده: <code>%d</code>", active, inactive, groups, users, mandatory, members, admins, special, warnings)
		return true, c.Send(msg, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorFeatureBack()})
	case keyboards.CreatorBroadcast:
		h.setFeatureFlow(userID, creatorFeatureFlow{Action: "broadcast"})
		return true, c.Send("📣 پیام همگانی را ارسال کنید. متن، عکس، ویدئو، فایل و سایر رسانه‌های قابل کپی پشتیبانی می‌شوند. پیام برای تمام مالکان فعال ثبت‌شده ارسال می‌شود.\n\nبرای بازگشت از دکمه زیر استفاده کنید.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorFlowKeyboard()})
	case keyboards.CreatorSecurity:
		active, inactive, groups, _, _, err := h.owners.Overview(ctx)
		if err != nil {
			return true, c.Send("❌ دریافت وضعیت دسترسی‌ها ناموفق بود.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorFeatureBack()})
		}
		owners, err := h.owners.ListOwners(ctx, 50)
		if err != nil {
			return true, c.Send("❌ دریافت فهرست مالکان ناموفق بود.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorFeatureBack()})
		}
		var b strings.Builder
		fmt.Fprintf(&b, "<b>🛡️ مدیریت امنیت و دسترسی</b>\n\n✅ مالکان فعال: <code>%d</code>\n⛔ مالکان غیرفعال: <code>%d</code>\n🛡 گروه‌های فعال: <code>%d</code>\n\n<b>وضعیت مالکان اخیر</b>", active, inactive, groups)
		for _, o := range owners {
			state := "⛔ غیرفعال"
			if o.Active {
				state = "✅ فعال"
			}
			name := strings.TrimSpace(o.FirstName + " " + o.LastName)
			if name == "" {
				name = "بدون نام"
			}
			fmt.Fprintf(&b, "\n• %s — <code>%d</code> — %s", html.EscapeString(name), o.TelegramID, state)
		}
		b.WriteString("\n\nبرای تغییر وضعیت هر مالک از بخش «مدیریت گروه‌ها» و دکمه‌های فعال‌سازی/غیرفعال‌سازی استفاده کنید.")
		return true, c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorFeatureBack()})
	case keyboards.CreatorServer:
		s := serverinfo.Read()
		if err := h.owners.DBPing(ctx); err != nil {
			return true, c.Send(fmt.Sprintf("<b>🖥️ مدیریت سرور</b>\n\n🏷 میزبان: <code>%s</code>\n⚙️ سیستم: <code>%s</code>\n🧠 CPU: <code>%s</code>\n💾 RAM: <code>%s</code>\n💿 دیسک: <code>%s</code>\n🧵 Goroutine: <code>%d</code>\n🗄 MySQL: ⛔ %s", html.EscapeString(s.Hostname), html.EscapeString(s.OSArch), html.EscapeString(s.CPU), html.EscapeString(s.Memory), html.EscapeString(s.Disk), runtime.NumGoroutine(), html.EscapeString(err.Error())), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorFeatureBack()})
		}
		return true, c.Send(fmt.Sprintf("<b>🖥️ مدیریت سرور</b>\n\n🏷 میزبان: <code>%s</code>\n⚙️ سیستم: <code>%s</code>\n🧠 CPU: <code>%s</code>\n💾 RAM: <code>%s</code>\n💿 دیسک: <code>%s</code>\n🧵 Goroutine: <code>%d</code>\n🗄 MySQL: ✅ متصل", html.EscapeString(s.Hostname), html.EscapeString(s.OSArch), html.EscapeString(s.CPU), html.EscapeString(s.Memory), html.EscapeString(s.Disk), runtime.NumGoroutine()), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorFeatureBack()})
	case keyboards.CreatorAudit:
		type auditView struct {
			At      time.Time
			Actor   int64
			Role    string
			Scope   string
			Action  string
			Details string
		}
		var all []auditView
		entries, err := h.owners.RecentAudit(ctx, 30)
		if err != nil {
			return true, c.Send("❌ دریافت گزارش رخدادها ناموفق بود.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorFeatureBack()})
		}
		for _, e := range entries {
			all = append(all, auditView{At: e.CreatedAt, Actor: e.ActorID, Scope: e.Scope, Action: e.Action, Details: e.Details})
		}
		groupIDs, groupErr := h.owners.GroupChatIDs(ctx)
		if groupErr == nil {
			for _, groupID := range groupIDs {
				db, openErr := h.groups.Open(ctx, groupID)
				if openErr != nil {
					h.log.Warn("open group database for audit", "group_id", groupID, "error", openErr)
					continue
				}
				logs, logErr := moderation.NewRepository(db).RecentLogs(ctx, 12)
				if logErr != nil {
					h.log.Warn("read group audit log", "group_id", groupID, "error", logErr)
					continue
				}
				for _, e := range logs {
					detail := e.Details
					if e.TargetID > 0 {
						detail = fmt.Sprintf("target=%d @%s | %s", e.TargetID, e.Username, detail)
					}
					all = append(all, auditView{At: e.CreatedAt, Actor: e.ActorID, Role: e.ActorRole, Scope: fmt.Sprintf("group %d", groupID), Action: e.Action, Details: detail})
				}
			}
		}
		sort.Slice(all, func(i, j int) bool { return all[i].At.After(all[j].At) })
		if len(all) > 15 {
			all = all[:15]
		}
		var b strings.Builder
		b.WriteString("<b>📜 آخرین رخدادهای سامانه و گروه‌ها</b>")
		if len(all) == 0 {
			b.WriteString("\n\nهنوز رخدادی ثبت نشده است.")
		}
		for _, e := range all {
			fmt.Fprintf(&b, "\n\n🕒 <code>%s</code>\n👤 <code>%d</code> (%s)\n📌 %s — %s\n📝 %s", e.At.Format("2006-01-02 15:04:05"), e.Actor, html.EscapeString(e.Role), html.EscapeString(e.Scope), html.EscapeString(e.Action), html.EscapeString(shortenText(e.Details, 120)))
		}
		return true, c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorFeatureBack()})
	case keyboards.CreatorBackup:
		return true, c.Send("<b>💾 پشتیبان‌گیری و بازیابی</b>\n\nپشتیبان‌گیری شامل دیتابیس مرکزی و دیتابیس تمام گروه‌های ثبت‌شده است.\nبرای بازیابی، فایل .sql یا .sql.gz را ارسال کنید؛ سپس تأیید جداگانه از شما گرفته می‌شود.", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorBackupMenu()})
	case keyboards.CreatorBackupNow:
		path, err := h.createFullBackup(ctx)
		if err != nil {
			h.log.Error("create database backup", "error", err)
			return true, c.Send("❌ ساخت پشتیبان ناموفق بود: "+html.EscapeString(err.Error()), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorBackupMenu()})
		}
		_ = h.owners.RecordAudit(ctx, userID, "database_backup_created", "system", filepath.Base(path))
		info, _ := os.Stat(path)
		if info != nil && info.Size() > 48*1024*1024 {
			return true, c.Send("⚠️ فایل پشتیبان از محدودیت ارسال تلگرام بزرگ‌تر است؛ فایل روی سرور ذخیره شد.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorBackupMenu()})
		}
		_, sendErr := h.bot.Send(c.Sender(), &tele.Document{File: tele.FromDisk(path), FileName: filepath.Base(path), Caption: "🐺 پشتیبان Wolf Security (دیتابیس مرکزی و گروه‌ها)"})
		if sendErr != nil {
			return true, c.Send("❌ ارسال فایل پشتیبان ناموفق بود؛ نسخه روی سرور ساخته شد.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorBackupMenu()})
		}
		return true, c.Send("✅ فایل پشتیبان برای شما ارسال شد.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorBackupMenu()})
	case keyboards.CreatorRestoreHelp:
		h.clearRestorePending(userID)
		h.setFeatureFlow(userID, creatorFeatureFlow{Action: "restore_wait"})
		return true, c.Send("♻️ فایل پشتیبان .sql یا .sql.gz را به همین گفتگوی خصوصی ارسال کنید. فقط فایل‌های حداکثر ۱۹ مگابایت پذیرفته می‌شوند. پس از دریافت، قبل از اجرای بازیابی تأیید جداگانه گرفته می‌شود.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorFlowKeyboard()})
	case keyboards.CreatorSettings:
		maintenance, _ := h.owners.Setting(ctx, "maintenance_mode")
		active := strings.EqualFold(maintenance, "on")
		status := "خاموش"
		if active {
			status = "روشن"
		}
		return true, c.Send("<b>⚙️ تنظیمات عمومی ربات</b>\n\n🚧 حالت تعمیرات: <b>"+status+"</b>\n\nدر حالت تعمیرات، کاربران و مالکان گروه امکان استفاده از ربات را ندارند؛ مالک سازنده همچنان دسترسی خواهد داشت.", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorSettingsKeyboard(active)})
	case keyboards.CreatorMaintenanceOn, keyboards.CreatorMaintenanceOff:
		value := "on"
		label := "فعال شد"
		if text == keyboards.CreatorMaintenanceOff {
			value, label = "off", "غیرفعال شد"
		}
		if err := h.owners.SetSetting(ctx, "maintenance_mode", value); err != nil {
			return true, c.Send("❌ ذخیره تنظیمات ناموفق بود.")
		}
		_ = h.owners.RecordAudit(ctx, userID, "maintenance_mode", "system", value)
		active := value == "on"
		return true, c.Send("✅ حالت تعمیرات "+label+".", &tele.SendOptions{ReplyMarkup: keyboards.CreatorSettingsKeyboard(active)})
	}
	return false, nil
}

func (h *Handler) handleCreatorFeatureInput(c tele.Context, flow creatorFeatureFlow, input string) error {
	if input == "/cancel" || input == "لغو" || input == "انصراف" || input == keyboards.CreatorBackStep {
		h.clearFeatureFlow(c.Sender().ID)
		if flow.Action == "restore_wait" {
			return c.Send("دریافت فایل پشتیبان لغو شد.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorBackupMenu()})
		}
		return c.Send("عملیات پیام همگانی لغو شد.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorPanel()})
	}
	if flow.Action == "restore_wait" {
		return c.Send("لطفاً فایل پشتیبان با پسوند .sql یا .sql.gz را ارسال کنید؛ برای بازگشت دکمه بازگشت را بزنید.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorFlowKeyboard()})
	}
	if flow.Action != "broadcast" {
		return nil
	}
	if strings.TrimSpace(input) == "" {
		return c.Send("متن پیام نمی‌تواند خالی باشد.")
	}
	h.setFeatureFlow(c.Sender().ID, creatorFeatureFlow{Action: "broadcast_confirm", Body: input, Message: c.Message()})
	return c.Send("<b>پیش‌نمایش پیام همگانی</b>\n\n"+html.EscapeString(input)+"\n\nبرای ارسال نهایی، دکمه تأیید ارسال را بزنید.", &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorBroadcastKeyboard()})
}

func (h *Handler) handleCreatorFeatureFlowButton(c tele.Context, text string) (bool, error) {
	flow, ok := h.featureFlowFor(c.Sender().ID)
	if !ok || flow.Action != "broadcast_confirm" {
		return false, nil
	}
	if text == keyboards.CreatorBroadcastCancel || text == keyboards.CreatorBackToPanel {
		h.clearFeatureFlow(c.Sender().ID)
		return true, c.Send("ارسال پیام همگانی لغو شد.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorPanel()})
	}
	if text != keyboards.CreatorBroadcastSend {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	owners, err := h.owners.ListAllOwners(ctx)
	if err != nil {
		return true, c.Send("❌ دریافت فهرست مالکان ناموفق بود.")
	}
	var sent, failed int
	for _, o := range owners {
		if !o.Active {
			continue
		}
		var sendErr error
		if flow.Message != nil {
			_, sendErr = h.bot.Copy(&tele.User{ID: o.TelegramID}, flow.Message)
		} else {
			_, sendErr = h.bot.Send(&tele.User{ID: o.TelegramID}, flow.Body)
		}
		if sendErr != nil {
			failed++
		} else {
			sent++
		}
		time.Sleep(45 * time.Millisecond)
	}
	h.clearFeatureFlow(c.Sender().ID)
	_ = h.owners.RecordAudit(ctx, c.Sender().ID, "broadcast", "owners", fmt.Sprintf("sent=%d failed=%d", sent, failed))
	return true, c.Send(fmt.Sprintf("✅ ارسال همگانی پایان یافت.\n\n📨 موفق: %d\n⚠️ ناموفق: %d", sent, failed), &tele.SendOptions{ReplyMarkup: keyboards.CreatorPanel()})
}

// handleCreatorBroadcastMedia captures Telegram media messages during a broadcast flow.
// The original message is copied so captions, entities and media stay intact.
func (h *Handler) handleCreatorBroadcastMedia(c tele.Context) error {
	if c.Chat() != nil && (c.Chat().Type == tele.ChatGroup || c.Chat().Type == tele.ChatSuperGroup) {
		return h.cacheGroupSender(c)
	}
	if c.Chat() == nil || c.Chat().Type != tele.ChatPrivate || c.Sender() == nil || c.Sender().ID != h.cfg.SuperOwnerID {
		return nil
	}
	flow, ok := h.featureFlowFor(c.Sender().ID)
	if !ok || flow.Action != "broadcast" {
		return nil
	}
	msg := c.Message()
	if msg == nil {
		return nil
	}
	flow.Action = "broadcast_confirm"
	flow.Message = msg
	flow.Body = strings.TrimSpace(msg.Caption)
	h.setFeatureFlow(c.Sender().ID, flow)
	preview := "<b>پیش‌نمایش پیام همگانی</b>\n\nرسانه انتخاب شد. "
	if flow.Body != "" {
		preview += "\n📝 " + html.EscapeString(flow.Body)
	} else {
		preview += "\nکپشن ندارد؛ رسانه بدون تغییر ارسال می‌شود."
	}
	preview += "\n\nبرای ارسال به همه مالکان فعال، دکمه تأیید ارسال را بزنید."
	return c.Send(preview, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorBroadcastKeyboard()})
}

func (h *Handler) handleCreatorDocument(c tele.Context) error {
	if c.Chat() != nil && (c.Chat().Type == tele.ChatGroup || c.Chat().Type == tele.ChatSuperGroup) {
		return h.cacheGroupSender(c)
	}
	if c.Chat() != nil && c.Chat().Type == tele.ChatPrivate && c.Sender() != nil && c.Sender().ID == h.cfg.SuperOwnerID {
		if flow, ok := h.featureFlowFor(c.Sender().ID); ok && flow.Action == "broadcast" {
			return h.handleCreatorBroadcastMedia(c)
		}
	}
	return h.receiveRestoreDocument(c)
}

func (h *Handler) receiveRestoreDocument(c tele.Context) error {
	if c.Chat() == nil || c.Chat().Type != tele.ChatPrivate || c.Sender() == nil || c.Sender().ID != h.cfg.SuperOwnerID {
		return nil
	}
	flow, ok := h.featureFlowFor(c.Sender().ID)
	if !ok || flow.Action != "restore_wait" {
		return nil
	}
	msg := c.Message()
	if msg == nil || msg.Document == nil {
		return nil
	}
	doc := msg.Document
	name := strings.ToLower(doc.FileName)
	if !strings.HasSuffix(name, ".sql") && !strings.HasSuffix(name, ".sql.gz") {
		return c.Send("❌ فقط فایل .sql یا .sql.gz پذیرفته می‌شود.")
	}
	if doc.FileSize <= 0 || doc.FileSize > 19*1024*1024 {
		return c.Send("❌ حجم فایل باید کمتر از ۱۹ مگابایت باشد.")
	}
	file, err := h.bot.FileByID(doc.FileID)
	if err != nil {
		return c.Send("❌ دریافت اطلاعات فایل از تلگرام ناموفق بود.")
	}
	suffix := ".sql"
	if strings.HasSuffix(name, ".sql.gz") {
		suffix = ".sql.gz"
	}
	path := filepath.Join(os.TempDir(), fmt.Sprintf("wolf-restore-%d-%d%s", c.Sender().ID, time.Now().UnixNano(), suffix))
	if err := h.bot.Download(&file, path); err != nil {
		return c.Send("❌ دانلود فایل پشتیبان ناموفق بود.")
	}
	h.setRestorePending(c.Sender().ID, path)
	h.clearFeatureFlow(c.Sender().ID)
	return c.Send("⚠️ فایل دریافت شد. بازیابی ممکن است داده‌های دیتابیس‌های فعلی را جایگزین کند. فقط اگر از منبع فایل مطمئن هستید، «تأیید بازیابی» را ارسال کنید. برای لغو «لغو بازیابی» را بفرستید.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorRestoreConfirmKeyboard()})
}

func (h *Handler) createFullBackup(ctx context.Context) (string, error) {
	cfg, err := mysql.ParseDSN(h.cfg.MySQLDSN)
	if err != nil {
		return "", err
	}
	if cfg.Net != "tcp" {
		return "", fmt.Errorf("only TCP MySQL DSN is supported for CLI backup")
	}
	host, port := cfg.Addr, "3306"
	if hpos := strings.LastIndex(cfg.Addr, ":"); hpos >= 0 {
		host, port = cfg.Addr[:hpos], cfg.Addr[hpos+1:]
	}
	if cfg.DBName == "" {
		return "", fmt.Errorf("central MySQL database name is empty")
	}
	ids, err := h.owners.GroupChatIDs(ctx)
	if err != nil {
		return "", err
	}
	databases := []string{cfg.DBName}
	for _, id := range ids {
		databases = append(databases, groupstore.DatabaseName(id))
	}
	backupDir := filepath.Join(filepath.Dir(h.cfg.GroupStorage), "backups")
	if err := os.MkdirAll(backupDir, 0700); err != nil {
		return "", err
	}
	path := filepath.Join(backupDir, "wolf-security-"+time.Now().Format("20060102-150405")+".sql.gz")
	out, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", err
	}
	gz := gzip.NewWriter(out)
	for _, databaseName := range databases {
		args := []string{"--host=" + host, "--port=" + port, "--user=" + cfg.User, "--single-transaction", "--quick", "--routines", "--triggers", "--no-tablespaces", "--databases", databaseName}
		cmd := exec.CommandContext(ctx, "mysqldump", args...)
		cmd.Env = append(os.Environ(), "MYSQL_PWD="+cfg.Passwd)
		cmd.Stdout = gz
		var stderr strings.Builder
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			_ = gz.Close()
			_ = out.Close()
			_ = os.Remove(path)
			return "", fmt.Errorf("mysqldump %s: %s: %w", databaseName, strings.TrimSpace(stderr.String()), err)
		}
	}
	if err := gz.Close(); err != nil {
		_ = out.Close()
		_ = os.Remove(path)
		return "", err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(path)
		return "", err
	}
	return path, nil
}

func (h *Handler) restoreBackup(c tele.Context, path string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cfg, err := mysql.ParseDSN(h.cfg.MySQLDSN)
	if err != nil {
		return c.Send("❌ تنظیمات MySQL قابل خواندن نیست.")
	}
	host, port := cfg.Addr, "3306"
	if hpos := strings.LastIndex(cfg.Addr, ":"); hpos >= 0 {
		host, port = cfg.Addr[:hpos], cfg.Addr[hpos+1:]
	}
	cmd := exec.CommandContext(ctx, "mysql", "--host="+host, "--port="+port, "--user="+cfg.User)
	cmd.Env = append(os.Environ(), "MYSQL_PWD="+cfg.Passwd)
	file, err := os.Open(path)
	if err != nil {
		return c.Send("❌ فایل پشتیبان پیدا نشد.")
	}
	defer file.Close()
	var reader io.Reader = file
	if strings.HasSuffix(strings.ToLower(path), ".gz") {
		gz, e := gzip.NewReader(file)
		if e != nil {
			return c.Send("❌ فایل فشرده معتبر نیست.")
		}
		defer gz.Close()
		reader = gz
	}
	cmd.Stdin = reader
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return c.Send("❌ بازیابی ناموفق بود: "+html.EscapeString(strings.TrimSpace(stderr.String())), &tele.SendOptions{ParseMode: tele.ModeHTML})
	}
	h.clearRestorePending(c.Sender().ID)
	h.clearFeatureFlow(c.Sender().ID)
	_ = os.Remove(path)
	// Restored databases replace schemas under existing connections. Close cached
	// per-group pools so subsequent requests reconnect against restored tables.
	if closeErr := h.groups.Close(); closeErr != nil {
		h.log.Warn("close group database pools after restore", "error", closeErr)
	}
	_ = h.owners.RecordAudit(ctx, c.Sender().ID, "database_restore", "system", filepath.Base(path))
	return c.Send("✅ عملیات بازیابی دیتابیس پایان یافت. اتصال‌های دیتابیس گروه‌ها در درخواست بعدی دوباره ساخته می‌شوند.", &tele.SendOptions{ReplyMarkup: keyboards.CreatorPanel()})
}
