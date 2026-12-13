package handlers

import (
	"context"
	"strings"

	"github.com/JavadWolf-af/Wolf_Security/internal/moderation"
	tele "gopkg.in/telebot.v4"
)

// resolveKnownGroupUsername resolves a username from data Telegram has
// already exposed to this bot: users cached in this group's database,
// current Telegram group administrators, or users known to the bot's
// central private-chat registry. Bot API does not provide a global lookup
// for arbitrary usernames, so an unknown non-admin cannot be resolved here.
func (h *Handler) resolveKnownGroupUsername(
	ctx context.Context,
	repo *moderation.Repository,
	groupID int64,
	username string,
) (moderation.Member, error) {
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	if username == "" {
		return moderation.Member{}, moderation.ErrMemberNotFound
	}

	if member, err := repo.FindMemberByUsername(ctx, username); err == nil {
		return member, nil
	}

	if admins, err := h.bot.AdminsOf(&tele.Chat{ID: groupID}); err == nil {
		for _, admin := range admins {
			if admin.User == nil || !strings.EqualFold(admin.User.Username, username) {
				continue
			}

			user := admin.User
			member := moderation.Member{
				TelegramID: user.ID,
				Username:   user.Username,
				Name:       strings.TrimSpace(user.FirstName + " " + user.LastName),
			}
			_ = repo.UpsertMember(ctx, member)
			return member, nil
		}
	}

	if h.owners != nil {
		if user, err := h.owners.FindBotUserByUsername(ctx, username); err == nil {
			member := moderation.Member{
				TelegramID: user.TelegramID,
				Username:   user.Username,
				Name:       strings.TrimSpace(user.FirstName + " " + user.LastName),
			}
			_ = repo.UpsertMember(ctx, member)
			return member, nil
		}
	}

	return moderation.Member{}, moderation.ErrMemberNotFound
}
