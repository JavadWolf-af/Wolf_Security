package handlers

import (
	"context"
	"strings"
	"time"

	"github.com/JavadWolf-af/Wolf_Security/internal/moderation"
	tele "gopkg.in/telebot.v4"
)

func isGroupChat(chat *tele.Chat) bool {
	return chat != nil && (chat.Type == tele.ChatGroup || chat.Type == tele.ChatSuperGroup)
}

// cacheGroupSender remembers users from supported group message events in
// registered or creator-provisioned groups. It allows later @username
// moderation without requiring a private /start interaction.
func (h *Handler) cacheGroupSender(c tele.Context) error {
	if !isGroupChat(c.Chat()) || c.Sender() == nil || c.Sender().IsBot {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, registrationErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID)
	if registrationErr != nil && !h.groups.IsProvisioned(c.Chat().ID) {
		// An unregistered group is cached only after the creator has explicitly
		// initialized it through a command/help/identity check.
		return nil
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		h.log.Warn("cache group message sender", "group_id", c.Chat().ID, "error", err)
		return nil
	}
	u := c.Sender()
	return moderation.NewRepository(db).UpsertMember(ctx, moderation.Member{
		TelegramID: u.ID,
		Username:   u.Username,
		Name:       strings.TrimSpace(u.FirstName + " " + u.LastName),
	})
}

// handleGroupMembershipEvent stores IDs and usernames as soon as users join,
// even before they send their first ordinary message.
func (h *Handler) handleGroupMembershipEvent(c tele.Context) error {
	msg := c.Message()
	if msg == nil || !isGroupChat(c.Chat()) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if _, err := h.owners.FindByGroupChatID(ctx, c.Chat().ID); err != nil && !h.groups.IsProvisioned(c.Chat().ID) {
		return nil
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		h.log.Warn("open group database for membership event", "group_id", c.Chat().ID, "error", err)
		return nil
	}
	repo := moderation.NewRepository(db)
	cache := func(u *tele.User) {
		if u == nil || u.IsBot {
			return
		}
		if err := repo.UpsertMember(ctx, moderation.Member{TelegramID: u.ID, Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName)}); err != nil {
			h.log.Warn("cache joined group member", "group_id", c.Chat().ID, "user_id", u.ID, "error", err)
		}
	}
	cache(msg.Sender)
	cache(msg.UserJoined)
	cache(msg.UserLeft)
	for i := range msg.UsersJoined {
		cache(&msg.UsersJoined[i])
	}
	return nil
}

// handleBotGroupAdminUpdate provisions the group's isolated database immediately
// when Telegram reports that this bot has become an administrator. The creator
// can then issue moderation commands in that group without registering a group
// owner first.
func (h *Handler) handleBotGroupAdminUpdate(c tele.Context) error {
	update := c.ChatMember()
	if update == nil || update.Chat == nil || !isGroupChat(update.Chat) ||
		update.NewChatMember == nil || update.NewChatMember.User == nil || h.bot.Me == nil {
		return nil
	}
	if update.NewChatMember.User.ID != h.bot.Me.ID {
		return nil
	}
	newRole := update.NewChatMember.Role
	if newRole != tele.Administrator && newRole != tele.Creator {
		return nil
	}
	oldRole := tele.Left
	if update.OldChatMember != nil {
		oldRole = update.OldChatMember.Role
	}
	if oldRole == tele.Administrator || oldRole == tele.Creator {
		return nil
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := h.groups.Provision(ctx, update.Chat.ID); err != nil {
		h.log.Error("provision group after bot promotion", "group_id", update.Chat.ID, "error", err)
		return nil
	}
	h.log.Info("group storage provisioned after bot became administrator", "group_id", update.Chat.ID)
	return nil
}
