package handlers

import (
	"encoding/json"
	"fmt"

	"github.com/JavadWolf-af/Wolf_Security/internal/moderation"
	tele "gopkg.in/telebot.v4"
)

func muteSnapshotFromRights(rights tele.Rights) moderation.MutePermissionSnapshot {
	return moderation.MutePermissionSnapshot{
		CanSendMessages:    rights.CanSendMessages,
		CanSendAudios:      rights.CanSendAudios,
		CanSendDocuments:   rights.CanSendDocuments,
		CanSendPhotos:      rights.CanSendPhotos,
		CanSendVideos:      rights.CanSendVideos,
		CanSendVideoNotes:  rights.CanSendVideoNotes,
		CanSendVoiceNotes:  rights.CanSendVoiceNotes,
		CanSendPolls:       rights.CanSendPolls,
		CanSendOther:       rights.CanSendOther,
		CanAddPreviews:     rights.CanAddPreviews,
		CanReactToMessages: rights.CanReactToMessages,
		CanEditTag:         rights.CanEditTag,
		CanChangeInfo:      rights.CanChangeInfo,
		CanInviteUsers:     rights.CanInviteUsers,
		CanPinMessages:     rights.CanPinMessages,
		CanManageTopics:    rights.CanManageTopics,
	}
}

func rightsFromMuteSnapshot(snapshot moderation.MutePermissionSnapshot) tele.Rights {
	return tele.Rights{
		CanSendMessages:    snapshot.CanSendMessages,
		CanSendAudios:      snapshot.CanSendAudios,
		CanSendDocuments:   snapshot.CanSendDocuments,
		CanSendPhotos:      snapshot.CanSendPhotos,
		CanSendVideos:      snapshot.CanSendVideos,
		CanSendVideoNotes:  snapshot.CanSendVideoNotes,
		CanSendVoiceNotes:  snapshot.CanSendVoiceNotes,
		CanSendPolls:       snapshot.CanSendPolls,
		CanSendOther:       snapshot.CanSendOther,
		CanAddPreviews:     snapshot.CanAddPreviews,
		CanReactToMessages: snapshot.CanReactToMessages,
		CanEditTag:         snapshot.CanEditTag,
		CanChangeInfo:      snapshot.CanChangeInfo,
		CanInviteUsers:     snapshot.CanInviteUsers,
		CanPinMessages:     snapshot.CanPinMessages,
		CanManageTopics:    snapshot.CanManageTopics,
		// These permissions are independent in the snapshot; do not let one
		// permission imply or overwrite another during restoration.
		Independent: true,
	}
}

func allAllowedMemberRights() tele.Rights {
	return tele.Rights{
		CanSendMessages: true, CanSendAudios: true, CanSendDocuments: true,
		CanSendPhotos: true, CanSendVideos: true, CanSendVideoNotes: true,
		CanSendVoiceNotes: true, CanSendPolls: true, CanSendOther: true,
		CanAddPreviews: true, CanReactToMessages: true, CanEditTag: true,
		CanChangeInfo: true, CanInviteUsers: true, CanPinMessages: true,
		CanManageTopics: true, Independent: true,
	}
}

func mutedMemberRights() tele.Rights {
	return tele.Rights{Independent: true}
}

type chatPermissions struct {
	CanSendMessages    *bool `json:"can_send_messages"`
	CanSendAudios      *bool `json:"can_send_audios"`
	CanSendDocuments   *bool `json:"can_send_documents"`
	CanSendPhotos      *bool `json:"can_send_photos"`
	CanSendVideos      *bool `json:"can_send_videos"`
	CanSendVideoNotes  *bool `json:"can_send_video_notes"`
	CanSendVoiceNotes  *bool `json:"can_send_voice_notes"`
	CanSendPolls       *bool `json:"can_send_polls"`
	CanSendOther       *bool `json:"can_send_other_messages"`
	CanAddPreviews     *bool `json:"can_add_web_page_previews"`
	CanReactToMessages *bool `json:"can_react_to_messages"`
	CanEditTag         *bool `json:"can_edit_tag"`
	CanChangeInfo      *bool `json:"can_change_info"`
	CanInviteUsers     *bool `json:"can_invite_users"`
	CanPinMessages     *bool `json:"can_pin_messages"`
	CanManageTopics    *bool `json:"can_manage_topics"`
}

type getChatResponse struct {
	Result *struct {
		Permissions *chatPermissions `json:"permissions"`
	} `json:"result"`
}

// decodeDefaultMemberRights decodes the complete Bot API response returned by
// tele.Bot.Raw (which includes the outer {"ok":true,"result":...} envelope).
// It preserves explicit false values and applies only Telegram's documented
// defaults for the three newer optional permission flags.
func decodeDefaultMemberRights(raw []byte) (tele.Rights, error) {
	var response getChatResponse
	if err := json.Unmarshal(raw, &response); err != nil {
		return tele.Rights{}, fmt.Errorf("خواندن پاسخ getChat ناموفق بود: %w", err)
	}
	if response.Result == nil {
		return tele.Rights{}, fmt.Errorf("پاسخ getChat فاقد result است")
	}
	if response.Result.Permissions == nil {
		// Telegram omits Chat.permissions when the chat has no custom default
		// restrictions. In that case regular members have unrestricted rights.
		return allAllowedMemberRights(), nil
	}
	p := response.Result.Permissions
	sendMessages := boolOrDefault(p.CanSendMessages, false)
	pinMessages := boolOrDefault(p.CanPinMessages, false)
	return tele.Rights{
		CanSendMessages:    sendMessages,
		CanSendAudios:      boolOrDefault(p.CanSendAudios, false),
		CanSendDocuments:   boolOrDefault(p.CanSendDocuments, false),
		CanSendPhotos:      boolOrDefault(p.CanSendPhotos, false),
		CanSendVideos:      boolOrDefault(p.CanSendVideos, false),
		CanSendVideoNotes:  boolOrDefault(p.CanSendVideoNotes, false),
		CanSendVoiceNotes:  boolOrDefault(p.CanSendVoiceNotes, false),
		CanSendPolls:       boolOrDefault(p.CanSendPolls, false),
		CanSendOther:       boolOrDefault(p.CanSendOther, false),
		CanAddPreviews:     boolOrDefault(p.CanAddPreviews, false),
		CanReactToMessages: boolOrDefault(p.CanReactToMessages, sendMessages),
		CanEditTag:         boolOrDefault(p.CanEditTag, pinMessages),
		CanChangeInfo:      boolOrDefault(p.CanChangeInfo, false),
		CanInviteUsers:     boolOrDefault(p.CanInviteUsers, false),
		CanPinMessages:     pinMessages,
		CanManageTopics:    boolOrDefault(p.CanManageTopics, pinMessages),
		Independent:        true,
	}, nil
}

// defaultMemberRights reads the raw getChat payload so optional permission
// fields remain distinguishable from explicit false values.
func (h *Handler) defaultMemberRights(groupID int64) (tele.Rights, error) {
	raw, err := h.bot.Raw("getChat", map[string]int64{"chat_id": groupID})
	if err != nil {
		return tele.Rights{}, fmt.Errorf("دریافت دسترسی‌های پیش‌فرض گروه ناموفق بود: %w", err)
	}
	return decodeDefaultMemberRights(raw)
}

func boolOrDefault(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}

// captureOriginalMemberRights captures custom restrictions when they exist;
// otherwise it uses the group's current default permissions.
func (h *Handler) captureOriginalMemberRights(groupID int64, member *tele.ChatMember) (moderation.MutePermissionSnapshot, error) {
	if member != nil && member.Role == tele.Restricted {
		current := muteSnapshotFromRights(member.Rights)
		if !current.AllDenied() {
			return current, nil
		}
		// Older Wolf Security versions muted users without saving permissions.
		// Their all-false rights are indistinguishable from that legacy mute,
		// so use the group's current default permissions as the safest recovery.
	}
	defaults, err := h.defaultMemberRights(groupID)
	if err != nil {
		return moderation.MutePermissionSnapshot{}, err
	}
	return muteSnapshotFromRights(defaults), nil
}
