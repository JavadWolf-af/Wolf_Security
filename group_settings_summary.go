package main

import (
 "context"
 "fmt"
 "strconv"
 "strings"
 "time"
 tele "gopkg.in/telebot.v4"
)

func (h *Handler) handleGroupSettingsCommand(c tele.Context) (bool,error) {
 if c==nil || c.Message()==nil || c.Chat()==nil || c.Sender()==nil || !isGroupChat(c.Chat()) { return false,nil }
 command:=strings.TrimSpace(c.Message().Text)
 if command!="تنظیمات" && !strings.EqualFold(command,"Settings") { return false,nil }
 ctx,cancel:=context.WithTimeout(context.Background(),8*time.Second); defer cancel()
 role,err:=h.groupRole(ctx,c.Chat().ID,c.Sender().ID)
 if err!=nil || (role!=groupRoleSuperOwner && role!=groupRoleGroupOwner && role!=groupRoleBotOwner && role!=groupRoleAdmin) { return false,nil }
 db,err:=h.groups.Open(ctx,c.Chat().ID); if err!=nil { return true,h.replyGroup(c,"❌ دریافت تنظیمات گروه ناموفق بود.") }
 repo:=NewModerationRepository(db)
 var b strings.Builder
 b.WriteString("🐺 <b>WOLF SECURITY</b>\n⚙️ <b>گزارش تنظیمات و وضعیت گروه</b>\n━━━━━━━━━━━━━━━━━━\n")
 var activeLocks []string
 for _,page:=range lockPages { for _,item:=range page { if isGroupLockOn(ctx,repo,item.Key) { activeLocks=append(activeLocks,"✅ "+item.Label) } } }
 if advancedSettingOn(ctx,repo,mediaLockPermanentKey) || mediaTimedLockActive(ctx,repo,time.Now()) || mediaTemporaryCommandActive(ctx,repo) || advancedSettingOn(ctx,repo,temporaryMediaEnabledKey) { activeLocks=append(activeLocks,"✅ رسانه") }
 b.WriteString("🔐 <b>قفل‌های فعال گروه</b>\n")
 if len(activeLocks)==0 { b.WriteString("└ هیچ قفلی فعال نیست.\n") } else { for _,item:=range activeLocks { b.WriteString("├ "+item+"\n") } }
 b.WriteString("━━━━━━━━━━━━━━━━━━\n👋 <b>تنظیمات ورود کاربران</b>\n")
 if enabled,e:=groupGreetingEnabled(ctx,repo,"welcome_enabled"); e==nil && enabled { b.WriteString("├ خوشامدگویی: ✅ فعال\n") }
 b.WriteString("━━━━━━━━━━━━━━━━━━\n⚙️ <b>تنظیمات گروه</b>\n")
 mode:=advancedSetting(ctx,repo,warningModeSettingKey,"")
 if mode=="kick" || mode=="permanent_mute" || mode=="temporary_mute" {
  count,e:=strconv.Atoi(advancedSetting(ctx,repo,warningCountSettingKey,strconv.Itoa(defaultWarningCount))); if e!=nil || count<1 { count=defaultWarningCount }
  label:=map[string]string{"kick":"اخراج","permanent_mute":"سکوت دائم","temporary_mute":"سکوت موقت"}[mode]
  b.WriteString(fmt.Sprintf("├ حالت اخطار: %s\n├ تعداد اخطار: %s\n",label,persianDigits(strconv.Itoa(count))))
  if mode=="temporary_mute" { minutes,e:=strconv.Atoi(advancedSetting(ctx,repo,warningTemporaryMuteMinutesSettingKey,strconv.Itoa(defaultWarningTemporaryMuteMinutes))); if e!=nil || minutes<1 { minutes=defaultWarningTemporaryMuteMinutes }; b.WriteString(fmt.Sprintf("├ مدت سکوت موقت: %s\n",formatWarningMuteDuration(minutes))) }
 }
 var filterCount int
 if e:=db.QueryRowContext(ctx,"SELECT COUNT(*) FROM group_filter_words WHERE is_active=1").Scan(&filterCount); e==nil && filterCount>0 { b.WriteString(fmt.Sprintf("├ تعداد کلمات فیلتر: %s\n",persianDigits(strconv.Itoa(filterCount)))) }
 b.WriteString("━━━━━━━━━━━━━━━━━━\n🆔 <b>شناسه عددی گروه</b>\n<code>"+strconv.FormatInt(c.Chat().ID,10)+"</code>\n━━━━━━━━━━━━━━━━━━\n<b>🐺 Wolf Security</b>")
 return true,h.replyGroup(c,b.String())
}
