package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	tele "gopkg.in/telebot.v4"
	"strconv"
	"strings"
	"time"
)

// Source: advanced_settings.go
const (
	advancedMediaInfo         = msgCentralizedE224BCBF59990FF3
	temporaryMediaEnabledKey  = "temporary_media_enabled"
	temporaryMediaAllKey      = "temporary_media_all_nontext"
	temporaryMediaMinutesKey  = "temporary_media_minutes"
	temporaryMediaUserModeKey = "temporary_media_user_mode"
	warningCountSettingKey    = "warning_count"
)

var temporaryMediaTypes = []struct{ Key, Label string }{
	{"gif", msgCentralized6C05BB2E45074F95}, {"sticker", msgCentralized3F9B00ED96AFBB53}, {"video", msgCentralized24F2F1367F5F544B},
	{"photo", msgCentralized3AFE16EF2D35BB7A}, {"file", msgCentralized20EFCC8C184DAF21}, {"audio", msgCentralized28C2352D66327B0D},
}

func (h *Handler) authorizeAdvancedSettings(ctx context.Context, groupID, userID int64) error {
	return h.authorizeBotCommand(ctx, groupID, userID, botCommandCapabilityAdvancedSettings)
}

func advancedSetting(ctx context.Context, repo *ModerationRepository, key, fallback string) string {
	value, err := repo.groupSetting(ctx, key)
	if err != nil || strings.TrimSpace(value) == "" {
		return fallback
	}
	return strings.TrimSpace(value)
}

func advancedSettingOn(ctx context.Context, repo *ModerationRepository, key string) bool {
	return strings.EqualFold(advancedSetting(ctx, repo, key, "off"), "on")
}

func (h *Handler) showAdvancedSettings(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized6FEC71AB39090C72})
	}
	if isSuperOwnerID(c.Sender().ID, h.cfg.SuperOwnerID) {
		if err := h.groups.Provision(ctx, c.Chat().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized8C616CBB79D331AC})
		}
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	repo := NewModerationRepository(db)
	var lines []string
	addActive := func(enabled bool, label string) {
		if enabled {
			lines = append(lines, "├ "+label+msgCentralized85E3086B14DAFBEA)
		}
	}

	// Greeting and goodbye have their own enable settings.
	if enabled, e := groupGreetingEnabled(ctx, repo, "welcome_enabled"); e == nil {
		addActive(enabled, msgCentralized4ACAE13866D44D2E)
	}
	if enabled, e := groupGreetingEnabled(ctx, repo, "goodbye_enabled"); e == nil {
		addActive(enabled, msgCentralized02DAE5C0AD289098)
	}

	// Identity is considered active when either identity flow is enabled.
	addActive(
		advancedSettingOn(ctx, repo, identityGroupEnabledKey) ||
			advancedSettingOn(ctx, repo, identityIncomingEnabledKey),
		msgCentralized4F3FA00DC2C08B9E,
	)

	addActive(advancedSettingOn(ctx, repo, forceAddEnabledKey), msgCentralizedF924B00EFA68B51B)
	addActive(advancedSettingOn(ctx, repo, groupMandatoryEnabledKey), msgCentralized688A753723298657)

	// The anti-tabchi feature includes its main switch and its related filters.
	addActive(
		advancedSettingOn(ctx, repo, antiTabchiEnabledKey) ||
			advancedSettingOn(ctx, repo, antiAdvertiserEnabledKey) ||
			advancedSettingOn(ctx, repo, antiBioLinkEnabledKey),
		msgCentralizedA2012BAA32B5B9C4,
	)
	addActive(advancedSettingOn(ctx, repo, antiTreasonEnabledKey), msgCentralized633DD66156A92D9D)
	addActive(advancedSettingOn(ctx, repo, burstEnabledKey), msgCentralizedDF1525ACAA2A0CB9)

	textLength := readTextLengthSettings(ctx, repo)
	addActive(textLength.MinEnabled || textLength.MaxEnabled, msgCentralized0BA3572CB7FA9C68)

	warningMode := advancedSetting(ctx, repo, warningModeSettingKey, "")
	addActive(
		warningMode == "kick" || warningMode == "permanent_mute" || warningMode == "temporary_mute",
		msgCentralized3DC8A291F7DBDBFB,
	)
	addActive(violationReportEnabled(ctx, repo), msgCentralized0BCB58FD385261B3)
	addActive(advancedSettingOn(ctx, repo, autoLockEnabledKey), msgCentralized76EDDA09222C9D24)
	addActive(advancedSettingOn(ctx, repo, limitEnabledKey), msgCentralized38C2FFDFFD2FF0D9)
	addActive(advancedSettingOn(ctx, repo, strictEnabledKey), msgCentralizedCA61455CE0935070)
	addActive(advancedSettingOn(ctx, repo, groupCleanupEnabledKey), msgCentralizedC0859CF60B714EC8)
	addActive(advancedSettingOn(ctx, repo, temporaryMediaEnabledKey), msgCentralized6B5A1C0FCB5468DD)
	body := msgCentralizedA7CAD95F149A95FD
	if len(lines) > 0 {
		body += "\n" + strings.Join(lines, "\n")
	} else {
		body += msgCentralized0B4ECE361AAF910D
	}
	return c.Edit(panelWidthText(body), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: advancedSettingsMarkup(ctx, repo)})
}

func advancedSettingsMarkup(ctx context.Context, repo *ModerationRepository) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	media := m.Data(msgCentralizedF9E38BA0E81335FE, "ga:info", "")
	media.Style = tele.ButtonStylePrimary
	identity := m.Data(msgCentralizedADB01D03CC6120D0, "ga:id:open", "")
	identity.Style = tele.ButtonStylePrimary
	treason := m.Data(msgCentralizedCCEA16689C9AAA66, "ga:treason:open", "")
	treason.Style = tele.ButtonStylePrimary
	mandatory := m.Data(msgCentralized3CCCB02DE102468D, "ga:membership:open", "")
	mandatory.Style = tele.ButtonStylePrimary
	forceAdd := m.Data(msgCentralizedA7B29B3A57F9ED5C, "ga:forceadd:open", "")
	forceAdd.Style = tele.ButtonStylePrimary
	welcome := m.Data(msgCentralized3DD7AEC09E4506D5, "ga:welcome:open", "")
	welcome.Style = tele.ButtonStylePrimary
	warnings := m.Data(msgCentralizedCD0FEBD500240E21, "ga:warnings:open", "")
	warnings.Style = tele.ButtonStylePrimary

	antiTabchi := m.Data(msgCentralized237FAB56DA41EA6A, "ga:anti-tabchi:open", "")
	strict := m.Data(msgCentralizedA57961D85204CE5F, "ga:strict:intro", "")
	strict.Style = tele.ButtonStylePrimary
	burst := m.Data(msgCentralized99650944460DA1F2, "ga:burst:open", "")
	autoLock := m.Data(msgCentralized901DD0A2140A1E96, "ga:auto:open", "")
	groupPermissions := m.Data(msgCentralizedE33DBC5855348B24, "ga:permissions:open", "")
	limitLock := m.Data(msgCentralizedA25A37ABA23DBDA1, "ga:limit:open", "")
	featureLock := m.Data(msgCentralized55BFC94A25366369, "ga:placeholder:feature-lock", "")
	groupCleanup := m.Data(msgCentralizedC828F10F66F12D43, "ga:cleanup:open", "")
	antiTabchi.Style = tele.ButtonStylePrimary
	burst.Style = tele.ButtonStylePrimary
	autoLock.Style = tele.ButtonStylePrimary
	groupPermissions.Style = tele.ButtonStylePrimary
	limitLock.Style = tele.ButtonStylePrimary
	featureLock.Style = tele.ButtonStylePrimary
	groupCleanup.Style = tele.ButtonStylePrimary
	goodbye := m.Data(msgCentralized301B55C239B2DFC5, "ga:goodbye:open", "")
	textLimit := m.Data(msgCentralized15B63B17FDBF82CB, "ga:text-length:open", "")
	violationReport := m.Data(msgCentralized2ED6359B915853C3, "ga:violation-report:open", "")
	goodbye.Style = tele.ButtonStylePrimary
	textLimit.Style = tele.ButtonStylePrimary
	violationReport.Style = tele.ButtonStylePrimary
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:back", "")
	back.Style = tele.ButtonStylePrimary

	// Enforce a single button style across the advanced settings page.
	// Enabled states must never turn any button green or add a check mark.
	for _, button := range []tele.Btn{
		welcome, goodbye, identity, forceAdd, mandatory,
		antiTabchi, strict, warnings, violationReport, textLimit,
		autoLock, limitLock, groupCleanup, media, treason,
		groupPermissions, burst, featureLock, back,
	} {
		button.Style = tele.ButtonStylePrimary
	}

	m.Inline(
		m.Row(welcome, goodbye),
		m.Row(identity, forceAdd),
		m.Row(mandatory),
		m.Row(antiTabchi, strict),
		m.Row(warnings, violationReport),
		m.Row(textLimit),
		m.Row(autoLock, limitLock),
		m.Row(groupCleanup, media),
		m.Row(treason, groupPermissions),
		m.Row(burst, featureLock),
		m.Row(back),
	)
	return m
}

const (
	defaultWarningCount                   = 3
	warningModeSettingKey                 = "warning_mode"
	warningTemporaryMuteMinutesSettingKey = "warning_temporary_mute_minutes"
	defaultWarningTemporaryMuteMinutes    = 180
	maxWarningTemporaryMuteMinutes        = 43200
	warningMuteAfterEachEnabledKey        = "warning_mute_after_each_enabled"
	warningMuteAfterEachMinutesKey        = "warning_mute_after_each_minutes"
	defaultWarningMuteAfterEachMinutes    = 30
	maxWarningMuteAfterEachMinutes        = 43200
)

func formatWarningMuteDuration(minutes int) string {
	if minutes < 1 {
		minutes = defaultWarningTemporaryMuteMinutes
	}
	hours, remainder := minutes/60, minutes%60
	if hours > 0 && remainder > 0 {
		return fmt.Sprintf(msgCentralized50C18DA26F7319A0, persianDigits(strconv.Itoa(hours)), persianDigits(strconv.Itoa(remainder)))
	}
	if hours > 0 {
		return fmt.Sprintf(msgCentralized6B69E4DEAF850AD0, persianDigits(strconv.Itoa(hours)))
	}
	return fmt.Sprintf(msgCentralized3CDA809FF907CC95, persianDigits(strconv.Itoa(minutes)))
}

func warningSettingsMarkup(count int, mode string, temporaryMuteMinutes int, muteAfterEach bool, muteAfterEachMinutes int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	countButton := m.Data(fmt.Sprintf(msgCentralized8327AFA90CFD7E67, persianDigits(strconv.Itoa(count))), "ga:warnings:count:noop", "")
	countButton.Style = tele.ButtonStylePrimary
	increase := m.Data("➕", "ga:warnings:count:1", "")
	decrease := m.Data("➖", "ga:warnings:count:-1", "")

	kickLabel, permanentMuteLabel, temporaryMuteLabel := msgCentralized4386C6DD22431980, msgCentralized7E5EAF232988D989, msgCentralizedB6C0DD61677A460F
	kickStyle, permanentMuteStyle, temporaryMuteStyle := tele.ButtonStylePrimary, tele.ButtonStylePrimary, tele.ButtonStylePrimary
	switch mode {
	case "kick":
		kickLabel, kickStyle = kickLabel+" ✅", tele.ButtonStyleSuccess
	case "permanent_mute":
		permanentMuteLabel, permanentMuteStyle = permanentMuteLabel+" ✅", tele.ButtonStyleSuccess
	case "temporary_mute":
		temporaryMuteLabel, temporaryMuteStyle = temporaryMuteLabel+" ✅", tele.ButtonStyleSuccess
	}
	kick := m.Data(kickLabel, "ga:warnings:mode:kick", "")
	kick.Style = kickStyle
	permanentMute := m.Data(permanentMuteLabel, "ga:warnings:mode:permanent_mute", "")
	permanentMute.Style = permanentMuteStyle
	temporaryMute := m.Data(temporaryMuteLabel, "ga:warnings:mode:temporary_mute", "")
	temporaryMute.Style = temporaryMuteStyle
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:warnings:back", "")
	back.Style = tele.ButtonStyleDanger

	rows := []tele.Row{m.Row(countButton), m.Row(increase, decrease), m.Row(kick), m.Row(permanentMute), m.Row(temporaryMute)}
	if mode == "temporary_mute" {
		duration := m.Data(msgCentralized49F9F60E75516D54+formatWarningMuteDuration(temporaryMuteMinutes), "ga:warnings:mute-time:noop", "")
		duration.Style = tele.ButtonStylePrimary
		minusHour := m.Data("❮❮", "ga:warnings:mute-time:-60", "")
		minusTen := m.Data("❮", "ga:warnings:mute-time:-10", "")
		plusTen := m.Data("❯", "ga:warnings:mute-time:10", "")
		plusHour := m.Data("❯❯", "ga:warnings:mute-time:60", "")
		rows = append(rows, m.Row(duration), m.Row(minusHour, minusTen, plusTen, plusHour))
	}
	muteAfterEachLabel := msgCentralized997ED55E16538594
	muteAfterEachStyle := tele.ButtonStylePrimary
	if muteAfterEach {
		muteAfterEachLabel = msgCentralized2521D4852874869D
		muteAfterEachStyle = tele.ButtonStyleSuccess
	}
	muteAfterEachButton := m.Data(muteAfterEachLabel, "ga:warnings:mute-after-each:toggle", "")
	muteAfterEachButton.Style = muteAfterEachStyle
	rows = append(rows, m.Row(muteAfterEachButton))
	if muteAfterEach {
		duration := m.Data(msgCentralized64CC6B5AFABE5A91+formatWarningMuteDuration(muteAfterEachMinutes), "ga:warnings:mute-after-each:time:noop", "")
		duration.Style = tele.ButtonStylePrimary
		minusThirty := m.Data("❮❮", "ga:warnings:mute-after-each:time:-30", "")
		minusFive := m.Data("❮", "ga:warnings:mute-after-each:time:-5", "")
		plusFive := m.Data("❯", "ga:warnings:mute-after-each:time:5", "")
		plusThirty := m.Data("❯❯", "ga:warnings:mute-after-each:time:30", "")
		rows = append(rows, m.Row(duration), m.Row(minusThirty, minusFive, plusFive, plusThirty))
	}
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func (h *Handler) showWarningSettings(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	repo := NewModerationRepository(db)
	count, err := strconv.Atoi(advancedSetting(ctx, repo, warningCountSettingKey, strconv.Itoa(defaultWarningCount)))
	if err != nil || count < 1 {
		count = defaultWarningCount
	}
	mode := advancedSetting(ctx, repo, warningModeSettingKey, "")
	muteMinutes, err := strconv.Atoi(advancedSetting(ctx, repo, warningTemporaryMuteMinutesSettingKey, strconv.Itoa(defaultWarningTemporaryMuteMinutes)))
	if err != nil || muteMinutes < 1 || muteMinutes > maxWarningTemporaryMuteMinutes {
		muteMinutes = defaultWarningTemporaryMuteMinutes
	}
	muteAfterEach := advancedSettingOn(ctx, repo, warningMuteAfterEachEnabledKey)
	muteAfterEachMinutes, err := strconv.Atoi(advancedSetting(ctx, repo, warningMuteAfterEachMinutesKey, strconv.Itoa(defaultWarningMuteAfterEachMinutes)))
	if err != nil || muteAfterEachMinutes < 1 || muteAfterEachMinutes > maxWarningMuteAfterEachMinutes {
		muteAfterEachMinutes = defaultWarningMuteAfterEachMinutes
	}
	body := msgCentralizedE1F75CC5640C035E
	return c.Edit(body, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: warningSettingsMarkup(count, mode, muteMinutes, muteAfterEach, muteAfterEachMinutes)})
}

func (h *Handler) adjustWarningTemporaryMuteTime(c tele.Context, delta int) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	repo := NewModerationRepository(db)
	minutes, err := strconv.Atoi(advancedSetting(ctx, repo, warningTemporaryMuteMinutesSettingKey, strconv.Itoa(defaultWarningTemporaryMuteMinutes)))
	if err != nil || minutes < 1 {
		minutes = defaultWarningTemporaryMuteMinutes
	}
	minutes += delta
	if minutes < 1 {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF91229A1B375BF77, ShowAlert: true})
	}
	if minutes > maxWarningTemporaryMuteMinutes {
		minutes = maxWarningTemporaryMuteMinutes
	}
	if err := repo.setGroupSetting(ctx, warningTemporaryMuteMinutesSettingKey, strconv.Itoa(minutes)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showWarningSettings(c)
}

func (h *Handler) toggleWarningMuteAfterEach(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
	}
	repo := NewModerationRepository(db)
	active := advancedSettingOn(ctx, repo, warningMuteAfterEachEnabledKey)
	value := "on"
	alert := msgCentralizedA418DF6FDD64B32A
	if active {
		value = "off"
		alert = msgCentralizedCD100E18978213CF
	}
	if err := repo.setGroupSetting(ctx, warningMuteAfterEachEnabledKey, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{Text: alert, ShowAlert: true}); err != nil {
		return err
	}
	return h.showWarningSettings(c)
}

func (h *Handler) adjustWarningMuteAfterEachTime(c tele.Context, delta int) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	repo := NewModerationRepository(db)
	minutes, err := strconv.Atoi(advancedSetting(ctx, repo, warningMuteAfterEachMinutesKey, strconv.Itoa(defaultWarningMuteAfterEachMinutes)))
	if err != nil || minutes < 1 {
		minutes = defaultWarningMuteAfterEachMinutes
	}
	minutes += delta
	if minutes < 1 {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedF91229A1B375BF77, ShowAlert: true})
	}
	if minutes > maxWarningMuteAfterEachMinutes {
		minutes = maxWarningMuteAfterEachMinutes
	}
	if err := repo.setGroupSetting(ctx, warningMuteAfterEachMinutesKey, strconv.Itoa(minutes)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showWarningSettings(c)
}

func (h *Handler) adjustWarningCount(c tele.Context, delta int) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	repo := NewModerationRepository(db)
	count, err := strconv.Atoi(advancedSetting(ctx, repo, warningCountSettingKey, strconv.Itoa(defaultWarningCount)))
	if err != nil || count < 1 {
		count = defaultWarningCount
	}
	if delta < 0 && count == 1 {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized9B5FCBF88A989F53, ShowAlert: true})
	}
	if delta > 0 && count < int(^uint(0)>>1) {
		count++
	} else if delta < 0 {
		count--
	}
	if err := repo.setGroupSetting(ctx, warningCountSettingKey, strconv.Itoa(count)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showWarningSettings(c)
}

func (h *Handler) showTemporaryMediaInfo(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	active := advancedSettingOn(ctx, NewModerationRepository(db), temporaryMediaEnabledKey)
	label := msgCentralizedC3FE957D9ED078EC
	if active {
		label = msgCentralizedF0DFA7181EE8BE75
	}
	return c.Edit(advancedMediaInfo, &tele.SendOptions{ReplyMarkup: temporaryMediaInfoMarkup(label, active)})
}

func temporaryMediaInfoMarkup(label string, active bool) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	toggle := m.Data(label, "ga:toggle", "")
	if active {
		toggle.Style = tele.ButtonStyleSuccess
	} else {
		toggle.Style = tele.ButtonStylePrimary
	}
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:advanced:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(toggle), m.Row(back))
	return m
}

func (h *Handler) toggleTemporaryMedia(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
	}
	repo := NewModerationRepository(db)
	active := advancedSettingOn(ctx, repo, temporaryMediaEnabledKey)
	value := "on"
	if active {
		value = "off"
	}
	if err := repo.setGroupSetting(ctx, temporaryMediaEnabledKey, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899})
	}
	if value == "on" {
		if err := c.Respond(&tele.CallbackResponse{Text: msgCentralizedB55F518DFAE3FEB0}); err != nil {
			return err
		}
		return h.showTemporaryMediaPanel(c)
	}
	if err := c.Respond(&tele.CallbackResponse{Text: msgCentralizedED91D16BD9054E37}); err != nil {
		return err
	}
	return h.showTemporaryMediaInfo(c)
}

func (h *Handler) showTemporaryMediaPanel(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	repo := NewModerationRepository(db)
	return c.Edit(advancedMediaInfo, &tele.SendOptions{ReplyMarkup: temporaryMediaPanelMarkup(ctx, repo)})
}

func temporaryMediaPanelMarkup(ctx context.Context, repo *ModerationRepository) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	rows := make([]tele.Row, 0, 7)
	active := advancedSettingOn(ctx, repo, temporaryMediaEnabledKey)
	toggleLabel := msgCentralizedC3FE957D9ED078EC
	toggleStyle := tele.ButtonStylePrimary
	if active {
		toggleLabel = msgCentralizedF0DFA7181EE8BE75
		toggleStyle = tele.ButtonStyleSuccess
	}
	toggle := m.Data(toggleLabel, "ga:toggle", "")
	toggle.Style = toggleStyle
	rows = append(rows, m.Row(toggle))

	all := advancedSettingOn(ctx, repo, temporaryMediaAllKey)
	allLabel := msgCentralized234542CE9C17C402
	if all {
		allLabel = msgCentralizedCD3DA1B0016288BB
	}
	allButton := m.Data(allLabel, "ga:all", "")
	if all {
		allButton.Style = tele.ButtonStyleSuccess
	} else {
		allButton.Style = tele.ButtonStylePrimary
	}
	rows = append(rows, m.Row(allButton))

	typeRow := make([]tele.Btn, 0, 2)
	for _, item := range temporaryMediaTypes {
		on := all || advancedSettingOn(ctx, repo, "temporary_media_"+item.Key)
		button := m.Data(item.Label, "ga:type:"+item.Key, "")
		if on {
			button.Style = tele.ButtonStyleSuccess
		} else {
			button.Style = tele.ButtonStylePrimary
		}
		typeRow = append(typeRow, button)
		if len(typeRow) == 2 {
			rows = append(rows, m.Row(typeRow...))
			typeRow = make([]tele.Btn, 0, 2)
		}
	}
	if len(typeRow) > 0 {
		rows = append(rows, m.Row(typeRow...))
	}

	minutes, _ := strconv.Atoi(advancedSetting(ctx, repo, temporaryMediaMinutesKey, "20"))
	if minutes < 1 {
		minutes = 1
	}
	timeButton := m.Data(fmt.Sprintf(msgCentralized745B1154ED554D52, minutes), "ga:noop", "")
	timeButton.Style = tele.ButtonStylePrimary
	rows = append(rows, m.Row(timeButton))
	minusFive := m.Data("❮❮", "ga:time:-5", "")
	minusOne := m.Data("❮", "ga:time:-1", "")
	plusOne := m.Data("❯", "ga:time:1", "")
	plusFive := m.Data("❯❯", "ga:time:5", "")

	rows = append(rows, m.Row(minusFive, minusOne, plusOne, plusFive))

	mode := advancedSetting(ctx, repo, temporaryMediaUserModeKey, "ordinary")
	userLabel := msgCentralizedE45F5CB010C2D694
	if mode == "all" {
		userLabel = msgCentralized00A8E538A663307E
	}
	userButton := m.Data(userLabel, "ga:user:toggle", "")
	userButton.Style = tele.ButtonStyleSuccess
	rows = append(rows, m.Row(userButton))
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:info", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func (h *Handler) updateTemporaryMediaSetting(c tele.Context, key, value string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
	}
	if err := NewModerationRepository(db).setGroupSetting(ctx, key, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899})
	}
	return h.showTemporaryMediaPanel(c)
}

func (h *Handler) adjustTemporaryMediaTime(c tele.Context, delta int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized726505CD01B434BF})
	}
	repo := NewModerationRepository(db)
	minutes, _ := strconv.Atoi(advancedSetting(ctx, repo, temporaryMediaMinutesKey, "20"))
	minutes += delta
	if minutes < 1 {
		minutes = 1
	}
	if minutes > 1440 {
		minutes = 1440
	}
	if err := repo.setGroupSetting(ctx, temporaryMediaMinutesKey, strconv.Itoa(minutes)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralizedC8789C52CF229F95})
	}
	return h.showTemporaryMediaPanel(c)
}

func (h *Handler) toggleWelcomeAutoDelete(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	repo := NewModerationRepository(db)
	value := "on"
	if advancedSettingOn(ctx, repo, welcomeAutoDeleteEnabledKey) {
		value = "off"
	}
	if err := repo.setGroupSetting(ctx, welcomeAutoDeleteEnabledKey, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showNormalWelcomePanel(c)
}

func (h *Handler) adjustWelcomeAutoDeleteTime(c tele.Context, delta int) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	repo := NewModerationRepository(db)
	seconds := welcomeAutoDeleteSeconds(ctx, repo) + delta
	if seconds < minimumWelcomeAutoDeleteSeconds {
		return c.Respond(&tele.CallbackResponse{
			Text:      msgCentralizedAAE422FFABE6CE13,
			ShowAlert: true,
		})
	}
	if seconds > 5999 {
		seconds = 5999
	}
	if err := repo.setGroupSetting(ctx, welcomeAutoDeleteSecondsKey, strconv.Itoa(seconds)); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showNormalWelcomePanel(c)
}

const managerRestrictionEnabledKey = "manager_restrictions_enabled"

type managerRestrictionOption struct {
	Key   string
	Label string
}

var managerRestrictionOptions = []managerRestrictionOption{
	{Key: "ban", Label: msgCentralized70C9BF7B42C0BFF3},
	{Key: "mute", Label: msgCentralizedE34BCD88B0D309D3},
	{Key: "warning", Label: msgCentralizedFC000598A01A609D},
	{Key: "settings", Label: msgCentralizedF576296FF7DA709D},
	{Key: "cleanup", Label: msgCentralizedD214754422BE9F2D},
	{Key: "exemption", Label: msgCentralizedF37A13F8739A5491},
	{Key: "pin", Label: msgCentralized6BD8766548957FE5},
	{Key: "bot_link", Label: msgCentralized49001C6A51F89936},
	{Key: "change_bot_link", Label: msgCentralized805D60148D9B7683},
	{Key: "fun_commands", Label: msgCentralizedCA5B5EB0EED05144},
	{Key: "echo", Label: msgCentralized075C5B15EBD30FF1},
	{Key: "special_member", Label: msgCentralized4072345A6EFBF01E},
}

func managerRestrictionSettingKey(option string) string {
	return "manager_restriction_" + option
}

func (h *Handler) managerRestrictionRepository(c tele.Context) (context.Context, context.CancelFunc, *ModerationRepository, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	if c.Chat() == nil || c.Sender() == nil {
		cancel()
		return nil, nil, nil, errors.New(msgCentralized233553583AE0927D)
	}
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		cancel()
		return nil, nil, nil, errors.New(msgCentralized305A5A79097C6155)
	}
	if isSuperOwnerID(c.Sender().ID, h.cfg.SuperOwnerID) {
		if err := h.groups.Provision(ctx, c.Chat().ID); err != nil {
			cancel()
			return nil, nil, nil, errors.New(msgCentralized8C616CBB79D331AC)
		}
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		cancel()
		return nil, nil, nil, errors.New(msgCentralized5630B5D06605E10C)
	}
	return ctx, cancel, NewModerationRepository(db), nil
}

func managerRestrictionsMarkup(ctx context.Context, repo *ModerationRepository) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	masterEnabled := advancedSettingOn(ctx, repo, managerRestrictionEnabledKey)
	masterLabel := msgCentralized886FAE19F72B5DA1
	if masterEnabled {
		masterLabel = msgCentralized88CBAC19F779B8E8
	}
	master := m.Data(masterLabel, "ga:feature-lock:master", "")
	master.Style = tele.ButtonStylePrimary
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:feature-lock:back", "")
	back.Style = tele.ButtonStyleDanger
	if !masterEnabled {
		m.Inline(m.Row(master), m.Row(back))
		return m
	}

	rows := make([]tele.Row, 0, len(managerRestrictionOptions)+2)
	rows = append(rows, m.Row(master))
	for _, option := range managerRestrictionOptions {
		label := msgCentralized63DE445EE6E09398 + option.Label + " : ✘"
		if advancedSettingOn(ctx, repo, managerRestrictionSettingKey(option.Key)) {
			label = msgCentralized63DE445EE6E09398 + option.Label + " : ✅"
		}
		button := m.Data(label, "ga:feature-lock:toggle:"+option.Key, "")
		button.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(button))
	}
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func (h *Handler) showManagerRestrictions(c tele.Context) error {
	ctx, cancel, repo, err := h.managerRestrictionRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	body := msgCentralized44C6A9E3A70D30B4
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: managerRestrictionsMarkup(ctx, repo)})
}

func (h *Handler) toggleManagerRestrictionMaster(c tele.Context) error {
	ctx, cancel, repo, err := h.managerRestrictionRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	value := "on"
	if advancedSettingOn(ctx, repo, managerRestrictionEnabledKey) {
		value = "off"
	}
	if err := repo.setGroupSetting(ctx, managerRestrictionEnabledKey, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899, ShowAlert: true})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showManagerRestrictions(c)
}

func (h *Handler) toggleManagerRestrictionOption(c tele.Context, optionKey string) error {
	var option *managerRestrictionOption
	for i := range managerRestrictionOptions {
		if managerRestrictionOptions[i].Key == optionKey {
			option = &managerRestrictionOptions[i]
			break
		}
	}
	if option == nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized88C50F28762C7279, ShowAlert: true})
	}
	ctx, cancel, repo, err := h.managerRestrictionRepository(c)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: err.Error(), ShowAlert: true})
	}
	defer cancel()
	if !advancedSettingOn(ctx, repo, managerRestrictionEnabledKey) {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized39CEAAD34D016329, ShowAlert: true})
	}
	key := managerRestrictionSettingKey(option.Key)
	enabled := !advancedSettingOn(ctx, repo, key)
	value := "off"
	status := msgHandleCreatorFlow33
	permission := msgCentralized2E633F78556AF346
	if enabled {
		value = "on"
		status = msgHandleCreatorFlow32
		permission = msgCentralized8E10F91730509192
	}
	if err := repo.setGroupSetting(ctx, key, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899, ShowAlert: true})
	}
	alert := fmt.Sprintf(msgCentralized75553921472E5622, option.Label, status, permission, option.Label)
	if err := c.Respond(&tele.CallbackResponse{Text: alert, ShowAlert: true}); err != nil {
		return err
	}
	return h.showManagerRestrictions(c)
}

func (h *Handler) handleAdvancedCallback(c tele.Context, data string) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	switch {
	case data == "ga:anti-tabchi:open":
		return h.showAntiTabchi(c)
	case data == "ga:strict:intro":
		return h.showStrictEntry(c)
	case strings.HasPrefix(data, "ga:strict:"):
		return h.handleStrictCallback(c, data)
	case strings.HasPrefix(data, "ga:anti-tabchi:"):
		return h.handleAntiTabchiCallback(c, data)
	case strings.HasPrefix(data, "ga:cleanup:"):
		return h.handleGroupCleanupCallback(c, data)
	case strings.HasPrefix(data, "ga:auto:"):
		return h.handleAutoLockCallback(c, data)
	case data == "ga:limit:open":
		return h.showLimitLock(c)
	case data == "ga:limit:toggle":
		return h.toggleLimitLock(c)
	case data == "ga:limit:noop":
		return c.Respond()
	case data == "ga:limit:back":
		return h.showAdvancedSettings(c)
	case strings.HasPrefix(data, "ga:limit:count:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:limit:count:"))
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized51250F46CD87308F})
		}
		return h.adjustLimitCount(c, delta)
	case strings.HasPrefix(data, "ga:limit:time:"):
		action := strings.TrimPrefix(data, "ga:limit:time:")
		if action == "reset" {
			return h.resetLimitDuration(c)
		}
		delta, err := strconv.Atoi(action)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized5B02846DB92662FD})
		}
		return h.adjustLimitDuration(c, delta)
	case strings.HasPrefix(data, "ga:limit:unit:"):
		return h.selectLimitUnit(c, strings.TrimPrefix(data, "ga:limit:unit:"))
	case data == "ga:limit:mode:toggle":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
		}
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
		}
		repo := NewModerationRepository(db)
		mode := "media"
		alert := msgCentralizedBADE009C109A852B
		if advancedSetting(ctx, repo, limitModeKey, "all") == "media" {
			mode = "all"
			alert = msgCentralizedCA4D33A16044EF49
		}
		if err := repo.setGroupSetting(ctx, limitModeKey, mode); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized6F7D0A3B28513C04})
		}
		if err := c.Respond(&tele.CallbackResponse{Text: alert, ShowAlert: true}); err != nil {
			return err
		}
		return h.showLimitLock(c)
	case strings.HasPrefix(data, "ga:limit:report:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:limit:report:"))
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralizedD036879D175CDC3A})
		}
		return h.adjustLimitReport(c, delta)
	case data == "ga:permissions:open":
		return h.showGroupPermissions(c)
	case strings.HasPrefix(data, "ga:permissions:toggle:"):
		return h.toggleGroupPermission(c, strings.TrimPrefix(data, "ga:permissions:toggle:"))
	case data == "ga:permissions:back":
		return h.showAdvancedSettings(c)
	case data == "ga:burst:open":
		return h.showBurstSettings(c)
	case data == "ga:burst:toggle":
		return h.toggleBurstProtection(c)
	case strings.HasPrefix(data, "ga:burst:mode:"):
		mode := strings.TrimPrefix(data, "ga:burst:mode:")
		if mode != "ban" && mode != "permanent_mute" && mode != "temporary_mute" {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized6FD2D21920685215})
		}
		return h.setBurstMode(c, mode)
	case data == "ga:burst:count:+", data == "ga:burst:count:-":
		delta := 1
		if strings.HasSuffix(data, ":-") {
			delta = -1
		}
		return h.adjustBurstCount(c, delta)
	case data == "ga:burst:duration:+":
		return h.adjustBurstDuration(c, 1)
	case data == "ga:burst:duration:-":
		return h.adjustBurstDuration(c, -1)
	case data == "ga:burst:noop":
		return c.Respond()
	case data == "ga:burst:back":
		return h.showAdvancedSettings(c)
	case data == "ga:placeholder:feature-lock":
		return h.showManagerRestrictions(c)
	case data == "ga:feature-lock:master":
		return h.toggleManagerRestrictionMaster(c)
	case data == "ga:feature-lock:back":
		return h.showAdvancedSettings(c)
	case strings.HasPrefix(data, "ga:feature-lock:toggle:"):
		return h.toggleManagerRestrictionOption(c, strings.TrimPrefix(data, "ga:feature-lock:toggle:"))
	case data == "ga:violation-report:open":
		return h.showViolationReport(c)
	case data == "ga:violation-report:back":
		return h.showAdvancedSettings(c)
	case data == "ga:violation-report:toggle":
		return h.toggleViolationReport(c)
	case data == "ga:violation-report:recipients":
		return h.showViolationReportRecipients(c)
	case data == "ga:violation-report:recipients:back":
		return h.showViolationReport(c)
	case strings.HasPrefix(data, "ga:violation-report:recipient:"):
		return h.toggleViolationReportRecipient(c, strings.TrimPrefix(data, "ga:violation-report:recipient:"))
	case data == "ga:text-length:open":
		return h.showTextLengthSettings(c)
	case data == "ga:text-length:back":
		return h.showAdvancedSettings(c)
	case data == "ga:text-length:noop":
		return c.Respond()
	case data == "ga:text-length:min:toggle":
		return h.toggleTextLengthSetting(c, "min")
	case data == "ga:text-length:max:toggle":
		return h.toggleTextLengthSetting(c, "max")
	case strings.HasPrefix(data, "ga:text-length:min:delta:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:text-length:min:delta:"))
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized6696A9398B9828F2, ShowAlert: true})
		}
		return h.adjustTextLength(c, "min", delta)
	case strings.HasPrefix(data, "ga:text-length:max:delta:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:text-length:max:delta:"))
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized6696A9398B9828F2, ShowAlert: true})
		}
		return h.adjustTextLength(c, "max", delta)
	case strings.HasPrefix(data, "ga:placeholder:"):
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized05934D89807CD056})
	case data == "ga:advanced:back":
		return h.showAdvancedSettings(c)
	case data == "ga:back":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
		}
		return c.Edit(msgCentralizedFC68E9CDFA841F39, &tele.SendOptions{ReplyMarkup: groupPanelInline()})
	case data == "ga:id:open":
		return h.showIdentityVerification(c)
	case data == "ga:treason:open":
		return h.showAntiTreason(c)
	case strings.HasPrefix(data, "ga:treason:"):
		return h.handleAntiTreasonCallback(c, data)
	case data == "ga:id:advanced":
		return h.showAdvancedSettings(c)
	case data == "ga:id:gate":
		return h.showIdentityIncomingInfo(c)
	case data == "ga:id:group":
		return h.toggleIdentityVerification(c, identityGroupEnabledKey, false)
	case data == "ga:id:incoming":
		return h.toggleIdentityVerification(c, identityIncomingEnabledKey, true)
	case data == "ga:id:back":
		return h.showIdentityVerification(c)
	case data == "ga:goodbye:open":
		return h.showGoodbyeSettingsEntry(c)
	case data == "ga:goodbye:intro:enable":
		return h.enableGoodbye(c)
	case data == "ga:goodbye:toggle":
		return h.disableGoodbye(c)
	case data == "ga:goodbye:intro:back":
		h.clearOwnerAction(c.Sender().ID)
		return h.showAdvancedSettings(c)
	case data == "ga:goodbye:media:open":
		h.clearOwnerAction(c.Sender().ID)
		return h.showGoodbyeMediaSettings(c)
	case data == "ga:goodbye:media:settings:back":
		h.clearOwnerAction(c.Sender().ID)
		return h.showGoodbyePanel(c)
	case data == "ga:goodbye:media:add":
		return h.beginGoodbyeMediaInput(c)
	case data == "ga:goodbye:media:cancel":
		return h.cancelGoodbyeMediaInput(c, false)
	case data == "ga:goodbye:media:back":
		return h.cancelGoodbyeMediaInput(c, true)
	case data == "ga:goodbye:preview":
		return h.previewGoodbyeMessage(c)
	case data == "ga:goodbye:auto-delete:toggle":
		return h.toggleGoodbyeAutoDelete(c)
	case strings.HasPrefix(data, "ga:goodbye:auto-delete:time:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:goodbye:auto-delete:time:"))
		if err != nil || (delta != -60 && delta != -1 && delta != 1 && delta != 60) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized23445DCCA40E5557})
		}
		return h.adjustGoodbyeAutoDeleteTime(c, delta)
	case data == "ga:goodbye:auto-delete:noop":
		return c.Respond()
	case strings.HasPrefix(data, "ga:goodbye:placeholder:"):
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized6F897EDE86C672D5})
	case data == "ga:welcome:open":
		return h.showWelcomeSettingsEntry(c)
	case data == "ga:warnings:open":
		return h.showWarningSettings(c)
	case data == "ga:warnings:back":
		return h.showAdvancedSettings(c)
	case data == "ga:warnings:count:noop":
		return c.Respond()
	case data == "ga:warnings:count:1":
		return h.adjustWarningCount(c, 1)
	case data == "ga:warnings:count:-1":
		return h.adjustWarningCount(c, -1)
	case strings.HasPrefix(data, "ga:warnings:mode:"):
		mode := strings.TrimPrefix(data, "ga:warnings:mode:")
		if mode != "kick" && mode != "permanent_mute" && mode != "temporary_mute" {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized6FD2D21920685215})
		}
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
		}
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
		}
		if err := NewModerationRepository(db).setGroupSetting(ctx, warningModeSettingKey, mode); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
		}
		if err := c.Respond(&tele.CallbackResponse{}); err != nil {
			return err
		}
		return h.showWarningSettings(c)
	case strings.HasPrefix(data, "ga:warnings:mute-time:"):
		raw := strings.TrimPrefix(data, "ga:warnings:mute-time:")
		if raw == "noop" {
			return c.Respond()
		}
		delta, err := strconv.Atoi(raw)
		if err != nil || (delta != -60 && delta != -10 && delta != 10 && delta != 60) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized23445DCCA40E5557})
		}
		return h.adjustWarningTemporaryMuteTime(c, delta)
	case data == "ga:warnings:mute-after-each:toggle":
		return h.toggleWarningMuteAfterEach(c)
	case strings.HasPrefix(data, "ga:warnings:mute-after-each:time:"):
		raw := strings.TrimPrefix(data, "ga:warnings:mute-after-each:time:")
		if raw == "noop" {
			return c.Respond()
		}
		delta, err := strconv.Atoi(raw)
		if err != nil || (delta != -30 && delta != -5 && delta != 5 && delta != 30) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized23445DCCA40E5557})
		}
		return h.adjustWarningMuteAfterEachTime(c, delta)
	case data == "ga:welcome:normal":
		return h.enableNormalWelcome(c)
	case data == "ga:welcome:toggle", data == "ga:advanced:welcome:toggle":
		return h.disableNormalWelcome(c)
	case data == "ga:welcome:intro:back":
		h.clearOwnerAction(c.Sender().ID)
		return h.showAdvancedSettings(c)
	case data == "ga:welcome:media:open":
		h.clearOwnerAction(c.Sender().ID)
		return h.showWelcomeMediaSettings(c)
	case data == "ga:welcome:media:settings:back":
		h.clearOwnerAction(c.Sender().ID)
		return h.showNormalWelcomePanel(c)
	case data == "ga:welcome:media:add":
		return h.beginWelcomeMediaInput(c)
	case data == "ga:welcome:media:delete":
		return h.deleteWelcomeMediaFromPanel(c)
	case data == "ga:welcome:media:cancel":
		return h.cancelWelcomeMediaInput(c, false)
	case data == "ga:welcome:media:back":
		return h.cancelWelcomeMediaInput(c, true)
	case data == "ga:welcome:preview":
		return h.previewWelcomeMessage(c)
	case data == "ga:welcome:auto-delete:toggle":
		return h.toggleWelcomeAutoDelete(c)
	case strings.HasPrefix(data, "ga:welcome:auto-delete:time:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:welcome:auto-delete:time:"))
		if err != nil || (delta != -60 && delta != -1 && delta != 1 && delta != 60) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized23445DCCA40E5557})
		}
		return h.adjustWelcomeAutoDeleteTime(c, delta)
	case data == "ga:welcome:auto-delete:noop":
		return c.Respond()
	case strings.HasPrefix(data, "ga:welcome:placeholder:"):
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized6F897EDE86C672D5})
	case data == "ga:advanced:welcome:back":
		h.clearOwnerAction(c.Sender().ID)
		return h.showAdvancedSettings(c)
	case data == "ga:forceadd:open":
		h.clearOwnerAction(c.Sender().ID)
		return h.showForceAdd(c)
	case data == "ga:forceadd:toggle":
		return h.toggleForceAdd(c)
	case data == "ga:forceadd:mode":
		return h.toggleForceAddMode(c)
	case strings.HasPrefix(data, "ga:forceadd:count:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:forceadd:count:"))
		if err != nil || (delta != -1 && delta != 1) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized11704CC3D3099A85})
		}
		return h.adjustForceAddRequired(c, delta)
	case data == "ga:forceadd:noop":
		return c.Respond()
	case strings.HasPrefix(data, "ga:forceadd:delete-time:"):
		raw := strings.TrimPrefix(data, "ga:forceadd:delete-time:")
		if raw == "noop" {
			return c.Respond()
		}
		delta, err := strconv.Atoi(raw)
		if err != nil || (delta != -1 && delta != 1) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized23445DCCA40E5557})
		}
		return h.adjustForceAddDeleteTime(c, delta)
	case data == "ga:forceadd:back":
		h.clearOwnerAction(c.Sender().ID)
		return h.showAdvancedSettings(c)
	case data == "ga:membership:open":
		h.clearOwnerAction(c.Sender().ID)
		return h.showGroupMandatoryMembership(c)
	case data == "ga:membership:toggle":
		h.clearOwnerAction(c.Sender().ID)
		return h.toggleGroupMandatoryMembership(c)
	case data == "ga:membership:destination":
		return h.beginGroupMandatoryInput(c, "group_mandatory_destination")
	case data == "ga:membership:delete-destination":
		return h.deleteGroupMandatoryDestination(c)
	case data == "ga:membership:noop":
		return c.Respond()
	case strings.HasPrefix(data, "ga:membership:time:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:membership:time:"))
		if err != nil || (delta != -5 && delta != -1 && delta != 1 && delta != 5) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized23445DCCA40E5557})
		}
		return h.adjustGroupMandatoryDeleteTime(c, delta)
	case data == "ga:membership:back":
		h.clearOwnerAction(c.Sender().ID)
		return h.showAdvancedSettings(c)
	case data == "ga:info":
		return h.showTemporaryMediaInfo(c)
	case data == "ga:toggle":
		return h.toggleTemporaryMedia(c)
	case data == "ga:all":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
		}
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
		}
		repo := NewModerationRepository(db)
		on := !advancedSettingOn(ctx, repo, temporaryMediaAllKey)
		value := "off"
		if on {
			value = "on"
		}
		if err := repo.setGroupSetting(ctx, temporaryMediaAllKey, value); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899})
		}
		for _, item := range temporaryMediaTypes {
			v := "off"
			if on {
				v = "on"
			}
			if err := repo.setGroupSetting(ctx, "temporary_media_"+item.Key, v); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899})
			}
		}
		return h.showTemporaryMediaPanel(c)
	case strings.HasPrefix(data, "ga:type:"):
		key := strings.TrimPrefix(data, "ga:type:")
		valid := false
		for _, item := range temporaryMediaTypes {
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
		if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
		}
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized22069EE5A89C9411})
		}
		repo := NewModerationRepository(db)
		if advancedSettingOn(ctx, repo, temporaryMediaAllKey) {
			if err := repo.setGroupSetting(ctx, temporaryMediaAllKey, "off"); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899})
			}
		}
		settingKey := "temporary_media_" + key
		value := "on"
		if advancedSettingOn(ctx, repo, settingKey) {
			value = "off"
		}
		if err := repo.setGroupSetting(ctx, settingKey, value); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899})
		}
		all := true
		for _, item := range temporaryMediaTypes {
			if !advancedSettingOn(ctx, repo, "temporary_media_"+item.Key) {
				all = false
				break
			}
		}
		if all {
			_ = repo.setGroupSetting(ctx, temporaryMediaAllKey, "on")
		}
		return h.showTemporaryMediaPanel(c)
	case strings.HasPrefix(data, "ga:time:"):
		delta, err := strconv.Atoi(strings.TrimPrefix(data, "ga:time:"))
		if err != nil || (delta != -5 && delta != -1 && delta != 1 && delta != 5) {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized23445DCCA40E5557})
		}
		return h.adjustTemporaryMediaTime(c, delta)
	case data == "ga:user:toggle":
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
		}
		db, err := h.groups.Open(ctx, c.Chat().ID)
		if err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized726505CD01B434BF})
		}
		repo := NewModerationRepository(db)
		mode := "ordinary"
		if advancedSetting(ctx, repo, temporaryMediaUserModeKey, "ordinary") == "ordinary" {
			mode = "all"
		}
		if err := repo.setGroupSetting(ctx, temporaryMediaUserModeKey, mode); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: msgCentralized0DAB3A8B8DAE2899})
		}
		notice := msgCentralizedDA73A5C3E3DBD995
		if mode == "all" {
			notice = msgCentralizedABE1692ECC91BFC1
		}
		if err := c.Respond(&tele.CallbackResponse{Text: notice}); err != nil {
			return err
		}
		return h.showTemporaryMediaPanel(c)
	case data == "ga:noop":
		return c.Respond(&tele.CallbackResponse{})
	}
	return nil
}

func (h *Handler) handleTemporaryMedia(c tele.Context) error {
	msg := c.Message()
	if msg == nil || !isGroupChat(c.Chat()) || c.Sender() == nil || c.Sender().IsBot {
		return nil
	}
	kind := ""
	switch {
	case msg.Animation != nil:
		kind = "gif"
	case msg.Sticker != nil:
		kind = "sticker"
	case msg.Video != nil:
		kind = "video"
	case msg.Photo != nil:
		kind = "photo"
	case msg.Document != nil:
		kind = "file"
	case msg.Audio != nil:
		kind = "audio"
	case msg.Voice != nil:
		kind = "voice"
	case msg.VideoNote != nil:
		kind = "video_note"
	}
	if kind == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, e := h.groups.Open(ctx, c.Chat().ID)
	if e != nil {
		return nil
	}
	role, e := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
	if e != nil || role != groupRoleMember {
		return nil
	}
	repo := NewModerationRepository(db)
	if !advancedSettingOn(ctx, repo, temporaryMediaEnabledKey) {
		return nil
	}
	if !advancedSettingOn(ctx, repo, "temporary_media_"+kind) && !advancedSettingOn(ctx, repo, temporaryMediaAllKey) {
		return nil
	}
	minutes, _ := strconv.Atoi(advancedSetting(ctx, repo, temporaryMediaMinutesKey, "20"))
	if minutes < 1 {
		minutes = 20
	}
	if e := repo.Schedule(ctx, "delete_message", int64(msg.ID), c.Sender().ID, time.Now().Add(time.Duration(minutes)*time.Minute).Unix()); e != nil {
		h.log.Warn("schedule temporary media deletion", "group_id", c.Chat().ID, "message_id", msg.ID, "error", e)
	}
	return nil
}

var _ = sql.ErrNoRows

func advancedWelcomeIntroMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	welcome := m.Data(msgCentralized28467937A324B0EE, "ga:welcome:normal", "")
	welcome.Style = tele.ButtonStylePrimary
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:advanced:welcome:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(welcome), m.Row(back))
	return m
}

func (h *Handler) showAdvancedWelcomeIntro(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	body := msgCentralizedC909F794ACCB8A85
	return c.Edit(body, &tele.SendOptions{ReplyMarkup: advancedWelcomeIntroMarkup()})
}

func (h *Handler) showWelcomeSettingsEntry(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	enabled, err := groupGreetingEnabled(ctx, NewModerationRepository(db), "welcome_enabled")
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if enabled {
		return h.showNormalWelcomePanel(c)
	}
	return h.showAdvancedWelcomeIntro(c)
}

func normalWelcomeMarkup(enabled, hasMedia, autoDeleteEnabled bool, autoDeleteSeconds int) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	welcome := m.Data(msgCentralized8D6A5CDFB3DFB8CF, "ga:welcome:toggle", "")
	welcome.Style = tele.ButtonStyleSuccess

	editLabel := msgCentralized63DC64644D84D0B9
	editStyle := tele.ButtonStylePrimary
	if hasMedia {
		editLabel = msgCentralizedE0E133DFB0425844
		editStyle = tele.ButtonStyleSuccess
	}
	editMessage := m.Data(editLabel, "ga:welcome:media:open", "")
	editMessage.Style = editStyle
	preview := m.Data(msgCentralized3E1F5DA931E63A09, "ga:welcome:preview", "")
	preview.Style = tele.ButtonStylePrimary

	autoDeleteLabel := msgCentralized3C34F5770785B1E8
	autoDeleteStyle := tele.ButtonStylePrimary
	if autoDeleteEnabled {
		autoDeleteLabel = msgCentralized5E4C61E2F50B711A
		autoDeleteStyle = tele.ButtonStyleSuccess
	}
	autoDelete := m.Data(autoDeleteLabel, "ga:welcome:auto-delete:toggle", "")
	autoDelete.Style = autoDeleteStyle
	back := m.Data(msgCentralizedBDFA6B8520918C8E, "ga:welcome:intro:back", "")
	back.Style = tele.ButtonStyleDanger

	if autoDeleteEnabled {
		timeButton := m.Data(msgCentralized128C2B0B4D75F7DC+formatWelcomeAutoDeleteDuration(autoDeleteSeconds), "ga:welcome:auto-delete:noop", "")
		timeButton.Style = tele.ButtonStylePrimary
		minusMinute := m.Data("❮❮", "ga:welcome:auto-delete:time:-60", "")
		minusSecond := m.Data("❮", "ga:welcome:auto-delete:time:-1", "")
		plusSecond := m.Data("❯", "ga:welcome:auto-delete:time:1", "")
		plusMinute := m.Data("❯❯", "ga:welcome:auto-delete:time:60", "")

		m.Inline(m.Row(welcome), m.Row(editMessage), m.Row(preview), m.Row(autoDelete), m.Row(timeButton), m.Row(minusMinute, minusSecond, plusSecond, plusMinute), m.Row(back))
	} else {
		m.Inline(m.Row(welcome), m.Row(editMessage), m.Row(preview), m.Row(autoDelete), m.Row(back))
	}
	return m
}

func (h *Handler) sendNormalWelcomePanel(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Send(msgCentralized305A5A79097C6155)
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Send(msgCentralized5630B5D06605E10C)
	}
	repo := NewModerationRepository(db)
	enabled, err := groupGreetingEnabled(ctx, repo, "welcome_enabled")
	if err != nil {
		return c.Send(msgGreetingSettingsFailed)
	}
	_, fileID := readWelcomeMedia(ctx, repo)
	body := msgCentralized3E712A0A762CA63C + defaultWelcomeCaption
	if fileID != "" {
		body += msgCentralized0C1FE31BADA7E6A6
	}
	return c.Send(panelWidthTextWithWidth(body, 52), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: normalWelcomeMarkup(enabled, fileID != "", advancedSettingOn(ctx, repo, welcomeAutoDeleteEnabledKey), welcomeAutoDeleteSeconds(ctx, repo))})
}

func (h *Handler) showNormalWelcomePanel(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	enabled, err := groupGreetingEnabled(ctx, NewModerationRepository(db), "welcome_enabled")
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	_, fileID := readWelcomeMedia(ctx, NewModerationRepository(db))
	body := msgCentralized3E712A0A762CA63C + defaultWelcomeCaption
	if fileID != "" {
		body += msgCentralized0C1FE31BADA7E6A6
	}
	return c.Edit(panelWidthTextWithWidth(body, 52), &tele.SendOptions{
		ParseMode:   tele.ModeHTML,
		ReplyMarkup: normalWelcomeMarkup(enabled, fileID != "", advancedSettingOn(ctx, NewModerationRepository(db), welcomeAutoDeleteEnabledKey), welcomeAutoDeleteSeconds(ctx, NewModerationRepository(db))),
	})
}

func (h *Handler) enableNormalWelcome(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	if err := NewModerationRepository(db).setGroupSetting(ctx, "welcome_enabled", "on"); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showNormalWelcomePanel(c)
}

func (h *Handler) disableNormalWelcome(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized305A5A79097C6155})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgCentralized5630B5D06605E10C})
	}
	if err := NewModerationRepository(db).setGroupSetting(ctx, "welcome_enabled", "off"); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.showAdvancedWelcomeIntro(c)
}
