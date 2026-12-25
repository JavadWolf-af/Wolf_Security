package app

import (
	"context"
	"fmt"
	tele "gopkg.in/telebot.v4"
	"strconv"
	"strings"
	"time"
)

// Source: violation_report.go
const (
	violationReportEnabledKey  = "violation_report_enabled"
	violationReportSelectedKey = "violation_report_selected_ids"
	violationReportMaxTargets  = 6
)

type violationReportRecipient struct {
	ID   int64
	Name string
}

func (h *Handler) violationReportRepository(c tele.Context) (context.Context, context.CancelFunc, *ModerationRepository, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	if c.Chat() == nil || c.Sender() == nil {
		cancel()
		return nil, nil, nil, fmt.Errorf(msgCentralized233553583AE0927D)
	}
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		cancel()
		return nil, nil, nil, fmt.Errorf(msgCentralized305A5A79097C6155)
	}
	if isSuperOwnerID(c.Sender().ID, h.cfg.SuperOwnerID) {
		if err := h.groups.Provision(ctx, c.Chat().ID); err != nil {
			cancel()
			return nil, nil, nil, fmt.Errorf(msgCentralized8C616CBB79D331AC)
		}
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		cancel()
		return nil, nil, nil, fmt.Errorf(msgCentralized5630B5D06605E10C)
	}
	return ctx, cancel, NewModerationRepository(db), nil
}

func violationReportEnabled(ctx context.Context, repo *ModerationRepository) bool {
	return advancedSettingOn(ctx, repo, violationReportEnabledKey)
}

func (h *Handler) violationReportRecipients(ctx context.Context, repo *ModerationRepository, groupID int64) ([]violationReportRecipient, error) {
	byID := make(map[int64]violationReportRecipient)
	order := make([]int64, 0, 16)
	add := func(id int64, name string) {
		if id <= 0 || (h.cfg.SuperOwnerID > 0 && id == h.cfg.SuperOwnerID) {
			return
		}
		name = strings.TrimSpace(name)
		if name == "" {
			name = fmt.Sprintf(msgGroupStatsUnknownMemberName, id)
		}
		if _, ok := byID[id]; !ok {
			order = append(order, id)
		}
		byID[id] = violationReportRecipient{ID: id, Name: name}
	}

	if owner, err := h.owners.FindByGroupChatID(ctx, groupID); err == nil && owner.Active {
		name := strings.TrimSpace(owner.FirstName + " " + owner.LastName)
		if name == "" && owner.Username != "" {
			name = "@" + strings.TrimPrefix(owner.Username, "@")
		}
		if name == "" {
			name = msgCentralized1C021F397503D9C3
		}
		add(owner.TelegramID, name)
	}

	admins, err := repo.ListAdmins(ctx, 100)
	if err != nil {
		return nil, err
	}
	for _, admin := range admins {
		name := adminDisplayName(admin)
		add(admin.TelegramID, name)
	}

	// Include Telegram group administrators as well as Wolf Security's
	// registered administrators so every current group admin can be selected.
	if telegramAdmins, adminErr := h.bot.AdminsOf(&tele.Chat{ID: groupID}); adminErr == nil {
		for _, admin := range telegramAdmins {
			if admin.User == nil || admin.User.IsBot {
				continue
			}
			name := strings.TrimSpace(admin.User.FirstName + " " + admin.User.LastName)
			if name == "" && admin.User.Username != "" {
				name = "@" + strings.TrimPrefix(admin.User.Username, "@")
			}
			add(admin.User.ID, name)
		}
	}

	result := make([]violationReportRecipient, 0, len(order))
	for _, id := range order {
		result = append(result, byID[id])
	}
	return result, nil
}

func adminDisplayName(member Member) string {
	if name := strings.TrimSpace(member.Name); name != "" {
		return name
	}
	if username := strings.TrimSpace(member.Username); username != "" {
		return "@" + strings.TrimPrefix(username, "@")
	}
	return fmt.Sprintf(msgGroupStatsUnknownMemberName, member.TelegramID)
}

func parseViolationReportRecipientIDs(raw string) []int64 {
	seen := make(map[int64]struct{})
	result := make([]int64, 0, violationReportMaxTargets)
	for _, token := range strings.Split(raw, ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(token), 10, 64)
		if err != nil || id <= 0 {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

func serializeViolationReportRecipientIDs(ids []int64) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, strconv.FormatInt(id, 10))
	}
	return strings.Join(parts, ",")
}

func violationReportMarkup(enabled bool) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	label := msgCentralizedD91A74E9D1A64DA1
	if enabled {
		label = msgCentralizedD97672E9D1F4A8E8
	}
	toggle := m.Data(label, "ga:violation-report:toggle", "")
	toggle.Style = tele.ButtonStylePrimary
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:violation-report:back", "")
	back.Style = tele.ButtonStyleDanger
	if enabled {
		recipients := m.Data(msgCentralized772B8220CB5FC3BD, "ga:violation-report:recipients", "")
		recipients.Style = tele.ButtonStylePrimary
		m.Inline(m.Row(toggle), m.Row(recipients), m.Row(back))
		return m
	}
	m.Inline(m.Row(toggle), m.Row(back))
	return m
}

func violationReportSelectionMarkup(recipients []violationReportRecipient, selected []int64) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	selectedSet := make(map[int64]struct{}, len(selected))
	for _, id := range selected {
		selectedSet[id] = struct{}{}
	}
	rows := make([]tele.Row, 0, len(recipients)+1)
	for _, recipient := range recipients {
		mark := " ✘"
		if _, ok := selectedSet[recipient.ID]; ok {
			mark = " ✅"
		}
		button := m.Data(recipient.Name+mark, fmt.Sprintf("ga:violation-report:recipient:%d", recipient.ID), "")
		button.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(button))
	}
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:violation-report:recipients:back", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

const violationReportPageText = msgCentralizedF8DD537675870F67

const violationReportRecipientsText = msgCentralized875B908A8446873C

func (h *Handler) showViolationReport(c tele.Context) error {
	ctx, cancel, repo, err := h.violationReportRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	return c.Edit(violationReportPageText, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: violationReportMarkup(violationReportEnabled(ctx, repo))})
}

func (h *Handler) toggleViolationReport(c tele.Context) error {
	ctx, cancel, repo, err := h.violationReportRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	enabled := !violationReportEnabled(ctx, repo)
	value := "off"
	alert := ""
	if enabled {
		value = "on"
		alert = msgCentralized88D9677FC2ACFC17
	}
	if err := repo.setGroupSetting(ctx, violationReportEnabledKey, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899, ShowAlert: true})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: alert, ShowAlert: enabled}); err != nil {
		return err
	}
	return h.showViolationReport(c)
}

func (h *Handler) showViolationReportRecipients(c tele.Context) error {
	ctx, cancel, repo, err := h.violationReportRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	if !violationReportEnabled(ctx, repo) {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized0C5B5AC987FA0CC0, ShowAlert: true})
	}
	recipients, err := h.violationReportRecipients(ctx, repo, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized875470AAE0901C97, ShowAlert: true})
	}
	selected := parseViolationReportRecipientIDs(advancedSetting(ctx, repo, violationReportSelectedKey, ""))
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return c.Edit(violationReportRecipientsText, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: violationReportSelectionMarkup(recipients, selected)})
}

func (h *Handler) toggleViolationReportRecipient(c tele.Context, rawID string) error {
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || id <= 0 {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized44C839CD450059A0, ShowAlert: true})
	}
	ctx, cancel, repo, err := h.violationReportRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	if !violationReportEnabled(ctx, repo) {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized0C5B5AC987FA0CC0, ShowAlert: true})
	}
	recipients, err := h.violationReportRecipients(ctx, repo, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized875470AAE0901C97, ShowAlert: true})
	}
	valid := false
	for _, recipient := range recipients {
		if recipient.ID == id {
			valid = true
			break
		}
	}
	if !valid {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized965BB50249A0778B, ShowAlert: true})
	}
	selected := parseViolationReportRecipientIDs(advancedSetting(ctx, repo, violationReportSelectedKey, ""))
	found := -1
	for i, selectedID := range selected {
		if selectedID == id {
			found = i
			break
		}
	}
	if found >= 0 {
		selected = append(selected[:found], selected[found+1:]...)
	} else {
		if len(selected) >= violationReportMaxTargets {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized8CBE0C5539B1A883, ShowAlert: true})
		}
		selected = append(selected, id)
	}
	if err := repo.setGroupSetting(ctx, violationReportSelectedKey, serializeViolationReportRecipientIDs(selected)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized4D162B65877484E7, ShowAlert: true})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return c.Edit(violationReportRecipientsText, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: violationReportSelectionMarkup(recipients, selected)})
}

// handleViolationReportCommand processes the reply-based «گزارش» command.
// Only Telegram group admins, the registered group owner, and the bot creator
// are excluded. Both ordinary and special members may submit reports.
func (h *Handler) handleViolationReportCommand(c tele.Context) (bool, error) {
	msg := c.Message()
	if msg == nil || c.Chat() == nil || c.Sender() == nil || !isGroupChat(c.Chat()) {
		return false, nil
	}
	if strings.TrimSpace(msg.Text) != msgCentralized5E6DD7397AFB2A72 {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, nil
	}
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, violationReportEnabledKey) {
		return false, nil
	}
	if msg.ReplyTo == nil {
		return true, h.replyGroup(c, msgCentralized95138AA23762F80D)
	}
	if isSuperOwnerID(c.Sender().ID, h.cfg.SuperOwnerID) {
		return true, nil
	}
	if owner, ownerErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID); ownerErr == nil && owner.TelegramID == c.Sender().ID {
		return true, nil
	}
	var registeredAdmin int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM admins WHERE telegram_id=?`, c.Sender().ID).Scan(&registeredAdmin); err == nil && registeredAdmin > 0 {
		return true, nil
	}
	chosen, err := h.selectedViolationReportRecipients(ctx, repo, c.Chat().ID)
	if err != nil {
		return true, err
	}
	if len(chosen) == 0 {
		return true, h.replyGroup(c, msgCentralized472C861F2D92DEE5)
	}
	mentions := make([]string, 0, len(chosen))
	for _, recipient := range chosen {
		// Put every selected recipient mention on the same invisible
		// word-joiner character immediately after the leading siren emoji.
		// The rendered message therefore shows only one 🚨 while each
		// Telegram text-link entity targets a different user.
		mentions = append(mentions, fmt.Sprintf(`<a href="tg://user?id=%d">⁠</a>`, recipient.ID))
	}
	body := "🚨" + strings.Join(mentions, "") + msgCentralized62B0B415B6CCD3F4
	_, err = h.bot.Send(c.Chat(), body, &tele.SendOptions{ReplyTo: msg, ParseMode: tele.ModeHTML, ReplyMarkup: violationReportActionMarkup(msg.ReplyTo.ID)})
	if err != nil {
		return true, err
	}
	return true, nil
}

// selectedViolationReportRecipients returns the explicitly selected recipients,
// or the first six available recipients when the selection is empty.
func (h *Handler) selectedViolationReportRecipients(ctx context.Context, repo *ModerationRepository, groupID int64) ([]violationReportRecipient, error) {
	recipients, err := h.violationReportRecipients(ctx, repo, groupID)
	if err != nil {
		return nil, err
	}
	selected := parseViolationReportRecipientIDs(advancedSetting(ctx, repo, violationReportSelectedKey, ""))
	chosen := make([]violationReportRecipient, 0, violationReportMaxTargets)
	if len(selected) == 0 {
		for _, recipient := range recipients {
			if len(chosen) == violationReportMaxTargets {
				break
			}
			chosen = append(chosen, recipient)
		}
		return chosen, nil
	}
	selectedSet := make(map[int64]struct{}, len(selected))
	for _, id := range selected {
		selectedSet[id] = struct{}{}
	}
	for _, recipient := range recipients {
		if _, ok := selectedSet[recipient.ID]; ok {
			chosen = append(chosen, recipient)
		}
	}
	return chosen, nil
}

func violationReportActionMarkup(reportedMessageID int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	review := m.Data(msgCentralizedF560306B1EEBD276, fmt.Sprintf("vr:review:%d", reportedMessageID), "")
	review.Style = tele.ButtonStyleSuccess
	remove := m.Data(msgCentralized3666D5BE3E766D3A, fmt.Sprintf("vr:delete:%d", reportedMessageID), "")
	remove.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(remove, review))
	return m
}

// handleViolationReportAction lets only the configured report recipients
// acknowledge a report or delete the message it refers to.
func (h *Handler) handleViolationReportAction(c tele.Context, action string, reportedMessageID int) error {
	if c.Message() == nil || c.Chat() == nil || c.Sender() == nil || reportedMessageID <= 0 || !isGroupChat(c.Chat()) {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized839F35512A9D34D2, ShowAlert: true})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized1B035DE7017D7E3D, ShowAlert: true})
	}
	repo := NewModerationRepository(db)
	allowed, err := h.selectedViolationReportRecipients(ctx, repo, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized2006666F48648B31, ShowAlert: true})
	}
	authorized := false
	for _, recipient := range allowed {
		if recipient.ID == c.Sender().ID {
			authorized = true
			break
		}
	}
	if !authorized {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized2E1825670E96F81B, ShowAlert: true})
	}
	switch action {
	case "review":
		if err := c.Edit(msgCentralized13660D4D7D29BE26, &tele.SendOptions{ReplyMarkup: nil}); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedCE38F1299EB01F94, ShowAlert: true})
		}
		return c.Respond()
	case "delete":
		reportedMessage := &tele.Message{ID: reportedMessageID, Chat: c.Chat()}
		if err := h.bot.Delete(reportedMessage); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized88EAFEBE75903647, ShowAlert: true})
		}
		if err := c.Edit(msgCentralized771B4E9F42F13D70, &tele.SendOptions{ReplyMarkup: nil}); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedFBF1A69B1F26A367, ShowAlert: true})
		}
		return c.Respond()
	default:
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized96706E3AAAADDC38, ShowAlert: true})
	}
}
