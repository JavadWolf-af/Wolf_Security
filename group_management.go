package main

import (
	"bytes"
	"context"
	"database/sql"
	_ "embed"
	"errors"
	"fmt"
	"html"
	"math"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	tele "gopkg.in/telebot.v4"
)

func (h *Handler) groupDashboard(ctx context.Context, o Owner) string {
	username := msgCreatorDashboard02
	if o.Username != "" {
		username = "@" + o.Username
	}
	name := strings.TrimSpace(o.FirstName + " " + o.LastName)
	if name == "" {
		name = msgCreatorDashboard01
	}
	var admins, special, members int64
	db, err := h.groups.Open(ctx, o.GroupChatID)
	if err == nil {
		_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM admins`).Scan(&admins)
		_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM special_members`).Scan(&special)
		_ = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM members`).Scan(&members)
	} else {
		h.log.Error("open group database for dashboard", "group_id", o.GroupChatID, "error", err)
	}
	if n, err := h.bot.Len(&tele.Chat{ID: o.GroupChatID}); err == nil {
		members = int64(n)
	}
	return panelWidthText(fmt.Sprintf(msgGroupDashboard01,

		o.TelegramID, html.EscapeString(name), html.EscapeString(username), html.EscapeString(o.GroupTitle), o.GroupChatID, admins, special, members))
}

type ownerActionFlow struct {
	GroupID      int64
	Action       string
	Step         string
	PreviousStep string
	Section      string
	Target       Member
}

func (h *Handler) setOwnerAction(userID int64, flow ownerActionFlow) {
	h.ownerActionMu.Lock()
	defer h.ownerActionMu.Unlock()
	h.ownerActions[userID] = flow
}

func (h *Handler) ownerActionFor(userID int64) (ownerActionFlow, bool) {
	h.ownerActionMu.Lock()
	defer h.ownerActionMu.Unlock()
	flow, ok := h.ownerActions[userID]
	return flow, ok
}

func (h *Handler) clearOwnerAction(userID int64) {
	h.ownerActionMu.Lock()
	delete(h.ownerActions, userID)
	h.ownerActionMu.Unlock()
}

func (h *Handler) handleGroupOwnerButton(c tele.Context, text string) (bool, error) {
	userID := c.Sender().ID
	switch text {
	case OwnerGroup, OwnerAdmins, OwnerSpecial, OwnerMembers, OwnerBackToPanel,
		OwnerAdminAdd, OwnerAdminList, OwnerAdminRemove,
		OwnerSpecialAdd, OwnerSpecialTimed, OwnerSpecialList, OwnerSpecialRemove,
		OwnerBan, OwnerBanTimed, OwnerMute, OwnerMuteTimed, OwnerWarn,
		OwnerWelcomeSettings, OwnerGoodbyeSettings, OwnerGroupSettingsBack,
		OwnerWelcomeText, OwnerWelcomePhoto, OwnerWelcomeToggle, OwnerWelcomePreview,
		OwnerWelcomeDefaultText, OwnerWelcomeDefaultPhoto, OwnerWelcomePhotoToggle,
		OwnerGoodbyeText, OwnerGoodbyePhoto, OwnerGoodbyeToggle, OwnerGoodbyePreview,
		OwnerGoodbyeDefaultText, OwnerGoodbyeDefaultPhoto:
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		o, err := h.owners.FindByTelegramID(ctx, userID)
		if err != nil || !o.Active {
			h.clearOwnerAction(userID)
			return true, c.Send(msgHandleGroupOwnerButton01, &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
		}
		if err := h.verifyGroupBotRights(o.GroupChatID); err != nil {
			return true, c.Send(msgHandleGroupOwnerButton02)
		}
		if err := h.groups.Provision(ctx, o.GroupChatID); err != nil {
			return true, c.Send(msgHandleGroupOwnerButton03)
		}
		switch text {
		case OwnerBackToPanel:
			h.clearOwnerAction(userID)
			return true, c.Send(h.groupDashboard(ctx, o), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: GroupOwnerPanel()})
		case OwnerGroup:
			h.clearOwnerAction(userID)
			return true, h.sendGroupManagementMenu(c, ctx, o)
		case OwnerGroupSettingsBack:
			h.clearOwnerAction(userID)
			return true, h.sendGroupManagementMenu(c, ctx, o)
		case OwnerWelcomeSettings:
			h.clearOwnerAction(userID)
			return true, h.sendWelcomeIntro(c, o.GroupChatID)
		case OwnerGoodbyeSettings:
			h.clearOwnerAction(userID)
			return true, h.sendGreetingSettings(c, o.GroupChatID, "goodbye")
		case OwnerWelcomeToggle, "خوش آمدگویی ❌", "خوش آمدگویی ✅":
			return true, h.toggleGreeting(c, o.GroupChatID, "welcome")
		case OwnerWelcomePhotoToggle:
			return true, h.toggleGreetingPhoto(c, o.GroupChatID, "welcome")
		case OwnerGoodbyeToggle:
			return true, h.toggleGreeting(c, o.GroupChatID, "goodbye")
		case OwnerWelcomeText:
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "group_welcome_text", Step: "text", Section: "welcome"})
			return true, c.Send(msgGreetingTextPrompt, &tele.SendOptions{ReplyMarkup: GreetingFlowKeyboard()})
		case OwnerGoodbyeText:
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "group_goodbye_text", Step: "text", Section: "goodbye"})
			return true, c.Send(msgGreetingTextPrompt, &tele.SendOptions{ReplyMarkup: GreetingFlowKeyboard()})
		case OwnerWelcomePhoto:
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "group_welcome_photo", Step: "photo", Section: "welcome"})
			return true, c.Send(msgGreetingPhotoPrompt, &tele.SendOptions{ReplyMarkup: GreetingFlowKeyboard()})
		case OwnerGoodbyePhoto:
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "group_goodbye_photo", Step: "photo", Section: "goodbye"})
			return true, c.Send(msgGreetingPhotoPrompt, &tele.SendOptions{ReplyMarkup: GreetingFlowKeyboard()})
		case OwnerWelcomeDefaultText:
			return true, h.resetGreetingSetting(c, o.GroupChatID, "welcome", "text")
		case OwnerWelcomeDefaultPhoto:
			return true, h.resetGreetingSetting(c, o.GroupChatID, "welcome", "photo")
		case OwnerGoodbyeDefaultText:
			return true, h.resetGreetingSetting(c, o.GroupChatID, "goodbye", "text")
		case OwnerGoodbyeDefaultPhoto:
			return true, h.resetGreetingSetting(c, o.GroupChatID, "goodbye", "photo")
		case OwnerWelcomePreview:
			return true, h.sendGreetingPreview(c, o, "welcome")
		case OwnerGoodbyePreview:
			return true, h.sendGreetingPreview(c, o, "goodbye")
		case OwnerAdmins:
			h.clearOwnerAction(userID)
			if err := h.sendOwnerSectionGuide(c, "admins"); err != nil {
				return true, err
			}
			return true, c.Send(msgHandleGroupOwnerButton05, &tele.SendOptions{ReplyMarkup: OwnerAdminsMenu()})
		case OwnerSpecial:
			h.clearOwnerAction(userID)
			if err := h.sendOwnerSectionGuide(c, "special"); err != nil {
				return true, err
			}
			return true, c.Send(msgHandleGroupOwnerButton06, &tele.SendOptions{ReplyMarkup: OwnerSpecialMenu()})
		case OwnerMembers:
			h.clearOwnerAction(userID)
			if err := h.sendOwnerSectionGuide(c, "members"); err != nil {
				return true, err
			}
			return true, c.Send(msgHandleGroupOwnerButton07, &tele.SendOptions{ReplyMarkup: OwnerMembersMenu()})
		case OwnerAdminList:
			if err := h.sendOwnerActionGuide(c, "list_admin"); err != nil {
				return true, err
			}
			return true, h.sendOwnerModerationList(c, o.GroupChatID, "admins")
		case OwnerSpecialList:
			if err := h.sendOwnerActionGuide(c, "list_special"); err != nil {
				return true, err
			}
			return true, h.sendOwnerModerationList(c, o.GroupChatID, "special")
		case OwnerAdminAdd:
			if err := h.sendOwnerActionGuide(c, "add_admin"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "add_admin", Step: "target", Section: "admins"})
			return true, c.Send(ownerActionPrompt("add_admin", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case OwnerAdminRemove:
			if err := h.sendOwnerActionGuide(c, "remove_admin"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "remove_admin", Step: "target", Section: "admins"})
			return true, c.Send(ownerActionPrompt("remove_admin", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case OwnerSpecialAdd:
			if err := h.sendOwnerActionGuide(c, "add_special"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "add_special", Step: "target", Section: "special"})
			return true, c.Send(ownerActionPrompt("add_special", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case OwnerSpecialTimed:
			if err := h.sendOwnerActionGuide(c, "add_special_timed"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "add_special_timed", Step: "target", Section: "special"})
			return true, c.Send(ownerActionPrompt("add_special_timed", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case OwnerSpecialRemove:
			if err := h.sendOwnerActionGuide(c, "remove_special"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "remove_special", Step: "target", Section: "special"})
			return true, c.Send(ownerActionPrompt("remove_special", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case OwnerBan:
			if err := h.sendOwnerActionGuide(c, "ban"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "ban", Step: "target", Section: "members"})
			return true, c.Send(ownerActionPrompt("ban", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case OwnerBanTimed:
			if err := h.sendOwnerActionGuide(c, "ban_timed"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "ban_timed", Step: "target", Section: "members"})
			return true, c.Send(ownerActionPrompt("ban_timed", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case OwnerMute:
			if err := h.sendOwnerActionGuide(c, "mute"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "mute", Step: "target", Section: "members"})
			return true, c.Send(ownerActionPrompt("mute", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case OwnerMuteTimed:
			if err := h.sendOwnerActionGuide(c, "mute_timed"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "mute_timed", Step: "target", Section: "members"})
			return true, c.Send(ownerActionPrompt("mute_timed", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case OwnerWarn:
			if err := h.sendOwnerActionGuide(c, "warn"); err != nil {
				return true, err
			}
			h.setOwnerAction(userID, ownerActionFlow{GroupID: o.GroupChatID, Action: "warn", Step: "target", Section: "members"})
			return true, c.Send(ownerActionPrompt("warn", "target"), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		}
	}

	if text == OwnerBackStep {
		flow, ok := h.ownerActionFor(userID)
		if ok && isGroupGreetingAction(flow.Action) {
			h.clearOwnerAction(userID)
			return true, h.sendGreetingSettings(c, flow.GroupID, flow.Section)
		}
		if !ok {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
			defer cancel()
			o, err := h.owners.FindByTelegramID(ctx, userID)
			if err != nil || !o.Active {
				return true, c.Send(msgHandleGroupOwnerButton08)
			}
			return true, c.Send(h.groupDashboard(ctx, o), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: GroupOwnerPanel()})
		}
		if flow.PreviousStep != "" {
			flow.Step = flow.PreviousStep
			flow.PreviousStep = ""
			h.setOwnerAction(userID, flow)
			return true, c.Send(ownerActionPrompt(flow.Action, flow.Step), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		}
		h.clearOwnerAction(userID)
		return true, h.sendOwnerSection(c, flow.GroupID, flow.Section)
	}
	return false, nil
}

func (h *Handler) sendOwnerSection(c tele.Context, groupID int64, section string) error {
	switch section {
	case "admins", "special", "members":
		if err := h.sendOwnerSectionGuide(c, section); err != nil {
			return err
		}
		switch section {
		case "admins":
			return c.Send(msgHandleGroupOwnerButton05, &tele.SendOptions{ReplyMarkup: OwnerAdminsMenu()})
		case "special":
			return c.Send(msgHandleGroupOwnerButton06, &tele.SendOptions{ReplyMarkup: OwnerSpecialMenu()})
		default:
			return c.Send(msgHandleGroupOwnerButton07, &tele.SendOptions{ReplyMarkup: OwnerMembersMenu()})
		}
	default:
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		o, err := h.owners.FindByTelegramID(ctx, c.Sender().ID)
		if err != nil || !o.Active || o.GroupChatID != groupID {
			return c.Send(msgSendOwnerSection01)
		}
		return h.sendGroupManagementMenu(c, ctx, o)
	}
}

func ownerActionPrompt(action, step string) string {
	if step == "target" {
		switch action {
		case "add_admin":
			return msgOwnerActionPrompt01
		case "remove_admin":
			return msgOwnerActionPrompt02
		case "add_special":
			return msgOwnerActionPrompt03
		case "add_special_timed":
			return msgOwnerActionPrompt04
		case "remove_special":
			return msgOwnerActionPrompt05
		case "ban":
			return msgOwnerActionPrompt06
		case "ban_timed":
			return msgOwnerActionPrompt07
		case "mute":
			return msgOwnerActionPrompt08
		case "mute_timed":
			return msgOwnerActionPrompt09
		case "warn":
			return msgOwnerActionPrompt10
		}
	}
	if step == "duration" {
		if action == "add_special_timed" {
			return msgOwnerActionPrompt11
		}
		return msgOwnerActionPrompt12
	}
	if step == "reason" {
		return msgOwnerActionPrompt13
	}
	return msgOwnerActionPrompt14
}

func (h *Handler) handleOwnerActionInput(c tele.Context, flow ownerActionFlow, input string) error {
	if isGroupGreetingAction(flow.Action) {
		return h.handleGroupGreetingTextInput(c, flow, input)
	}
	userID := c.Sender().ID
	if strings.TrimSpace(input) == "/cancel" || strings.TrimSpace(input) == msgPanelButton07 || strings.TrimSpace(input) == msgPanelButton08 {
		h.clearOwnerAction(userID)
		return c.Send(msgPanelButton09, &tele.SendOptions{ReplyMarkup: GroupOwnerPanel()})
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	registered, err := h.owners.FindByTelegramID(ctx, userID)
	if err != nil || !registered.Active || registered.GroupChatID != flow.GroupID {
		h.clearOwnerAction(userID)
		return c.Send(msgHandleOwnerActionInput01, &tele.SendOptions{ReplyMarkup: &tele.ReplyMarkup{RemoveKeyboard: true}})
	}
	if err := h.verifyGroupBotRights(flow.GroupID); err != nil {
		h.clearOwnerAction(userID)
		return c.Send(msgHandleOwnerActionInput02, &tele.SendOptions{ReplyMarkup: GroupOwnerPanel()})
	}

	db, err := h.groups.Open(ctx, flow.GroupID)
	if err != nil {
		return c.Send(msgHandleOwnerActionInput03)
	}
	repo := NewModerationRepository(db)

	if flow.Step == "target" {
		target, err := h.resolveGroupMember(ctx, repo, flow.GroupID, input)
		if err != nil {
			return c.Send(msgHandleOwnerActionInput04)
		}
		if target.TelegramID == registered.TelegramID || target.TelegramID == h.cfg.SuperOwnerID || (h.bot.Me != nil && target.TelegramID == h.bot.Me.ID) {
			return c.Send(msgHandleOwnerActionInput05)
		}
		if target.TelegramID == userID && (flow.Action == "add_admin" || flow.Action == "add_special" || flow.Action == "add_special_timed" || flow.Action == "ban" || flow.Action == "ban_timed" || flow.Action == "mute" || flow.Action == "mute_timed" || flow.Action == "warn") {
			return c.Send(msgHandleOwnerActionInput06)
		}
		flow.Target = target

		switch flow.Action {
		case "add_admin", "add_special", "add_special_timed", "ban", "ban_timed", "mute", "mute_timed", "warn":
			if err := h.ensureTargetIsGroupMember(flow.GroupID, target.TelegramID); err != nil {
				return c.Send("⛔ " + err.Error())
			}
		}

		switch flow.Action {
		case "add_admin", "add_special", "remove_admin", "remove_special", "ban", "mute":
			return h.completeOwnerAction(c, flow, repo, 0, "")
		case "add_special_timed", "ban_timed", "mute_timed":
			flow.PreviousStep = "target"
			flow.Step = "duration"
			h.setOwnerAction(userID, flow)
			return c.Send(ownerActionPrompt(flow.Action, flow.Step), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		case "warn":
			flow.PreviousStep = "target"
			flow.Step = "reason"
			h.setOwnerAction(userID, flow)
			return c.Send(ownerActionPrompt(flow.Action, flow.Step), &tele.SendOptions{ReplyMarkup: OwnerFlowKeyboard()})
		}
	}

	if flow.Step == "duration" {
		minutes, ok := parsePositiveMinutes(input)
		if !ok {
			return c.Send(msgHandleOwnerActionInput07)
		}
		if _, err := minutesFromNow(minutes); err != nil {
			return c.Send(msgHandleOwnerActionInput08)
		}
		return h.completeOwnerAction(c, flow, repo, minutes, "")
	}
	if flow.Step == "reason" {
		reason := strings.TrimSpace(input)
		if reason == "" {
			return c.Send(msgHandleOwnerActionInput09)
		}
		if reason == msgHandleOwnerActionInput10 {
			reason = msgHandleOwnerActionInput11
		}
		return h.completeOwnerAction(c, flow, repo, 0, reason)
	}
	return c.Send(msgHandleOwnerActionInput12, &tele.SendOptions{ReplyMarkup: GroupOwnerPanel()})
}

func (h *Handler) completeOwnerAction(c tele.Context, flow ownerActionFlow, repo *ModerationRepository, minutes int64, reason string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	actorID := c.Sender().ID
	registered, err := h.owners.FindByTelegramID(ctx, actorID)
	if err != nil || !registered.Active || registered.GroupChatID != flow.GroupID {
		h.clearOwnerAction(actorID)
		return c.Send(msgCompleteOwnerAction01)
	}
	if flow.Target.TelegramID == registered.TelegramID || flow.Target.TelegramID == h.cfg.SuperOwnerID || (h.bot.Me != nil && flow.Target.TelegramID == h.bot.Me.ID) {
		return c.Send(msgHandleOwnerActionInput05)
	}

	role := "owner-dm"
	target := flow.Target
	switch flow.Action {
	case "add_admin":
		err := repo.AddAdmin(ctx, target)
		if err != nil {
			return c.Send(msgCompleteOwnerAction02 + err.Error())
		}
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "add_admin", TargetID: target.TelegramID, Username: target.Username, Details: "added via private panel"})
		return h.finishOwnerAction(c, "✅ "+html.EscapeString(memberDisplay(target))+msgCompleteOwnerAction03)
	case "remove_admin":
		if err := repo.RemoveAdmin(ctx, target.TelegramID); err != nil {
			return c.Send(msgCompleteOwnerAction04)
		}
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "remove_admin", TargetID: target.TelegramID, Username: target.Username, Details: "removed via private panel"})
		return h.finishOwnerAction(c, msgCompleteOwnerAction05+html.EscapeString(memberDisplay(target))+msgCompleteOwnerAction06)
	case "add_special", "add_special_timed":
		var expires *int64
		if minutes > 0 {
			unix, err := minutesFromNow(minutes)
			if err != nil {
				return c.Send(msgCompleteOwnerAction07)
			}
			expires = &unix
		}
		if err := repo.AddSpecial(ctx, target, expires); err != nil {
			return c.Send(msgCompleteOwnerAction08)
		}
		detail := msgCompleteOwnerAction09
		if expires != nil {
			detail = formatJalaliDateTime(*expires)
		}
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "add_special", TargetID: target.TelegramID, Username: target.Username, Details: detail})
		return h.finishOwnerAction(c, fmt.Sprintf(msgCompleteOwnerAction10, html.EscapeString(memberDisplay(target)), html.EscapeString(detail)))
	case "remove_special":
		if err := repo.RemoveSpecial(ctx, target.TelegramID); err != nil {
			return c.Send(msgCompleteOwnerAction11)
		}
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "remove_special", TargetID: target.TelegramID, Username: target.Username, Details: "removed via private panel"})
		return h.finishOwnerAction(c, msgCompleteOwnerAction12+html.EscapeString(memberDisplay(target))+msgCompleteOwnerAction06)
	case "ban", "ban_timed":
		notice, actionErr := h.applyBan(ctx, flow.GroupID, repo, actorID, role, target, minutes)
		if actionErr != nil {
			return c.Send(msgCompleteOwnerAction13 + html.EscapeString(actionErr.Error()))
		}
		if _, sendErr := h.bot.Send(&tele.Chat{ID: flow.GroupID}, notice, &tele.SendOptions{ParseMode: tele.ModeHTML}); sendErr != nil {
			return h.finishOwnerAction(c, msgCompleteOwnerAction14)
		}
		return h.finishOwnerAction(c, msgCompleteOwnerAction15+notice)
	case "mute", "mute_timed":
		notice, actionErr := h.applyMute(ctx, flow.GroupID, repo, actorID, role, target, minutes)
		if actionErr != nil {
			return c.Send(msgCompleteOwnerAction16 + html.EscapeString(actionErr.Error()))
		}
		if _, sendErr := h.bot.Send(&tele.Chat{ID: flow.GroupID}, notice, &tele.SendOptions{ParseMode: tele.ModeHTML}); sendErr != nil {
			return h.finishOwnerAction(c, msgCompleteOwnerAction17)
		}
		return h.finishOwnerAction(c, msgCompleteOwnerAction18+notice)
	case "warn":
		if err := h.ensureTargetIsGroupMember(flow.GroupID, target.TelegramID); err != nil {
			return c.Send("⛔ " + err.Error())
		}
		count, err := repo.AddWarning(ctx, target, actorID, reason)
		if err != nil {
			return c.Send(msgCompleteOwnerAction19)
		}
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "warning", TargetID: target.TelegramID, Username: target.Username, Details: reason})
		_, _ = h.bot.Send(&tele.Chat{ID: flow.GroupID}, fmt.Sprintf(msgCompleteOwnerAction20, html.EscapeString(memberDisplay(target)), html.EscapeString(reason), count), &tele.SendOptions{ParseMode: tele.ModeHTML})
		return h.finishOwnerAction(c, msgCompleteOwnerAction21)
	}
	return c.Send(msgCompleteOwnerAction22)
}

func (h *Handler) finishOwnerAction(c tele.Context, message string) error {
	h.clearOwnerAction(c.Sender().ID)
	return c.Send(message, &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: GroupOwnerPanel()})
}

func (h *Handler) resolveGroupMember(ctx context.Context, repo *ModerationRepository, groupID int64, input string) (Member, error) {
	input = strings.TrimSpace(input)
	if id, ok := parsePositiveMinutes(input); ok {
		member := Member{TelegramID: id}
		if known, e := repo.FindMemberByID(ctx, id); e == nil {
			member = known
		}
		return member, nil
	}
	username := strings.TrimPrefix(input, "@")
	if !validGroupUsername(username) {
		return Member{}, errors.New("invalid username")
	}
	member, err := h.resolveKnownGroupUsername(ctx, repo, groupID, username)
	if err != nil {
		return Member{}, errors.New(msgResolveGroupMember01)
	}
	return member, nil
}

func (h *Handler) sendOwnerModerationList(c tele.Context, groupID int64, kind string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return c.Send(msgHandleOwnerActionInput03)
	}
	repo := NewModerationRepository(db)
	if kind == "admins" {
		list, err := repo.ListAdmins(ctx, 50)
		if err != nil {
			return c.Send(msgSendOwnerModerationList01)
		}
		return c.Send(formatModerationMembers(msgSendOwnerModerationList02, list), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: OwnerAdminsMenu()})
	}
	list, err := repo.ListSpecial(ctx, 50)
	if err != nil {
		return c.Send(msgSendOwnerModerationList03)
	}
	return c.Send(formatModerationMembers(msgSendOwnerModerationList04, list), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: OwnerSpecialMenu()})
}

type copyCommand struct {
	label string
	value string
}

func guideCommandLines(commands []copyCommand) []string {
	lines := make([]string, 0, len(commands))
	for _, command := range commands {
		label := strings.TrimSpace(strings.TrimPrefix(command.label, "📋"))
		lines = append(lines, "• <b>"+htmlEscape(label)+"</b>\n<code>"+htmlEscape(command.value)+"</code>")
	}
	return lines
}

func buildCommandGuideMessage(title, description string, commands []copyCommand) string {
	var b strings.Builder
	b.WriteString(title)
	b.WriteString("\n\n")
	b.WriteString(description)
	b.WriteString(msgBuildCommandGuideMessage01)
	b.WriteString(strings.Join(guideCommandLines(commands), "\n"))
	b.WriteString(msgBuildCommandGuideMessage02)
	b.WriteString(msgBuildCommandGuideMessage03)
	b.WriteString(msgBuildCommandGuideMessage04)
	b.WriteString(msgBuildCommandGuideMessage05)
	b.WriteString(msgBuildCommandGuideMessage06)
	b.WriteString(msgBuildCommandGuideMessage07)
	return b.String()
}

func ownerActionGuide(action string) (string, string, []copyCommand, bool) {
	adminCommands := []copyCommand{
		{msgOwnerActionGuide01, msgOwnerActionGuide02},
		{msgOwnerActionGuide03, msgOwnerActionGuide04},
		{msgOwnerActionGuide05, msgOwnerActionGuide06},
		{msgOwnerActionGuide07, msgOwnerActionGuide08},
		{msgOwnerActionGuide09, msgOwnerActionGuide10},
	}
	specialCommands := []copyCommand{
		{msgOwnerActionGuide11, msgOwnerActionGuide12},
		{msgOwnerActionGuide13, msgOwnerActionGuide14},
		{msgOwnerActionGuide15, msgOwnerActionGuide16},
		{msgOwnerActionGuide17, msgOwnerActionGuide18},
		{msgOwnerActionGuide19, msgOwnerActionGuide20},
		{msgOwnerActionGuide21, msgOwnerActionGuide22},
		{msgOwnerActionGuide23, msgOwnerActionGuide24},
	}
	banCommands := []copyCommand{
		{msgOwnerActionGuide25, msgOwnerActionGuide26},
		{msgOwnerActionGuide27, msgOwnerActionGuide28},
		{msgOwnerActionGuide29, msgOwnerActionGuide30},
		{msgOwnerActionGuide31, msgOwnerActionGuide32},
		{msgOwnerActionGuide33, msgOwnerActionGuide34},
		{msgOwnerActionGuide35, msgOwnerActionGuide36},
		{msgOwnerActionGuide37, msgOwnerActionGuide38},
		{msgOwnerActionGuide39, msgOwnerActionGuide40},
		{msgOwnerActionGuide41, msgOwnerActionGuide42},
		{msgOwnerActionGuide43, msgOwnerActionGuide44},
		{msgOwnerActionGuide45, msgOwnerActionGuide46},
		{msgOwnerActionGuide47, msgOwnerActionGuide48},
		{msgOwnerActionGuide49, msgOwnerActionGuide50},
		{msgOwnerActionGuide51, msgOwnerActionGuide52},
		{msgOwnerActionGuide53, msgOwnerActionGuide54},
		{msgOwnerActionGuide55, msgOwnerActionGuide56},
		{msgOwnerActionGuide57, msgOwnerActionGuide58},
		{msgOwnerActionGuide59, msgOwnerActionGuide60},
		{msgOwnerActionGuide61, msgOwnerActionGuide62},
	}
	muteCommands := []copyCommand{
		{msgOwnerActionGuide63, msgOwnerActionGuide64},
		{msgOwnerActionGuide65, msgOwnerActionGuide66},
		{msgOwnerActionGuide67, msgOwnerActionGuide68},
		{msgOwnerActionGuide69, msgOwnerActionGuide70},
		{msgOwnerActionGuide71, msgOwnerActionGuide72},
		{msgOwnerActionGuide73, msgOwnerActionGuide74},
		{msgOwnerActionGuide75, msgOwnerActionGuide76},
	}
	warningCommands := []copyCommand{
		{msgOwnerActionGuide77, msgOwnerActionGuide78},
		{msgOwnerActionGuide79, msgOwnerActionGuide80},
		{msgOwnerActionGuide81, msgOwnerActionGuide82},
		{msgOwnerActionGuide83, msgOwnerActionGuide84},
		{msgOwnerActionGuide85, msgOwnerActionGuide86},
	}

	switch action {
	case "add_admin":
		return msgOwnerActionGuide87, msgOwnerActionGuide88, adminCommands, true
	case "remove_admin":
		return msgOwnerActionGuide89, msgOwnerActionGuide90, adminCommands, true
	case "list_admin":
		return msgOwnerActionGuide91, msgOwnerActionGuide92, adminCommands, true
	case "add_special":
		return msgOwnerActionGuide93, msgOwnerActionGuide94, specialCommands, true
	case "add_special_timed":
		return msgOwnerActionGuide95, msgOwnerActionGuide96, specialCommands, true
	case "remove_special":
		return msgOwnerActionGuide97, msgOwnerActionGuide98, specialCommands, true
	case "list_special":
		return msgOwnerActionGuide99, msgOwnerActionGuide100, specialCommands, true
	case "ban":
		return msgOwnerActionGuide101, msgOwnerActionGuide102, banCommands, true
	case "ban_timed":
		return msgOwnerActionGuide103, msgOwnerActionGuide104, banCommands, true
	case "unban":
		return msgOwnerActionGuide105, msgOwnerActionGuide106, banCommands, true
	case "mute":
		return msgOwnerActionGuide107, msgOwnerActionGuide108, muteCommands, true
	case "mute_timed":
		return msgOwnerActionGuide109, msgOwnerActionGuide110, muteCommands, true
	case "unmute":
		return msgOwnerActionGuide111, msgOwnerActionGuide112, muteCommands, true
	case "warn":
		return msgOwnerActionGuide113, msgOwnerActionGuide114, warningCommands, true
	case "clear_warnings":
		return msgOwnerActionGuide115, msgOwnerActionGuide116, warningCommands, true
	default:
		return "", "", nil, false
	}
}

func (h *Handler) sendOwnerActionGuide(c tele.Context, action string) error {
	title, description, commands, ok := ownerActionGuide(action)
	if !ok {
		return fmt.Errorf("unknown owner action guide %q", action)
	}
	body := buildCommandGuideMessage(title, description, commands)
	return c.Send(body, &tele.SendOptions{ParseMode: tele.ModeHTML})
}

func htmlEscape(value string) string {
	value = strings.ReplaceAll(value, "&", "&amp;")
	value = strings.ReplaceAll(value, "<", "&lt;")
	value = strings.ReplaceAll(value, ">", "&gt;")
	return value
}

func groupCommandGuide() []copyCommand {
	return []copyCommand{
		{msgGroupCommandGuide01, msgOwnerActionGuide02},
		{msgGroupCommandGuide02, msgOwnerActionGuide04},
		{msgOwnerActionGuide09, msgOwnerActionGuide10},
		{msgGroupCommandGuide03, msgOwnerActionGuide06},
		{msgGroupCommandGuide04, msgOwnerActionGuide08},
		{msgGroupCommandGuide05, msgOwnerActionGuide12},
		{msgGroupCommandGuide06, msgOwnerActionGuide14},
		{msgGroupCommandGuide07, msgOwnerActionGuide16},
		{msgGroupCommandGuide08, msgOwnerActionGuide18},
		{msgOwnerActionGuide23, msgOwnerActionGuide24},
		{msgOwnerActionGuide19, msgOwnerActionGuide20},
		{msgOwnerActionGuide21, msgOwnerActionGuide22},
		{msgOwnerActionGuide25, msgOwnerActionGuide26},
		{msgGroupCommandGuide09, msgOwnerActionGuide54},
		{msgOwnerActionGuide27, msgOwnerActionGuide28},
		{msgGroupCommandGuide10, msgOwnerActionGuide60},
		{msgOwnerActionGuide29, msgOwnerActionGuide30},
		{msgOwnerActionGuide31, msgOwnerActionGuide32},
		{msgOwnerActionGuide33, msgOwnerActionGuide34},
		{msgOwnerActionGuide35, msgOwnerActionGuide36},
		{msgOwnerActionGuide37, msgOwnerActionGuide38},
		{msgOwnerActionGuide39, msgOwnerActionGuide40},
		{msgOwnerActionGuide41, msgOwnerActionGuide42},
		{msgOwnerActionGuide43, msgOwnerActionGuide44},
		{msgOwnerActionGuide45, msgOwnerActionGuide46},
		{msgOwnerActionGuide47, msgOwnerActionGuide48},
		{msgOwnerActionGuide49, msgOwnerActionGuide50},
		{msgOwnerActionGuide51, msgOwnerActionGuide52},
		{msgOwnerActionGuide61, msgOwnerActionGuide62},
		{msgOwnerActionGuide63, msgOwnerActionGuide64},
		{msgGroupCommandGuide11, msgOwnerActionGuide72},
		{msgOwnerActionGuide65, msgOwnerActionGuide66},
		{msgGroupCommandGuide12, msgOwnerActionGuide74},
		{msgOwnerActionGuide67, msgOwnerActionGuide68},
		{msgOwnerActionGuide69, msgOwnerActionGuide70},
		{msgOwnerActionGuide75, msgOwnerActionGuide76},
		{msgOwnerActionGuide77, msgGroupCommandGuide13},
		{msgOwnerActionGuide79, msgGroupCommandGuide14},
		{msgOwnerActionGuide81, msgOwnerActionGuide82},
		{msgOwnerActionGuide83, msgOwnerActionGuide84},
		{msgOwnerActionGuide85, msgOwnerActionGuide86},
	}
}

func (h *Handler) sendGroupCommandGuide(c tele.Context) error {
	commands := groupCommandGuide()
	description := msgSendGroupCommandGuide01
	body := buildCommandGuideMessage(msgSendGroupCommandGuide02, description, commands)
	return h.replyGroup(c, body)
}

func ownerSectionGuideData(section string) (string, string, []copyCommand, bool) {
	switch section {
	case "admins":
		return msgOwnerSectionGuideData01, msgOwnerSectionGuideData02, []copyCommand{
			{msgOwnerSectionGuideData03, msgOwnerActionGuide02},
			{msgOwnerSectionGuideData04, msgOwnerActionGuide04},
			{msgOwnerActionGuide09, msgOwnerActionGuide10},
			{msgGroupCommandGuide03, msgOwnerActionGuide06},
			{msgGroupCommandGuide04, msgOwnerActionGuide08},
		}, true
	case "special":
		return msgOwnerSectionGuideData05, msgOwnerSectionGuideData06, []copyCommand{
			{msgOwnerSectionGuideData07, msgOwnerActionGuide12},
			{msgOwnerActionGuide13, msgOwnerActionGuide14},
			{msgOwnerSectionGuideData08, msgOwnerActionGuide16},
			{msgOwnerSectionGuideData09, msgOwnerActionGuide18},
			{msgOwnerSectionGuideData10, msgOwnerActionGuide24},
			{msgOwnerSectionGuideData11, msgOwnerActionGuide20},
			{msgOwnerActionGuide21, msgOwnerActionGuide22},
		}, true
	case "members":
		return msgOwnerSectionGuideData12, msgOwnerSectionGuideData13, groupCommandGuide(), true
	default:
		return "", "", nil, false
	}
}

func (h *Handler) sendOwnerSectionGuide(c tele.Context, section string) error {
	title, description, commands, ok := ownerSectionGuideData(section)
	if !ok {
		return fmt.Errorf("unknown owner section guide %q", section)
	}
	body := buildCommandGuideMessage(title, description, commands)
	return c.Send(body, &tele.SendOptions{ParseMode: tele.ModeHTML})
}

const ownerGroupHelpText = msgGlobal11

const ownerAdminsHelpText = msgGlobal12

const ownerSpecialHelpText = msgGlobal13

const ownerMembersHelpText = msgGlobal14

func isGroupChat(chat *tele.Chat) bool {
	return chat != nil && (chat.Type == tele.ChatGroup || chat.Type == tele.ChatSuperGroup)
}

func (h *Handler) handleEditedGroupMessage(c tele.Context) error {
	if blocked, err := h.handleGroupIdentityVerification(c); blocked || err != nil { return err }
	// Telegram delivers edits through OnEdited, not OnText/OnMedia.
	// Enforce the edit-specific lock before caching the sender.
	if blocked, err := h.enforceGroupContentLock(c); blocked || err != nil {
		return err
	}
	return h.cacheGroupSender(c)
}

func (h *Handler) cacheGroupSender(c tele.Context) error {
	if blocked, err := h.handleGroupIdentityVerification(c); blocked || err != nil { return err }
	if blocked, err := h.enforceForceAdd(c, true); blocked || err != nil { return err }
	if blocked, err := h.enforceGroupContentLock(c); blocked || err != nil {
		return err
	}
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
	return NewModerationRepository(db).UpsertMember(ctx, Member{
		TelegramID: u.ID,
		Username:   u.Username,
		Name:       strings.TrimSpace(u.FirstName + " " + u.LastName),
	})
}

func (h *Handler) handleGroupMembershipEvent(c tele.Context) error {
	msg := c.Message()
	if msg == nil || !isGroupChat(c.Chat()) {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := h.owners.FindByGroupChatID(ctx, c.Chat().ID); err != nil && !h.groups.IsProvisioned(c.Chat().ID) {
		return nil
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		h.log.Warn("open group database for membership event", "group_id", c.Chat().ID, "error", err)
		return nil
	}
	repo := NewModerationRepository(db)
	if msg.UserLeft != nil && !msg.UserLeft.IsBot {
		if ensureErr := ensureIdentityGroupTables(ctx, db); ensureErr == nil {
			var promptID int64
			_ = db.QueryRowContext(ctx, `SELECT prompt_message_id FROM identity_verification_sessions WHERE user_id=?`, msg.UserLeft.ID).Scan(&promptID)
			_, _ = db.ExecContext(ctx, `DELETE FROM identity_verification_sessions WHERE user_id=?`, msg.UserLeft.ID)
			_, _ = db.ExecContext(ctx, `DELETE FROM identity_verified_members WHERE user_id=?`, msg.UserLeft.ID)
			if promptID > 0 { _ = h.bot.Delete(&tele.Message{ID:int(promptID), Chat:c.Chat()}) }
		}
	}
	cache := func(u *tele.User) {
		if u == nil || u.IsBot {
			return
		}
		if err := repo.UpsertMember(ctx, Member{TelegramID: u.ID, Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName)}); err != nil {
			h.log.Warn("cache group membership event", "group_id", c.Chat().ID, "user_id", u.ID, "error", err)
		}
	}
	cache(msg.Sender)
	seen := make(map[int64]struct{})
	joined := make([]*tele.User, 0, len(msg.UsersJoined)+1)
	addJoined := func(u *tele.User) {
		if u == nil || u.IsBot {
			return
		}
		if _, ok := seen[u.ID]; ok {
			return
		}
		seen[u.ID] = struct{}{}
		joined = append(joined, u)
	}
	addJoined(msg.UserJoined)
	for i := range msg.UsersJoined {
		addJoined(&msg.UsersJoined[i])
	}
	for _, u := range joined {
		cache(u)
		if err := h.sendGroupGreeting(c.Chat(), repo, "welcome", u); err != nil {
			h.log.Warn("send group welcome message", "group_id", c.Chat().ID, "user_id", u.ID, "error", err)
		}
	}
	if msg.UserLeft != nil {
		cache(msg.UserLeft)
		if !msg.UserLeft.IsBot {
			if err := h.sendGroupGreeting(c.Chat(), repo, "goodbye", msg.UserLeft); err != nil {
				h.log.Warn("send group goodbye message", "group_id", c.Chat().ID, "user_id", msg.UserLeft.ID, "error", err)
			}
		}
	}
	return nil
}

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

var errPrivateInviteNeedsChatID = errors.New("private invite links cannot be resolved to a chat ID by the Telegram Bot API")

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

func (h *Handler) resolveKnownGroupUsername(
	ctx context.Context,
	repo *ModerationRepository,
	groupID int64,
	username string,
) (Member, error) {
	username = strings.TrimPrefix(strings.TrimSpace(username), "@")
	if username == "" {
		return Member{}, ErrMemberNotFound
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
			member := Member{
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
			member := Member{
				TelegramID: user.TelegramID,
				Username:   user.Username,
				Name:       strings.TrimSpace(user.FirstName + " " + user.LastName),
			}
			_ = repo.UpsertMember(ctx, member)
			return member, nil
		}
	}

	return Member{}, ErrMemberNotFound
}

func (h *Handler) handleGroupText(c tele.Context) error {
	msg := c.Message()
	if msg == nil || c.Chat() == nil || c.Sender() == nil || c.Sender().IsBot {
		return nil
	}
	if blocked, err := h.enforceForceAdd(c, false); blocked || err != nil { return err }
	if flow, ok := h.ownerActionFor(c.Sender().ID); ok && flow.GroupID == c.Chat().ID {
		switch flow.Action {
		case "filter_words":
			return h.handleFilterWordInput(c, flow, msg.Text)
		case "filter_remove":
			return h.handleFilterWordRemoveInput(c, flow, msg.Text)
		case "exempt_members":
			return h.handleExemptMemberInput(c, flow, msg.Text)
		case "group_mandatory_destination", "group_mandatory_text":
			return h.handleGroupMandatoryInput(c, flow, msg.Text)
		}
	}
	if strings.TrimSpace(msg.Text) == "پنل" || strings.TrimSpace(msg.Text) == "/panel" {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		if err := h.authorizeGroupPanel(ctx, c.Chat().ID, c.Sender().ID); err != nil {
			return h.replyGroup(c, "⚠️ این پنل مال شما نیست و شما نمی‌توانید آن را مدیریت کنید.")
		}
		return c.Send(panelWidthText("• لطفاً بخش مورد نظر را انتخاب کنید:"), &tele.SendOptions{ReplyMarkup: groupPanelInline()})
	}

	// Parse first so ordinary chat messages never create group databases.
	command, args, isCommand := parseGroupModerationCommand(msg.Text)
	if !isCommand {
		blocked, lockErr := h.enforceGroupContentLock(c)
		if blocked || lockErr != nil {
			return lockErr
		}
		return nil
	}
	// Remove the moderator's command together with the bot response after 30s.
	// Telegram requires the bot to have can_delete_messages in this group.
	h.scheduleGroupMessageDeletion(msg, 30*time.Second)

	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	sender := c.Sender()
	isCreator := isSuperOwnerID(sender.ID, h.cfg.SuperOwnerID)

	registered, lookupErr := h.owners.FindByGroupChatID(ctx, c.Chat().ID)
	groupNeedsProvision := false
	if errors.Is(lookupErr, sql.ErrNoRows) {
		// The super owner is intentionally allowed to operate in ANY group
		// where the bot is present, even when that group has no registered
		if !isCreator {
			return nil
		}
		groupNeedsProvision = true
		registered = Owner{GroupChatID: c.Chat().ID, Active: true}
	} else if lookupErr != nil {
		h.log.Error("lookup group owner before moderation command", "group_id", c.Chat().ID, "error", lookupErr)
		if isCreator {
			return h.replyGroup(c, msgGroupLookupFailed+html.EscapeString(lookupErr.Error()))
		}
		return nil
	}

	// The super owner can use the bot in every group, registered or not.
	// Provision is idempotent and also repairs a missing database behind an
	// old storage directory. For other users, initialize only missing storage.
	if isCreator || groupNeedsProvision || !h.groups.IsProvisioned(c.Chat().ID) {
		if err := h.groups.Provision(ctx, c.Chat().ID); err != nil {
			h.log.Error("ensure group moderation storage", "group_id", c.Chat().ID, "error", err)
			if isCreator {
				return h.replyGroup(c, msgGroupProvisionFailed+html.EscapeString(err.Error()))
			}
			return nil
		}
	}

	if !isCreator {
		if maintenance, e := h.owners.Setting(ctx, "maintenance_mode"); e == nil && strings.EqualFold(maintenance, "on") {
			return nil
		}
	}

	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		h.log.Error("open group moderation database", "group_id", c.Chat().ID, "error", err)
		if isCreator {
			return h.replyGroup(c, msgGroupDatabaseFailed+html.EscapeString(err.Error()))
		}
		return nil
	}
	repo := NewModerationRepository(db)
	_ = repo.UpsertMember(ctx, Member{
		TelegramID: sender.ID,
		Username:   sender.Username,
		Name:       strings.TrimSpace(sender.FirstName + " " + sender.LastName),
	})
	if command == msgHandleGroupText01 || command == msgHandleGroupText02 {
		return h.sendGroupCommandGuide(c)
	}
	role, allowed, err := h.groupActorRole(ctx, repo, registered, sender.ID)
	if err != nil {
		return h.replyGroup(c, msgPermissionCheckFailed)
	}
	if !allowed {
		return h.replyGroup(c, msgNoModerationPermission)
	}
	if command == msgOwnerActionGuide10 {
		members, listErr := repo.ListAdmins(ctx, 50)
		if listErr != nil {
			return h.replyGroup(c, msgAdminsListFailed)
		}
		return h.replyGroup(c, formatModerationMembers(msgHandleGroupText03, members))
	}
	if command == msgOwnerActionGuide24 {
		members, listErr := repo.ListSpecial(ctx, 50)
		if listErr != nil {
			return h.replyGroup(c, msgSpecialListFailed)
		}
		return h.replyGroup(c, formatModerationMembers(msgSendOwnerModerationList04, members))
	}

	target, durationMinutes, reason, err := h.parseCommandTarget(ctx, repo, msg, command, args)
	if err != nil {
		return h.replyGroup(c, "⚠️ "+err.Error())
	}
	if target.TelegramID == registered.TelegramID || target.TelegramID == h.cfg.SuperOwnerID || (h.bot.Me != nil && target.TelegramID == h.bot.Me.ID) {
		return h.replyGroup(c, msgProtectedAccount)
	}
	if role == "admin" {
		isTargetAdmin, adminErr := repo.IsAdmin(ctx, target.TelegramID)
		if adminErr != nil {
			return h.replyGroup(c, msgTargetRoleCheckFailed)
		}
		if isTargetAdmin && (command == msgOwnerActionGuide54 || command == msgOwnerActionGuide56 || command == msgHandleGroupText04 || command == msgOwnerActionGuide58 || command == msgOwnerActionGuide62 || command == msgOwnerActionGuide72 || command == msgOwnerActionGuide76 || command == msgHandleGroupText05 || command == msgOwnerActionGuide86) {
			return h.replyGroup(c, msgPeerAdminActionDenied)
		}
	}

	switch command {
	case msgOwnerActionGuide04:
		if err := h.ensureTargetIsGroupMember(c.Chat().ID, target.TelegramID); err != nil {
			return h.replyGroup(c, "⛔ "+err.Error())
		}
		if err := repo.AddAdmin(ctx, target); err != nil {
			return h.replyGroup(c, msgAddAdminFailed+html.EscapeString(err.Error()))
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "add_admin", target, msgHandleGroupText06)
		return h.replyGroup(c, messageAdminAdded(memberDisplay(target), target.TelegramID))
	case msgOwnerActionGuide08:
		if err := repo.RemoveAdmin(ctx, target.TelegramID); err != nil {
			return h.replyGroup(c, msgAdminNotFound)
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "remove_admin", target, msgHandleGroupText07)
		return h.replyGroup(c, messageAdminRemoved(memberDisplay(target)))
	case msgOwnerActionGuide14:
		if err := h.ensureTargetIsGroupMember(c.Chat().ID, target.TelegramID); err != nil {
			return h.replyGroup(c, "⛔ "+err.Error())
		}
		var expires *int64
		if durationMinutes > 0 {
			unix, e := minutesFromNow(durationMinutes)
			if e != nil {
				return h.replyGroup(c, msgSpecialDurationInvalid)
			}
			expires = &unix
		}
		if err := repo.AddSpecial(ctx, target, expires); err != nil {
			return h.replyGroup(c, msgSpecialAddFailed)
		}
		detail := msgCompleteOwnerAction09
		if expires != nil {
			detail = fmt.Sprintf(msgHandleGroupText08, formatJalaliDateTime(*expires))
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "add_special", target, detail)
		return h.replyGroup(c, messageSpecialAdded(memberDisplay(target), detail))
	case msgOwnerActionGuide22:
		if err := repo.RemoveSpecial(ctx, target.TelegramID); err != nil {
			return h.replyGroup(c, msgSpecialNotFound)
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "remove_special", target, msgHandleGroupText09)
		return h.replyGroup(c, messageSpecialRemoved(memberDisplay(target)))
	case msgOwnerActionGuide54, msgOwnerActionGuide56, msgHandleGroupText04, msgOwnerActionGuide58:
		notice, actionErr := h.applyBan(ctx, c.Chat().ID, repo, sender.ID, role, target, durationMinutes)
		if actionErr != nil {
			return h.replyGroup(c, msgBanFailed+html.EscapeString(actionErr.Error()))
		}
		return h.replyGroup(c, notice)
	case msgOwnerActionGuide62:
		notice, actionErr := h.applyUnban(ctx, c.Chat().ID, repo, sender.ID, role, target)
		if actionErr != nil {
			return h.replyGroup(c, msgUnbanFailed+html.EscapeString(actionErr.Error()))
		}
		return h.replyGroup(c, notice)
	case msgOwnerActionGuide76:
		notice, actionErr := h.applyUnmute(ctx, c.Chat().ID, repo, sender.ID, role, target)
		if actionErr != nil {
			return h.replyGroup(c, msgUnmuteFailed+html.EscapeString(actionErr.Error()))
		}
		return h.replyGroup(c, notice)
	case msgOwnerActionGuide86:
		removed, clearErr := repo.ClearWarnings(ctx, target.TelegramID)
		if clearErr != nil {
			return h.replyGroup(c, msgWarningsClearFailed+html.EscapeString(clearErr.Error()))
		}
		if removed == 0 {
			return h.replyGroup(c, msgNoWarnings)
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "clear_warnings", target, fmt.Sprintf("%d warnings removed", removed))
		return h.replyGroup(c, messageWarningsCleared(int64(removed), memberDisplay(target)))
	case msgOwnerActionGuide72:
		notice, actionErr := h.applyMute(ctx, c.Chat().ID, repo, sender.ID, role, target, durationMinutes)
		if actionErr != nil {
			return h.replyGroup(c, msgMuteFailed+html.EscapeString(actionErr.Error()))
		}
		return h.replyGroup(c, notice)
	case msgHandleGroupText05:
		if err := h.ensureTargetIsGroupMember(c.Chat().ID, target.TelegramID); err != nil {
			return h.replyGroup(c, "⛔ "+err.Error())
		}
		if reason == "" {
			reason = msgHandleOwnerActionInput11
		}
		count, e := repo.AddWarning(ctx, target, sender.ID, reason)
		if e != nil {
			return h.replyGroup(c, msgWarningAddFailed)
		}
		h.logGroupAction(ctx, repo, sender.ID, role, "warning", target, reason)
		return h.replyGroup(c, messageWarningAdded(memberDisplay(target), reason, int64(count)))
	}
	return nil
}

func isSuperOwnerID(actorID, superOwnerID int64) bool {
	return actorID > 0 && superOwnerID > 0 && actorID == superOwnerID
}

func mergeUniqueGroupIDs(groups ...[]int64) []int64 {
	seen := make(map[int64]struct{})
	result := make([]int64, 0)
	for _, ids := range groups {
		for _, id := range ids {
			if id == 0 {
				continue
			}
			if _, exists := seen[id]; exists {
				continue
			}
			seen[id] = struct{}{}
			result = append(result, id)
		}
	}
	return result
}

func parseGroupModerationCommand(raw string) (string, []string, bool) {
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) == 0 {
		return "", nil, false
	}
	joined := strings.Join(fields, " ")
	aliases := []struct {
		text      string
		canonical string
	}{
		{msgOwnerActionGuide10, msgOwnerActionGuide10},
		{msgOwnerActionGuide24, msgOwnerActionGuide24},
		{msgParseGroupModerationCommand01, msgOwnerActionGuide62},
		{msgParseGroupModerationCommand02, msgOwnerActionGuide62},
		{msgParseGroupModerationCommand03, msgOwnerActionGuide62},
		{msgParseGroupModerationCommand04, msgOwnerActionGuide62},
		{msgParseGroupModerationCommand05, msgOwnerActionGuide62},
		{msgParseGroupModerationCommand06, msgOwnerActionGuide62},
		{msgOwnerActionGuide62, msgOwnerActionGuide62},
		{msgParseGroupModerationCommand07, msgOwnerActionGuide62},
		{msgOwnerActionGuide76, msgOwnerActionGuide76},
		{msgParseGroupModerationCommand08, msgOwnerActionGuide76},
		{msgParseGroupModerationCommand09, msgOwnerActionGuide86},
		{msgOwnerActionGuide86, msgOwnerActionGuide86},
		{msgOwnerActionGuide04, msgOwnerActionGuide04},
		{msgOwnerActionGuide08, msgOwnerActionGuide08},
		{msgOwnerActionGuide14, msgOwnerActionGuide14},
		{msgOwnerActionGuide22, msgOwnerActionGuide22},
		{msgHandleGroupText05, msgHandleGroupText05},
		{msgHandleGroupText02, msgHandleGroupText02},
		{msgHandleGroupText01, msgHandleGroupText01},
		{msgOwnerActionGuide54, msgOwnerActionGuide54},
		{msgOwnerActionGuide56, msgOwnerActionGuide56},
		{msgHandleGroupText04, msgHandleGroupText04},
		{msgOwnerActionGuide58, msgOwnerActionGuide58},
		{msgOwnerActionGuide72, msgOwnerActionGuide72},
	}
	for _, item := range aliases {
		if joined == item.text {
			return item.canonical, nil, true
		}
		if strings.HasPrefix(joined, item.text+" ") {
			args := strings.Fields(strings.TrimSpace(strings.TrimPrefix(joined, item.text)))
			return item.canonical, args, true
		}
	}
	return "", nil, false
}

func (h *Handler) groupActorRole(ctx context.Context, repo *ModerationRepository, registered Owner, actorID int64) (string, bool, error) {
	// Super-owner authorization is based only on the configured numeric ID.
	// It does not depend on group-owner registration or Telegram administrator role.
	if isSuperOwnerID(actorID, h.cfg.SuperOwnerID) {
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

func (h *Handler) parseCommandTarget(ctx context.Context, repo *ModerationRepository, msg *tele.Message, command string, args []string) (Member, int64, string, error) {
	isDurationCommand := command == msgOwnerActionGuide14 || command == msgOwnerActionGuide54 || command == msgOwnerActionGuide56 || command == msgHandleGroupText04 || command == msgOwnerActionGuide58 || command == msgOwnerActionGuide72
	var target Member
	var minutes int64
	var reason string

	// A reply is always the primary target. Do not fall through to argument
	// parsing merely because the command contains no username/ID: that was the
	// source of the misleading "reply or ID" error for reply-based commands.
	if msg != nil && msg.ReplyTo == nil && h != nil && h.log != nil {
		chatID := int64(0)
		if msg.Chat != nil {
			chatID = msg.Chat.ID
		}
		h.log.Warn("moderation command arrived without Telegram reply_to payload", "message_id", msg.ID, "chat_id", chatID, "command", command)
	}
	if msg != nil && msg.ReplyTo != nil {
		if u := msg.ReplyTo.Sender; u != nil && u.ID > 0 {
			target = Member{TelegramID: u.ID, Username: u.Username, Name: strings.TrimSpace(u.FirstName + " " + u.LastName)}
			if isDurationCommand {
				for _, arg := range args {
					if n, ok := parsePositiveMinutes(arg); ok {
						minutes = n
						break
					}
				}
			}
			if command == msgHandleGroupText05 {
				reason = strings.TrimSpace(strings.Join(args, " "))
			}
			return target, minutes, reason, nil
		}
		// Telegram supplied a reply object but did not include a user sender.
		// This occurs for channel/anonymous senders and truncated reply payloads;
		// never guess a user from the replied-to message ID. Log enough metadata
		// to distinguish this from Telegram omitting reply_to entirely.
		if h != nil && h.log != nil {
			chatID := int64(0)
			if msg.Chat != nil {
				chatID = msg.Chat.ID
			}
			h.log.Warn("moderation reply has no user sender", "message_id", msg.ID, "reply_message_id", msg.ReplyTo.ID, "chat_id", chatID, "command", command)
		}
		return target, 0, "", errors.New(msgParseCommandTarget07)
	}

	work := append([]string(nil), args...)
	if len(work) == 0 {
		return target, 0, "", errors.New(msgParseCommandTarget01)
	}

	// For timed commands without a reply, the supported form is:
	// command <minutes> <target>. With a username, the duration may appear
	// before or after it. With two numeric values, the first is the duration.
	if isDurationCommand && len(work) >= 2 {
		usernameIndex := -1
		for i, token := range work {
			if strings.HasPrefix(token, "@") || (!isNumericToken(token) && validGroupUsername(token)) {
				usernameIndex = i
				break
			}
		}
		if usernameIndex >= 0 {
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
		} else if n, ok := parsePositiveMinutes(work[0]); ok {
			minutes = n
			work = work[1:]
		}
	}

	var targetToken string
	if command == msgHandleGroupText05 {
		// With a reply, every argument is the reason. Without a reply, accept
		// `اخطار <reason> @username` and `اخطار <numeric-id> <reason>`.
		if len(work) == 0 {
			return target, 0, "", errors.New(msgParseCommandTarget02)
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
		if targetIndex < 0 {
			return target, 0, "", errors.New(msgParseCommandTarget03)
		}
		targetToken = work[targetIndex]
		reasonParts := append([]string(nil), work[:targetIndex]...)
		reasonParts = append(reasonParts, work[targetIndex+1:]...)
		reason = strings.TrimSpace(strings.Join(reasonParts, " "))
	} else {
		if len(work) == 0 {
			return target, minutes, "", errors.New(msgParseCommandTarget04)
		}
		targetToken = strings.TrimSpace(work[len(work)-1])
	}

	if strings.HasPrefix(targetToken, "@") || validGroupUsername(targetToken) && !isNumericToken(targetToken) {
		username := strings.TrimPrefix(targetToken, "@")
		m, err := repo.FindMemberByUsername(ctx, username)
		if err != nil {
			known, lookupErr := h.owners.FindBotUserByUsername(ctx, username)
			if lookupErr != nil {
				return target, 0, "", errors.New(msgParseCommandTarget05)
			}
			m = Member{TelegramID: known.TelegramID, Username: known.Username, Name: strings.TrimSpace(known.FirstName + " " + known.LastName)}
			_ = repo.UpsertMember(ctx, m)
		}
		target = m
	} else {
		id, ok := parsePositiveMinutes(targetToken)
		if !ok {
			return target, 0, "", errors.New(msgParseCommandTarget06)
		}
		target = Member{TelegramID: id}
		if m, lookupErr := repo.FindMemberByID(ctx, id); lookupErr == nil {
			target = m
		}
	}
	return target, minutes, reason, nil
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

func (h *Handler) applyBan(ctx context.Context, groupID int64, repo *ModerationRepository, actorID int64, role string, target Member, minutes int64) (string, error) {
	var until int64
	if minutes > 0 {
		var err error
		until, err = minutesFromNow(minutes)
		if err != nil {
			return "", fmt.Errorf(msgApplyBan01)
		}
	}
	if err := h.ensureTargetCanBeModerated(groupID, target.TelegramID); err != nil {
		return "", err
	}

	// A permanent ban cancels a prior auto-unban. Restore the previous timer
	// if Telegram rejects the permanent ban request.
	var previous *ScheduledAction
	if minutes == 0 {
		var err error
		previous, err = repo.FindSchedule(ctx, "unban", target.TelegramID)
		if err != nil {
			return "", fmt.Errorf(msgApplyBan02, err)
		}
		if err := repo.CancelSchedule(ctx, "unban", target.TelegramID); err != nil {
			return "", fmt.Errorf(msgApplyBan03, err)
		}
	}

	if err := h.bot.Ban(&tele.Chat{ID: groupID}, &tele.ChatMember{User: &tele.User{ID: target.TelegramID}, RestrictedUntil: tele.Forever()}); err != nil {
		if previous != nil {
			_ = repo.Schedule(ctx, previous.Type, previous.UserID, previous.ActorID, previous.ExecuteAtUnix)
		}
		return "", fmt.Errorf(msgApplyBan04, err)
	}
	if minutes > 0 {
		if err := repo.Schedule(ctx, "unban", target.TelegramID, actorID, until); err != nil {
			_ = h.bot.Unban(&tele.Chat{ID: groupID}, &tele.User{ID: target.TelegramID}, true)
			return "", fmt.Errorf(msgApplyBan05, err)
		}
		h.recordAntiTreasonAction(ctx, groupID, actorID, target.TelegramID, "ban")
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "temporary_ban", TargetID: target.TelegramID, Username: target.Username, Details: fmt.Sprintf("%d minutes; until %s", minutes, time.Unix(until, 0).Format(time.RFC3339))})
		return messageTemporaryBan(memberDisplay(target), minutes, formatJalaliDateTime(until)), nil
	}

	h.recordAntiTreasonAction(ctx, groupID, actorID, target.TelegramID, "ban")
	_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "permanent_ban", TargetID: target.TelegramID, Username: target.Username, Details: "permanent"})
	return messageUserBanned(memberDisplay(target)), nil
}

func (h *Handler) applyMute(ctx context.Context, groupID int64, repo *ModerationRepository, actorID int64, role string, target Member, minutes int64) (string, error) {
	var until int64
	if minutes > 0 {
		var err error
		until, err = minutesFromNow(minutes)
		if err != nil {
			return "", fmt.Errorf(msgApplyMute01)
		}
	}
	if err := h.ensureTargetCanBeModerated(groupID, target.TelegramID); err != nil {
		return "", err
	}

	// Keep the first pre-mute permissions. Repeated mute commands must never
	// replace the original snapshot with the already-restricted permissions.
	snapshot, err := repo.FindMutePermissionSnapshot(ctx, target.TelegramID)
	if err != nil {
		return "", fmt.Errorf(msgApplyMute02, err)
	}
	createdSnapshot := false
	if snapshot == nil {
		member, memberErr := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, &tele.User{ID: target.TelegramID})
		if memberErr != nil {
			return "", fmt.Errorf(msgApplyMute03, memberErr)
		}
		original, captureErr := h.captureMuteSnapshotForMember(ctx, groupID, repo, member)
		if captureErr != nil {
			return "", captureErr
		}
		if err := repo.SaveMutePermissionSnapshot(ctx, target.TelegramID, original); err != nil {
			return "", fmt.Errorf(msgApplyMute04, err)
		}
		createdSnapshot = true
		// Re-read the canonical row in case two moderation commands raced.
		snapshot, err = repo.FindMutePermissionSnapshot(ctx, target.TelegramID)
		if err != nil || snapshot == nil {
			if err == nil {
				err = fmt.Errorf("snapshot was not available after saving")
			}
			return "", fmt.Errorf(msgApplyMute05, err)
		}
	}

	var previous *ScheduledAction
	if minutes == 0 {
		previous, err = repo.FindSchedule(ctx, "unmute", target.TelegramID)
		if err != nil {
			if createdSnapshot {
				_ = repo.DeleteMutePermissionSnapshot(ctx, target.TelegramID)
			}
			return "", fmt.Errorf(msgApplyMute06, err)
		}
		if err := repo.CancelSchedule(ctx, "unmute", target.TelegramID); err != nil {
			if createdSnapshot {
				_ = repo.DeleteMutePermissionSnapshot(ctx, target.TelegramID)
			}
			return "", fmt.Errorf(msgApplyMute07, err)
		}
	}

	if err := h.bot.Restrict(&tele.Chat{ID: groupID}, &tele.ChatMember{
		User: &tele.User{ID: target.TelegramID}, RestrictedUntil: tele.Forever(), Rights: mutedMemberRights(),
	}); err != nil {
		if previous != nil {
			_ = repo.Schedule(ctx, previous.Type, previous.UserID, previous.ActorID, previous.ExecuteAtUnix)
		}
		if createdSnapshot {
			_ = repo.DeleteMutePermissionSnapshot(ctx, target.TelegramID)
		}
		return "", fmt.Errorf(msgApplyMute08, err)
	}
	if minutes > 0 {
		if err := repo.Schedule(ctx, "unmute", target.TelegramID, actorID, until); err != nil {
			// If the timer cannot be persisted, immediately restore the exact
			// pre-mute rights instead of falling back to tele.NoRestrictions().
			restoreErr := h.bot.Restrict(&tele.Chat{ID: groupID}, &tele.ChatMember{
				User: &tele.User{ID: target.TelegramID}, Rights: rightsFromMuteSnapshot(*snapshot),
			})
			if restoreErr == nil {
				_ = repo.CancelSchedule(ctx, "unmute", target.TelegramID)
				_ = repo.DeleteMutePermissionSnapshot(ctx, target.TelegramID)
				return "", fmt.Errorf(msgApplyMute09, err)
			}
			return "", fmt.Errorf(msgApplyMute10, err, restoreErr)
		}
		h.recordAntiTreasonAction(ctx, groupID, actorID, target.TelegramID, "mute")
		_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "temporary_mute", TargetID: target.TelegramID, Username: target.Username, Details: fmt.Sprintf("%d minutes; until %s", minutes, time.Unix(until, 0).Format(time.RFC3339))})
		return messageTemporaryMute(memberDisplay(target), minutes, formatJalaliDateTime(until)), nil
	}

	h.recordAntiTreasonAction(ctx, groupID, actorID, target.TelegramID, "mute")
	_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "permanent_mute", TargetID: target.TelegramID, Username: target.Username, Details: "permanent"})
	return messageUserMuted(memberDisplay(target)), nil
}

func (h *Handler) applyUnban(ctx context.Context, groupID int64, repo *ModerationRepository, actorID int64, role string, target Member) (string, error) {
	previous, err := repo.FindSchedule(ctx, "unban", target.TelegramID)
	if err != nil {
		return "", fmt.Errorf(msgApplyUnban01, err)
	}
	if err := repo.CancelSchedule(ctx, "unban", target.TelegramID); err != nil {
		return "", fmt.Errorf(msgApplyUnban02, err)
	}
	if err := h.bot.Unban(&tele.Chat{ID: groupID}, &tele.User{ID: target.TelegramID}, true); err != nil {
		if previous != nil {
			_ = repo.Schedule(ctx, previous.Type, previous.UserID, previous.ActorID, previous.ExecuteAtUnix)
		}
		return "", fmt.Errorf(msgApplyUnban03, err)
	}
	_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "unban", TargetID: target.TelegramID, Username: target.Username, Details: "manual unban"})
	return messageUserUnbanned(memberDisplay(target)), nil
}

func (h *Handler) applyUnmute(ctx context.Context, groupID int64, repo *ModerationRepository, actorID int64, role string, target Member) (string, error) {
	member, err := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, &tele.User{ID: target.TelegramID})
	if err != nil {
		return "", errors.New(msgTargetMembershipUnknown)
	}
	if member.Role == tele.Left || member.Role == tele.Kicked || (member.Role == tele.Restricted && !member.Member) {
		return "", errors.New(msgTargetNotInGroup)
	}
	if member.Role == tele.Creator || member.Role == tele.Administrator {
		return "", errors.New(msgApplyUnmute01)
	}

	snapshot, err := repo.FindMutePermissionSnapshot(ctx, target.TelegramID)
	if err != nil {
		return "", fmt.Errorf(msgApplyUnmute02, err)
	}
	if snapshot == nil {
		// Never guess from current group defaults: they may have changed since
		// the mute, and doing so could grant or remove permissions incorrectly.
		return "", errors.New(msgApplyUnmute03)
	}
	restoreRights := rightsFromMuteSnapshot(*snapshot)

	previous, err := repo.FindSchedule(ctx, "unmute", target.TelegramID)
	if err != nil {
		return "", fmt.Errorf(msgApplyUnmute04, err)
	}
	if err := repo.CancelSchedule(ctx, "unmute", target.TelegramID); err != nil {
		return "", fmt.Errorf(msgApplyUnmute05, err)
	}
	if err := h.bot.Restrict(&tele.Chat{ID: groupID}, &tele.ChatMember{User: &tele.User{ID: target.TelegramID}, Rights: restoreRights}); err != nil {
		if previous != nil {
			_ = repo.Schedule(ctx, previous.Type, previous.UserID, previous.ActorID, previous.ExecuteAtUnix)
		}
		return "", fmt.Errorf(msgApplyUnmute06, err)
	}
	if err := repo.DeleteMutePermissionSnapshot(ctx, target.TelegramID); err != nil {
		return "", fmt.Errorf(msgApplyUnmute07, err)
	}
	_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: "unmute", TargetID: target.TelegramID, Username: target.Username, Details: "restored saved pre-mute permissions"})
	return messageUserUnmuted(memberDisplay(target)), nil
}

func (h *Handler) ensureTargetCanBeModerated(groupID, targetID int64) error {
	if targetID <= 0 {
		return errors.New(msgEnsureTargetCanBeModerated01)
	}
	member, err := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, &tele.User{ID: targetID})
	if err != nil {
		return errors.New(msgTargetMembershipUnknown)
	}
	if member.Role == tele.Left || member.Role == tele.Kicked || (member.Role == tele.Restricted && !member.Member) {
		return errors.New(msgTargetNotInGroup)
	}
	if member.Role == tele.Creator || member.Role == tele.Administrator {
		return errors.New(msgEnsureTargetCanBeModerated02)
	}
	return nil
}

func (h *Handler) ensureTargetIsGroupMember(groupID, targetID int64) error {
	member, err := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, &tele.User{ID: targetID})
	if err != nil {
		return errors.New(msgTargetMembershipUnknown)
	}
	if member.Role == tele.Left || member.Role == tele.Kicked || (member.Role == tele.Restricted && !member.Member) {
		return errors.New(msgTargetNotInGroup)
	}
	return nil
}

func (h *Handler) logGroupAction(ctx context.Context, repo *ModerationRepository, actorID int64, role, action string, target Member, details string) {
	_ = repo.Log(ctx, LogEntry{ActorID: actorID, ActorRole: role, Action: action, TargetID: target.TelegramID, Username: target.Username, Details: details})
}

func (h *Handler) replyGroup(c tele.Context, message string) error {
	message = ensureRTL(message)
	sent, err := h.bot.Send(c.Chat(), message, &tele.SendOptions{ReplyTo: c.Message(), ParseMode: tele.ModeHTML})
	if err != nil {
		return err
	}
	h.scheduleGroupMessageDeletion(sent, 30*time.Second)
	return nil
}

// ensureRTL adds Unicode's right-to-left mark. Telegram does not expose a
// text-align option for messages, so this is the reliable direction hint.
func ensureRTL(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return value
	}
	if strings.HasPrefix(value, "\u200f") {
		return value
	}
	return "\u200f" + value
}

func (h *Handler) scheduleGroupMessageDeletion(message *tele.Message, delay time.Duration) {
	if h == nil || h.bot == nil || message == nil || delay <= 0 {
		return
	}
	time.AfterFunc(delay, func() {
		if err := h.bot.Delete(message); err != nil && h.log != nil {
			h.log.Warn("auto-delete group message failed",
				"group_id", message.Chat.ID, "message_id", message.ID, "error", err)
		}
	})
}

func formatModerationMembers(title string, members []Member) string {
	var b strings.Builder
	b.WriteString("<b>" + html.EscapeString(title) + "</b>")
	if len(members) == 0 {
		b.WriteString(msgFormatModerationMembers01)
		return b.String()
	}
	for i, m := range members {
		fmt.Fprintf(&b, "\n\n%d. %s\n🆔 <code>%d</code>", i+1, html.EscapeString(memberDisplay(m)), m.TelegramID)
		if m.Username != "" {
			fmt.Fprintf(&b, "\n🔗 @%s", html.EscapeString(m.Username))
		}
		if m.ExpiresAtUnix != nil {
			fmt.Fprintf(&b, msgFormatModerationMembers02, formatJalaliDateTime(*m.ExpiresAtUnix))
		} else if strings.Contains(title, msgFormatModerationMembers03) {
			b.WriteString(msgFormatModerationMembers04)
		}
	}
	return b.String()
}

func memberDisplay(m Member) string {
	if strings.TrimSpace(m.Name) != "" {
		return strings.TrimSpace(m.Name)
	}
	if m.Username != "" {
		return "@" + strings.TrimPrefix(m.Username, "@")
	}
	return fmt.Sprintf(msgMemberDisplay01, m.TelegramID)
}

func GroupOwnerPanel() *tele.ReplyMarkup { return groupPanelInline() }

func GroupOwnerSectionBack() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(styled(m, OwnerBackToPanel, tele.ButtonStylePrimary)))
	return m
}

func OwnerAdminsMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, OwnerAdminAdd, tele.ButtonStyleSuccess), styled(m, OwnerAdminList, tele.ButtonStylePrimary)),
		m.Row(styled(m, OwnerAdminRemove, tele.ButtonStyleDanger)),
		m.Row(styled(m, OwnerBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

func OwnerSpecialMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, OwnerSpecialAdd, tele.ButtonStyleSuccess), styled(m, OwnerSpecialTimed, tele.ButtonStylePrimary)),
		m.Row(styled(m, OwnerSpecialList, tele.ButtonStylePrimary), styled(m, OwnerSpecialRemove, tele.ButtonStyleDanger)),
		m.Row(styled(m, OwnerBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

func OwnerMembersMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, OwnerBan, tele.ButtonStyleDanger), styled(m, OwnerBanTimed, tele.ButtonStylePrimary)),
		m.Row(styled(m, OwnerMute, tele.ButtonStyleDanger), styled(m, OwnerMuteTimed, tele.ButtonStylePrimary)),
		m.Row(styled(m, OwnerWarn, tele.ButtonStyleSuccess)),
		m.Row(styled(m, OwnerBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

func OwnerFlowKeyboard() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(styled(m, OwnerBackStep, tele.ButtonStylePrimary)))
	return m
}

const (
	OwnerGroup   = msgGlobal65
	OwnerAdmins  = msgGlobal66
	OwnerSpecial = msgGlobal67
	OwnerMembers = msgGlobal68

	OwnerBackToPanel = msgGlobal69
	OwnerBackStep    = msgGlobal45

	OwnerAdminAdd      = msgGlobal70
	OwnerAdminList     = msgOwnerActionGuide09
	OwnerAdminRemove   = msgGlobal71
	OwnerSpecialAdd    = msgGlobal72
	OwnerSpecialTimed  = msgGlobal73
	OwnerSpecialList   = msgOwnerActionGuide23
	OwnerSpecialRemove = msgGlobal74
	OwnerBan           = msgGlobal75
	OwnerBanTimed      = msgGlobal76
	OwnerMute          = msgGlobal77
	OwnerMuteTimed     = msgGlobal78
	OwnerWarn          = msgGlobal79

	OwnerHelp        = msgGlobal84
	OwnerGroupHelp   = msgGlobal85
	OwnerAdminHelp   = msgGlobal86
	OwnerSpecialHelp = msgGlobal87
	OwnerMembersHelp = msgGlobal88
	OwnerFlowHelp    = msgGlobal89
)

const ownerPanelHelpText = msgGlobal10
const ownerFlowHelpText = msgGlobal15

// Group management settings and greeting automation.
const (
	OwnerWelcomeSettings     = msgGroupManagementMenuWelcome
	OwnerGoodbyeSettings     = msgGroupManagementMenuGoodbye
	OwnerGroupSettingsBack   = msgGroupManagementBack
	OwnerWelcomeText         = msgWelcomeTextButton
	OwnerWelcomePhoto        = msgWelcomePhotoButton
	OwnerWelcomeToggle       = msgWelcomeToggleButton
	OwnerWelcomePreview      = msgWelcomePreviewButton
	OwnerWelcomeDefaultText  = msgWelcomeDefaultTextButton
	OwnerWelcomeDefaultPhoto = msgWelcomeDefaultPhotoButton
	OwnerWelcomePhotoToggle  = msgWelcomePhotoToggleButton
	OwnerGoodbyeText         = msgGoodbyeTextButton
	OwnerGoodbyePhoto        = msgGoodbyePhotoButton
	OwnerGoodbyeToggle       = msgGoodbyeToggleButton
	OwnerGoodbyePreview      = msgGoodbyePreviewButton
	OwnerGoodbyeDefaultText  = msgGoodbyeDefaultTextButton
	OwnerGoodbyeDefaultPhoto = msgGoodbyeDefaultPhotoButton
)

//go:embed wolf_security_logo.jpg
var wolfSecurityLogo []byte

var defaultWolfLogoCache struct {
	sync.Mutex
	fileID string
}

func isGroupGreetingAction(action string) bool {
	return action == "group_welcome_text" || action == "group_welcome_photo" ||
		action == "group_goodbye_text" || action == "group_goodbye_photo"
}

func greetingSettingKeys(kind string) (enabledKey, textKey, photoKey, defaultText string, ok bool) {
	switch kind {
	case "welcome":
		return "welcome_enabled", "welcome_text", "welcome_photo_file_id", msgWelcomeDefaultText, true
	case "goodbye":
		return "goodbye_enabled", "goodbye_text", "goodbye_photo_file_id", msgGoodbyeDefaultText, true
	default:
		return "", "", "", "", false
	}
}

func (r *ModerationRepository) groupSetting(ctx context.Context, key string) (string, error) {
	var value string
	err := r.db.QueryRowContext(ctx, `SELECT setting_value FROM group_settings WHERE setting_key = ?`, key).Scan(&value)
	return value, err
}

func (r *ModerationRepository) setGroupSetting(ctx context.Context, key, value string) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO group_settings (setting_key, setting_value) VALUES (?, ?) ON DUPLICATE KEY UPDATE setting_value = VALUES(setting_value)`, key, value)
	return err
}

func groupSettingOrDefault(ctx context.Context, repo *ModerationRepository, key, fallback string) (string, error) {
	value, err := repo.groupSetting(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return fallback, nil
	}
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	return value, nil
}

func groupGreetingEnabled(ctx context.Context, repo *ModerationRepository, key string) (bool, error) {
	value, err := repo.groupSetting(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		// Welcome messages start disabled for newly configured groups.
		return key != "welcome_enabled", nil
	}
	if err != nil {
		return false, err
	}
	return !strings.EqualFold(strings.TrimSpace(value), "off"), nil
}

// groupGreetingPhotoEnabled controls whether the welcome greeting includes an image.
// Missing settings preserve the historical behavior: images are enabled by default.
func groupGreetingPhotoEnabled(ctx context.Context, repo *ModerationRepository, kind string) (bool, error) {
	if kind != "welcome" {
		return true, nil
	}
	value, err := repo.groupSetting(ctx, "welcome_photo_enabled")
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	return !strings.EqualFold(strings.TrimSpace(value), "off"), nil
}

func GroupManagementMenu() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(
		m.Row(styled(m, OwnerWelcomeSettings, tele.ButtonStyleSuccess), styled(m, OwnerGoodbyeSettings, tele.ButtonStylePrimary)),
		m.Row(styled(m, OwnerBackToPanel, tele.ButtonStylePrimary)),
	)
	return m
}

func WelcomeIntroMenu(enabled bool) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	label := "خوش آمدگویی ❌"
	if enabled {
		label = "خوش آمدگویی ✅"
	}
	toggle := m.Data(label, "ga:welcome:toggle", "")
	toggle.Style = tele.ButtonStylePrimary
	back := m.Data("◀ بازگشت", "ga:welcome:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(toggle), m.Row(back))
	return m
}

func GreetingSettingsMenu(kind string) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	if kind == "welcome" {
		m.Reply(
			m.Row(styled(m, OwnerWelcomeText, tele.ButtonStylePrimary), styled(m, OwnerWelcomePhoto, tele.ButtonStyleSuccess)),
			m.Row(styled(m, OwnerWelcomeToggle, tele.ButtonStylePrimary), styled(m, OwnerWelcomePreview, tele.ButtonStyleSuccess)),
			m.Row(styled(m, OwnerWelcomeDefaultText, tele.ButtonStylePrimary), styled(m, OwnerWelcomeDefaultPhoto, tele.ButtonStylePrimary)),
			m.Row(styled(m, OwnerWelcomePhotoToggle, tele.ButtonStyleSuccess)),
			m.Row(styled(m, OwnerGroupSettingsBack, tele.ButtonStylePrimary)),
		)
		return m
	}
	m.Reply(
		m.Row(styled(m, OwnerGoodbyeText, tele.ButtonStylePrimary), styled(m, OwnerGoodbyePhoto, tele.ButtonStyleSuccess)),
		m.Row(styled(m, OwnerGoodbyeToggle, tele.ButtonStylePrimary), styled(m, OwnerGoodbyePreview, tele.ButtonStyleSuccess)),
		m.Row(styled(m, OwnerGoodbyeDefaultText, tele.ButtonStylePrimary), styled(m, OwnerGoodbyeDefaultPhoto, tele.ButtonStylePrimary)),
		m.Row(styled(m, OwnerGroupSettingsBack, tele.ButtonStylePrimary)),
	)
	return m
}

func GreetingFlowKeyboard() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{ResizeKeyboard: true, IsPersistent: true}
	m.Reply(m.Row(styled(m, OwnerBackStep, tele.ButtonStylePrimary)))
	return m
}

func (h *Handler) sendGroupManagementMenu(c tele.Context, ctx context.Context, owner Owner) error {
	body := msgGroupManagementIntro + "\n\n" + h.groupDashboard(ctx, owner)
	return c.Send(panelWidthText(body), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: GroupManagementMenu()})
}

func (h *Handler) toggleWelcomeIntro(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	owner, err := h.owners.FindByTelegramID(ctx, c.Sender().ID)
	if err != nil || !owner.Active {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, owner.GroupChatID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	repo := NewModerationRepository(db)
	enabled, err := groupGreetingEnabled(ctx, repo, "welcome_enabled")
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	next := "on"
	if enabled {
		next = "off"
	}
	if err := repo.setGroupSetting(ctx, "welcome_enabled", next); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: msgGreetingSettingsFailed})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	if next == "on" {
		return h.sendGreetingSettings(c, owner.GroupChatID, "welcome")
	}
	body := "• در این بخش شما قادر هستید\nخوش‌آمدگویی را بر اساس سلیقه خود تنظیم کنید!"
	return c.Edit(panelWidthText(body), &tele.SendOptions{ReplyMarkup: WelcomeIntroMenu(false)})
}

func (h *Handler) backFromWelcomeIntro(c tele.Context) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	owner, err := h.owners.FindByTelegramID(ctx, c.Sender().ID)
	if err != nil || !owner.Active {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	if err := c.Respond(&tele.CallbackResponse{}); err != nil {
		return err
	}
	return h.sendGroupManagementMenu(c, ctx, owner)
}

func (h *Handler) sendWelcomeIntro(c tele.Context, groupID int64) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return c.Send(msgGreetingSettingsFailed)
	}
	repo := NewModerationRepository(db)
	enabled, err := groupGreetingEnabled(ctx, repo, "welcome_enabled")
	if err != nil {
		return c.Send(msgGreetingSettingsFailed)
	}
	if enabled {
		return h.sendGreetingSettings(c, groupID, "welcome")
	}
	body := "• در این بخش شما قادر هستید\nخوش‌آمدگویی را بر اساس سلیقه خود تنظیم کنید!"
	return c.Send(panelWidthText(body), &tele.SendOptions{ReplyMarkup: WelcomeIntroMenu(false)})
}

func (h *Handler) sendGreetingSettings(c tele.Context, groupID int64, kind string) error {
	enabledKey, textKey, photoKey, defaultText, ok := greetingSettingKeys(kind)
	if !ok {
		return c.Send(msgGreetingSettingsFailed)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		h.log.Error("open group database for greeting settings", "group_id", groupID, "error", err)
		return c.Send(msgGreetingSettingsFailed)
	}
	repo := NewModerationRepository(db)
	enabled, err := groupGreetingEnabled(ctx, repo, enabledKey)
	if err != nil {
		return c.Send(msgGreetingSettingsFailed)
	}
	body, err := groupSettingOrDefault(ctx, repo, textKey, defaultText)
	if err != nil {
		return c.Send(msgGreetingSettingsFailed)
	}
	photoID, err := repo.groupSetting(ctx, photoKey)
	if errors.Is(err, sql.ErrNoRows) {
		photoID, err = "", nil
	}
	if err != nil {
		return c.Send(msgGreetingSettingsFailed)
	}
	status := msgGreetingStatusOn
	if !enabled {
		status = msgGreetingStatusOff
	}
	imageStatus := msgGreetingImageDefault
	if photoID != "" {
		imageStatus = msgGreetingImageCustom
	}
	photoEnabled, err := groupGreetingPhotoEnabled(ctx, repo, kind)
	if err != nil {
		return c.Send(msgGreetingSettingsFailed)
	}
	if !photoEnabled {
		imageStatus = msgGreetingImageOff
	}
	title := msgWelcomeMenuTitle
	if kind == "goodbye" {
		title = msgGoodbyeMenuTitle
	}
	message := title + fmt.Sprintf(msgGreetingMenuStatus, status, imageStatus, html.EscapeString(body))
	return c.Send(panelWidthText(message), &tele.SendOptions{ParseMode: tele.ModeHTML, ReplyMarkup: GreetingSettingsMenu(kind)})
}

func (h *Handler) resetGreetingSetting(c tele.Context, groupID int64, kind, valueType string) error {
	_, textKey, photoKey, _, ok := greetingSettingKeys(kind)
	if !ok {
		return c.Send(msgGreetingSettingsFailed)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return c.Send(msgGreetingSettingsFailed)
	}
	repo := NewModerationRepository(db)
	key := textKey
	message := msgGreetingTextReset
	if valueType == "photo" {
		key = photoKey
		message = msgGreetingPhotoReset
	}
	if err := repo.setGroupSetting(ctx, key, ""); err != nil {
		h.log.Error("reset group greeting setting", "group_id", groupID, "key", key, "error", err)
		return c.Send(msgGreetingSettingsFailed)
	}
	if err := c.Send(message); err != nil {
		return err
	}
	return h.sendGreetingSettings(c, groupID, kind)
}

func (h *Handler) toggleGreeting(c tele.Context, groupID int64, kind string) error {
	enabledKey, _, _, _, ok := greetingSettingKeys(kind)
	if !ok {
		return c.Send(msgGreetingSettingsFailed)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return c.Send(msgGreetingSettingsFailed)
	}
	repo := NewModerationRepository(db)
	enabled, err := groupGreetingEnabled(ctx, repo, enabledKey)
	if err != nil {
		return c.Send(msgGreetingSettingsFailed)
	}
	newValue, notice := "off", msgGreetingDisabled
	if !enabled {
		newValue, notice = "on", msgGreetingEnabled
	}
	if err := repo.setGroupSetting(ctx, enabledKey, newValue); err != nil {
		return c.Send(msgGreetingSettingsFailed)
	}
	if kind == "welcome" {
		if newValue == "on" {
			return h.sendGreetingSettings(c, groupID, kind)
		}
		return h.sendWelcomeIntro(c, groupID)
	}
	if err := c.Send(notice); err != nil {
		return err
	}
	return h.sendGreetingSettings(c, groupID, kind)
}

func (h *Handler) toggleGreetingPhoto(c tele.Context, groupID int64, kind string) error {
	if kind != "welcome" {
		return c.Send(msgGreetingSettingsFailed)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return c.Send(msgGreetingSettingsFailed)
	}
	repo := NewModerationRepository(db)
	enabled, err := groupGreetingPhotoEnabled(ctx, repo, kind)
	if err != nil {
		return c.Send(msgGreetingSettingsFailed)
	}
	newValue := "off"
	notice := msgGreetingPhotoDisabled
	if !enabled {
		newValue = "on"
		notice = msgGreetingPhotoEnabled
	}
	if err := repo.setGroupSetting(ctx, "welcome_photo_enabled", newValue); err != nil {
		h.log.Error("toggle welcome photo", "group_id", groupID, "error", err)
		return c.Send(msgGreetingSettingsFailed)
	}
	if err := c.Send(notice); err != nil {
		return err
	}
	return h.sendGreetingSettings(c, groupID, kind)
}

func (h *Handler) sendGreetingPreview(c tele.Context, owner Owner, kind string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, owner.GroupChatID)
	if err != nil {
		return c.Send(msgGreetingPreviewFailed)
	}
	user := &tele.User{FirstName: "دوست جدید", Username: "wolf_member"}
	if err := h.sendGreetingMedia(c.Chat(), NewModerationRepository(db), owner.GroupTitle, kind, user, true); err != nil {
		h.log.Warn("send greeting preview", "group_id", owner.GroupChatID, "kind", kind, "error", err)
		return c.Send(msgGreetingPreviewFailed)
	}
	return nil
}

func (h *Handler) handleGroupGreetingTextInput(c tele.Context, flow ownerActionFlow, input string) error {
	userID := c.Sender().ID
	input = strings.TrimSpace(input)
	if input == "/cancel" || input == msgPanelButton07 || input == msgPanelButton08 {
		h.clearOwnerAction(userID)
		return h.sendGreetingSettings(c, flow.GroupID, flow.Section)
	}
	if flow.Action != "group_welcome_text" && flow.Action != "group_goodbye_text" {
		return c.Send(msgGreetingPhotoRequired, &tele.SendOptions{ReplyMarkup: GreetingFlowKeyboard()})
	}
	if input == "" {
		return c.Send(msgGreetingTextEmpty, &tele.SendOptions{ReplyMarkup: GreetingFlowKeyboard()})
	}
	if len([]rune(input)) > 900 {
		return c.Send(msgGreetingTextTooLong, &tele.SendOptions{ReplyMarkup: GreetingFlowKeyboard()})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	owner, err := h.owners.FindByTelegramID(ctx, userID)
	if err != nil || !owner.Active || owner.GroupChatID != flow.GroupID {
		h.clearOwnerAction(userID)
		return c.Send(msgGreetingOwnerChanged, &tele.SendOptions{ReplyMarkup: GroupOwnerPanel()})
	}
	if err := h.verifyGroupBotRights(flow.GroupID); err != nil {
		return c.Send(msgHandleGroupOwnerButton02)
	}
	db, err := h.groups.Open(ctx, flow.GroupID)
	if err != nil {
		return c.Send(msgGreetingSettingsFailed)
	}
	_, textKey, _, _, ok := greetingSettingKeys(flow.Section)
	if !ok {
		return c.Send(msgGreetingSettingsFailed)
	}
	if err := NewModerationRepository(db).setGroupSetting(ctx, textKey, input); err != nil {
		h.log.Error("save group greeting text", "group_id", flow.GroupID, "error", err)
		return c.Send(msgGreetingSettingsFailed)
	}
	h.clearOwnerAction(userID)
	if err := c.Send(msgGreetingTextSaved); err != nil {
		return err
	}
	return h.sendGreetingSettings(c, flow.GroupID, flow.Section)
}

func (h *Handler) handleGroupGreetingPhotoInput(c tele.Context) (bool, error) {
	if c.Chat() == nil || c.Chat().Type != tele.ChatPrivate || c.Sender() == nil {
		return false, nil
	}
	flow, ok := h.ownerActionFor(c.Sender().ID)
	if !ok || !isGroupGreetingAction(flow.Action) {
		return false, nil
	}
	if flow.Action != "group_welcome_photo" && flow.Action != "group_goodbye_photo" {
		return true, c.Send(msgGreetingTextRequired, &tele.SendOptions{ReplyMarkup: GreetingFlowKeyboard()})
	}
	msg := c.Message()
	if msg == nil || msg.Photo == nil || strings.TrimSpace(msg.Photo.FileID) == "" {
		return true, c.Send(msgGreetingPhotoRequired, &tele.SendOptions{ReplyMarkup: GreetingFlowKeyboard()})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	owner, err := h.owners.FindByTelegramID(ctx, c.Sender().ID)
	if err != nil || !owner.Active || owner.GroupChatID != flow.GroupID {
		h.clearOwnerAction(c.Sender().ID)
		return true, c.Send(msgGreetingOwnerChanged, &tele.SendOptions{ReplyMarkup: GroupOwnerPanel()})
	}
	if err := h.verifyGroupBotRights(flow.GroupID); err != nil {
		return true, c.Send(msgHandleGroupOwnerButton02)
	}
	db, err := h.groups.Open(ctx, flow.GroupID)
	if err != nil {
		return true, c.Send(msgGreetingSettingsFailed)
	}
	_, _, photoKey, _, ok := greetingSettingKeys(flow.Section)
	if !ok {
		return true, c.Send(msgGreetingSettingsFailed)
	}
	if err := NewModerationRepository(db).setGroupSetting(ctx, photoKey, msg.Photo.FileID); err != nil {
		h.log.Error("save group greeting photo", "group_id", flow.GroupID, "error", err)
		return true, c.Send(msgGreetingSettingsFailed)
	}
	h.clearOwnerAction(c.Sender().ID)
	if err := c.Send(msgGreetingPhotoSaved); err != nil {
		return true, err
	}
	return true, h.sendGreetingSettings(c, flow.GroupID, flow.Section)
}

func (h *Handler) sendGroupGreeting(chat *tele.Chat, repo *ModerationRepository, kind string, member *tele.User) error {
	if chat == nil || member == nil {
		return nil
	}
	return h.sendGreetingMedia(chat, repo, chat.Title, kind, member)
}

func (h *Handler) sendGreetingMedia(to tele.Recipient, repo *ModerationRepository, groupTitle, kind string, member *tele.User, forcePreview ...bool) error {
	enabledKey, textKey, photoKey, defaultText, ok := greetingSettingKeys(kind)
	if !ok {
		return fmt.Errorf("unsupported greeting type %q", kind)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	enabled, err := groupGreetingEnabled(ctx, repo, enabledKey)
	if err != nil {
		return err
	}
	if !enabled && !(len(forcePreview) > 0 && forcePreview[0]) {
		return nil
	}
	caption, err := groupSettingOrDefault(ctx, repo, textKey, defaultText)
	if err != nil {
		return err
	}
	photoID, err := repo.groupSetting(ctx, photoKey)
	if errors.Is(err, sql.ErrNoRows) {
		photoID, err = "", nil
	}
	if err != nil {
		return err
	}
	caption = ensureRTL(renderGroupGreeting(caption, groupTitle, member))
	photoEnabled, err := groupGreetingPhotoEnabled(ctx, repo, kind)
	if err != nil {
		return err
	}
	if kind == "welcome" && !photoEnabled {
		sent, sendErr := h.bot.Send(to, ensureRTL(caption), &tele.SendOptions{ParseMode: tele.ModeHTML})
		if sendErr == nil {
			h.scheduleGroupMessageDeletion(sent, 30*time.Second)
		}
		return sendErr
	}
	if strings.TrimSpace(photoID) != "" {
		photo := &tele.Photo{File: tele.File{FileID: photoID}, Caption: caption}
		if sent, sendErr := h.bot.Send(to, photo, &tele.SendOptions{ParseMode: tele.ModeHTML}); sendErr == nil {
			h.scheduleGroupMessageDeletion(sent, 30*time.Second)
			return nil
		} else {
			h.log.Warn("send custom group greeting image; falling back to Wolf Security logo", "error", sendErr)
		}
	}
	if err := h.sendDefaultWolfLogo(to, caption); err == nil {
		return nil
	} else {
		h.log.Warn("send default Wolf Security logo; falling back to text", "error", err)
	}
	sent, err := h.bot.Send(to, ensureRTL(caption), &tele.SendOptions{ParseMode: tele.ModeHTML})
	if err == nil {
		h.scheduleGroupMessageDeletion(sent, 30*time.Second)
	}
	return err
}

func (h *Handler) sendDefaultWolfLogo(to tele.Recipient, caption string) error {
	defaultWolfLogoCache.Lock()
	defer defaultWolfLogoCache.Unlock()
	if defaultWolfLogoCache.fileID != "" {
		photo := &tele.Photo{File: tele.File{FileID: defaultWolfLogoCache.fileID}, Caption: caption}
		if sent, err := h.bot.Send(to, photo, &tele.SendOptions{ParseMode: tele.ModeHTML}); err == nil {
			h.scheduleGroupMessageDeletion(sent, 30*time.Second)
			return nil
		}
		defaultWolfLogoCache.fileID = ""
	}
	photo := &tele.Photo{File: tele.FromReader(bytes.NewReader(wolfSecurityLogo)), Caption: caption}
	sent, err := h.bot.Send(to, photo, &tele.SendOptions{ParseMode: tele.ModeHTML})
	if err != nil {
		return err
	}
	h.scheduleGroupMessageDeletion(sent, 30*time.Second)
	if sent != nil && sent.Photo != nil && sent.Photo.FileID != "" {
		defaultWolfLogoCache.fileID = sent.Photo.FileID
	}
	return nil
}

func renderGroupGreeting(template, groupTitle string, member *tele.User) string {
	name := "دوست جدید"
	username := "نامشخص"
	if member != nil {
		fullName := strings.TrimSpace(member.FirstName + " " + member.LastName)
		if fullName != "" {
			name = html.EscapeString(fullName)
		}
		if strings.TrimSpace(member.Username) != "" {
			username = "@" + html.EscapeString(strings.TrimPrefix(strings.TrimSpace(member.Username), "@"))
		}
	}
	if strings.TrimSpace(groupTitle) == "" {
		groupTitle = "گروه ما"
	}
	groupTitle = html.EscapeString(groupTitle)
	now := time.Now().In(tehranLocation)
	jy, jm, jd := gregorianToJalali(now.Year(), int(now.Month()), now.Day())
	weekdays := [...]string{"یکشنبه", "دوشنبه", "سه‌شنبه", "چهارشنبه", "پنجشنبه", "جمعه", "شنبه"}
	months := [...]string{"", "فروردین", "اردیبهشت", "خرداد", "تیر", "مرداد", "شهریور", "مهر", "آبان", "آذر", "دی", "بهمن", "اسفند"}
	clock := persianDigits(now.Format("15:04"))
	date := persianDigits(fmt.Sprintf("%s %d %s %d", weekdays[int(now.Weekday())], jd, months[jm], jy))
	return ensureRTL(strings.NewReplacer(
		"{name}", name,
		"{username}", username,
		"{group}", groupTitle,
		"{time}", clock,
		"{date}", date,
	).Replace(template))
}

func (h *Handler) verifyGroupBotRights(groupID int64) error {
	me := h.bot.Me
	if me == nil {
		return fmt.Errorf("bot identity is unavailable")
	}
	member, err := h.bot.ChatMemberOf(&tele.Chat{ID: groupID}, me)
	if err != nil {
		return err
	}
	if member.Role != tele.Administrator && member.Role != tele.Creator {
		return fmt.Errorf("bot is not an administrator")
	}
	if !member.Rights.CanDeleteMessages || !member.Rights.CanRestrictMembers {
		return fmt.Errorf("missing can_delete_messages or can_restrict_members")
	}
	return nil
}

func (h *Handler) registerPrivateGroupFromGroup(c tele.Context) error {
	if c.Chat() == nil || (c.Chat().Type != tele.ChatGroup && c.Chat().Type != tele.ChatSuperGroup) || c.Sender() == nil {
		return c.Send(msgRegisterPrivateGroupFromGroup01)
	}
	flow, ok := h.creatorFlowFor(h.cfg.SuperOwnerID)
	if !ok || flow.Step != flowOwnerAwaitPrivateGroup {
		return c.Send(msgRegisterPrivateGroupFromGroup02)
	}
	ownerID, err := strconv.ParseInt(flow.Values["telegram_id"], 10, 64)
	if err != nil || ownerID <= 0 {
		return c.Send(msgRegisterPrivateGroupFromGroup03)
	}
	if c.Sender().ID != ownerID {
		return c.Send(msgRegisterPrivateGroupFromGroup04)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if err := h.saveOwnerForChat(ctx, flow.Values, c.Chat()); err != nil {
		return h.ownerRegistrationError(c, c.Chat().ID, err)
	}
	h.clearCreatorFlow(h.cfg.SuperOwnerID)
	return c.Send(fmt.Sprintf(msgRegisterPrivateGroupFromGroup05, html.EscapeString(c.Chat().Title), c.Chat().ID, ownerID), &tele.SendOptions{ParseMode: tele.ModeHTML})
}

// handleGroupServiceMessage processes Telegram service messages through the
// same group-lock enforcement and sender-cache path as other group messages.
// This handler is registered for service-message updates by panels.go.
func (h *Handler) handleGroupServiceMessage(c tele.Context) error {
	return h.cacheGroupSender(c)
}
