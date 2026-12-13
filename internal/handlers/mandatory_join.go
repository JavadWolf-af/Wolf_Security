package handlers

import (
	"context"
	"fmt"
	"html"
	"strings"
	"time"

	"github.com/JavadWolf-af/Wolf_Security/internal/keyboards"
	"github.com/JavadWolf-af/Wolf_Security/internal/owner"
	tele "gopkg.in/telebot.v4"
)

const mandatoryPromptCooldown = 60 * time.Second

// mandatoryChatURL returns the configured invite URL, or a public t.me link.
func mandatoryChatURL(chat owner.MandatoryChat) string {
	if link := strings.TrimSpace(chat.InviteURL); link != "" {
		return link
	}
	username := strings.TrimPrefix(strings.TrimSpace(chat.Username), "@")
	if username != "" {
		return "https://t.me/" + username
	}
	return ""
}

func mandatoryJoinTitle(chat owner.MandatoryChat) string {
	title := strings.TrimSpace(chat.Title)
	if title == "" {
		title = "کانال یا گروه پشتیبانی"
	}
	return title
}

func mandatoryJoinMarkup(chats []owner.MandatoryChat) *tele.ReplyMarkup {
	markup := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, len(chats))
	for _, chat := range chats {
		link := mandatoryChatURL(chat)
		if link == "" {
			continue
		}
		label := "🔗 عضویت در " + mandatoryJoinTitle(chat)
		if len([]rune(label)) > 60 {
			label = string([]rune(label)[:59]) + "…"
		}
		button := markup.URL(label, link)
		button.Style = tele.ButtonStyleSuccess
		rows = append(rows, markup.Row(button))
	}
	if len(rows) == 0 {
		return nil
	}
	markup.Inline(rows...)
	return markup
}

func mandatoryJoinPromptText(chats []owner.MandatoryChat) string {
	var b strings.Builder
	b.WriteString("🔒 <b>عضویت اجباری در کانال‌ها و گروه‌های پشتیبانی</b>\n\n")
	b.WriteString("برای استفاده از Wolf Security، ابتدا باید عضو تمام مقصدهای زیر شوید:\n")
	for _, chat := range chats {
		fmt.Fprintf(&b, "\n• <b>%s</b>", html.EscapeString(mandatoryJoinTitle(chat)))
		if mandatoryChatURL(chat) == "" {
			b.WriteString(" — <i>لینک عضویت ثبت نشده است؛ با سازنده ربات تماس بگیرید.</i>")
		}
	}
	b.WriteString("\n\nپس از عضویت در همه مقصدها، دکمه سبز «تأیید عضویت» را بزنید.")
	return b.String()
}

// sendMandatoryJoinPrompt sends the URL keyboard and confirmation Reply Keyboard
// as two messages because Telegram allows only one reply_markup per message.
func (h *Handler) sendMandatoryJoinPrompt(c tele.Context, chats []owner.MandatoryChat) error {
	if err := c.Send(mandatoryJoinPromptText(chats), &tele.SendOptions{
		ParseMode:             tele.ModeHTML,
		ReplyMarkup:           mandatoryJoinMarkup(chats),
		DisableWebPagePreview: true,
	}); err != nil {
		return err
	}
	return c.Send("⚡ پس از عضویت در تمام کانال‌ها و گروه‌های بالا، عضویت خود را بررسی کنید.", &tele.SendOptions{
		ReplyMarkup: keyboards.MandatoryJoinConfirmKeyboard(),
	})
}

func (h *Handler) sendMandatoryJoinPromptToUser(userID int64, chats []owner.MandatoryChat) error {
	user := &tele.User{ID: userID}
	if _, err := h.bot.Send(user, mandatoryJoinPromptText(chats), &tele.SendOptions{
		ParseMode:             tele.ModeHTML,
		ReplyMarkup:           mandatoryJoinMarkup(chats),
		DisableWebPagePreview: true,
	}); err != nil {
		return err
	}
	_, err := h.bot.Send(user, "⚡ پس از عضویت در تمام کانال‌ها و گروه‌های بالا، عضویت خود را بررسی کنید.", &tele.SendOptions{
		ReplyMarkup: keyboards.MandatoryJoinConfirmKeyboard(),
	})
	return err
}

func (h *Handler) handleMandatoryJoinConfirm(c tele.Context) error {
	if c.Chat() == nil || c.Chat().Type != tele.ChatPrivate || c.Sender() == nil {
		return nil
	}
	user := c.Sender()
	if user.ID == h.cfg.SuperOwnerID {
		return c.Send(h.creatorDashboard(user), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: keyboards.CreatorPanel()})
	}

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if _, err := h.owners.RecordStart(ctx, user.ID, user.Username, user.FirstName, user.LastName); err != nil {
		h.log.Error("record user after mandatory confirmation", "user_id", user.ID, "error", err)
	}
	if maintenance, err := h.owners.Setting(ctx, "maintenance_mode"); err == nil && strings.EqualFold(maintenance, "on") {
		return c.Send("🚧 ربات موقتاً در حالت تعمیرات است. لطفاً بعداً دوباره تلاش کنید.", &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
	}

	unjoined, err := h.verifyMandatoryMembership(user.ID)
	if err != nil {
		h.log.Error("verify mandatory membership after confirmation", "user_id", user.ID, "error", err)
		return c.Send("⚠️ بررسی عضویت ناموفق بود. لطفاً چند لحظه بعد دوباره تلاش کنید.")
	}
	if len(unjoined) > 0 {
		return h.sendMandatoryJoinPrompt(c, unjoined)
	}
	if err := c.Send("✅ عضویت شما در تمام مقصدهای اجباری تأیید شد.", &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}}); err != nil {
		return err
	}
	return h.sendStartDestination(c, user)
}

func chatMemberIsPresent(member *tele.ChatMember) bool {
	if member == nil {
		return false
	}
	switch member.Role {
	case tele.Creator, tele.Administrator, tele.Member:
		return true
	case tele.Restricted:
		return member.Member
	default:
		return false
	}
}

func (h *Handler) handleMandatoryChatMemberUpdate(c tele.Context) error {
	update := c.ChatMember()
	if update == nil || update.Chat == nil || update.NewChatMember == nil || update.NewChatMember.User == nil {
		return nil
	}
	user := update.NewChatMember.User
	if user.IsBot || user.ID <= 0 {
		return nil
	}
	oldPresent := chatMemberIsPresent(update.OldChatMember)
	newPresent := chatMemberIsPresent(update.NewChatMember)
	if oldPresent == newPresent {
		// Permission edits for an existing member do not change membership.
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	required, err := h.owners.IsMemberOfMandatoryChat(ctx, update.Chat.ID)
	if err != nil {
		h.log.Warn("check whether changed chat is mandatory", "chat_id", update.Chat.ID, "error", err)
		return nil
	}
	if !required {
		return nil
	}
	if oldPresent && !newPresent {
		h.queueMandatoryMembershipRecheck(user.ID)
	} else if !oldPresent && newPresent {
		// Joining again resets the reminder cooldown so a later leave can be
		// reported immediately.
		h.mandatoryRecheckMu.Lock()
		delete(h.mandatoryLastPrompt, user.ID)
		h.mandatoryRecheckMu.Unlock()
	}
	return nil
}

func (h *Handler) queueMandatoryMembershipRecheck(userID int64) {
	if userID <= 0 || h.mandatoryRecheckQueue == nil {
		return
	}
	h.mandatoryRecheckMu.Lock()
	if _, exists := h.mandatoryRecheckQueued[userID]; exists {
		h.mandatoryRecheckMu.Unlock()
		return
	}
	h.mandatoryRecheckQueued[userID] = struct{}{}
	select {
	case h.mandatoryRecheckQueue <- userID:
		h.mandatoryRecheckMu.Unlock()
	default:
		delete(h.mandatoryRecheckQueued, userID)
		h.mandatoryRecheckMu.Unlock()
		h.log.Warn("mandatory membership recheck queue is full", "user_id", userID)
	}
}

func (h *Handler) runMandatoryMembershipWorker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case userID := <-h.mandatoryRecheckQueue:
			h.mandatoryRecheckMu.Lock()
			delete(h.mandatoryRecheckQueued, userID)
			lastPrompt := h.mandatoryLastPrompt[userID]
			if !lastPrompt.IsZero() && time.Since(lastPrompt) < mandatoryPromptCooldown {
				h.mandatoryRecheckMu.Unlock()
				continue
			}
			h.mandatoryLastPrompt[userID] = time.Now()
			h.mandatoryRecheckMu.Unlock()

			unjoined, err := h.verifyMandatoryMembership(userID)
			if err != nil {
				h.log.Warn("worker could not verify mandatory membership", "user_id", userID, "error", err)
				continue
			}
			if len(unjoined) == 0 {
				continue
			}
			if err := h.sendMandatoryJoinPromptToUser(userID, unjoined); err != nil {
				// Telegram does not allow a bot to start a private conversation.
				// If this user has never opened the bot, the /start gate will show
				// the same mandatory-join panel when they first contact it.
				h.log.Warn("could not send mandatory-join reminder to user", "user_id", userID, "error", err)
			}
		}
	}
}
