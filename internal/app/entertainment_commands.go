package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/JavadWolf-af/Wolf_Security/entertainment"
	"github.com/gotd/td/tg"
	tele "gopkg.in/telebot.v4"
	"hash/crc32"
	"html"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Source: entertainment_commands.go
var entertainmentServices = entertainment.NewClient()

func entertainmentCommandArgs(raw string, aliases ...string) (string, bool) {
	raw = strings.TrimSpace(raw)
	for _, alias := range aliases {
		if len(raw) < len(alias) {
			continue
		}
		head := raw[:len(alias)]
		if !strings.EqualFold(head, alias) {
			continue
		}
		if len(raw) == len(alias) {
			return "", true
		}
		if raw[len(alias)] == ' ' || raw[len(alias)] == '\t' {
			return strings.TrimSpace(raw[len(alias):]), true
		}
	}
	return "", false
}

func (h *Handler) handleEntertainmentCommand(c tele.Context) (bool, error) {
	if c == nil || c.Message() == nil || c.Chat() == nil || c.Sender() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	raw := strings.TrimSpace(c.Message().Text)
	if raw == "" {
		return false, nil
	}

	// Group-level administrative entertainment actions stay silent for users
	// outside the four authorized bot roles.
	if isEntertainmentManagementCommand(raw) {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		if err := h.authorizeEntertainmentManagement(ctx, c); err != nil {
			return true, nil
		}
	}

	if args, ok := entertainmentCommandArgs(raw, "echo", msgCentralized7705FBEDE5A64C77, msgCentralized915CDA12A023006E, msgCentralized4C610C76EBC20126); ok {
		ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
		defer cancel()
		if err := h.authorizeBotCommand(ctx, c.Chat().ID, c.Sender().ID, botCommandCapabilityEcho); err != nil {
			return true, nil
		}
		if args == "" {
			return true, h.replyGroup(c, msgCentralizedFCC9AE94E31D2777)
		}
		if utf8.RuneCountInString(args) > 3500 {
			return true, h.replyGroup(c, msgCentralized0368559A36E2D798)
		}

		replyTo := c.Message().ReplyTo
		replyToSenderID := int64(0)
		if replyTo != nil && replyTo.Sender != nil {
			replyToSenderID = replyTo.Sender.ID
		}
		botUserID := int64(0)
		if h.bot != nil && h.bot.Me != nil {
			botUserID = h.bot.Me.ID
		}
		response := entertainmentEchoResponse(args, replyToSenderID, botUserID)

		// Delete the command before sending so it does not remain visible in the group.
		if err := h.bot.Delete(c.Message()); err != nil {
			return true, h.replyGroup(c, msgCentralized7AC605F8FF2C73D8)
		}
		if replyTo == nil {
			return true, c.Send(response)
		}
		return true, c.Send(response, &tele.SendOptions{ReplyTo: replyTo})
	}
	if args, ok := entertainmentCommandArgs(raw, "time", msgCentralizedD04FB27F5889A5DE); ok && args == "" {
		return true, c.Send(entertainment.CurrentTimeText(time.Now()))
	}
	if args, ok := entertainmentCommandArgs(raw, "date", "calendar", msgCentralized704A57E7C3F31712); ok && args == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		calendarText, err := entertainmentServices.PersianCalendarWithEvents(ctx, time.Now())
		if err != nil {
			calendarText = entertainment.PersianCalendarText(time.Now()) + msgCentralized9A8C26B193BB140F
		}
		return true, c.Send(calendarText)
	}
	if args, ok := entertainmentCommandArgs(raw, "bio", msgCentralized196DB975181C04CB); ok {
		text := entertainment.RandomBio()
		if args != "" {
			text = findEntertainmentBio(args)
			if text == "" {
				return true, h.replyGroup(c, msgCentralizedE30668EF03B5ECCD)
			}
		}
		return true, c.Send(text)
	}
	if args, ok := entertainmentCommandArgs(raw, "fal", msgCentralized6B244D09BB6520B7); ok && args == "" {
		return true, c.Send(entertainment.RandomFortune())
	}
	if args, ok := entertainmentCommandArgs(raw, "joke", msgCentralized3451035386BB4436); ok && args == "" {
		return true, c.Send(entertainment.RandomJoke())
	}
	if args, ok := entertainmentCommandArgs(raw, "poem", msgCentralizedB26DC4A8A32915FD); ok {
		text := entertainment.RandomPoem(args)
		if text == "" {
			return true, h.replyGroup(c, msgCentralized16F7E12ACF02844F)
		}
		return true, c.Send(text)
	}
	if args, ok := entertainmentCommandArgs(raw, "weather", msgCentralizedF33C5F36D4374A19); ok {
		return true, h.handleEntertainmentWeather(c, args)
	}
	if args, ok := entertainmentCommandArgs(raw, "azan", msgCentralized0A2333CAC8EEDADB); ok {
		return true, h.handleEntertainmentPrayer(c, args)
	}
	if args, ok := entertainmentCommandArgs(raw, "tr", "translate", msgCentralized72D249A03D18E546); ok {
		return true, h.handleEntertainmentTranslation(c, args)
	}
	if args, ok := entertainmentCommandArgs(raw, "getmeans", "meaning", msgCentralized1909DACBD289DDA9); ok {
		return true, h.handleEntertainmentMeaning(c, args)
	}
	if args, ok := entertainmentCommandArgs(raw, "id", msgCentralizedC92C50699E149886); ok {
		return true, h.handleEntertainmentIdentity(c, args, false)
	}
	if args, ok := entertainmentCommandArgs(raw, "info", msgCentralizedE510A02F5861C7DA); ok {
		return true, h.handleEntertainmentIdentity(c, args, true)
	}
	if args, ok := entertainmentCommandArgs(raw, "joindate", msgCentralizedF9F0D0B77F08121E); ok {
		return true, h.handleEntertainmentJoinDate(c, args)
	}
	if handled, err := h.handleEntertainmentNickname(c, raw); handled || err != nil {
		return handled, err
	}
	if handled, err := h.handleEntertainmentAsl(c, raw); handled || err != nil {
		return handled, err
	}
	if handled, err := h.handleEntertainmentRules(c, raw); handled || err != nil {
		return handled, err
	}
	if handled, err := h.handleEntertainmentTag(c, raw); handled || err != nil {
		return handled, err
	}
	if handled, err := h.handleEntertainmentLink(c, raw); handled || err != nil {
		return handled, err
	}
	if handled, err := h.handleEntertainmentPin(c, raw); handled || err != nil {
		return handled, err
	}
	if handled, err := h.handleEntertainmentPhoto(c, raw); handled || err != nil {
		return handled, err
	}
	if handled, err := h.handleEntertainmentProfile(c, raw); handled || err != nil {
		return handled, err
	}
	if handled, err := h.handleEntertainmentSticker(c, raw); handled || err != nil {
		return handled, err
	}
	return false, nil
}

func isEchoCommandText(raw string) bool {
	_, ok := entertainmentCommandArgs(raw, "echo", msgCentralized7705FBEDE5A64C77, msgCentralized915CDA12A023006E, msgCentralized4C610C76EBC20126)
	return ok
}

// When a command replies to the bot's own message, use the requested joke response.
func entertainmentEchoResponse(text string, replyToSenderID, botUserID int64) string {
	if replyToSenderID > 0 && botUserID > 0 && replyToSenderID == botUserID {
		return msgCentralizedDB8BE74B0BE4B78E
	}
	return text
}

func isEntertainmentManagementCommand(raw string) bool {
	commands := [][]string{
		{msgCentralized555EC0B01E6B82C2, "clean nicknames"},
		{msgCentralized517468EE8080ED9D, "setrules"},
		{msgCentralized7CDEA29D27E7DD76, "delrules"},
		{msgCentralized24139474FB529365, "setlink"},
		{msgCentralized69E0652674F7269A, "dellink"},
		{msgCentralizedEF268F89FE10BB8A, "createlink"},
		{msgCentralized6BD8766548957FE5, "pin"},
		{msgCentralized5266976D970A7949, "unpin"},
		{msgCentralizedC22D9FDBC0EDC037, "setphoto"},
	}
	for _, aliases := range commands {
		if _, ok := entertainmentCommandArgs(raw, aliases...); ok {
			return true
		}
	}
	return false
}

func findEntertainmentBio(keyword string) string {
	keyword = strings.TrimSpace(keyword)
	for _, item := range []string{
		msgCentralizedEE198D0C14DF812D, msgCentralized431CD69D0773E4DF,
		msgCentralized0380F695153C7724, msgCentralized350F386FE7894943,
		msgCentralizedEC06264BB3AE3900, msgCentralizedAF8E3A3008453A0A, msgCentralizedEA49929C8DD3FD27,
	} {
		if strings.Contains(item, keyword) {
			return item
		}
	}
	return ""
}

func (h *Handler) handleEntertainmentWeather(c tele.Context, city string) error {
	if strings.TrimSpace(city) == "" {
		return h.replyGroup(c, msgCentralizedF27B03841C87F94D)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	result, err := entertainmentServices.Weather(ctx, city)
	if err != nil {
		return h.replyGroup(c, "❌ "+html.EscapeString(err.Error()))
	}
	message := fmt.Sprintf(
		msgCentralized477AEA57F2097702,
		html.EscapeString(result.City+msgCentralized5D085B7BC6C80789+result.Country), html.EscapeString(result.Condition),
		entertainment.PersianDigits(fmt.Sprintf("%.1f", result.Temperature)),
		entertainment.PersianDigits(fmt.Sprintf("%.1f", result.FeelsLike)),
		entertainment.PersianDigits(strconv.Itoa(result.Humidity)),
		entertainment.PersianDigits(fmt.Sprintf("%.1f", result.WindSpeed)),
	)
	return c.Send(message, &tele.SendOptions{ParseMode: tele.ModeHTML})
}

func (h *Handler) handleEntertainmentPrayer(c tele.Context, city string) error {
	if strings.TrimSpace(city) == "" {
		return h.replyGroup(c, msgCentralized3BB65BFD04F5D99B)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	result, err := entertainmentServices.PrayerTimes(ctx, city, time.Now())
	if err != nil {
		return h.replyGroup(c, "❌ "+html.EscapeString(err.Error()))
	}
	order := []string{msgCentralizedF06B72096E1D0B53, msgCentralized3B324FC257005C9B, msgCentralizedFA1946E68F9B8113, msgCentralized900DEAF10CAB23AC, msgCentralized7BE171A29B3A5F34, msgCentralized65074FBF0894DE47, msgCentralized947443F112DBE4A5}
	var b strings.Builder
	fmt.Fprintf(&b, msgCentralized500BCBC66536C9C7, html.EscapeString(result.City), entertainment.PersianDigits(html.EscapeString(result.Date)))
	for _, label := range order {
		if value := result.Timings[label]; value != "" {
			fmt.Fprintf(&b, "• %s: %s\n", label, entertainment.PersianDigits(value))
		}
	}
	b.WriteString(msgCentralized602F3B7F5A090494)
	return c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML})
}

func (h *Handler) handleEntertainmentTranslation(c tele.Context, target string) error {
	if c.Message().ReplyTo == nil {
		return h.replyGroup(c, msgCentralized06C004DB2BFC87AB)
	}
	text := strings.TrimSpace(c.Message().ReplyTo.Text)
	if text == "" {
		text = strings.TrimSpace(c.Message().ReplyTo.Caption)
	}
	if text == "" {
		return h.replyGroup(c, msgCentralized18B72BAC77BC35E5)
	}
	if target == "" {
		return h.replyGroup(c, msgCentralizedC9418BB9D008B3B1)
	}
	if strings.Contains(target, " ") {
		target = strings.Fields(target)[0]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	translated, err := entertainmentServices.Translate(ctx, text, target)
	if err != nil {
		return h.replyGroup(c, msgCentralized7F26F5438ADE67A4+html.EscapeString(err.Error()))
	}
	return c.Send(msgCentralized468E530060FF2897+html.EscapeString(translated), &tele.SendOptions{ParseMode: tele.ModeHTML})
}

func (h *Handler) handleEntertainmentMeaning(c tele.Context, word string) error {
	if word == "" {
		return h.replyGroup(c, msgCentralizedE7D592A20220F84D)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	meaning, err := entertainmentServices.Meaning(ctx, word)
	if err != nil {
		return h.replyGroup(c, "❌ "+html.EscapeString(err.Error()))
	}
	return c.Send(msgCentralizedEC9E0DED2C421A37+html.EscapeString(word)+"</b>\n\n"+html.EscapeString(meaning), &tele.SendOptions{ParseMode: tele.ModeHTML})
}

func (h *Handler) entertainmentTarget(c tele.Context, db *sql.DB, rawTarget string) (Member, *tele.User, error) {
	if c.Message().ReplyTo != nil && c.Message().ReplyTo.Sender != nil {
		u := c.Message().ReplyTo.Sender
		return Member{TelegramID: u.ID, Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName)}, u, nil
	}
	rawTarget = strings.TrimSpace(rawTarget)
	if rawTarget == "" {
		u := c.Sender()
		return Member{TelegramID: u.ID, Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName)}, u, nil
	}
	if id, err := strconv.ParseInt(normalizeTelegramDigits(strings.TrimPrefix(rawTarget, "@")), 10, 64); err == nil && id > 0 {
		member, findErr := NewModerationRepository(db).FindMemberByID(context.Background(), id)
		if findErr != nil {
			member = Member{TelegramID: id}
		}
		return member, &tele.User{ID: id, Username: member.Username, FirstName: member.Name}, nil
	}
	username := strings.TrimPrefix(rawTarget, "@")
	member, err := h.resolveKnownGroupUsername(context.Background(), NewModerationRepository(db), c.Chat().ID, username)
	if err != nil {
		return Member{}, nil, err
	}
	return member, &tele.User{ID: member.TelegramID, Username: member.Username, FirstName: member.Name}, nil
}

func (h *Handler) openEntertainmentDB(ctx context.Context, groupID int64) (*sql.DB, error) {
	if h.groups == nil {
		return nil, errors.New("group database store is unavailable")
	}
	if !h.groups.IsProvisioned(groupID) {
		if err := h.groups.Provision(ctx, groupID); err != nil {
			return nil, err
		}
	}
	return h.groups.Open(ctx, groupID)
}

var (
	entertainmentSchemaReady sync.Map
	entertainmentSchemaMutex sync.Mutex
)

func ensureEntertainmentSchema(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return errors.New("group database is unavailable")
	}
	if _, ok := entertainmentSchemaReady.Load(db); ok {
		return nil
	}

	entertainmentSchemaMutex.Lock()
	defer entertainmentSchemaMutex.Unlock()
	if _, ok := entertainmentSchemaReady.Load(db); ok {
		return nil
	}

	queries := []string{
		`CREATE TABLE IF NOT EXISTS group_entertainment_profiles (
			telegram_id BIGINT NOT NULL PRIMARY KEY,
			nickname VARCHAR(100) NOT NULL DEFAULT '',
			asl TEXT NOT NULL,
			updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS group_entertainment_sticker_packs (
			telegram_id BIGINT NOT NULL,
			set_format VARCHAR(16) NOT NULL DEFAULT 'static',
			set_name VARCHAR(64) NOT NULL,
			set_title VARCHAR(64) NOT NULL,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (telegram_id, set_format),
			UNIQUE KEY uniq_entertainment_sticker_set_name (set_name)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS group_entertainment_temporary_pins (
			chat_id BIGINT NOT NULL,
			message_id BIGINT NOT NULL,
			unpin_at_unix BIGINT NOT NULL,
			attempts TINYINT UNSIGNED NOT NULL DEFAULT 0,
			created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
			PRIMARY KEY (chat_id, message_id),
			INDEX idx_entertainment_temporary_pins_due (unpin_at_unix)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	}
	for _, query := range queries {
		if _, err := db.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("ensure entertainment schema: %w", err)
		}
	}

	// Migrate the first version of the sticker table to support one set per format.
	var formatColumn int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM INFORMATION_SCHEMA.COLUMNS
		WHERE TABLE_SCHEMA=DATABASE() AND TABLE_NAME='group_entertainment_sticker_packs'
		AND COLUMN_NAME='set_format'`).Scan(&formatColumn); err != nil {
		return fmt.Errorf("check sticker pack format column: %w", err)
	}
	if formatColumn == 0 {
		if _, err := db.ExecContext(ctx, `ALTER TABLE group_entertainment_sticker_packs
			ADD COLUMN set_format VARCHAR(16) NOT NULL DEFAULT 'static' AFTER telegram_id`); err != nil {
			return fmt.Errorf("add sticker pack format column: %w", err)
		}
		if _, err := db.ExecContext(ctx, `ALTER TABLE group_entertainment_sticker_packs DROP PRIMARY KEY`); err != nil {
			return fmt.Errorf("migrate sticker pack primary key: %w", err)
		}
		if _, err := db.ExecContext(ctx, `ALTER TABLE group_entertainment_sticker_packs
			ADD PRIMARY KEY (telegram_id, set_format), ADD UNIQUE KEY uniq_entertainment_sticker_set_name (set_name)`); err != nil {
			return fmt.Errorf("complete sticker pack migration: %w", err)
		}
	}

	entertainmentSchemaReady.Store(db, struct{}{})
	return nil
}

func (h *Handler) authorizeEntertainmentManagement(ctx context.Context, c tele.Context) error {
	return h.authorizeBotCommand(ctx, c.Chat().ID, c.Sender().ID, botCommandCapabilityEntertainment)
}

func (h *Handler) handleEntertainmentIdentity(c tele.Context, target string, detailed bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
	if err != nil {
		return h.replyGroup(c, msgCentralizedFB7919BCAAD71B47)
	}
	member, user, err := h.entertainmentTarget(c, db, target)
	if err != nil {
		return h.replyGroup(c, msgCentralized02EB7F4DC24B7471)
	}
	name := strings.TrimSpace(member.Name)
	if name == "" {
		name = msgCentralized5A727402A3FD4E59
	}
	username := msgCreatorDashboard02
	if member.Username != "" {
		username = "@" + strings.TrimPrefix(member.Username, "@")
	}
	var b strings.Builder
	fmt.Fprintf(&b, msgCentralized0DA843BF38504D3E, html.EscapeString(name), html.EscapeString(username), member.TelegramID)
	if detailed {
		if user != nil {
			if status, statusErr := h.bot.ChatMemberOf(c.Chat(), user); statusErr == nil && status != nil {
				role := ""
				switch status.Role {
				case tele.Creator:
					role = msgCentralized1C021F397503D9C3
				case tele.Administrator:
					role = msgCentralized9DB317AACABE3176
				case tele.Member:
					role = msgCentralized8BE11BF106AB1278
				case tele.Restricted:
					role = msgCentralized898CECD1E7A502A9
				case tele.Left:
					role = msgCentralized0B5BBF8421BBBBFD
				case tele.Kicked:
					role = msgCentralized35DCDD25ECFAFF9B
				}
				if role != "" {
					fmt.Fprintf(&b, msgCentralizedBB8269742EAC3A4C, role)
				}
			}
		}
	}
	return c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML})
}

func (h *Handler) handleEntertainmentJoinDate(c tele.Context, target string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
	if err != nil {
		return h.replyGroup(c, msgCentralized5384252501E007A0)
	}
	member, _, err := h.entertainmentTarget(c, db, target)
	if err != nil {
		return h.replyGroup(c, msgCentralized02EB7F4DC24B7471)
	}
	if err := ensureGroupStatsTables(ctx, db); err != nil {
		return h.replyGroup(c, msgCentralizedF602911DA9FB1268)
	}
	var joined int64
	err = db.QueryRowContext(ctx, `SELECT occurred_at_unix FROM group_member_events WHERE user_id=? AND event_type='join' ORDER BY occurred_at_unix ASC LIMIT 1`, member.TelegramID).Scan(&joined)
	if errors.Is(err, sql.ErrNoRows) {
		return h.replyGroup(c, msgCentralizedA584B45ED4A86C21)
	}
	if err != nil {
		return h.replyGroup(c, msgCentralized5D2172324200EE40)
	}
	return h.replyGroup(c, msgCentralized5DD42AAAE23E1D42+formatJalaliDateTime(joined))
}

func (h *Handler) handleEntertainmentNickname(c tele.Context, raw string) (bool, error) {
	if args, ok := entertainmentCommandArgs(raw, msgCentralized61C58254C077341C, "setnickname"); ok {
		if args == "" {
			return true, h.replyGroup(c, msgCentralized85F40AAFC82E1694)
		}
		if utf8.RuneCountInString(args) > 32 {
			return true, h.replyGroup(c, msgCentralized02A62C8A28C3F9CD)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralized13F26E0C7447B5C5)
		}
		if err = ensureEntertainmentSchema(ctx, db); err != nil {
			return true, h.replyGroup(c, msgCentralized6590612F95A44BBF)
		}
		_, err = db.ExecContext(ctx, `INSERT INTO group_entertainment_profiles (telegram_id,nickname,asl) VALUES (?,?,'') ON DUPLICATE KEY UPDATE nickname=VALUES(nickname)`, c.Sender().ID, args)
		if err != nil {
			return true, h.replyGroup(c, msgCentralized13F26E0C7447B5C5)
		}
		return true, h.replyGroup(c, msgCentralized7C35774B7FE75ED2+html.EscapeString(args))
	}
	if args, ok := entertainmentCommandArgs(raw, msgCentralized1965B7C902A1CF6D, "delnickname"); ok && args == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralized4BBFC79F1ADB4C87)
		}
		if err = ensureEntertainmentSchema(ctx, db); err != nil {
			return true, err
		}
		_, err = db.ExecContext(ctx, "UPDATE group_entertainment_profiles SET nickname='' WHERE telegram_id=?", c.Sender().ID)
		if err != nil {
			return true, err
		}
		return true, h.replyGroup(c, msgCentralized94E1A768914391B7)
	}
	if args, ok := entertainmentCommandArgs(raw, msgCentralizedFFC409DED2BD6FC9, "nickname"); ok && args == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralized6F19043B3CE29EB3)
		}
		if err = ensureEntertainmentSchema(ctx, db); err != nil {
			return true, err
		}
		var nickname string
		err = db.QueryRowContext(ctx, "SELECT nickname FROM group_entertainment_profiles WHERE telegram_id=?", c.Sender().ID).Scan(&nickname)
		if errors.Is(err, sql.ErrNoRows) || nickname == "" {
			return true, h.replyGroup(c, msgCentralizedFD04D66A48DFDFB3)
		}
		if err != nil {
			return true, err
		}
		return true, h.replyGroup(c, msgCentralized9F9011D3C681105C+html.EscapeString(nickname))
	}
	if args, ok := entertainmentCommandArgs(raw, msgCentralized98C536DBFAD6CFDC, "nicknamelist"); ok && args == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralizedDC3BFC7ED191471D)
		}
		if err = ensureEntertainmentSchema(ctx, db); err != nil {
			return true, err
		}
		rows, err := db.QueryContext(ctx, `SELECT p.nickname, m.display_name, m.username, p.telegram_id FROM group_entertainment_profiles p LEFT JOIN members m ON m.telegram_id=p.telegram_id WHERE p.nickname<>'' ORDER BY p.updated_at DESC LIMIT 50`)
		if err != nil {
			return true, h.replyGroup(c, msgCentralizedDC3BFC7ED191471D)
		}
		defer rows.Close()
		var b strings.Builder
		b.WriteString(msgCentralized5C175D4C9D4966A5)
		count := 0
		for rows.Next() {
			var nickname, name, username string
			var id int64
			if err := rows.Scan(&nickname, &name, &username, &id); err != nil {
				return true, err
			}
			if name == "" {
				name = username
			}
			if name == "" {
				name = strconv.FormatInt(id, 10)
			}
			fmt.Fprintf(&b, "• %s — %s\n", html.EscapeString(name), html.EscapeString(nickname))
			count++
		}
		if err := rows.Err(); err != nil {
			return true, err
		}
		if count == 0 {
			return true, h.replyGroup(c, msgCentralized720F03099A03858C)
		}
		return true, c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML})
	}
	if args, ok := entertainmentCommandArgs(raw, msgCentralized555EC0B01E6B82C2, "clean nicknames"); ok && args == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeEntertainmentManagement(ctx, c); err != nil {
			return true, h.replyGroup(c, msgCentralized5A261AFAD3EDBB5D)
		}
		db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralizedD80AF21B71B94E53)
		}
		if err = ensureEntertainmentSchema(ctx, db); err != nil {
			return true, err
		}
		result, err := db.ExecContext(ctx, "UPDATE group_entertainment_profiles SET nickname=''")
		if err != nil {
			return true, err
		}
		n, _ := result.RowsAffected()
		return true, h.replyGroup(c, fmt.Sprintf(msgCentralizedB2545DE2A591AC15, entertainment.PersianDigits(strconv.FormatInt(n, 10))))
	}
	return false, nil
}

func (h *Handler) handleEntertainmentAsl(c tele.Context, raw string) (bool, error) {
	if args, ok := entertainmentCommandArgs(raw, msgCentralized2AD0861BD4065D37, "setglobalasl"); ok {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralized31A2D938706E5D55)
		}
		if err := ensureEntertainmentSchema(ctx, db); err != nil {
			return true, err
		}
		if args != "" {
			_, err = db.ExecContext(ctx, `INSERT INTO group_entertainment_profiles (telegram_id,nickname,asl) VALUES (?, '', ?) ON DUPLICATE KEY UPDATE asl=VALUES(asl)`, c.Sender().ID, args)
			if err != nil {
				return true, err
			}
		}
		var asl string
		err = db.QueryRowContext(ctx, "SELECT asl FROM group_entertainment_profiles WHERE telegram_id=?", c.Sender().ID).Scan(&asl)
		if err != nil || strings.TrimSpace(asl) == "" {
			return true, h.replyGroup(c, msgCentralizedDD869F2E13A45375)
		}
		if h.owners == nil || h.owners.db == nil {
			return true, h.replyGroup(c, msgCentralized2B60CDFD3570CFF1)
		}
		_, err = h.owners.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS global_user_asl (telegram_id BIGINT PRIMARY KEY, asl TEXT NOT NULL, updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
		if err == nil {
			_, err = h.owners.db.ExecContext(ctx, `INSERT INTO global_user_asl (telegram_id,asl) VALUES (?,?) ON DUPLICATE KEY UPDATE asl=VALUES(asl)`, c.Sender().ID, asl)
		}
		if err != nil {
			return true, h.replyGroup(c, msgCentralizedD807EA7AEE29328C)
		}
		return true, h.replyGroup(c, msgCentralized46A99997D0A620CF)
	}
	if args, ok := entertainmentCommandArgs(raw, msgCentralized520390D01375600E, "setasl"); ok {
		if args == "" {
			return true, h.replyGroup(c, msgCentralized7276ACC216B27B8F)
		}
		if utf8.RuneCountInString(args) > 1200 {
			return true, h.replyGroup(c, msgCentralizedA8102F48FE885F20)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralizedFE5F73FEAD6C0DB0)
		}
		if err = ensureEntertainmentSchema(ctx, db); err != nil {
			return true, err
		}
		_, err = db.ExecContext(ctx, `INSERT INTO group_entertainment_profiles (telegram_id,nickname,asl) VALUES (?, '', ?) ON DUPLICATE KEY UPDATE asl=VALUES(asl)`, c.Sender().ID, args)
		if err != nil {
			return true, h.replyGroup(c, msgCentralizedFE5F73FEAD6C0DB0)
		}
		return true, h.replyGroup(c, msgCentralized2AE94CABC048A744)
	}
	if args, ok := entertainmentCommandArgs(raw, msgCentralized6BD727CC245F9D23, "delasl"); ok && args == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralized127B72FAADB9A1E9)
		}
		_, err = db.ExecContext(ctx, "UPDATE group_entertainment_profiles SET asl='' WHERE telegram_id=?", c.Sender().ID)
		if err != nil {
			return true, err
		}
		if h.owners != nil && h.owners.db != nil {
			_, _ = h.owners.db.ExecContext(ctx, "DELETE FROM global_user_asl WHERE telegram_id=?", c.Sender().ID)
		}
		return true, h.replyGroup(c, msgCentralizedE7C9800330207F49)
	}
	if args, ok := entertainmentCommandArgs(raw, msgCentralized7CB3944A56A16800, "myasl"); ok && args == "" {
		return true, h.sendEntertainmentAsl(c, c.Sender().ID)
	}
	if args, ok := entertainmentCommandArgs(raw, msgCentralizedEE922FF06D68428F, "asl"); ok {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralized6C3EECE6F60489B5)
		}
		member, _, err := h.entertainmentTarget(c, db, args)
		if err != nil {
			return true, h.replyGroup(c, msgCentralizedECE85DA3D2468B4F)
		}
		return true, h.sendEntertainmentAsl(c, member.TelegramID)
	}
	return false, nil
}

func (h *Handler) sendEntertainmentAsl(c tele.Context, userID int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
	if err != nil {
		return h.replyGroup(c, msgCentralized6C3EECE6F60489B5)
	}
	if err = ensureEntertainmentSchema(ctx, db); err != nil {
		return err
	}
	var asl string
	err = db.QueryRowContext(ctx, "SELECT asl FROM group_entertainment_profiles WHERE telegram_id=?", userID).Scan(&asl)
	if err != nil {
		asl = ""
	}
	if strings.TrimSpace(asl) == "" && h.owners != nil && h.owners.db != nil {
		err = h.owners.db.QueryRowContext(ctx, "SELECT asl FROM global_user_asl WHERE telegram_id=?", userID).Scan(&asl)
		if err != nil {
			asl = ""
		}
	}
	if strings.TrimSpace(asl) == "" {
		return h.replyGroup(c, msgCentralizedF98B7965B6BDCE31)
	}
	return c.Send(msgCentralizedB0449F83757D2799+html.EscapeString(asl), &tele.SendOptions{ParseMode: tele.ModeHTML})
}

func (h *Handler) handleEntertainmentRules(c tele.Context, raw string) (bool, error) {
	if args, ok := entertainmentCommandArgs(raw, msgCentralized517468EE8080ED9D, "setrules"); ok {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeEntertainmentManagement(ctx, c); err != nil {
			return true, h.replyGroup(c, msgCentralized672AB6841248BD78)
		}
		if args == "" && c.Message().ReplyTo != nil {
			args = strings.TrimSpace(c.Message().ReplyTo.Text)
			if args == "" {
				args = strings.TrimSpace(c.Message().ReplyTo.Caption)
			}
		}
		if args == "" {
			return true, h.replyGroup(c, msgCentralizedBA70DAF3F2EDAE3F)
		}
		if utf8.RuneCountInString(args) > 3500 {
			return true, h.replyGroup(c, msgCentralized5DB674CC5CFCF9A1)
		}
		db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralizedDCCC6AADBE2CAFBE)
		}
		_, err = db.ExecContext(ctx, `INSERT INTO group_settings (setting_key,setting_value) VALUES ('entertainment_rules',?) ON DUPLICATE KEY UPDATE setting_value=VALUES(setting_value)`, args)
		if err != nil {
			return true, h.replyGroup(c, msgCentralizedDCCC6AADBE2CAFBE)
		}
		return true, h.replyGroup(c, msgCentralizedC04DF94644490BAE)
	}
	if args, ok := entertainmentCommandArgs(raw, msgCentralized7CDEA29D27E7DD76, "delrules"); ok && args == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeEntertainmentManagement(ctx, c); err != nil {
			return true, h.replyGroup(c, msgCentralized4ED2ACE25B2579A5)
		}
		db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralized93D0EDCA2CE977E0)
		}
		_, err = db.ExecContext(ctx, "DELETE FROM group_settings WHERE setting_key='entertainment_rules'")
		if err != nil {
			return true, err
		}
		return true, h.replyGroup(c, msgCentralized48A850E9B5B2AA97)
	}
	if args, ok := entertainmentCommandArgs(raw, msgCentralized34BD73CDDEC97DD2, "rules"); ok && args == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralizedC14F9F6B7D1E03FC)
		}
		var rules string
		err = db.QueryRowContext(ctx, "SELECT setting_value FROM group_settings WHERE setting_key='entertainment_rules'").Scan(&rules)
		if errors.Is(err, sql.ErrNoRows) || strings.TrimSpace(rules) == "" {
			return true, h.replyGroup(c, msgCentralizedE0389E79D4B2B28C)
		}
		if err != nil {
			return true, err
		}
		return true, c.Send(msgCentralized05038E17F2CEBD00+html.EscapeString(rules), &tele.SendOptions{ParseMode: tele.ModeHTML})
	}
	return false, nil
}

func (h *Handler) handleEntertainmentTag(c tele.Context, raw string) (bool, error) {
	args, ok := entertainmentCommandArgs(raw, msgCentralized732DB77B3FE0E6DC, "tag")
	if !ok {
		return false, nil
	}
	page := 1
	if args != "" {
		value, parseErr := strconv.Atoi(normalizeTelegramDigits(strings.TrimSpace(args)))
		if parseErr != nil || value < 1 {
			return true, h.replyGroup(c, msgCentralizedF4314460DCAD445A)
		}
		page = value
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	const pageSize = 10
	mentions := make([]string, 0)
	completeList := false

	// Prefer the actual Telegram participant list for supergroups. The same
	// MTProto paging implementation is already used by the cleanup commands.
	if h.mtproto != nil {
		if _, channelErr := telegramSupergroupChannelID(c.Chat().ID); channelErr == nil {
			participants, fetchErr := h.fetchTelegramParticipants(ctx, c.Chat().ID, &tg.ChannelParticipantsRecent{})
			if fetchErr == nil {
				completeList = true
				seen := make(map[int64]struct{}, len(participants))
				for _, member := range participants {
					if member.UserID <= 0 || member.Bot || member.Deleted {
						continue
					}
					if _, exists := seen[member.UserID]; exists {
						continue
					}
					seen[member.UserID] = struct{}{}
					name := strings.TrimSpace(member.Name)
					if member.Username != "" {
						name = "@" + strings.TrimPrefix(member.Username, "@")
					}
					if name == "" {
						name = strconv.FormatInt(member.UserID, 10)
					}
					mentions = append(mentions, fmt.Sprintf("<a href=\"tg://user?id=%d\">%s</a>", member.UserID, html.EscapeString(name)))
				}
			}
		}
	}

	// Basic groups or groups whose MTProto peer cache is not ready can only
	// use members the bot has already seen; make that limitation explicit.
	if !completeList {
		db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralized852029EEE4071AD2)
		}
		rows, err := db.QueryContext(ctx, `SELECT telegram_id, username, display_name
			FROM members ORDER BY updated_at DESC LIMIT 10000`)
		if err != nil {
			return true, h.replyGroup(c, msgCentralized852029EEE4071AD2)
		}
		seen := make(map[int64]struct{})
		for rows.Next() {
			var id int64
			var username, name string
			if err := rows.Scan(&id, &username, &name); err != nil {
				rows.Close()
				return true, err
			}
			if id <= 0 {
				continue
			}
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
			display := strings.TrimSpace(name)
			if username != "" {
				display = "@" + strings.TrimPrefix(username, "@")
			}
			if display == "" {
				display = strconv.FormatInt(id, 10)
			}
			mentions = append(mentions, fmt.Sprintf("<a href=\"tg://user?id=%d\">%s</a>", id, html.EscapeString(display)))
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return true, err
		}
		rows.Close()
	}

	if len(mentions) == 0 {
		return true, h.replyGroup(c, msgCentralized8036386EA6EB879F)
	}
	totalPages := (len(mentions) + pageSize - 1) / pageSize
	if page > totalPages {
		return true, h.replyGroup(c, fmt.Sprintf(msgCentralized80A422CBDDB639C8, entertainment.PersianDigits(strconv.Itoa(totalPages))))
	}
	start := (page - 1) * pageSize
	end := start + pageSize
	if end > len(mentions) {
		end = len(mentions)
	}

	var b strings.Builder
	b.WriteString(msgCentralizedD32BBF9F6C3B7A07)
	fmt.Fprintf(&b, msgCentralized93E0E990B344795A,
		entertainment.PersianDigits(strconv.Itoa(page)),
		entertainment.PersianDigits(strconv.Itoa(totalPages)))
	if !completeList {
		b.WriteString(msgCentralizedD01AC69C425464AB)
	}
	b.WriteString(strings.Join(mentions[start:end], " "))
	return true, c.Send(b.String(), &tele.SendOptions{ParseMode: tele.ModeHTML})
}

func (h *Handler) handleEntertainmentLink(c tele.Context, raw string) (bool, error) {
	if args, ok := entertainmentCommandArgs(raw, msgCentralized24139474FB529365, "setlink"); ok {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeEntertainmentManagement(ctx, c); err != nil {
			return true, h.replyGroup(c, msgCentralized37485374F671213C)
		}
		if !strings.HasPrefix(args, "https://t.me/") && !strings.HasPrefix(args, "http://t.me/") {
			return true, h.replyGroup(c, msgCentralizedB37F9F1DC1B2230B)
		}
		if _, err := url.ParseRequestURI(args); err != nil {
			return true, h.replyGroup(c, msgCentralizedF2BDD86376BCC56D)
		}
		db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralizedEAA571842FD9BC4E)
		}
		_, err = db.ExecContext(ctx, `INSERT INTO group_settings (setting_key,setting_value) VALUES ('entertainment_saved_link',?) ON DUPLICATE KEY UPDATE setting_value=VALUES(setting_value)`, args)
		if err != nil {
			return true, err
		}
		return true, h.replyGroup(c, msgCentralizedE2DF1B636E6BC3A5)
	}
	if args, ok := entertainmentCommandArgs(raw, msgCentralized69E0652674F7269A, "dellink"); ok && args == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeEntertainmentManagement(ctx, c); err != nil {
			return true, h.replyGroup(c, msgCentralizedB93D2FB88C269664)
		}
		db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralizedF44886ADC30D01E4)
		}
		_, err = db.ExecContext(ctx, "DELETE FROM group_settings WHERE setting_key='entertainment_saved_link'")
		if err != nil {
			return true, err
		}
		return true, h.replyGroup(c, msgCentralizedFFD337B7F1B3D6DA)
	}
	if args, ok := entertainmentCommandArgs(raw, msgCentralizedEF268F89FE10BB8A, "createlink"); ok && args == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeEntertainmentManagement(ctx, c); err != nil {
			return true, h.replyGroup(c, msgCentralizedCC21365ACB7EADC5)
		}
		link, err := h.bot.InviteLink(c.Chat())
		if err != nil {
			return true, h.replyGroup(c, msgCentralized0916122F19559702)
		}
		return true, c.Send(msgCentralizedB8086C2F9B6BC906+html.EscapeString(link), &tele.SendOptions{ParseMode: tele.ModeHTML})
	}
	if args, ok := entertainmentCommandArgs(raw, msgCentralized424324FC76C7837E, "link"); ok && args == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralized0F630B575468F4E8)
		}
		var link string
		err = db.QueryRowContext(ctx, "SELECT setting_value FROM group_settings WHERE setting_key='entertainment_saved_link'").Scan(&link)
		if err != nil || link == "" {
			link, err = h.bot.InviteLink(c.Chat())
			if err != nil {
				return true, h.replyGroup(c, msgCentralized3EB1415549EEE461)
			}
		}
		return true, c.Send(msgCentralized82A199B73A853626+html.EscapeString(link), &tele.SendOptions{ParseMode: tele.ModeHTML})
	}
	return false, nil
}

func (h *Handler) handleEntertainmentPin(c tele.Context, raw string) (bool, error) {
	args, ok := entertainmentCommandArgs(raw, msgCentralized6BD8766548957FE5, "pin")
	if ok {
		if c.Message().ReplyTo == nil {
			return true, h.replyGroup(c, msgCentralized454FF1CAFDF8D52D)
		}
		minutes := int64(0)
		if args != "" {
			var valid bool
			minutes, valid = parsePositiveMinutes(args)
			if !valid || minutes > 10080 {
				return true, h.replyGroup(c, msgCentralized53EB1B27570779AB)
			}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeEntertainmentManagement(ctx, c); err != nil {
			return true, h.replyGroup(c, msgCentralized82CB85A63A812DBF)
		}
		if err := h.bot.Pin(c.Message().ReplyTo); err != nil {
			return true, h.replyGroup(c, msgCentralized9763547D78D8E774)
		}
		if minutes > 0 {
			db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
			if err == nil {
				err = ensureEntertainmentSchema(ctx, db)
			}
			if err == nil {
				_, err = db.ExecContext(ctx, `INSERT INTO group_entertainment_temporary_pins
					(chat_id, message_id, unpin_at_unix, attempts)
					VALUES (?, ?, ?, 0)
					ON DUPLICATE KEY UPDATE unpin_at_unix=VALUES(unpin_at_unix), attempts=0`,
					c.Chat().ID, c.Message().ReplyTo.ID, time.Now().Add(time.Duration(minutes)*time.Minute).Unix())
			}
			if err != nil {
				_ = h.bot.Unpin(c.Chat(), c.Message().ReplyTo)
				return true, h.replyGroup(c, msgCentralized6612D02D63F3E416)
			}
		}
		return true, h.replyGroup(c, msgCentralized743D294646354A56)
	}

	args, ok = entertainmentCommandArgs(raw, msgCentralized5266976D970A7949, "unpin")
	if ok && args == "" {
		if c.Message().ReplyTo == nil {
			return true, h.replyGroup(c, msgCentralizedCDEB3DC399591FD1)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeEntertainmentManagement(ctx, c); err != nil {
			return true, h.replyGroup(c, msgCentralizedAFBD2ED34C50C734)
		}
		if err := h.bot.Unpin(c.Chat(), c.Message().ReplyTo); err != nil {
			return true, h.replyGroup(c, msgCentralized1C47CDB9DC9EB077)
		}
		if db, err := h.openEntertainmentDB(ctx, c.Chat().ID); err == nil {
			if ensureEntertainmentSchema(ctx, db) == nil {
				_, _ = db.ExecContext(ctx, "DELETE FROM group_entertainment_temporary_pins WHERE chat_id=? AND message_id=?", c.Chat().ID, c.Message().ReplyTo.ID)
			}
		}
		return true, h.replyGroup(c, msgCentralized0A0605F36D53EAB1)
	}
	if ok {
		return true, h.replyGroup(c, msgCentralized4184D0CEC4288B6C)
	}
	return false, nil
}

func (h *Handler) handleEntertainmentPhoto(c tele.Context, raw string) (bool, error) {
	args, ok := entertainmentCommandArgs(raw, msgCentralizedC22D9FDBC0EDC037, "setphoto")
	if !ok || args != "" {
		return false, nil
	}
	if c.Message().ReplyTo == nil || c.Message().ReplyTo.Photo == nil {
		return true, h.replyGroup(c, msgCentralized00C2EB9FDACD1B06)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeEntertainmentManagement(ctx, c); err != nil {
		return true, h.replyGroup(c, msgCentralizedA54B5CFC41931C95)
	}
	if err := h.bot.SetGroupPhoto(c.Chat(), c.Message().ReplyTo.Photo); err != nil {
		return true, h.replyGroup(c, msgCentralizedB8CC85A92BD8D54C)
	}
	return true, h.replyGroup(c, msgCentralized31E3D8D6EAD2ACF0)
}

func (h *Handler) handleEntertainmentProfile(c tele.Context, raw string) (bool, error) {
	args, ok := entertainmentCommandArgs(raw, msgCentralizedA66555CE68B7292E, "getpro")
	if !ok {
		return false, nil
	}
	index := 1
	if args != "" {
		n, err := strconv.Atoi(normalizeTelegramDigits(strings.TrimSpace(args)))
		if err != nil || n < 1 || n > 100 {
			return true, h.replyGroup(c, msgCentralizedD85AE106A5E89FC5)
		}
		index = n
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, msgCentralized3D2AC144A9847914)
	}
	member, user, err := h.entertainmentTarget(c, db, "")
	if err != nil || user == nil {
		return true, h.replyGroup(c, msgCentralized02EB7F4DC24B7471)
	}
	photos, err := h.bot.ProfilePhotosOf(user, index-1, 1)
	if err != nil {
		return true, h.replyGroup(c, msgCentralizedE6C254164D0D996C)
	}
	if len(photos) == 0 {
		return true, h.replyGroup(c, msgCentralizedB0AECC75D961DBBE)
	}
	_, err = h.bot.Send(c.Chat(), &photos[0], &tele.SendOptions{Caption: fmt.Sprintf(msgCentralized6AEB559EF5783183, entertainment.PersianDigits(strconv.Itoa(index)), html.EscapeString(memberDisplay(member)))})
	return true, err
}

func (h *Handler) handleEntertainmentSticker(c tele.Context, raw string) (bool, error) {
	if args, ok := entertainmentCommandArgs(raw, msgCentralized8867E6AFFACBA6D1, msgCentralizedED071A5DA874EB5D, msgCentralized97B87B9523C00670, "packlist"); ok && args == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralizedCCDC41C20B122C78)
		}
		if err := ensureEntertainmentSchema(ctx, db); err != nil {
			return true, err
		}
		rows, err := db.QueryContext(ctx, `SELECT set_name, set_title, set_format
			FROM group_entertainment_sticker_packs WHERE telegram_id=? ORDER BY set_format`, c.Sender().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralizedCCDC41C20B122C78)
		}
		defer rows.Close()
		var b strings.Builder
		b.WriteString(msgCentralized1448EDFE1A460F6B)
		count := 0
		for rows.Next() {
			var name, title, format string
			if err := rows.Scan(&name, &title, &format); err != nil {
				return true, err
			}
			formatLabel := entertainmentStickerFormatLabel(format)
			fmt.Fprintf(&b, "• %s\n%s\nhttps://t.me/addstickers/%s\n\n",
				html.EscapeString(title), formatLabel, url.PathEscape(name))
			count++
		}
		if err := rows.Err(); err != nil {
			return true, err
		}
		if count == 0 {
			return true, h.replyGroup(c, msgCentralizedD745DD634D8A7556)
		}
		return true, c.Send(strings.TrimSpace(b.String()), &tele.SendOptions{ParseMode: tele.ModeHTML})
	}

	if args, ok := entertainmentCommandArgs(raw, msgCentralized8C67A6BD32EFBD87, "delsticker"); ok && args == "" {
		if c.Message().ReplyTo == nil || c.Message().ReplyTo.Sticker == nil {
			return true, h.replyGroup(c, msgCentralized054DD48356EFB4FF)
		}
		if err := h.bot.DeleteSticker(c.Message().ReplyTo.Sticker.FileID); err != nil {
			return true, h.replyGroup(c, msgCentralized0B7759E09776F290)
		}
		return true, h.replyGroup(c, msgCentralized3C39359A565C33E5)
	}

	if args, ok := entertainmentCommandArgs(raw, msgCentralized1207462A37733394, "delpack"); ok && args == "" {
		ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
		defer cancel()
		db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralized302518D5207F2B94)
		}
		if err := ensureEntertainmentSchema(ctx, db); err != nil {
			return true, err
		}
		rows, err := db.QueryContext(ctx, `SELECT set_name, set_format FROM group_entertainment_sticker_packs WHERE telegram_id=?`, c.Sender().ID)
		if err != nil {
			return true, h.replyGroup(c, msgCentralizedBA7C8FFB13E5BF58)
		}
		type pack struct{ name, format string }
		packs := make([]pack, 0)
		for rows.Next() {
			var item pack
			if err := rows.Scan(&item.name, &item.format); err != nil {
				rows.Close()
				return true, err
			}
			packs = append(packs, item)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return true, err
		}
		rows.Close()
		if len(packs) == 0 {
			return true, h.replyGroup(c, msgCentralized1E8E581CAFF7B965)
		}
		deleted := 0
		for _, item := range packs {
			if err := h.bot.DeleteStickerSet(item.name); err != nil {
				continue
			}
			_, _ = db.ExecContext(ctx, "DELETE FROM group_entertainment_sticker_packs WHERE telegram_id=? AND set_format=?", c.Sender().ID, item.format)
			deleted++
		}
		if deleted == 0 {
			return true, h.replyGroup(c, msgCentralized2AC43B16486FED95)
		}
		return true, h.replyGroup(c, fmt.Sprintf(msgCentralized6F9A792C7C511B3A, entertainment.PersianDigits(strconv.Itoa(deleted))))
	}

	if args, ok := entertainmentCommandArgs(raw, msgCentralized2B0BFFE395D40804, "createpack", msgCentralizedF1F08C32D668CA2A, "addsticker"); ok {
		if c.Message().ReplyTo == nil {
			return true, h.replyGroup(c, msgCentralized9944B161AFC561FB)
		}
		return true, h.addRepliedStickerToUserPack(c, args)
	}

	if _, ok := entertainmentCommandArgs(raw, msgCentralized1C64CE40AFA6D7BB, "tophoto"); ok {
		if c.Message().ReplyTo == nil {
			return true, h.replyGroup(c, msgCentralized9648015CF24E2233)
		}
		return true, h.convertEntertainmentStickerMedia(c, "photo")
	}
	if _, ok := entertainmentCommandArgs(raw, msgCentralized69ED20BB69A7C5D0, "togif"); ok {
		if c.Message().ReplyTo == nil {
			return true, h.replyGroup(c, msgCentralized9648015CF24E2233)
		}
		return true, h.convertEntertainmentStickerMedia(c, "gif")
	}
	if _, ok := entertainmentCommandArgs(raw, msgCentralized73239829B28FBD6F, "tosticker"); ok {
		if c.Message().ReplyTo == nil {
			return true, h.replyGroup(c, msgCentralized7897D47E5A25F23D)
		}
		return true, h.convertEntertainmentStickerMedia(c, "video_sticker")
	}
	return false, nil
}

func entertainmentStickerFormatLabel(format string) string {
	switch format {
	case tele.StickerStatic:
		return msgCentralized407C9C2A285DD9A4
	case tele.StickerAnimated:
		return msgCentralized9B743D78748ACBC2
	case tele.StickerVideo:
		return msgCentralizedD891C98A8903EDA1
	default:
		return msgCentralized4F7BB4DAF15FEDE3
	}
}

func entertainmentStickerPackName(userID, groupID int64, format, botUsername string) string {
	seed := fmt.Sprintf("%d:%s", groupID, format)
	return fmt.Sprintf("w%d_%08x_by_%s", userID, crc32.ChecksumIEEE([]byte(seed)), strings.ToLower(strings.TrimPrefix(botUsername, "@")))
}

func (h *Handler) addStickerFileToUserPack(ctx context.Context, c tele.Context, file tele.File, format tele.StickerSetFormat, title string) error {
	db, err := h.openEntertainmentDB(ctx, c.Chat().ID)
	if err != nil {
		return h.replyGroup(c, msgCentralized88292948AC915CC4)
	}
	if err := ensureEntertainmentSchema(ctx, db); err != nil {
		return err
	}
	if h.bot.Me == nil || strings.TrimSpace(h.bot.Me.Username) == "" {
		return h.replyGroup(c, msgCentralizedFC132C5017FBE246)
	}
	var name, storedTitle string
	err = db.QueryRowContext(ctx, `SELECT set_name, set_title FROM group_entertainment_sticker_packs
		WHERE telegram_id=? AND set_format=?`, c.Sender().ID, string(format)).Scan(&name, &storedTitle)
	isNew := errors.Is(err, sql.ErrNoRows)
	if err != nil && !isNew {
		return err
	}
	if isNew {
		title = strings.TrimSpace(title)
		if title == "" {
			title = strings.TrimSpace(c.Sender().FirstName + " " + c.Sender().LastName)
		}
		if title == "" {
			title = "Wolf Security Stickers"
		}
		if runes := []rune(title); len(runes) > 64 {
			title = string(runes[:64])
		}
		name = entertainmentStickerPackName(c.Sender().ID, c.Chat().ID, string(format), h.bot.Me.Username)
		storedTitle = title
	}
	input := tele.InputSticker{File: file, Format: string(format), Emojis: []string{"🙂"}}
	if isNew {
		set := &tele.StickerSet{
			Type: tele.StickerRegular, Name: name, Title: storedTitle,
			Input: []tele.InputSticker{input},
		}
		if err := h.bot.CreateStickerSet(&tele.User{ID: c.Sender().ID}, set); err != nil {
			return h.replyGroup(c, msgCentralized877A67BF10C9B94E+html.EscapeString(err.Error()))
		}
		_, err := db.ExecContext(ctx, `INSERT INTO group_entertainment_sticker_packs
			(telegram_id, set_format, set_name, set_title) VALUES (?,?,?,?)`,
			c.Sender().ID, string(format), name, storedTitle)
		if err != nil {
			return h.replyGroup(c, msgCentralizedA4BBF688AF8151AD)
		}
		return h.replyGroup(c, msgCentralized66562853EE4418AB+name)
	}
	if err := h.bot.AddStickerToSet(&tele.User{ID: c.Sender().ID}, name, input); err != nil {
		return h.replyGroup(c, msgCentralized761D567C20B454BA+html.EscapeString(err.Error()))
	}
	return h.replyGroup(c, msgCentralized791CEFFD4348EBEB)
}

func (h *Handler) addRepliedStickerToUserPack(c tele.Context, title string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	reply := c.Message().ReplyTo

	if reply.Sticker != nil {
		format := tele.StickerStatic
		if reply.Sticker.Video {
			format = tele.StickerVideo
		} else if reply.Sticker.Animated {
			format = tele.StickerAnimated
		}
		return h.addStickerFileToUserPack(ctx, c, tele.File{FileID: reply.Sticker.FileID}, format, title)
	}

	file, ext, err := entertainmentReplyFile(reply)
	if err != nil {
		return h.replyGroup(c, msgCentralizedB70D8592FD93087A)
	}
	if ext == ".tgs" || ext == ".webm" || ext == ".mp4" || ext == ".gif" {
		return h.replyGroup(c, msgCentralizedACB31F3FB7D7E637)
	}
	ffmpeg, err := entertainment.FFmpegAvailable()
	if err != nil {
		return h.replyGroup(c, "⚠️ "+err.Error())
	}
	tempDir, err := os.MkdirTemp("", "wolf-sticker-*")
	if err != nil {
		return h.replyGroup(c, msgCentralizedD42021160318537D)
	}
	defer os.RemoveAll(tempDir)
	inputPath := filepath.Join(tempDir, "source"+ext)
	outputPath := filepath.Join(tempDir, "sticker.webp")
	if file.FileSize > 20*1024*1024 {
		return h.replyGroup(c, msgCentralized1B75778A8F8B4828)
	}
	if err := h.bot.Download(&file, inputPath); err != nil {
		return h.replyGroup(c, msgCentralizedCE7698B8294E244B)
	}
	if err := entertainment.ConvertImageToStaticSticker(ctx, ffmpeg, inputPath, outputPath); err != nil {
		return h.replyGroup(c, msgCentralizedEE573B6619AAF222+html.EscapeString(err.Error()))
	}
	return h.addStickerFileToUserPack(ctx, c, tele.FromDisk(outputPath), tele.StickerStatic, title)
}

func entertainmentReplyFile(message *tele.Message) (tele.File, string, error) {
	if message == nil {
		return tele.File{}, "", errors.New(msgCentralizedCAA85015589BA486)
	}
	switch {
	case message.Sticker != nil:
		if message.Sticker.Animated {
			return message.Sticker.File, ".tgs", nil
		}
		if message.Sticker.Video {
			return message.Sticker.File, ".webm", nil
		}
		return message.Sticker.File, ".webp", nil
	case message.Photo != nil:
		return *message.Photo.MediaFile(), ".jpg", nil
	case message.Video != nil:
		return *message.Video.MediaFile(), ".mp4", nil
	case message.Animation != nil:
		return *message.Animation.MediaFile(), ".mp4", nil
	case message.Document != nil:
		file := *message.Document.MediaFile()
		ext := strings.ToLower(filepath.Ext(message.Document.FileName))
		if ext == "" {
			switch strings.ToLower(message.Document.MIME) {
			case "image/webp":
				ext = ".webp"
			case "image/png":
				ext = ".png"
			case "image/jpeg":
				ext = ".jpg"
			case "image/gif":
				ext = ".gif"
			case "video/webm":
				ext = ".webm"
			case "video/mp4":
				ext = ".mp4"
			case "application/x-tgsticker":
				ext = ".tgs"
			}
		}
		if ext == "" {
			return tele.File{}, "", errors.New(msgCentralizedD14C4E538526EDE7)
		}
		return file, ext, nil
	default:
		return tele.File{}, "", errors.New(msgCentralized7A0473967C3B8BDA)
	}
}

func (h *Handler) convertEntertainmentStickerMedia(c tele.Context, conversion string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	file, ext, err := entertainmentReplyFile(c.Message().ReplyTo)
	if err != nil {
		return h.replyGroup(c, msgCentralized6DEB1665B3496DCF)
	}
	if ext == ".tgs" {
		return h.replyGroup(c, msgCentralized40FC2E28EE17FBF4)
	}
	ffmpeg, err := entertainment.FFmpegAvailable()
	if err != nil {
		return h.replyGroup(c, "⚠️ "+err.Error())
	}
	tempDir, err := os.MkdirTemp("", "wolf-media-convert-*")
	if err != nil {
		return h.replyGroup(c, msgCentralizedFE658195454F9084)
	}
	defer os.RemoveAll(tempDir)
	if file.FileSize > 20*1024*1024 {
		return h.replyGroup(c, msgCentralized1B75778A8F8B4828)
	}
	inputPath := filepath.Join(tempDir, "source"+ext)
	if err := h.bot.Download(&file, inputPath); err != nil {
		return h.replyGroup(c, msgCentralized0334347736479E80)
	}

	switch conversion {
	case "photo":
		output := filepath.Join(tempDir, "sticker.png")
		if err := entertainment.ConvertStickerToPhoto(ctx, ffmpeg, inputPath, output); err != nil {
			return h.replyGroup(c, msgCentralizedE16F5F4E39A340C6+html.EscapeString(err.Error()))
		}
		_, err = h.bot.Send(c.Chat(), &tele.Photo{File: tele.FromDisk(output)}, &tele.SendOptions{Caption: msgCentralized0708F03E00B8CF40})
		return err
	case "gif":
		output := filepath.Join(tempDir, "sticker.gif")
		if err := entertainment.ConvertStickerToGIF(ctx, ffmpeg, inputPath, output); err != nil {
			return h.replyGroup(c, msgCentralizedA4A30D3C9CB5BC1B+html.EscapeString(err.Error()))
		}
		_, err = h.bot.Send(c.Chat(), &tele.Animation{File: tele.FromDisk(output)}, &tele.SendOptions{Caption: msgCentralized0BF4FFB6FF6C60BA})
		return err
	case "video_sticker":
		if ext != ".mp4" && ext != ".webm" && ext != ".gif" {
			return h.replyGroup(c, msgCentralized21CC9FD715C0F6AE)
		}
		output := filepath.Join(tempDir, "sticker.webm")
		if err := entertainment.ConvertVideoToVideoSticker(ctx, ffmpeg, inputPath, output); err != nil {
			return h.replyGroup(c, msgCentralized06C70FFC9DB56858+html.EscapeString(err.Error()))
		}
		return h.addStickerFileToUserPack(ctx, c, tele.FromDisk(output), tele.StickerVideo, "")
	default:
		return h.replyGroup(c, msgCentralized20EF7BEDF95F8109)
	}
}

func (h *Handler) runEntertainmentPinScheduler(ctx context.Context) {
	if h == nil || h.groups == nil {
		return
	}
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			groupIDs, err := h.groups.ProvisionedChatIDs()
			if err != nil {
				if h.log != nil {
					h.log.Warn("list groups for temporary entertainment pins", "error", err)
				}
				continue
			}
			if h.owners != nil {
				ownerCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
				ownedIDs, ownerErr := h.owners.GroupChatIDs(ownerCtx)
				cancel()
				if ownerErr == nil {
					groupIDs = mergeUniqueGroupIDs(groupIDs, ownedIDs)
				}
			}
			for _, groupID := range groupIDs {
				h.processDueEntertainmentPins(ctx, groupID)
			}
		}
	}
}

func (h *Handler) processDueEntertainmentPins(parent context.Context, groupID int64) {
	ctx, cancel := context.WithTimeout(parent, 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return
	}
	if err := ensureEntertainmentSchema(ctx, db); err != nil {
		return
	}
	rows, err := db.QueryContext(ctx, `SELECT message_id, attempts
		FROM group_entertainment_temporary_pins
		WHERE chat_id=? AND unpin_at_unix<=? ORDER BY unpin_at_unix LIMIT 25`, groupID, time.Now().Unix())
	if err != nil {
		return
	}
	type duePin struct {
		messageID int64
		attempts  int
	}
	due := make([]duePin, 0)
	for rows.Next() {
		var item duePin
		if err := rows.Scan(&item.messageID, &item.attempts); err != nil {
			rows.Close()
			return
		}
		due = append(due, item)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return
	}
	rows.Close()
	for _, item := range due {
		if item.messageID <= 0 {
			continue
		}
		unpinErr := h.bot.Unpin(&tele.Chat{ID: groupID}, int(item.messageID))
		if unpinErr == nil {
			_, _ = db.ExecContext(ctx, "DELETE FROM group_entertainment_temporary_pins WHERE chat_id=? AND message_id=?", groupID, item.messageID)
			continue
		}
		if item.attempts >= 4 {
			_, _ = db.ExecContext(ctx, "DELETE FROM group_entertainment_temporary_pins WHERE chat_id=? AND message_id=?", groupID, item.messageID)
			if h.log != nil {
				h.log.Warn("gave up unpinning temporary entertainment message", "group_id", groupID, "message_id", item.messageID, "error", unpinErr)
			}
			continue
		}
		_, _ = db.ExecContext(ctx, `UPDATE group_entertainment_temporary_pins
			SET attempts=attempts+1, unpin_at_unix=? WHERE chat_id=? AND message_id=?`,
			time.Now().Add(time.Minute).Unix(), groupID, item.messageID)
		if h.log != nil {
			h.log.Warn("retry temporary entertainment unpin", "group_id", groupID, "message_id", item.messageID, "error", unpinErr)
		}
	}
}

// Source: font_command.go
// handleFontCommand is a public entertainment command and doesn't require a bot role.
func (h *Handler) handleFontCommand(c tele.Context) (bool, error) {
	if c.Message() == nil || c.Chat() == nil || c.Sender() == nil {
		return false, nil
	}
	text, matched := entertainment.ParseFontCommand(c.Message().Text)
	if !matched {
		return false, nil
	}
	if text == "" {
		return true, c.Send(msgCentralizedDF4DEBDFECC387D7)
	}
	if utf8.RuneCountInString(text) > entertainment.MaxFontInputRunes {
		return true, c.Send(fmt.Sprintf(msgCentralizedB0D9B15471193ADF, entertainment.PersianDigits(fmt.Sprint(entertainment.MaxFontInputRunes))))
	}
	output := entertainment.RenderFontVariants(text)
	if len([]rune(output)) > 3900 {
		return true, c.Send(msgCentralizedF5B1B7FF694359B0)
	}
	return true, c.Send(output, &tele.SendOptions{ParseMode: tele.ModeHTML})
}
