package handlers

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

var errPrivateInviteNeedsChatID = errors.New("private invite links cannot be resolved to a chat ID by the Telegram Bot API")

// groupReference represents a group identifier the creator can provide.
// Private invite links need a second confirmation from inside the group because
// Telegram's Bot API getChat accepts a chat ID or public username, not invite URLs.
type groupReference struct {
	ChatID        int64
	Username      string
	InviteURL     string
	PrivateInvite bool
}

func parseGroupReference(input string) (groupReference, error) {
	input = strings.TrimSpace(strings.Trim(input, "<>"))
	input = strings.TrimRight(input, ".,;!?)]}»")
	if input == "" {
		return groupReference{}, fmt.Errorf("empty group reference")
	}

	if id, err := strconv.ParseInt(input, 10, 64); err == nil {
		if id >= 0 {
			return groupReference{}, fmt.Errorf("group chat ID must be negative")
		}
		return groupReference{ChatID: id}, nil
	}

	if strings.HasPrefix(input, "@") {
		username := strings.TrimPrefix(input, "@")
		if !validGroupUsername(username) {
			return groupReference{}, fmt.Errorf("invalid public group username")
		}
		return groupReference{Username: "@" + username}, nil
	}

	// Also accept Telegram's tg://join?invite=... form.
	if strings.HasPrefix(strings.ToLower(input), "tg://") {
		u, err := url.Parse(input)
		if err != nil {
			return groupReference{}, fmt.Errorf("invalid Telegram URL: %w", err)
		}
		if strings.EqualFold(u.Host, "join") {
			invite := strings.TrimSpace(u.Query().Get("invite"))
			if invite == "" {
				return groupReference{}, fmt.Errorf("missing private invite hash")
			}
			return groupReference{PrivateInvite: true, InviteURL: "https://t.me/+" + invite}, nil
		}
		return groupReference{}, fmt.Errorf("unsupported Telegram URL")
	}

	candidate := input
	if !strings.Contains(candidate, "://") {
		candidate = "https://" + strings.TrimPrefix(candidate, "//")
	}
	u, err := url.Parse(candidate)
	if err != nil {
		return groupReference{}, fmt.Errorf("invalid group link: %w", err)
	}
	host := strings.ToLower(u.Hostname())
	switch host {
	case "t.me", "www.t.me", "telegram.me", "www.telegram.me":
		// supported Telegram link host
	default:
		// A plain username without @ is also accepted for convenience.
		if !strings.Contains(input, "/") && validGroupUsername(input) {
			return groupReference{Username: "@" + input}, nil
		}
		return groupReference{}, fmt.Errorf("only t.me or telegram.me links are supported")
	}

	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) == 0 || parts[0] == "" {
		return groupReference{}, fmt.Errorf("Telegram link does not contain a group")
	}

	first := parts[0]
	if strings.HasPrefix(first, "+") {
		if len(strings.TrimPrefix(first, "+")) == 0 {
			return groupReference{}, fmt.Errorf("missing private invite hash")
		}
		return groupReference{PrivateInvite: true, InviteURL: "https://t.me/" + first}, nil
	}
	if strings.EqualFold(first, "joinchat") {
		if len(parts) < 2 || parts[1] == "" {
			return groupReference{}, fmt.Errorf("missing private invite hash")
		}
		return groupReference{PrivateInvite: true, InviteURL: "https://t.me/joinchat/" + parts[1]}, nil
	}

	// Telegram private message links have the form t.me/c/<internal-chat-id>/<message-id>.
	// Their Bot API chat ID is the same decimal ID prefixed by -100.
	if strings.EqualFold(first, "c") {
		if len(parts) < 2 || parts[1] == "" {
			return groupReference{}, fmt.Errorf("missing private chat ID in message link")
		}
		if _, err := strconv.ParseUint(parts[1], 10, 64); err != nil {
			return groupReference{}, fmt.Errorf("invalid private chat ID in message link")
		}
		id, err := strconv.ParseInt("-100"+parts[1], 10, 64)
		if err != nil {
			return groupReference{}, fmt.Errorf("private chat ID is out of range")
		}
		return groupReference{ChatID: id}, nil
	}

	// Public preview links may add /s/ before the public username.
	if strings.EqualFold(first, "s") {
		if len(parts) < 2 {
			return groupReference{}, fmt.Errorf("missing public username in Telegram link")
		}
		first = parts[1]
	}
	if !validGroupUsername(first) {
		return groupReference{}, fmt.Errorf("invalid public group username")
	}
	return groupReference{Username: "@" + first}, nil
}

func validGroupUsername(value string) bool {
	if len(value) < 5 || len(value) > 32 {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
		isDigit := c >= '0' && c <= '9'
		if i == 0 && !isLetter {
			return false
		}
		if !isLetter && !isDigit && c != '_' {
			return false
		}
	}
	return true
}
