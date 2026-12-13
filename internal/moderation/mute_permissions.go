package moderation

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// MutePermissionSnapshot stores the exact ChatPermissions that were in effect
// immediately before Wolf Security muted a member. It is stored per group so
// manual and scheduled unmute operations can restore the same permissions.
type MutePermissionSnapshot struct {
	CanSendMessages    bool `json:"can_send_messages"`
	CanSendAudios      bool `json:"can_send_audios"`
	CanSendDocuments   bool `json:"can_send_documents"`
	CanSendPhotos      bool `json:"can_send_photos"`
	CanSendVideos      bool `json:"can_send_videos"`
	CanSendVideoNotes  bool `json:"can_send_video_notes"`
	CanSendVoiceNotes  bool `json:"can_send_voice_notes"`
	CanSendPolls       bool `json:"can_send_polls"`
	CanSendOther       bool `json:"can_send_other_messages"`
	CanAddPreviews     bool `json:"can_add_web_page_previews"`
	CanReactToMessages bool `json:"can_react_to_messages"`
	CanEditTag         bool `json:"can_edit_tag"`
	CanChangeInfo      bool `json:"can_change_info"`
	CanInviteUsers     bool `json:"can_invite_users"`
	CanPinMessages     bool `json:"can_pin_messages"`
	CanManageTopics    bool `json:"can_manage_topics"`
}

// AllDenied reports whether every member permission was disabled. This is used
// only to identify legacy Wolf Security mutes created before snapshots existed.
func (p MutePermissionSnapshot) AllDenied() bool {
	return !p.CanSendMessages && !p.CanSendAudios && !p.CanSendDocuments &&
		!p.CanSendPhotos && !p.CanSendVideos && !p.CanSendVideoNotes &&
		!p.CanSendVoiceNotes && !p.CanSendPolls && !p.CanSendOther &&
		!p.CanAddPreviews && !p.CanReactToMessages && !p.CanEditTag &&
		!p.CanChangeInfo && !p.CanInviteUsers && !p.CanPinMessages &&
		!p.CanManageTopics
}

func (r *Repository) ensureMutePermissionTable(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS mute_permission_snapshots (
		user_id BIGINT NOT NULL PRIMARY KEY,
		permissions_json LONGTEXT NOT NULL,
		created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
		updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
	) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`)
	if err != nil {
		return fmt.Errorf("create mute permission snapshot table: %w", err)
	}
	return nil
}

// SaveMutePermissionSnapshot stores the first pre-mute permissions. A repeated
// mute must not overwrite the original snapshot with the already-muted rights.
func (r *Repository) SaveMutePermissionSnapshot(ctx context.Context, userID int64, snapshot MutePermissionSnapshot) error {
	if userID <= 0 {
		return errors.New("mute snapshot user ID must be positive")
	}
	if err := r.ensureMutePermissionTable(ctx); err != nil {
		return err
	}
	data, err := json.Marshal(snapshot)
	if err != nil {
		return fmt.Errorf("encode mute permission snapshot: %w", err)
	}
	_, err = r.db.ExecContext(ctx, `INSERT IGNORE INTO mute_permission_snapshots (user_id, permissions_json)
		VALUES (?, ?)`, userID, string(data))
	if err != nil {
		return fmt.Errorf("save mute permission snapshot: %w", err)
	}
	return nil
}

// FindMutePermissionSnapshot returns nil when the user has no saved snapshot.
func (r *Repository) FindMutePermissionSnapshot(ctx context.Context, userID int64) (*MutePermissionSnapshot, error) {
	if userID <= 0 {
		return nil, errors.New("mute snapshot user ID must be positive")
	}
	if err := r.ensureMutePermissionTable(ctx); err != nil {
		return nil, err
	}
	var data string
	err := r.db.QueryRowContext(ctx, `SELECT permissions_json FROM mute_permission_snapshots WHERE user_id=?`, userID).Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read mute permission snapshot: %w", err)
	}
	var snapshot MutePermissionSnapshot
	if err := json.Unmarshal([]byte(data), &snapshot); err != nil {
		return nil, fmt.Errorf("decode mute permission snapshot: %w", err)
	}
	return &snapshot, nil
}

func (r *Repository) DeleteMutePermissionSnapshot(ctx context.Context, userID int64) error {
	if userID <= 0 {
		return errors.New("mute snapshot user ID must be positive")
	}
	if err := r.ensureMutePermissionTable(ctx); err != nil {
		return err
	}
	if _, err := r.db.ExecContext(ctx, `DELETE FROM mute_permission_snapshots WHERE user_id=?`, userID); err != nil {
		return fmt.Errorf("delete mute permission snapshot: %w", err)
	}
	return nil
}
