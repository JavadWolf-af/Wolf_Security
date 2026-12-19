package main

import (
 "context"
 "fmt"
 "reflect"
 "strconv"
 "strings"
 "time"
 tele "gopkg.in/telebot.v4"
)

const (
 mediaLockPermanentKey="media_lock_permanent"
 mediaLockUntilKey="media_lock_until"
 mediaTemporaryCommandMinutesKey="media_temporary_command_minutes"
)
type mediaLockCommand struct { kind string; minutes int64; matched bool }

func parseMediaDuration(raw string)(int64,bool) {
 f:=strings.Fields(strings.ToLower(strings.TrimSpace(raw))); if len(f)==0 || len(f)>2 { return 0,false }
 n,e:=strconv.ParseInt(normalizeTelegramDigits(f[0]),10,64); if e!=nil || n<=0 { return 0,false }
 unit:="m"; if len(f)==2 { unit=f[1] }
 switch unit {
 case "m","دقیقه","دقيقه":
 case "h","ساعت": if n>8760 { return 0,false }; n*=60
 case "d","روز": if n>365 { return 0,false }; n*=1440
 default: return 0,false
 }
 if n>525600 { return 0,false }; return n,true
}
func parseMediaLockCommand(raw string) mediaLockCommand {
 s:=strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(normalizeTelegramDigits(raw)))," "))
 switch s { case "بازکردن رسانه","باز کردن رسانه","unlock media","unlock tmedia": return mediaLockCommand{kind:"unlock",matched:true}; case "قفل رسانه","lock media": return mediaLockCommand{kind:"permanent",matched:true} }
 var prefix,kind string
 switch { case strings.HasPrefix(s,"قفل رسانه موقت "): prefix,kind="قفل رسانه موقت ","temporary"; case strings.HasPrefix(s,"lock tmedia "): prefix,kind="lock tmedia ","temporary"; case strings.HasPrefix(s,"قفل رسانه "): prefix,kind="قفل رسانه ","timed"; case strings.HasPrefix(s,"lock media "): prefix,kind="lock media ","timed"; default:return mediaLockCommand{} }
 minutes,ok:=parseMediaDuration(strings.TrimSpace(strings.TrimPrefix(s,prefix))); if !ok{return mediaLockCommand{}}
 return mediaLockCommand{kind:kind,minutes:minutes,matched:true}
}
func (h *Handler) handleMediaLockCommand(c tele.Context)(bool,error) {
 if c==nil || c.Message()==nil || c.Chat()==nil || c.Sender()==nil || !isGroupChat(c.Chat()) { return false,nil }
 cmd:=parseMediaLockCommand(c.Message().Text); if !cmd.matched{return false,nil}
 ctx,cancel:=context.WithTimeout(context.Background(),8*time.Second); defer cancel()
 role,e:=h.groupRole(ctx,c.Chat().ID,c.Sender().ID)
 if e!=nil || (role!=groupRoleSuperOwner && role!=groupRoleGroupOwner && role!=groupRoleBotOwner && role!=groupRoleAdmin) { return true,h.replyGroup(c,"⛔ فقط مقام‌های مجاز گروه می‌توانند قفل رسانه را تغییر دهند.") }
 if role==groupRoleSuperOwner { if e:=h.groups.Provision(ctx,c.Chat().ID); e!=nil{return true,h.replyGroup(c,"❌ آماده‌سازی تنظیمات گروه ناموفق بود.")} }
 db,e:=h.groups.Open(ctx,c.Chat().ID); if e!=nil{return true,h.replyGroup(c,"❌ دسترسی به تنظیمات گروه ناموفق بود.")}
 repo:=NewModerationRepository(db)
 if cmd.kind=="unlock" {
  for _,kv:=range [][2]string{{mediaLockPermanentKey,"off"},{mediaLockUntilKey,"0"},{mediaTemporaryCommandMinutesKey,"0"},{temporaryMediaEnabledKey,"off"}} { if e:=repo.setGroupSetting(ctx,kv[0],kv[1]);e!=nil{return true,h.replyGroup(c,"❌ ذخیره وضعیت قفل رسانه ناموفق بود.")} }
  return true,h.replyGroup(c,"🎉 <b>محدودیت رسانه غیرفعال گردید 🧊</b>\n🔓 محدودیت ارسال رسانه برداشته شد و کاربران عادی می‌توانند رسانه ارسال کنند.\n\n🐺 <b>Wolf Security</b>")
 }
 switch cmd.kind {
 case "permanent": e=repo.setGroupSetting(ctx,mediaLockPermanentKey,"on")
 case "timed": e=repo.setGroupSetting(ctx,mediaLockUntilKey,strconv.FormatInt(time.Now().Add(time.Duration(cmd.minutes)*time.Minute).Unix(),10))
 case "temporary": e=repo.setGroupSetting(ctx,mediaTemporaryCommandMinutesKey,strconv.FormatInt(cmd.minutes,10))
 }
 if e!=nil{return true,h.replyGroup(c,"❌ ذخیره وضعیت قفل رسانه ناموفق بود.")}
 description:="🔒 ارسال رسانه برای کاربران عادی گروه ممنوع شد."
 if cmd.kind=="timed" { description=fmt.Sprintf("🔒 ارسال رسانه برای کاربران عادی به مدت %s محدود شد.",formatWarningMuteDuration(int(cmd.minutes))) }
 if cmd.kind=="temporary" { description=fmt.Sprintf("⏳ رسانه‌های کاربران عادی پس از %s از زمان ارسال حذف می‌شوند.",formatWarningMuteDuration(int(cmd.minutes))) }
 return true,h.replyGroup(c,"🎉 <b>محدودیت رسانه فعال گردید 🧊</b>\n"+description+"\n\n🐺 <b>Wolf Security</b>")
}
func isMediaLockMessage(msg *tele.Message)bool {
 if msg==nil{return false}; v:=reflect.ValueOf(msg); if v.Kind()==reflect.Ptr{v=v.Elem()}
 for _,field:=range []string{"Photo","Video","Audio","Document","Animation","Sticker","Voice","VideoNote"} { if !fieldIsZero(v,field){return true} }; return false
}
func mediaTimedLockActive(ctx context.Context,repo *ModerationRepository,now time.Time)bool {
 value,e:=repo.groupSetting(ctx,mediaLockUntilKey); if e!=nil{return false}; until,e:=strconv.ParseInt(strings.TrimSpace(value),10,64); return e==nil && until>now.Unix()
}
func mediaTemporaryCommandActive(ctx context.Context,repo *ModerationRepository)bool {
 value,e:=repo.groupSetting(ctx,mediaTemporaryCommandMinutesKey); if e!=nil{return false}; n,e:=strconv.ParseInt(strings.TrimSpace(value),10,64); return e==nil && n>0
}
func (h *Handler) enforceMediaCommandLocks(ctx context.Context,repo *ModerationRepository,c tele.Context)(bool,error) {
 if c==nil || c.Message()==nil || c.Sender()==nil || !isMediaLockMessage(c.Message()){return false,nil}
 if advancedSettingOn(ctx,repo,mediaLockPermanentKey)||mediaTimedLockActive(ctx,repo,time.Now()) {
  if e:=c.Delete();e!=nil && h.log!=nil { h.log.Warn("delete media blocked by media lock","group_id",c.Chat().ID,"message_id",c.Message().ID,"error",e) }; return true,nil
 }
 if mediaTemporaryCommandActive(ctx,repo) {
  minutes,_:=strconv.Atoi(advancedSetting(ctx,repo,mediaTemporaryCommandMinutesKey,"0"))
  if minutes>0 { if e:=repo.Schedule(ctx,"delete_message",int64(c.Message().ID),c.Sender().ID,time.Now().Add(time.Duration(minutes)*time.Minute).Unix());e!=nil && h.log!=nil { h.log.Warn("schedule temporary media deletion","group_id",c.Chat().ID,"message_id",c.Message().ID,"error",e) } }
 }
 return false,nil
}
