package handlers

import (
	"testing"

	"github.com/JavadWolf-af/Wolf_Security/internal/moderation"
	tele "gopkg.in/telebot.v4"
)

func TestMutePermissionSnapshotRoundTripPreservesAllChatPermissions(t *testing.T) {
	original := tele.Rights{
		CanSendMessages: true, CanSendAudios: false, CanSendDocuments: true,
		CanSendPhotos: false, CanSendVideos: true, CanSendVideoNotes: false,
		CanSendVoiceNotes: true, CanSendPolls: false, CanSendOther: true,
		CanAddPreviews: false, CanReactToMessages: true, CanEditTag: false,
		CanChangeInfo: true, CanInviteUsers: false, CanPinMessages: true,
		CanManageTopics: false, Independent: false,
	}

	snapshot := muteSnapshotFromRights(original)
	restored := rightsFromMuteSnapshot(snapshot)

	if muteSnapshotFromRights(restored) != snapshot {
		t.Fatalf("restored permissions differ from original snapshot:\n got: %#v\nwant: %#v", muteSnapshotFromRights(restored), snapshot)
	}
	if !restored.Independent {
		t.Fatal("restored permissions must be independent to preserve each saved permission exactly")
	}
}

func TestMutedMemberRightsDisableEveryMemberPermission(t *testing.T) {
	snapshot := muteSnapshotFromRights(mutedMemberRights())
	if !snapshot.AllDenied() {
		t.Fatalf("mute rights must disable all member permissions; got %#v", snapshot)
	}
}

func TestAllDeniedSnapshotRecognizesLegacyMute(t *testing.T) {
	var snapshot moderation.MutePermissionSnapshot
	if !snapshot.AllDenied() {
		t.Fatal("zero-value permission snapshot should be recognized as all denied")
	}
	snapshot.CanEditTag = true
	if snapshot.AllDenied() {
		t.Fatal("snapshot with any allowed permission must not be treated as legacy full mute")
	}
}

func TestDecodeDefaultMemberRightsUsesTelegramOptionalFieldDefaults(t *testing.T) {
	rights, err := decodeDefaultMemberRights([]byte(`{"ok":true,"result":{"permissions":{"can_send_messages":true,"can_pin_messages":true}}}`))
	if err != nil {
		t.Fatalf("decodeDefaultMemberRights returned error: %v", err)
	}
	if !rights.CanReactToMessages {
		t.Fatal("omitted can_react_to_messages must default to can_send_messages")
	}
	if !rights.CanEditTag {
		t.Fatal("omitted can_edit_tag must default to can_pin_messages")
	}
	if !rights.CanManageTopics {
		t.Fatal("omitted can_manage_topics must default to can_pin_messages")
	}
}

func TestDecodeDefaultMemberRightsPreservesExplicitFalse(t *testing.T) {
	rights, err := decodeDefaultMemberRights([]byte(`{"ok":true,"result":{"permissions":{"can_send_messages":true,"can_pin_messages":true,"can_react_to_messages":false,"can_edit_tag":false,"can_manage_topics":false}}}`))
	if err != nil {
		t.Fatalf("decodeDefaultMemberRights returned error: %v", err)
	}
	if rights.CanReactToMessages || rights.CanEditTag || rights.CanManageTopics {
		t.Fatalf("explicit false permissions must remain false: %#v", rights)
	}
}

func TestDecodeDefaultMemberRightsTreatsMissingPermissionsAsUnrestricted(t *testing.T) {
	rights, err := decodeDefaultMemberRights([]byte(`{"ok":true,"result":{"id":-100123,"type":"supergroup"}}`))
	if err != nil {
		t.Fatalf("decodeDefaultMemberRights returned error: %v", err)
	}
	if !rights.CanSendMessages || !rights.CanChangeInfo || !rights.CanInviteUsers || !rights.CanPinMessages || !rights.CanManageTopics || !rights.CanEditTag || !rights.CanReactToMessages {
		t.Fatalf("expected all member permissions to be enabled when group permissions are absent: %#v", rights)
	}
}

func TestDecodeDefaultMemberRightsUsesTelegramRawResultEnvelope(t *testing.T) {
	rights, err := decodeDefaultMemberRights([]byte(`{"ok":true,"result":{"id":-100123,"permissions":{"can_send_messages":true,"can_send_audios":false,"can_send_documents":true,"can_send_photos":false,"can_send_videos":true,"can_send_video_notes":false,"can_send_voice_notes":true,"can_send_polls":false,"can_send_other_messages":true,"can_add_web_page_previews":false,"can_change_info":false,"can_invite_users":true,"can_pin_messages":false}}}`))
	if err != nil {
		t.Fatalf("decodeDefaultMemberRights returned error: %v", err)
	}
	if !rights.CanSendMessages || rights.CanSendAudios || !rights.CanSendDocuments || rights.CanSendPhotos ||
		!rights.CanSendVideos || rights.CanSendVideoNotes || !rights.CanSendVoiceNotes || rights.CanSendPolls ||
		!rights.CanSendOther || rights.CanAddPreviews || rights.CanChangeInfo || !rights.CanInviteUsers || rights.CanPinMessages {
		t.Fatalf("decoded group defaults do not preserve explicit permission values: %#v", rights)
	}
	if !rights.CanReactToMessages || rights.CanEditTag || rights.CanManageTopics {
		t.Fatalf("documented defaults for omitted newer permissions were not applied: %#v", rights)
	}
}

func TestDecodeDefaultMemberRightsRejectsMissingRawResultEnvelope(t *testing.T) {
	if _, err := decodeDefaultMemberRights([]byte(`{"permissions":{"can_send_messages":true}}`)); err == nil {
		t.Fatal("expected missing Bot API result envelope to be rejected")
	}
}
