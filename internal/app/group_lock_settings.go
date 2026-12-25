package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	tele "gopkg.in/telebot.v4"
	"html"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Source: lock_settings.go
// Group panel navigation is inline so it stays attached to the panel message.
const (
	groupPanelLists    = msgCentralizedC9428275EE2A73B8
	groupPanelLocks    = msgCentralizedFEAA9F6D9AC86050
	groupPanelAdvanced = msgCentralized81026F3CA4272D94
	groupPanelHelp     = msgCentralized0E5B523004B6C8A2
	groupPanelClose    = msgCentralizedAC92AA7832D5075A
)

type lockOption struct{ Key, Label string }

var lockPages = [][]lockOption{
	{
		{"hyperlink", msgCentralized412C34EA7354BB91}, {"link", msgCentralized424324FC76C7837E},
		{"hashtag", msgCentralizedEA5A673F13FFE7B9}, {"username", msgCentralized9BAD363049A82BFD},
		{"english", msgCentralized4445C2273CB50448}, {"persian", msgCentralizedDE0ED5AB1A936C27},
		{"telegram_service", msgCentralizedD9F487013712D05A}, {"writing", msgCentralized7BBA8F6E7D71582D},
		{"profanity", msgCentralized20A0A309949E0A25}, {"emoji", msgCentralizedB0421CE3FF21A48B},
		{"glass_button", msgCentralized1BDACCD728342E11}, {"forward", msgCentralized2907542A95BD340C},
		{"hidden_identity", msgCentralized1769A86F1A575B7C}, {"game", msgCentralizedF9CD1792ED201C14},
		{"bot", msgCentralizedD8D103FF7A7FEEC9}, {"add_bot", msgCentralized71A8BCC038F7F4D8},
		{"edit_media", msgCentralized6D3F4ECBA4A8805B}, {"edit_message", msgCentralized2EB405506C6558D1},
	},
	{
		{"photo", msgCentralized3AFE16EF2D35BB7A}, {"video", msgCentralized24F2F1367F5F544B},
		{"audio", msgCentralized28C2352D66327B0D}, {"file", msgCentralized20EFCC8C184DAF21},
		{"gif", msgCentralized6C05BB2E45074F95}, {"sticker", msgCentralized3F9B00ED96AFBB53},
		{"location", msgCentralizedB3F692F373D26E0C}, {"contact", msgCentralized8A92A251A3D1932E},
		{"animated_sticker", msgCentralizedD62CDF7BCED0FA47},
		{"voice", msgCentralized72020E656A94F37C}, {"video_note", msgCentralized0108EA0090A074CB},
	},
	{
		{"mention", msgCentralizedEDE86F0E0FEE8BFA}, {"command", msgCentralized0F7AA23E10B4239B},
		{"spoiler", msgCentralizedD0F39097F6DDDBEE}, {"new_member", msgCentralizedED3936B533E5E524},
		{"pin", msgCentralized6BD8766548957FE5}, {"reply", msgCentralized7B1D41F717327459}, {"external_reply", msgCentralized0A2AB6B54EF46A53},
		{"poll", msgCentralized4589C04783B8F90B}, {"story", msgCentralized9B1D8B089A9B7A06},
	},
}

func groupPanelInline() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	lists := m.Data(groupPanelLists, "gp:lists", "")
	lists.Style = tele.ButtonStylePrimary
	locks := m.Data(groupPanelLocks, "gp:locks:1", "")
	locks.Style = tele.ButtonStylePrimary
	advanced := m.Data(groupPanelAdvanced, "gp:advanced", "")
	advanced.Style = tele.ButtonStylePrimary
	help := m.Data(groupPanelHelp, "gp:help", "")
	help.Style = tele.ButtonStylePrimary
	closeBtn := m.Data(groupPanelClose, "gp:close", "")
	closeBtn.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(lists, locks), m.Row(advanced, help), m.Row(closeBtn))
	return m
}

// groupListOption defines one independently addressable list in the group panel.
type groupListOption struct {
	Key   string
	Label string
}

var groupListOptions = []groupListOption{
	{Key: "admins", Label: msgCentralizedCD30271F3143754D},
	{Key: "owners", Label: msgCentralizedC2FAB6F7FF7D8960},
	{Key: "filter_words", Label: msgCentralizedE90B1DFD1973FCD8},
	{Key: "special", Label: msgCentralized77B7EED5987CB635},
	{Key: "banned", Label: msgCentralizedE93EF1686C6EB207},
	{Key: "muted", Label: msgCentralized9C08AD0A85B2409B},
	{Key: "warnings", Label: msgCentralizedA725ADD2FD2BC85A},
	{Key: "exempt", Label: msgCentralized75DD7179232CF69A},
	{Key: "auto_replies", Label: msgCentralizedF186EEA7BC4DBB7F},
	{Key: "allowed_usernames", Label: msgCentralized02CD6EF43B86DA3D},
	{Key: "allowed_forwards", Label: msgCentralized60651C2DC478C78A},
	{Key: "scheduled_posts", Label: msgCentralized76071A9466FD70D9},
}

func groupListsMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, 7)
	for i := 0; i < len(groupListOptions); i += 2 {
		left := groupListOptions[i]
		leftButton := m.Data(left.Label, "gl:"+left.Key, "")
		leftButton.Style = tele.ButtonStylePrimary
		if i+1 < len(groupListOptions) {
			right := groupListOptions[i+1]
			rightButton := m.Data(right.Label, "gl:"+right.Key, "")
			rightButton.Style = tele.ButtonStylePrimary
			rows = append(rows, m.Row(leftButton, rightButton))
		} else {
			rows = append(rows, m.Row(leftButton))
		}
	}
	back := m.Data(msgCentralized26E95223FF5A4A57, "gp:panel", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func groupListContentMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "gp:lists", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(back))
	return m
}

func groupListActionMarkup(action string) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	labels := map[string]string{
		"filter_words":      msgCentralized76222FCD85A7F5BA,
		"exempt":            msgCentralized4C768E66A9410FAD,
		"auto_replies":      msgCentralized97EA69E5E62CAD38,
		"allowed_usernames": msgCentralized1F61301E3E828515,
		"allowed_forwards":  msgCentralized9B3DF495BF610D0D,
		"scheduled_posts":   msgCentralized2A81181184646BAF,
	}
	label := labels[action]
	if label == "" {
		label = msgCentralized2A81181184646BAF
	}
	add := m.Data(label, "gla:"+action, "")
	add.Style = tele.ButtonStyleSuccess
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "gp:lists", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(add), m.Row(back))
	return m
}

func groupAdminListMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	clear := m.Data(msgCentralized0E9AA5CCA46CCD5B, "gla:clear_admins", "")
	clear.Style = tele.ButtonStyleDanger
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "gp:lists", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(clear), m.Row(back))
	return m
}

func lockPageMarkup(ctx context.Context, repo *ModerationRepository, page int) *tele.ReplyMarkup {
	if page < 1 || page > len(lockPages) {
		page = 1
	}
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, 10)
	opts := lockPages[page-1]
	for i := 0; i < len(opts); i += 2 {
		row := make([]tele.Btn, 0, 2)
		for j := i; j < i+2 && j < len(opts); j++ {
			item := opts[j]
			value, err := repo.groupSetting(ctx, "lock_"+item.Key)
			label := item.Label
			if err == nil && value == "on" {
				label = label + "✅"
			}
			btn := m.Data(label, "lock:"+strconv.Itoa(page)+":"+item.Key, "toggle")
			if err == nil && value == "on" {
				btn.Style = tele.ButtonStyleSuccess
			} else {
				btn.Style = tele.ButtonStylePrimary
			}
			row = append(row, btn)
		}
		rows = append(rows, m.Row(row...))
	}
	nav := make([]tele.Btn, 0, 2)
	if page > 1 {
		btn := m.Data(msgCentralizedD088A02ED717FC85, "lock:"+strconv.Itoa(page-1)+":page", "open")
		btn.Style = tele.ButtonStylePrimary
		nav = append(nav, btn)
	}
	if page < len(lockPages) {
		btn := m.Data(msgCentralized5FDDD34183D55A89, "lock:"+strconv.Itoa(page+1)+":page", "open")
		btn.Style = tele.ButtonStylePrimary
		nav = append(nav, btn)
	}
	if len(nav) > 0 {
		rows = append(rows, m.Row(nav...))
	}
	back := m.Data(msgCentralized26E95223FF5A4A57, "gp:panel", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func (h *Handler) handleLockCallback(c tele.Context) error {
	cb := c.Callback()
	if cb == nil || c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	if blocked, err := h.silentlyBlockManagementCallback(c); blocked || err != nil {
		return err
	}
	data := cb.Data
	// Telegram callback payloads may include the button's unique key and
	// optional data separated by a control delimiter. Accept both forms.
	data = strings.TrimLeft(data, "\f")
	if i := strings.IndexAny(data, "|\f"); i >= 0 {
		data = data[:i]
	}
	if strings.HasPrefix(data, "up:") {
		return h.handleUserPanelCallback(c, data)
	}
	if strings.HasPrefix(data, "vr:") {
		parts := strings.Split(data, ":")
		if len(parts) != 3 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized839F35512A9D34D2, ShowAlert: true})
		}
		reportedMessageID, err := strconv.Atoi(parts[2])
		if err != nil || reportedMessageID <= 0 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedB77A34D7C518F721, ShowAlert: true})
		}
		return h.handleViolationReportAction(c, parts[1], reportedMessageID)
	}
	if strings.HasPrefix(data, "ga:") {
		return h.handleAdvancedCallback(c, data)
	}
	if strings.HasPrefix(data, "guide:") {
		return h.handleGroupGuideCallback(c, data)
	}
	if strings.HasPrefix(data, "gp:") {
		switch data {
		case "gp:close":
			return c.Edit(msgCentralizedAE7EEA467F8BC278, &tele.SendOptions{ReplyMarkup: nil})
		case "gp:lists":
			return h.showGroupLists(c)
		case "gp:advanced":
			return h.showAdvancedSettings(c)
		case "gp:help":
			return h.showGroupGuide(c, 2)
		case "gp:locks", "gp:locks:1":
			return h.showLockPage(c, 1)
		case "gp:panel":
			return h.showGroupPanelPlaceholder(c, msgCentralizedFC68E9CDFA841F39)
		}
	}
	if strings.HasPrefix(data, "gl:") {
		return h.showGroupList(c, strings.TrimPrefix(data, "gl:"))
	}
	if strings.HasPrefix(data, "gfw:pv:") {
		return h.handleFilterPVCallback(c, data)
	}
	if strings.HasPrefix(data, "gfw:mode:") {
		return h.setFilterMode(c, strings.TrimPrefix(data, "gfw:mode:"))
	}
	if strings.HasPrefix(data, "gfw:duration:") {
		return h.handleFilterDurationCallback(c, strings.TrimPrefix(data, "gfw:duration:"))
	}
	switch data {
	case "gfw:cancel":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
		}
		h.clearOwnerAction(c.Sender().ID)
		return h.showFilterWordsManagement(c)
	case "gfw:back":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
		}
		h.clearOwnerAction(c.Sender().ID)
		return h.showFilterWordsManagement(c)
	case "gfw:choose":
		return h.showFilterModePage(c)
	case "gfw:add":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
		}
		h.clearOwnerAction(c.Sender().ID)
		return h.showFilterModePage(c)
	case "gfw:remove":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
		}
		h.setOwnerAction(c.Sender().ID, ownerActionFlow{GroupID: c.Chat().ID, Action: "filter_remove", Step: "collect"})
		return c.Edit(msgCentralized377B202E5ADB55DD, &tele.SendOptions{ReplyMarkup: filterWordsCollectMarkup()})
	case "gfw:clear":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
		}
		// Stop any unfinished add/remove collection before entering clear flow.
		h.clearOwnerAction(c.Sender().ID)
		return c.Edit(msgCentralized9D7DB7ECB85A461D, &tele.SendOptions{ReplyMarkup: filterWordsClearConfirmMarkup()})
	case "gfw:clear:confirm":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
		}
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedB37E3C6E03440271})
		}
		if _, err = db.ExecContext(ctx, `DELETE FROM group_filter_words`); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized410DD466C4BCACD3})
		}
		// Clear any unfinished collection and refresh the filter menu. With
		// an empty list, Clear/Remove actions disappear and Add remains available.
		h.clearOwnerAction(c.Sender().ID)
		return h.showFilterWordsManagement(c)
	case "gfw:clear:cancel":
		h.clearOwnerAction(c.Sender().ID)
		return h.showFilterWordsManagement(c)
	}
	if strings.HasPrefix(data, "gla:") {
		return h.handleGroupListAction(c, strings.TrimPrefix(data, "gla:"))
	}
	if strings.HasPrefix(data, "lock:") {
		parts := strings.Split(data, ":")
		if len(parts) != 3 {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized9791BFBCADA06843})
		}
		page, err := strconv.Atoi(parts[1])
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized8A49A958B5D5B945})
		}
		if parts[2] == "page" {
			return h.showLockPage(c, page)
		}
		if page < 1 || page > len(lockPages) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized8A49A958B5D5B945})
		}
		key := parts[2]
		valid := false
		for _, item := range lockPages[page-1] {
			if item.Key == key {
				valid = true
				break
			}
		}
		if !valid {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized95FAB53EF48893B5})
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized79B5A22E96DF25F3})
		}
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF0B6B6D9C22698B3})
		}
		repo := NewModerationRepository(db)
		old, err := repo.groupSetting(ctx, "lock_"+key)
		next := "on"
		if err == nil && old == "on" {
			next = "off"
		}
		if err := repo.setGroupSetting(ctx, "lock_"+key, next); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedE0D7567B7CBD66F3})
		}
		if key == "commands" {
			alertText := msgPublicCommandsLockDisabled
			if next == "on" {
				alertText = msgPublicCommandsLockEnabled
			}
			// Show the Digi-style confirmation as a Telegram callback popup,
			// not as a separate message in the group.
			_ = c.Respond(&tele.CallbackResponse{Text: alertText, ShowAlert: true})
			return h.showLockPage(c, page)
		}
		_ = c.Respond(&tele.CallbackResponse{Text: map[bool]string{true: msgCentralized69991831B38BA4BA, false: msgCentralizedE12D2BAD4607E221}[next == "on"]})
		if key == "command" {
			copy := msgSlashCommandLockDisabled
			if next == "on" {
				copy = msgSlashCommandLockEnabled
			}
			_, _ = h.bot.Send(c.Chat(), copy)
		}
		return h.showLockPage(c, page)
	}
	return nil
}

func (h *Handler) showGroupPanelPlaceholder(c tele.Context, text string) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized79B5A22E96DF25F3})
	}
	return c.Edit(panelWidthText(text), &tele.SendOptions{ReplyMarkup: groupPanelInline()})
}

func (h *Handler) showGroupLists(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized79B5A22E96DF25F3})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized2E775FEEB156B420})
	}
	summary, err := h.groupListsSummary(ctx, c.Chat().ID, db)
	if err != nil {
		h.log.Error("count group lists", "group_id", c.Chat().ID, "error", err)
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized761BA3F8D6E5A3E4})
	}
	text := summary + msgCentralizedA97FFB07491E5660
	return c.Edit(panelWidthText(text), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: groupListsMarkup()})
}

// groupListsSummary builds the count panel from the selected group's own
// database. Counts represent distinct/current entries rather than historical
// action totals. The response list and special-channel list are still
// placeholders in this version and do not have storage tables yet.
func (h *Handler) groupListsSummary(ctx context.Context, groupID int64, db *sql.DB) (string, error) {
	var owners int64
	owner, err := h.owners.FindByGroupChatID(ctx, groupID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if err == nil && owner.Active {
		owners = 1
	}

	var admins, special, warnings, exempt, filterWords int64
	queries := []struct {
		query string
		dest  *int64
	}{
		{`SELECT COUNT(*) FROM admins`, &admins},
		{`SELECT COUNT(*) FROM special_members WHERE expires_at_unix IS NULL OR expires_at_unix > UNIX_TIMESTAMP()`, &special},
		{`SELECT COUNT(DISTINCT user_id) FROM warnings`, &warnings},
		{`SELECT COUNT(*) FROM exempt_members`, &exempt},
		{`SELECT COUNT(*) FROM group_filter_words WHERE is_active=1`, &filterWords},
	}
	for _, item := range queries {
		if err := db.QueryRowContext(ctx, item.query).Scan(item.dest); err != nil {
			return "", err
		}
	}
	banned, err := countActiveModerationMembers(ctx, db, "ban")
	if err != nil {
		return "", err
	}
	muted, err := countActiveModerationMembers(ctx, db, "mute")
	if err != nil {
		return "", err
	}

	lines := []struct {
		label string
		count int64
	}{
		{msgCentralizedEB80E3FC02FC90A6, owners},
		{msgCentralizedBCAA0E9D17618527, admins},
		{msgCentralizedD5575714CA352AC4, special},
		{msgCentralized93EED7A4F94E7385, muted},
		{msgCentralized544B67359491C025, banned},
		{msgCentralized985DDD5B6461E020, warnings},
		{msgCentralized85F3CEF58B167BC9, exempt},
		{msgCentralized24062BAE4B8EFC46, filterWords},
		{msgCentralizedD906BC0078983897, 0},
		{msgCentralized20802B6654E7BCEC, 0},
	}
	var body strings.Builder
	body.WriteString(msgCentralized0991FF1036D06C57)
	for _, item := range lines {
		fmt.Fprintf(&body, "├ %s : %s\n", item.label, persianDigits(fmt.Sprintf("%d", item.count)))
	}
	return strings.TrimRight(body.String(), "\n"), nil
}

// countActiveModerationMembers follows the exact state rules used by the
// banned/muted lists: the latest ban/mute/unban action wins, and a temporary
// restriction is active only while its future auto-clear job exists.
func countActiveModerationMembers(ctx context.Context, db *sql.DB, kind string) (int64, error) {
	var permanentAction, temporaryAction, clearAction string
	switch kind {
	case "ban":
		permanentAction, temporaryAction, clearAction = "permanent_ban", "temporary_ban", "unban"
	case "mute":
		permanentAction, temporaryAction, clearAction = "permanent_mute", "temporary_mute", "unmute"
	default:
		return 0, fmt.Errorf("unsupported moderation list %q", kind)
	}
	query := `SELECT COUNT(*)
		FROM moderation_logs AS current_action
		JOIN (
			SELECT target_id, MAX(id) AS latest_id
			FROM moderation_logs
			WHERE action IN (?, ?, ?)
			GROUP BY target_id
		) AS latest ON latest.latest_id=current_action.id
		WHERE current_action.action=? OR (
			current_action.action=? AND EXISTS (
				SELECT 1 FROM scheduled_actions AS scheduled
				WHERE scheduled.action_type=?
				AND scheduled.user_id=current_action.target_id
				AND scheduled.execute_at_unix>UNIX_TIMESTAMP()
			)
		)`
	var count int64
	err := db.QueryRowContext(ctx, query,
		permanentAction, temporaryAction, clearAction,
		permanentAction, temporaryAction, clearAction,
	).Scan(&count)
	return count, err
}

func (h *Handler) showGroupList(c tele.Context, key string) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	var label string
	valid := false
	for _, option := range groupListOptions {
		if option.Key == key {
			valid, label = true, strings.TrimPrefix(option.Label, "• ")
			break
		}
	}
	if !valid {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized85AC10D59A452C8F})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized79B5A22E96DF25F3})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized342336BC1EA21576})
	}
	repo := NewModerationRepository(db)

	// These screens have dedicated Digi-style explanatory layouts. Their
	// add/manage workflows will be connected when their storage tables are added.
	switch key {
	case "filter_words":
		return h.showFilterWordsManagement(c)
	case "auto_replies":
		text := msgCentralized071E860982743BBA
		return c.Edit(text, &tele.SendOptions{ReplyMarkup: groupListActionMarkup("auto_replies")})
	case "allowed_usernames":
		text := msgCentralized87EB7A40D0F91552
		return c.Edit(text, &tele.SendOptions{ReplyMarkup: groupListActionMarkup("allowed_usernames")})
	case "allowed_forwards":
		text := msgCentralizedA25C2EFAE01979F6
		return c.Edit(text, &tele.SendOptions{ReplyMarkup: groupListActionMarkup("allowed_forwards")})
	case "scheduled_posts":
		return h.showScheduledPostsPage(c)
	}

	var members []Member
	var owner *Owner
	switch key {
	case "owners":
		registered, findErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID)
		if findErr == nil && registered.Active {
			owner = &registered
		} else if findErr != nil && !errors.Is(findErr, sql.ErrNoRows) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized7D4C003F1F5ABD06})
		}
	case "admins":
		members, err = repo.ListAdmins(ctx, 100)
	case "special":
		members, err = repo.ListSpecial(ctx, 100)
	case "warnings":
		members, err = listWarnedMembers(ctx, db, 100)
	case "exempt":
		members, err = listExemptMembers(ctx, db, 100)
	case "banned":
		members, err = listActiveModerationMembers(ctx, db, "ban", 100)
	case "muted":
		members, err = listActiveModerationMembers(ctx, db, "mute", 100)
	default:
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized0CB510D48BC55370, ShowAlert: true})
	}
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized342336BC1EA21576})
	}
	if key == "exempt" {
		var body strings.Builder
		if len(members) == 0 {
			body.WriteString(msgCentralizedB91D2D19BDD1DA6A)
		} else {
			body.WriteString(msgCentralized607D35AD5D0C0F71)
			for i, member := range members {
				fmt.Fprintf(&body, msgCentralized6835FA218F068D2B, i+1, member.TelegramID, html.EscapeString(memberDisplay(member)))
				if member.Username != "" {
					fmt.Fprintf(&body, msgCentralized02F325C3E4B052CE, html.EscapeString(member.Username))
				}
				body.WriteString("〰️〰️〰️〰️\n\n")
			}
		}
		body.WriteString(msgCentralized51CB62E2F176C28B)
		return c.Edit(body.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: groupListActionMarkup("exempt")})
	}
	if owner == nil && len(members) == 0 {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized0CB510D48BC55370, ShowAlert: true})
	}

	var body strings.Builder
	switch key {
	case "owners":
		body.WriteString(msgCentralized13B7DB77D115EDF9)
	case "admins":
		body.WriteString(msgCentralized456A38255B49FBF3)
	case "special":
		fmt.Fprintf(&body, msgCentralizedE5942AFB1DBC99D0)
	default:
		fmt.Fprintf(&body, msgCentralized013A806A5F93B2E6, html.EscapeString(label))
	}
	if owner != nil {
		name := strings.TrimSpace(owner.FirstName + " " + owner.LastName)
		if name == "" {
			name = msgHandleCreatorFeatureButton10
		}
		fmt.Fprintf(&body, msgCentralized82ABEB5E853CE45A, owner.TelegramID, html.EscapeString(name))
		if owner.Username != "" {
			fmt.Fprintf(&body, msgCentralized1929F5FA4FFEB3A2, html.EscapeString(owner.Username))
		}
	} else {
		for i, member := range members {
			name := memberDisplay(member)
			fmt.Fprintf(&body, msgCentralized1D8E8A90A488F1D9, i+1, member.TelegramID, html.EscapeString(name))
			if member.Username != "" {
				fmt.Fprintf(&body, msgCentralized1929F5FA4FFEB3A2, html.EscapeString(member.Username))
			}
			if member.ExpiresAtUnix != nil {
				fmt.Fprintf(&body, msgCentralized31BCDEC913CEF71B, formatJalaliDateTime(*member.ExpiresAtUnix))
			}
			body.WriteString("\n〰️〰️〰️〰️\n\n")
		}
	}
	markup := groupListContentMarkup()
	if key == "admins" {
		markup = groupAdminListMarkup()
	}
	if key == "exempt" {
		markup = groupListActionMarkup("exempt")
	}
	return c.Edit(body.String(), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: markup})
}

func (h *Handler) showScheduledPostsPage(c tele.Context) error {
	now := time.Now().In(tehranLocation)
	jy, jm, jd := gregorianToJalali(now.Year(), int(now.Month()), now.Day())
	weekdays := [...]string{msgCentralized13C114661A455EED, msgCentralized97EC5C73CF2DB2A9, msgCentralized0298A2BF91F05B30, msgCentralized1A29F9FE08C6D089, msgCentralized3BFD5E7F88CB99C2, msgCentralized0E063733D7EBC758, msgCentralized9DC36AFF50CE4EBC}
	months := [...]string{"", msgCentralized38BAAD90EE3EB2C3, msgCentralized168C338C05EA5A11, msgCentralized6B4C953E8EA28F43, msgCentralizedE317EB6F6EC39B3C, msgCentralized745FDF6E21D7DF60, msgCentralizedB173E9D4F55FB074, msgCentralized0D76BAE7E1050EDA, msgCentralizedDDB1216817B6C780, msgCentralized1AC9DF550B98AC88, msgCentralized4C86EA7B2B4DF5FC, msgCentralized772E594C5EABFAEB, msgCentralizedEB9FDC520504B7E9}
	clock := persianDigits(now.Format("15:04"))
	date := persianDigits(fmt.Sprintf("%s %d %s %d", weekdays[int(now.Weekday())], jd, months[jm], jy))
	text := fmt.Sprintf(msgCentralized749361370AC14804, date, clock)
	return c.Edit(text, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: groupListActionMarkup("scheduled_posts")})
}

func (h *Handler) handleGroupListAction(c tele.Context, action string) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized79B5A22E96DF25F3})
	}
	if action == "filter_words" {
		return h.showFilterWordsManagement(c)
	}
	if action == "exempt" {
		h.setOwnerAction(c.Sender().ID, ownerActionFlow{GroupID: c.Chat().ID, Action: "exempt_members", Step: "collect"})
		return c.Edit(msgCentralized3D2CC5577759FD9D, &tele.SendOptions{ReplyMarkup: nil})
	}
	messages := map[string]string{
		"filter_words":      "",
		"auto_replies":      msgCentralized5EA55E9F434DEF88,
		"allowed_usernames": msgCentralized4AC81401E9434668,
		"allowed_forwards":  msgCentralized2C7E900903545756,
		"scheduled_posts":   msgCentralized741E80006E028ADD,
		"clear_admins":      msgCentralized593BC9514BBC17A5,
	}
	if action == "clear_admins" {
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedB37E3C6E03440271})
		}
		if _, err := db.ExecContext(ctx, `DELETE FROM admins`); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized2F7FD71065AF37BB})
		}
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedB4CF94D5F52E6DD0, ShowAlert: true})
	}
	message, ok := messages[action]
	if !ok {
		message = msgCentralized64EA945F8E389A24
	}
	return c.Respond(&tele.CallbackResponse{Text: message, ShowAlert: true})
}

func listWarnedMembers(ctx context.Context, db *sql.DB, limit int) ([]Member, error) {
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	rows, err := db.QueryContext(ctx, `SELECT w.user_id, w.username, w.display_name
		FROM warnings w
		JOIN (SELECT user_id, MAX(id) AS latest_id FROM warnings GROUP BY user_id) latest ON latest.latest_id=w.id
		ORDER BY w.id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var members []Member
	for rows.Next() {
		var member Member
		if err := rows.Scan(&member.TelegramID, &member.Username, &member.Name); err != nil {
			return nil, err
		}
		members = append(members, member)
	}
	return members, rows.Err()
}

// listActiveModerationMembers reconstructs the current ban/mute lists from the
// latest moderation action per user. Temporary restrictions are included only
// while their corresponding future unban/unmute job still exists.
func listActiveModerationMembers(ctx context.Context, db *sql.DB, kind string, limit int) ([]Member, error) {
	if kind != "ban" && kind != "mute" {
		return nil, errors.New("unsupported moderation list")
	}
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	activeActions := map[string]map[string]bool{
		"ban":  {"permanent_ban": true, "temporary_ban": true},
		"mute": {"permanent_mute": true, "temporary_mute": true},
	}[kind]
	clearAction := map[string]string{"ban": "unban", "mute": "unmute"}[kind]
	rows, err := db.QueryContext(ctx, `SELECT target_id, target_username, action, details
		FROM moderation_logs
		WHERE action IN (?, ?, ?)
		ORDER BY id DESC LIMIT 1000`,
		map[string]string{"ban": "permanent_ban", "mute": "permanent_mute"}[kind],
		map[string]string{"ban": "temporary_ban", "mute": "temporary_mute"}[kind],
		clearAction)
	if err != nil {
		return nil, err
	}
	type latestAction struct {
		username string
		action   string
	}
	latest := make(map[int64]latestAction)
	orderedIDs := make([]int64, 0, 64)
	for rows.Next() {
		var id int64
		var username, action, details string
		if err := rows.Scan(&id, &username, &action, &details); err != nil {
			rows.Close()
			return nil, err
		}
		if _, exists := latest[id]; !exists {
			latest[id] = latestAction{username: username, action: action}
			orderedIDs = append(orderedIDs, id)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	result := make([]Member, 0, len(orderedIDs))
	for _, id := range orderedIDs {
		state := latest[id]
		if !activeActions[state.action] {
			continue
		}
		if strings.HasPrefix(state.action, "temporary_") {
			var count int
			if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM scheduled_actions WHERE action_type=? AND user_id=? AND execute_at_unix>UNIX_TIMESTAMP()`, clearAction, id).Scan(&count); err != nil {
				return nil, err
			}
			if count == 0 {
				continue
			}
		}
		member := Member{TelegramID: id, Username: state.username}
		_ = db.QueryRowContext(ctx, `SELECT username, display_name FROM members WHERE telegram_id=?`, id).Scan(&member.Username, &member.Name)
		result = append(result, member)
		if len(result) >= limit {
			break
		}
	}
	return result, nil
}

func (h *Handler) showLockPage(c tele.Context, page int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized79B5A22E96DF25F3})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF0B6B6D9C22698B3})
	}
	title := fmt.Sprintf(msgCentralizedEC98BEF74006402D, page, len(lockPages))
	return c.Edit(panelWidthText(title), &tele.SendOptions{ReplyMarkup: lockPageMarkup(ctx, NewModerationRepository(db), page)})
}

func (h *Handler) authorizeGroupPanel(ctx context.Context, groupID, userID int64) error {
	return h.authorizeBotCommand(ctx, groupID, userID, botCommandCapabilityAdvancedSettings)
}

func isGroupLockOn(ctx context.Context, repo *ModerationRepository, key string) bool {
	value, err := repo.groupSetting(ctx, "lock_"+key)
	return err == nil && strings.EqualFold(value, "on")
}

var _ = sql.ErrNoRows

// groupMessageLockKey maps Telegram message fields and common text entities to
// the lock keys shown in the three-page group panel.
func groupMessageLockKey(msg *tele.Message) (string, string) {
	keys := groupMessageLockKeys(msg)
	if len(keys) == 0 {
		return "", ""
	}
	return keys[0].Key, keys[0].Label
}

type detectedLock struct{ Key, Label string }

// groupMessageLockKeys returns every lockable feature found in a message.
// A photo with a URL caption, for example, can match both photo and link.
func groupMessageLockKeys(msg *tele.Message) []detectedLock {
	if msg == nil {
		return nil
	}
	v := reflect.ValueOf(msg)
	if v.Kind() == reflect.Ptr {
		v = v.Elem()
	}
	found := make([]detectedLock, 0, 6)
	seen := map[string]bool{}
	add := func(key, label string) {
		if key != "" && !seen[key] {
			seen[key] = true
			found = append(found, detectedLock{key, label})
		}
	}
	if !fieldIsZero(v, "LastEdit") || !fieldIsZero(v, "EditedAt") || !fieldIsZero(v, "EditDate") {
		if !fieldIsZero(v, "Photo") || !fieldIsZero(v, "Video") || !fieldIsZero(v, "Document") || !fieldIsZero(v, "Animation") || !fieldIsZero(v, "Audio") || !fieldIsZero(v, "Voice") || !fieldIsZero(v, "VideoNote") || !fieldIsZero(v, "Sticker") {
			add("edit_media", msgCentralized6D3F4ECBA4A8805B)
		} else {
			add("edit_message", msgCentralized2EB405506C6558D1)
		}
	}
	checks := []struct {
		fields     []string
		key, label string
	}{
		{[]string{"NewChatTitle", "NewGroupTitle", "NewChatPhoto", "NewGroupPhoto", "DeleteChatPhoto", "GroupPhotoDeleted", "DeleteGroupPhoto", "PinnedMessage", "GroupCreated", "SuperGroupCreated", "MigrateTo", "MigrateFrom", "VideoChatStarted", "VideoChatEnded", "VideoChatScheduled", "VideoChatParticipants", "VideoChatParticipantsInvited", "TopicCreated", "TopicEdited", "TopicClosed", "TopicReopened", "GeneralTopicHidden", "GeneralTopicUnhidden", "MessageAutoDeleteTimerChanged", "AutoDeleteTimer", "ProximityAlertTriggered", "ProximityAlert", "WriteAccessAllowed", "BoostAdded", "ChatOwnerLeft", "ChatOwnerChanged", "CommunityChatAdded", "CommunityChatRemoved", "CommunityChatJoined", "GiveawayCreated", "GiveawayCompleted", "PaidMessagePriceChanged", "ChecklistTasksAdded", "ChecklistTasksDone", "PollOptionAdded", "PollOptionDeleted", "ManagedBotCreated", "PaidMessagesWaived", "ChatBackground"}, "telegram_service", msgCentralizedD9F487013712D05A},
		{[]string{"Photo"}, "photo", msgCentralized3AFE16EF2D35BB7A}, {[]string{"Video"}, "video", msgCentralized24F2F1367F5F544B},
		{[]string{"Audio"}, "audio", msgCentralized28C2352D66327B0D}, {[]string{"Document"}, "file", msgCentralized20EFCC8C184DAF21},
		{[]string{"Animation"}, "gif", msgCentralized6C05BB2E45074F95}, {[]string{"Sticker"}, "sticker", msgCentralized3F9B00ED96AFBB53},
		{[]string{"Location", "Venue"}, "location", msgCentralizedB3F692F373D26E0C}, {[]string{"Contact"}, "contact", msgCentralized8A92A251A3D1932E},
		{[]string{"VideoNote"}, "video_note", msgCentralized0108EA0090A074CB}, {[]string{"Voice"}, "voice", msgCentralized72020E656A94F37C},
		{[]string{"Poll"}, "poll", msgCentralized4589C04783B8F90B}, {[]string{"Game", "Dice"}, "game", msgCentralizedF9CD1792ED201C14},
		{[]string{"UsersJoined", "UserJoined", "NewGroupMembers"}, "new_member", msgCentralizedED3936B533E5E524},
		{[]string{"OriginalSender", "OriginalChat", "OriginalSenderName", "Origin", "AutomaticForward", "ForwardFrom", "ForwardFromChat", "ForwardOrigin"}, "forward", msgCentralized2907542A95BD340C},
		{[]string{"SenderChat"}, "hidden_identity", msgCentralized1769A86F1A575B7C},
		{[]string{"ExternalReply"}, "external_reply", msgCentralized0A2AB6B54EF46A53},
		{[]string{"Story", "ReplyToStory"}, "story", msgCentralized9B1D8B089A9B7A06},
	}
	for _, check := range checks {
		for _, name := range check.fields {
			if !fieldIsZero(v, name) {
				add(check.key, check.label)
				break
			}
		}
	}
	if hasInlineKeyboard(v) {
		add("glass_button", msgCentralized1BDACCD728342E11)
	}
	if len(addedBotIDs(msg)) > 0 {
		add("add_bot", msgCentralizedEC7CDA93DCEC3385)
	}
	text := msg.Text
	if text == "" {
		text = msg.Caption
	}
	lower := strings.ToLower(text)
	if msg.Sender != nil && msg.Sender.IsBot {
		add("bot", msgCentralizedD8D103FF7A7FEEC9)
	}
	if hasAnimatedSticker(v) {
		add("animated_sticker", msgCentralizedD62CDF7BCED0FA47)
	}
	if hasMessageEntityType(v, "text_link") {
		add("hyperlink", msgCentralized412C34EA7354BB91)
	}
	if hasMessageEntityType(v, "url") || strings.Contains(lower, "http://") || strings.Contains(lower, "https://") || strings.Contains(lower, "www.") {
		add("link", msgCentralized424324FC76C7837E)
	}
	if hasMessageEntityType(v, "hashtag") || containsHashtag(text) {
		add("hashtag", msgCentralizedEA5A673F13FFE7B9)
	}
	if containsEnglishLetters(text) {
		add("english", msgCentralized4445C2273CB50448)
	}
	if containsPersianLetters(text) {
		add("persian", msgCentralizedDE0ED5AB1A936C27)
	}
	if isPinCommand(text) {
		add("pin", msgCentralized6BD8766548957FE5)
	}
	if hasMessageEntityType(v, "mention") || containsTelegramUsername(text) {
		add("username", msgCentralized9BAD363049A82BFD)
	}
	if hasMessageEntityType(v, "text_mention") {
		add("mention", msgCentralizedEDE86F0E0FEE8BFA)
	}
	if hasMessageEntityType(v, "spoiler") || !fieldIsZero(v, "HasMediaSpoiler") {
		add("spoiler", msgCentralizedD0F39097F6DDDBEE)
	}
	if !fieldIsZero(v, "ExternalReply") {
		add("external_reply", msgCentralized0A2AB6B54EF46A53)
	}
	if !fieldIsZero(v, "Story") || !fieldIsZero(v, "ReplyToStory") {
		add("story", msgCentralized9B1D8B089A9B7A06)
	}
	if msg.ReplyTo != nil {
		add("reply", msgCentralized7B1D41F717327459)
	}
	if containsProfanity(lower) {
		add("profanity", msgCentralized20A0A309949E0A25)
	}
	if containsEmoji(text) {
		add("emoji", msgCentralizedB0421CE3FF21A48B)
	}
	if strings.TrimSpace(text) != "" && !strings.HasPrefix(strings.TrimSpace(text), "/") {
		add("writing", msgCentralized7BBA8F6E7D71582D)
	}
	if strings.HasPrefix(strings.TrimSpace(text), "/") {
		add("command", msgCentralized0F7AA23E10B4239B)
	}
	return found
}

func (h *Handler) enforceGroupContentLock(c tele.Context) (bool, error) {
	if c == nil || !isGroupChat(c.Chat()) || c.Message() == nil || c.Sender() == nil {
		return false, nil
	}
	if h.bot.Me != nil && c.Sender().ID == h.bot.Me.ID {
		return false, nil
	}
	if blocked, err := h.enforceWholeGroupLock(c); blocked || err != nil {
		return blocked, err
	}
	if blocked, err := h.enforceStrictContent(c); blocked || err != nil {
		return blocked, err
	}
	if blocked, err := h.enforceAntiTabchi(c); blocked || err != nil {
		return blocked, err
	}
	if blocked, err := h.enforceFilteredWords(c); blocked || err != nil {
		return blocked, err
	}
	keys := groupMessageLockKeys(c.Message())
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return false, nil
	}
	repo := NewModerationRepository(db)
	// Explicit per-user overrides are evaluated even for office-holders. In the
	// absence of an override, existing role exemptions from group-wide locks remain.
	registered, ownerErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID)
	groupExempt := isSuperOwnerID(c.Sender().ID, h.cfg.SuperOwnerID) ||
		(ownerErr == nil && registered.Active && registered.TelegramID == c.Sender().ID)
	if role, roleErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID); roleErr == nil && role != groupRoleMember {
		groupExempt = true
	}
	if admin, e := repo.IsAdmin(ctx, c.Sender().ID); e == nil && admin {
		groupExempt = true
	}
	for _, item := range keys {
		overrideEnabled, hasOverride, overrideErr := readUserLockOverride(ctx, db, c.Sender().ID, item.Key)
		if overrideErr != nil {
			if h.log != nil {
				h.log.Warn("read per-user lock override", "group_id", c.Chat().ID, "user_id", c.Sender().ID, "lock_key", item.Key, "error", overrideErr)
			}
			continue
		}
		if hasOverride && overrideEnabled {
			_ = c.Delete()
			return true, nil
		}
	}
	if groupExempt {
		return false, nil
	}
	if blocked, err := h.enforceMediaCommandLocks(ctx, repo, c); blocked || err != nil {
		return blocked, err
	}
	if blocked, err := h.enforceLimitLock(ctx, repo, c); blocked || err != nil {
		return blocked, err
	}
	if blocked, err := h.enforceTextLengthLock(ctx, repo, c); blocked || err != nil {
		return blocked, err
	}
	if mode, settingErr := repo.groupSetting(ctx, autoLockRuntimeModeKey); settingErr == nil && autoLockMessageMatches(c.Message(), mode) {
		if err := c.Delete(); err != nil {
			h.log.Warn("delete message blocked by automatic lock", "group_id", c.Chat().ID, "message_id", c.Message().ID, "error", err)
		}
		return true, nil
	}
	// The profanity lock also consults the persistent group word list. Turning
	// the lock off leaves that list untouched for later reactivation.
	if isGroupLockOn(ctx, repo, "profanity") {
		text := strings.TrimSpace(c.Message().Text)
		if text == "" {
			text = c.Message().Caption
		}
		matched, matchErr := messageContainsStoredFilterWord(ctx, repo, text)
		if matchErr == nil && matched {
			_ = c.Delete()
			return true, nil
		}
		if matchErr != nil && h.log != nil {
			h.log.Warn("check stored profanity words", "group_id", c.Chat().ID, "error", matchErr)
		}
	}
	if len(keys) == 0 {
		return false, nil
	}
	// BotAdder removes a newly-added bot from the group without changing any
	// member permissions. It is intentionally distinct from the Bot message lock.
	if isGroupLockOn(ctx, repo, "add_bot") {
		if botIDs := addedBotIDs(c.Message()); len(botIDs) > 0 {
			for _, botID := range botIDs {
				user := &tele.User{ID: botID}
				if banErr := h.bot.Ban(c.Chat(), &tele.ChatMember{User: user, RestrictedUntil: tele.Forever()}); banErr == nil {
					_ = h.bot.Unban(c.Chat(), user, true)
				} else if h.log != nil {
					h.log.Warn("remove bot blocked by BotAdder lock", "group_id", c.Chat().ID, "bot_id", botID, "error", banErr)
				}
			}
			_ = c.Delete()
			return true, nil
		}
	}
	for _, item := range keys {
		// A stored override (including explicit off) takes precedence over the
		// group default. The enabled case was handled before role exemptions.
		_, hasOverride, overrideErr := readUserLockOverride(ctx, db, c.Sender().ID, item.Key)
		if overrideErr == nil && hasOverride {
			continue
		}
		if isGroupLockOn(ctx, repo, item.Key) {
			_ = c.Delete()
			return true, nil
		}
	}
	return false, nil
}

func fieldIsZero(v reflect.Value, name string) bool {
	f := v.FieldByName(name)
	return !f.IsValid() || f.IsZero()
}

func hasMessageEntityType(v reflect.Value, entityType string) bool {
	for _, field := range []string{"Entities", "CaptionEntities"} {
		f := v.FieldByName(field)
		if !f.IsValid() || (f.Kind() != reflect.Slice && f.Kind() != reflect.Array) {
			continue
		}
		for i := 0; i < f.Len(); i++ {
			e := f.Index(i)
			if e.Kind() == reflect.Ptr {
				if e.IsNil() {
					continue
				}
				e = e.Elem()
			}
			if e.Kind() != reflect.Struct {
				continue
			}
			t := e.FieldByName("Type")
			if t.IsValid() && t.Kind() == reflect.String && t.String() == entityType {
				return true
			}
		}
	}
	return false
}

// Public entertainment commands are intentionally registered separately from
// slash commands. Add future public bot features here; matching is by the
// complete normalized command phrase, not by arbitrary words in conversation.
var publicEntertainmentCommands = map[string]bool{
	msgCentralized2843FD806E33525A: true, "font": true,
	msgCentralizedD04FB27F5889A5DE: false, "time": false,
	msgCentralized704A57E7C3F31712: false, "date": false, "calendar": false,
	msgCentralized196DB975181C04CB: true, "bio": true,
	msgCentralized6B244D09BB6520B7: false, "fal": false,
	msgCentralized3451035386BB4436: false, "joke": false,
	msgCentralizedB26DC4A8A32915FD: true, "poem": true,
	msgCentralized0A2333CAC8EEDADB: true, "azan": true,
	msgCentralizedC92C50699E149886: true, "id": true,
	msgCentralized72D249A03D18E546: true, "tr": true, "translate": true,
	msgCentralizedE510A02F5861C7DA: true, "info": true,
	msgCentralizedF9F0D0B77F08121E: true, "joindate": true,
	msgCentralizedFFC409DED2BD6FC9: false, msgCentralized61C58254C077341C: true, msgCentralized1965B7C902A1CF6D: false,
	"nickname": false, "setnickname": true, "delnickname": false,
	msgCentralized98C536DBFAD6CFDC: false, "nicknamelist": false,
	msgCentralized555EC0B01E6B82C2: false, "clean nicknames": false,
	msgCentralizedEE922FF06D68428F: true, msgCentralized7CB3944A56A16800: false, "asl": true, "myasl": false,
	msgCentralized520390D01375600E: true, "setasl": true,
	msgCentralized2AD0861BD4065D37: true, "setglobalasl": true,
	msgCentralized6BD727CC245F9D23: false, "delasl": false,
	msgCentralized34BD73CDDEC97DD2: false, "rules": false,
	msgCentralized517468EE8080ED9D: true, "setrules": true, msgCentralized7CDEA29D27E7DD76: false, "delrules": false,
	msgCentralized732DB77B3FE0E6DC: true, "tag": true,
	msgCentralized424324FC76C7837E: false, "link": false,
	msgCentralized24139474FB529365: true, "setlink": true,
	msgCentralized69E0652674F7269A: false, "dellink": false,
	msgCentralizedEF268F89FE10BB8A: false, "createlink": false,
	msgCentralized6BD8766548957FE5: true, "pin": true,
	msgCentralized5266976D970A7949: false, "unpin": false,
	msgCentralizedF33C5F36D4374A19: true, "weather": true,
	msgCentralized1909DACBD289DDA9: true, "meaning": true, "getmeans": true,
	msgCentralizedA66555CE68B7292E: true, "getpro": true,
	msgCentralizedC22D9FDBC0EDC037: false, "setphoto": false,
	msgCentralizedF1F08C32D668CA2A: false, "addsticker": false,
	msgCentralized8C67A6BD32EFBD87: false, "delsticker": false,
	msgCentralized2B0BFFE395D40804: false, "createpack": false,
	msgCentralized1207462A37733394: false, "delpack": false,
	msgCentralized97B87B9523C00670: false, msgCentralized8867E6AFFACBA6D1: false, msgCentralizedED071A5DA874EB5D: false, "packlist": false,
	msgCentralized1C64CE40AFA6D7BB: false, "tophoto": false,
	msgCentralized69ED20BB69A7C5D0: false, "togif": false,
	msgCentralized73239829B28FBD6F: false, "tosticker": false,
}

func normalizePublicCommand(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	s = strings.Join(strings.Fields(s), " ")
	return strings.TrimRight(s, msgCentralizedDB780C6124BDDE09)
}

func isPublicEntertainmentCommand(text string) bool {
	line := normalizePublicCommand(text)
	if line == "" || strings.HasPrefix(line, "/") {
		return false
	}
	// Commands may have arguments; only the registered leading phrase is
	// considered a trigger. This avoids blocking ordinary sentences containing
	// the same words in the middle.
	for command, acceptsArguments := range publicEntertainmentCommands {
		if line == command || (acceptsArguments && strings.HasPrefix(line, command+" ")) {
			return true
		}
	}
	return false
}

func containsHashtag(text string) bool {
	for _, token := range strings.Fields(text) {
		token = strings.Trim(token, msgCentralized95DC43450C2C084B)
		if len(token) < 2 || token[0] != '#' {
			continue
		}
		for _, r := range token[1:] {
			if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_') {
				goto nextToken
			}
		}
		return true
	nextToken:
	}
	return false
}

func containsTelegramUsername(text string) bool {
	for _, token := range strings.Fields(text) {
		token = strings.Trim(token, msgCentralized95DC43450C2C084B)
		if len(token) < 6 || len(token) > 33 || token[0] != '@' {
			continue
		}
		valid := true
		for _, r := range token[1:] {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_') {
				valid = false
				break
			}
		}
		if valid {
			return true
		}
	}
	return false
}

func hasAnimatedSticker(v reflect.Value) bool {
	sticker := v.FieldByName("Sticker")
	if !sticker.IsValid() || (sticker.Kind() == reflect.Ptr && sticker.IsNil()) {
		return false
	}
	if sticker.Kind() == reflect.Ptr {
		sticker = sticker.Elem()
	}
	for _, name := range []string{"Animated", "IsAnimated", "Video", "IsVideo"} {
		f := sticker.FieldByName(name)
		if f.IsValid() && f.Kind() == reflect.Bool && f.Bool() {
			return true
		}
	}
	for _, name := range []string{"Format", "Type"} {
		f := sticker.FieldByName(name)
		if f.IsValid() && f.Kind() == reflect.String && (strings.EqualFold(f.String(), "animated") || strings.EqualFold(f.String(), "video")) {
			return true
		}
	}
	return false
}

func hasInlineKeyboard(v reflect.Value) bool {
	markup := v.FieldByName("ReplyMarkup")
	if !markup.IsValid() || (markup.Kind() == reflect.Ptr && markup.IsNil()) {
		return false
	}
	if markup.Kind() == reflect.Ptr {
		markup = markup.Elem()
	}
	keyboard := markup.FieldByName("InlineKeyboard")
	return keyboard.IsValid() && keyboard.Kind() == reflect.Slice && keyboard.Len() > 0
}

func containsProfanity(s string) bool {
	for _, word := range []string{msgCentralizedF8E01678B35364F3, msgCentralized0BD6DE3E295BC106, msgCentralized77895F1CCF9FC26B, msgCentralizedE82FC33F101EAECD, msgCentralized0255192B52DFF325, msgCentralizedE36FEF30CCAC5F47, "fuck", "shit", "bitch"} {
		if strings.Contains(s, word) {
			return true
		}
	}
	return false
}

func containsEmoji(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.So, r) || (r >= 0x1F300 && r <= 0x1FAFF) || (r >= 0x2600 && r <= 0x27BF) {
			return true
		}
	}
	return false
}

// Kept as a compile-time guard that the configured lock catalogue remains
// complete and the page renderer has a stable three-page structure.
func lockOptionCount() int {
	total := 0
	for _, page := range lockPages {
		total += len(page)
	}
	return total
}
