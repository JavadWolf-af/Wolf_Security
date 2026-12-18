package main

import (
	"context"
	"time"

	tele "gopkg.in/telebot.v4"
)

const (
	identityGroupEnabledKey    = "identity_verification_group_enabled"
	identityIncomingEnabledKey = "identity_verification_incoming_enabled"
	identityVerificationInfo   = "• با امکانات این بخش می‌توانید\n\n⋆ کاربران داخل گروه را تأیید کنید\n⋆ کاربران را قبل از ورود به گروه تأیید کنید\n\n⋆ نوع تأیید (کپچا) یک پرسش ساده است\n⋆ ربات‌ها معمولاً توانایی پاسخگویی دقیق به آن را ندارند."
	identityIncomingInfo       = "وقتی لینک مستقیم گروه را در کانال‌ها یا گروه‌های دیگر می‌گذارید، ربات‌های تبلیغاتی (تبچی) وارد گروه شما شده و شروع به ارسال اسپم می‌کنند.\n\n💡 راه حل چیست؟ (درگاه ورودی)\nاز این پس می‌توانید به جای لینک مستقیم گروه، «لینک درگاه زیر» را در کانال‌ها، بنرهای تبلیغاتی و گروه‌ها بگذارید.\n\n⚙️ درگاه ورودی چگونه کار می‌کند؟\n۱. کاربر روی لینک کلیک می‌کند.\n۲. ربات یک سؤال ساده از او می‌پرسد.\n۳. پس از تأیید، کاربر واقعی وارد گروه می‌شود و ربات‌های مزاحم پشت در می‌مانند!\n\n🔗 لینک درگاه ورودی گروه:\nلینک اختصاصی پس از راه‌اندازی فرایند کپچا در این قسمت نمایش داده می‌شود."
)

func (h *Handler) showIdentityVerification(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."})
	}
	repo := NewModerationRepository(db)
	return c.Edit(panelWidthText(identityVerificationInfo), &tele.SendOptions{ReplyMarkup: identityVerificationMarkup(ctx, repo)})
}

func identityVerificationMarkup(ctx context.Context, repo *ModerationRepository) *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	groupOn := advancedSettingOn(ctx, repo, identityGroupEnabledKey)
	incomingOn := advancedSettingOn(ctx, repo, identityIncomingEnabledKey)

	groupLabel := "✘ تأیید هویت کاربران گروه"
	groupStyle := tele.ButtonStylePrimary
	if groupOn {
		groupLabel = " تأیید هویت کاربران گروه ✅"
		groupStyle = tele.ButtonStyleSuccess
	}
	group := m.Data(groupLabel, "ga:id:group", "")
	group.Style = groupStyle

	incomingLabel := "✘ تأیید هویت کاربران ورودی"
	incomingStyle := tele.ButtonStylePrimary
	if incomingOn {
		incomingLabel = " تأیید هویت کاربران ورودی ✅"
		incomingStyle = tele.ButtonStyleSuccess
	}
	incoming := m.Data(incomingLabel, "ga:id:incoming", "")
	incoming.Style = incomingStyle

	rows := []tele.Row{m.Row(group), m.Row(incoming)}
	if incomingOn {
		gate := m.Data("🔗 نمایش لینک درگاه ورودی", "ga:id:gate", "")
		gate.Style = tele.ButtonStylePrimary
		rows = append(rows, m.Row(gate))
	}
	back := m.Data("بازگشت ⤷", "ga:id:advanced", "")
	back.Style = tele.ButtonStyleDanger
	rows = append(rows, m.Row(back))
	m.Inline(rows...)
	return m
}

func (h *Handler) toggleIdentityVerification(c tele.Context, key string, showIncomingDetails bool) error {
	if c.Chat() == nil || c.Sender() == nil {
		return nil
	}
	if key != identityGroupEnabledKey && key != identityIncomingEnabledKey {
		return c.Respond(&tele.CallbackResponse{Text: "گزینه نامعتبر است."})
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "خطا در دریافت تنظیمات گروه."})
	}
	repo := NewModerationRepository(db)
	value := "on"
	if advancedSettingOn(ctx, repo, key) {
		value = "off"
	}
	if key == identityIncomingEnabledKey && value == "off" {
		if err := h.disableIdentityIncomingGate(ctx, c.Chat().ID); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "پاک‌سازی لینک‌های درگاه ناموفق بود؛ تنظیم همچنان فعال باقی ماند."})
		}
	}
	if key == identityGroupEnabledKey {
		if err := ensureIdentityGroupTables(ctx, db); err != nil {
			return c.Respond(&tele.CallbackResponse{Text: "آماده‌سازی تأیید هویت ناموفق بود."})
		}
		if value == "off" {
			if err := h.disableGroupIdentityVerificationForChat(ctx, c.Chat().ID, db); err != nil {
				return c.Respond(&tele.CallbackResponse{Text: "بازگردانی دسترسی کاربران ناموفق بود؛ تنظیم همچنان فعال باقی ماند."})
			}
		}
	}
	if err := repo.setGroupSetting(ctx, key, value); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "ذخیره تنظیمات ناموفق بود."})
	}
	if key == identityGroupEnabledKey && value == "on" {
		_, _ = db.ExecContext(ctx, "DELETE FROM identity_verified_members")
	}
	if value == "on" && showIncomingDetails {
		if err := c.Respond(&tele.CallbackResponse{Text: "تأیید هویت کاربران ورودی فعال شد."}); err != nil {
			return err
		}
		return c.Edit(panelWidthText(h.identityIncomingInfoText(c.Chat().ID)), &tele.SendOptions{ReplyMarkup: identityIncomingInfoMarkup()})
	}
	if value == "off" && showIncomingDetails {
		if err := c.Respond(&tele.CallbackResponse{Text: "تأیید هویت کاربران ورودی غیرفعال شد."}); err != nil {
			return err
		}
		return c.Edit(panelWidthText(identityVerificationInfo), &tele.SendOptions{ReplyMarkup: identityVerificationMarkup(ctx, repo)})
	}
	if value == "on" {
		if err := c.Respond(&tele.CallbackResponse{Text: "تأیید هویت کاربران گروه فعال شد."}); err != nil {
			return err
		}
	} else {
		if err := c.Respond(&tele.CallbackResponse{Text: "تأیید هویت کاربران گروه غیرفعال شد."}); err != nil {
			return err
		}
	}
	return c.Edit(panelWidthText(identityVerificationInfo), &tele.SendOptions{ReplyMarkup: identityVerificationMarkup(ctx, repo)})
}

func (h *Handler) showIdentityIncomingInfo(c tele.Context) error {
	if c.Chat() == nil || c.Sender() == nil { return nil }
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := h.authorizeAdvancedSettings(ctx, c.Chat().ID, c.Sender().ID); err != nil {
		return c.Respond(&tele.CallbackResponse{Text: "دسترسی ندارید."})
	}
	return c.Edit(panelWidthText(h.identityIncomingInfoText(c.Chat().ID)), &tele.SendOptions{ReplyMarkup: identityIncomingInfoMarkup()})
}

func identityIncomingInfoMarkup() *tele.ReplyMarkup {
	m := &tele.ReplyMarkup{}
	back := m.Data("بازگشت ⤷", "ga:id:back", "")
	back.Style = tele.ButtonStyleDanger
	m.Inline(m.Row(back))
	return m
}
