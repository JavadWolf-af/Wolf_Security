package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	tele "gopkg.in/telebot.v4"
	"html"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Source: group_stats.go
const (
	groupStatsTrackingSinceKey = "group_stats_tracking_since"
	groupStatsSchedulesKey     = "group_stats_schedules"
	groupStatsSchedulerEvery   = 30 * time.Second
	groupStatsMaxSchedules     = 5
	groupStatsDedupeRetention  = 14 * 24 * time.Hour
)

var (
	groupStatsSchemaReady sync.Map
	groupStatsLocation, _ = time.LoadLocation("Asia/Tehran")
)

type groupStatsSchedule struct {
	Frequency string `json:"frequency"`
	Hour      int    `json:"hour"`
	Minute    int    `json:"minute"`
	Format    string `json:"format"`
	LastRun   string `json:"last_run,omitempty"`
}

type groupStatsCommand struct {
	Kind      string
	OwnerOnly bool
	Args      []string
}

type groupStatsTotals struct {
	Messages          int64
	Text              int64
	Media             int64
	Photos            int64
	Videos            int64
	Files             int64
	Audio             int64
	Voice             int64
	Stickers          int64
	Other             int64
	Active            int64
	GroupMembers      int64
	GroupMembersKnown bool
	Joins             int64
	Leaves            int64
}

type groupStatsMember struct {
	UserID   int64
	Username string
	Name     string
	Messages int64
	Text     int64
	Media    int64
}

type groupStatsInviter struct {
	UserID   int64
	Username string
	Name     string
	Count    int64
}

func statsLocation() *time.Location {
	if groupStatsLocation != nil {
		return groupStatsLocation
	}
	return time.FixedZone("Asia/Tehran", 3*60*60+30*60)
}

func ensureGroupStatsTables(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return errors.New("group database is unavailable")
	}
	if _, ok := groupStatsSchemaReady.Load(db); ok {
		return nil
	}
	queries := []string{
		`CREATE TABLE IF NOT EXISTS group_activity_daily (
			activity_day DATE NOT NULL,
			user_id BIGINT NOT NULL,
			username VARCHAR(64) NOT NULL DEFAULT '',
			display_name VARCHAR(255) NOT NULL DEFAULT '',
			messages BIGINT NOT NULL DEFAULT 0,
			text_messages BIGINT NOT NULL DEFAULT 0,
			media_messages BIGINT NOT NULL DEFAULT 0,
			photo_messages BIGINT NOT NULL DEFAULT 0,
			video_messages BIGINT NOT NULL DEFAULT 0,
			file_messages BIGINT NOT NULL DEFAULT 0,
			audio_messages BIGINT NOT NULL DEFAULT 0,
			voice_messages BIGINT NOT NULL DEFAULT 0,
			sticker_messages BIGINT NOT NULL DEFAULT 0,
			other_messages BIGINT NOT NULL DEFAULT 0,
			PRIMARY KEY (activity_day, user_id),
			INDEX idx_group_activity_user_day (user_id, activity_day),
			INDEX idx_group_activity_day_messages (activity_day, messages)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS group_activity_message_dedupe (
			message_id BIGINT NOT NULL PRIMARY KEY,
			occurred_at_unix BIGINT NOT NULL,
			INDEX idx_group_activity_dedupe_date (occurred_at_unix)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS group_member_events (
			message_id BIGINT NOT NULL,
			user_id BIGINT NOT NULL,
			actor_id BIGINT NOT NULL DEFAULT 0,
			event_type VARCHAR(8) NOT NULL,
			event_day DATE NOT NULL,
			occurred_at_unix BIGINT NOT NULL,
			PRIMARY KEY (message_id, user_id, event_type),
			INDEX idx_group_member_event_day (event_day, event_type),
			INDEX idx_group_member_event_actor (actor_id, event_type, event_day)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	}
	for _, query := range queries {
		if _, err := db.ExecContext(ctx, query); err != nil {
			return fmt.Errorf("ensure group activity statistics schema: %w", err)
		}
	}
	groupStatsSchemaReady.Store(db, struct{}{})
	return nil
}

func (h *Handler) ensureGroupStatsTracking(ctx context.Context, groupID int64, db *sql.DB) error {
	if err := ensureGroupStatsTables(ctx, db); err != nil {
		return err
	}
	repo := NewModerationRepository(db)
	if advancedSetting(ctx, repo, groupStatsTrackingSinceKey, "") == "" {
		return repo.setGroupSetting(ctx, groupStatsTrackingSinceKey, strconv.FormatInt(time.Now().Unix(), 10))
	}
	return nil
}

func groupStatsMessageKind(msg *tele.Message) (kind string, isText, isMedia bool, ok bool) {
	if msg == nil {
		return "", false, false, false
	}
	// Service updates are not member activity messages.
	if msg.UserJoined != nil || len(msg.UsersJoined) > 0 || msg.UserLeft != nil ||
		msg.GroupCreated || msg.SuperGroupCreated || msg.ChannelCreated ||
		msg.MigrateTo != 0 || msg.MigrateFrom != 0 || msg.PinnedMessage != nil {
		return "", false, false, false
	}
	switch {
	case msg.Photo != nil:
		return "photo", msg.Caption != "", true, true
	case msg.Video != nil || msg.VideoNote != nil || msg.LivePhoto != nil:
		return "video", msg.Caption != "", true, true
	case msg.Document != nil || msg.Animation != nil:
		return "file", msg.Caption != "", true, true
	case msg.Audio != nil:
		return "audio", msg.Caption != "", true, true
	case msg.Voice != nil:
		return "voice", msg.Caption != "", true, true
	case msg.Sticker != nil:
		return "sticker", false, true, true
	case msg.Text != "":
		return "text", true, false, true
	case msg.Caption != "":
		return "text", true, false, true
	case msg.Contact != nil || msg.Location != nil || msg.Venue != nil ||
		msg.Poll != nil || msg.Game != nil || msg.Dice != nil || msg.Invoice != nil:
		return "other", false, false, true
	default:
		return "", false, false, false
	}
}

func (h *Handler) trackGroupActivityMessage(c tele.Context) {
	if h == nil || c == nil || c.Chat() == nil || c.Sender() == nil ||
		!isGroupChat(c.Chat()) || c.Sender().IsBot {
		return
	}
	msg := c.Message()
	kind, isText, isMedia, ok := groupStatsMessageKind(msg)
	if !ok || msg.ID <= 0 {
		return
	}
	// Wolf Security commands are operational traffic, not regular member activity.
	if strings.TrimSpace(msg.Text) != "" {
		if _, isStatsCommand := parseGroupStatsCommand(msg.Text); isStatsCommand || isWolfManagementCommandText(msg.Text) {
			return
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	if _, err := h.owners.FindByGroupChatID(ctx, c.Chat().ID); err != nil && !h.groups.IsProvisioned(c.Chat().ID) {
		return
	}
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		if h.log != nil {
			h.log.Warn("open group database for activity tracking", "group_id", c.Chat().ID, "error", err)
		}
		return
	}
	if err := h.ensureGroupStatsTracking(ctx, c.Chat().ID, db); err != nil {
		if h.log != nil {
			h.log.Warn("prepare group activity tracking", "group_id", c.Chat().ID, "error", err)
		}
		return
	}

	at := time.Now()
	if msg.Unixtime > 0 {
		at = time.Unix(msg.Unixtime, 0)
	}
	at = at.In(statsLocation())
	day := at.Format("2006-01-02")
	user := c.Sender()
	kindCounts := map[string]int{
		"photo": 0, "video": 0, "file": 0, "audio": 0,
		"voice": 0, "sticker": 0, "other": 0,
	}
	if _, exists := kindCounts[kind]; exists {
		kindCounts[kind] = 1
	}
	textCount, mediaCount := 0, 0
	if isText {
		textCount = 1
	}
	if isMedia {
		mediaCount = 1
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx,
		`INSERT IGNORE INTO group_activity_message_dedupe (message_id, occurred_at_unix) VALUES (?, ?)`,
		msg.ID, at.Unix())
	if err != nil {
		if h.log != nil {
			h.log.Warn("deduplicate group activity message", "group_id", c.Chat().ID, "message_id", msg.ID, "error", err)
		}
		return
	}
	inserted, err := result.RowsAffected()
	if err != nil || inserted == 0 {
		return
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO group_activity_daily
		(activity_day, user_id, username, display_name, messages, text_messages, media_messages,
		 photo_messages, video_messages, file_messages, audio_messages, voice_messages, sticker_messages, other_messages)
		VALUES (?, ?, ?, ?, 1, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON DUPLICATE KEY UPDATE
			username=VALUES(username), display_name=VALUES(display_name),
			messages=messages+1, text_messages=text_messages+VALUES(text_messages),
			media_messages=media_messages+VALUES(media_messages),
			photo_messages=photo_messages+VALUES(photo_messages),
			video_messages=video_messages+VALUES(video_messages),
			file_messages=file_messages+VALUES(file_messages),
			audio_messages=audio_messages+VALUES(audio_messages),
			voice_messages=voice_messages+VALUES(voice_messages),
			sticker_messages=sticker_messages+VALUES(sticker_messages),
			other_messages=other_messages+VALUES(other_messages)`,
		day, user.ID, user.Username, strings.TrimSpace(user.FirstName+" "+user.LastName),
		textCount, mediaCount, kindCounts["photo"], kindCounts["video"], kindCounts["file"],
		kindCounts["audio"], kindCounts["voice"], kindCounts["sticker"], kindCounts["other"])
	if err != nil {
		if h.log != nil {
			h.log.Warn("save group daily activity", "group_id", c.Chat().ID, "user_id", user.ID, "error", err)
		}
		return
	}
	if err := tx.Commit(); err != nil && h.log != nil {
		h.log.Warn("commit group activity", "group_id", c.Chat().ID, "message_id", msg.ID, "error", err)
		return
	}
	_ = NewModerationRepository(db).UpsertMember(ctx, Member{
		TelegramID: user.ID, Username: user.Username,
		Name: strings.TrimSpace(user.FirstName + " " + user.LastName),
	})
	// Keep the idempotency table bounded without adding a DELETE to every message.
	if at.Minute() == 0 && at.Second() < 5 {
		_, _ = db.ExecContext(ctx, `DELETE FROM group_activity_message_dedupe WHERE occurred_at_unix < ?`,
			at.Add(-groupStatsDedupeRetention).Unix())
	}
}

func (h *Handler) recordGroupMemberEvent(ctx context.Context, db *sql.DB, messageID int, user *tele.User, actorID int64, eventType string, at time.Time) {
	if db == nil || user == nil || user.IsBot || user.ID <= 0 ||
		messageID <= 0 || (eventType != "join" && eventType != "leave") {
		return
	}
	if actorID == user.ID {
		actorID = 0
	}
	if err := ensureGroupStatsTables(ctx, db); err != nil {
		if h.log != nil {
			h.log.Warn("prepare member event statistics", "error", err)
		}
		return
	}
	if at.IsZero() {
		at = time.Now()
	}
	at = at.In(statsLocation())
	_, err := db.ExecContext(ctx, `INSERT IGNORE INTO group_member_events
		(message_id, user_id, actor_id, event_type, event_day, occurred_at_unix)
		VALUES (?, ?, ?, ?, ?, ?)`, messageID, user.ID, actorID, eventType, at.Format("2006-01-02"), at.Unix())
	if err != nil && h.log != nil {
		h.log.Warn("record group membership activity", "user_id", user.ID, "event", eventType, "error", err)
	}
}

func normalizeGroupStatsCommand(raw string) string {
	value := strings.ToLower(strings.TrimSpace(normalizeTelegramDigits(raw)))
	value = strings.NewReplacer("\u200c", "", "\u200f", "", "\u200e", "", msgCentralizedCDED4617D27D54CD, msgCentralizedCC259E17D0F9F9CB, msgCentralizedCDCEAC17D2635190, msgCentralizedCC9C9417D15F0F32).Replace(value)
	return strings.Join(strings.Fields(value), " ")
}

func parseGroupStatsCommand(raw string) (groupStatsCommand, bool) {
	value := normalizeGroupStatsCommand(raw)
	switch value {
	case msgCentralizedB0453BF3C95604FA, "stats":
		return groupStatsCommand{Kind: "today"}, true
	case msgCentralized8378895A90742430, "addstats":
		return groupStatsCommand{Kind: "invites"}, true
	case msgCentralized73342A34CB2DED91, "rankstats":
		return groupStatsCommand{Kind: "roles"}, true
	case msgCentralized1AC0EAD130707EF3, msgCentralized7C31F8B9448F760F, "stats 30 mem":
		return groupStatsCommand{Kind: "top30"}, true
	case msgCentralized869CB5584E971461, "totalstats":
		return groupStatsCommand{Kind: "total"}, true
	case msgCentralizedDCE7B84B175C92D5, "weeklystats":
		return groupStatsCommand{Kind: "weekly"}, true
	case msgCentralized7CA0C09D8956B866, "userstats":
		return groupStatsCommand{Kind: "user"}, true
	case msgCentralized7191EC842C797A14, "remautostats":
		return groupStatsCommand{Kind: "remove_auto", OwnerOnly: true}, true
	case msgCentralized7043FCC53CF90FD1, "statsstatus":
		return groupStatsCommand{Kind: "auto_status", OwnerOnly: true}, true
	}
	fields := strings.Fields(value)
	if len(fields) >= 3 && fields[0] == msgCentralizedD98537905C3E2156 && fields[1] == msgCentralizedB0453BF3C95604FA && fields[2] == msgCentralized64ECD5FAAE4262AB {
		args := []string{}
		if len(fields) > 3 {
			args = fields[3:]
		}
		return groupStatsCommand{Kind: "set_auto", OwnerOnly: true, Args: args}, true
	}
	if len(fields) >= 1 && fields[0] == "setautostats" {
		args := []string{}
		if len(fields) > 1 {
			args = fields[1:]
		}
		return groupStatsCommand{Kind: "set_auto", OwnerOnly: true, Args: args}, true
	}
	return groupStatsCommand{}, false
}

func validGroupStatsSchedule(schedule groupStatsSchedule) bool {
	return (schedule.Frequency == "daily" || schedule.Frequency == "weekly") &&
		schedule.Hour >= 0 && schedule.Hour <= 23 &&
		schedule.Minute >= 0 && schedule.Minute <= 59 &&
		(schedule.Format == "short" || schedule.Format == "full")
}

func groupStatsScheduleKey(schedule groupStatsSchedule) string {
	return fmt.Sprintf("%s-%02d%02d", schedule.Frequency, schedule.Hour, schedule.Minute)
}

func loadGroupStatsSchedules(ctx context.Context, repo *ModerationRepository) ([]groupStatsSchedule, error) {
	raw, err := repo.groupSetting(ctx, groupStatsSchedulesKey)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && strings.TrimSpace(raw) == "") {
		return []groupStatsSchedule{}, nil
	}
	if err != nil {
		return nil, err
	}
	var schedules []groupStatsSchedule
	if err := json.Unmarshal([]byte(raw), &schedules); err != nil {
		return nil, fmt.Errorf("decode automatic statistics schedules: %w", err)
	}
	if len(schedules) > groupStatsMaxSchedules {
		return nil, errors.New("too many automatic statistics schedules")
	}
	seen := make(map[string]bool, len(schedules))
	for _, schedule := range schedules {
		key := groupStatsScheduleKey(schedule)
		if !validGroupStatsSchedule(schedule) || seen[key] {
			return nil, errors.New("invalid or duplicate automatic statistics schedule")
		}
		seen[key] = true
	}
	return schedules, nil
}

func saveGroupStatsSchedules(ctx context.Context, repo *ModerationRepository, schedules []groupStatsSchedule) error {
	if len(schedules) > groupStatsMaxSchedules {
		return errors.New(msgGroupStatsScheduleLimit)
	}
	seen := make(map[string]bool, len(schedules))
	for _, schedule := range schedules {
		key := groupStatsScheduleKey(schedule)
		if !validGroupStatsSchedule(schedule) || seen[key] {
			return errors.New(msgGroupStatsScheduleDuplicate)
		}
		seen[key] = true
	}
	sort.Slice(schedules, func(i, j int) bool {
		return groupStatsScheduleKey(schedules[i]) < groupStatsScheduleKey(schedules[j])
	})
	raw, err := json.Marshal(schedules)
	if err != nil {
		return err
	}
	return repo.setGroupSetting(ctx, groupStatsSchedulesKey, string(raw))
}

func parseGroupStatsSchedule(args []string) (groupStatsSchedule, error) {
	if len(args) < 2 || len(args) > 3 {
		return groupStatsSchedule{}, errors.New(msgGroupStatsScheduleNeedArgs)
	}
	frequency := strings.ToLower(strings.TrimSpace(args[0]))
	switch frequency {
	case msgGroupStatsFrequencyDaily:
		frequency = "daily"
	case msgCentralizedC02F4E9203BB77A4:
		frequency = "weekly"
	}
	clock := strings.Split(args[1], ":")
	if len(clock) != 2 {
		return groupStatsSchedule{}, errors.New(msgGroupStatsScheduleClockFormat)
	}
	hour, errHour := strconv.Atoi(normalizeTelegramDigits(clock[0]))
	minute, errMinute := strconv.Atoi(normalizeTelegramDigits(clock[1]))
	if errHour != nil || errMinute != nil {
		return groupStatsSchedule{}, errors.New(msgGroupStatsScheduleClockInvalid)
	}
	format := "full"
	if len(args) == 3 {
		format = strings.ToLower(strings.TrimSpace(args[2]))
		switch format {
		case msgGroupStatsFormatShort:
			format = "short"
		case msgGroupStatsFormatFull:
			format = "full"
		}
	}
	schedule := groupStatsSchedule{Frequency: frequency, Hour: hour, Minute: minute, Format: format}
	if !validGroupStatsSchedule(schedule) {
		return groupStatsSchedule{}, errors.New(msgGroupStatsScheduleInvalid)
	}
	return schedule, nil
}

func groupStatsScheduleLabel(schedule groupStatsSchedule) string {
	frequency := msgGroupStatsFrequencyDaily
	if schedule.Frequency == "weekly" {
		frequency = msgGroupStatsFrequencyWeekly
	}
	format := msgGroupStatsFormatFull
	if schedule.Format == "short" {
		format = msgGroupStatsFormatShort
	}
	return fmt.Sprintf(msgGroupStatsScheduleLabel, frequency,
		persianDigits(fmt.Sprintf("%02d:%02d", schedule.Hour, schedule.Minute)), format)
}

func groupStatsDayRange(now time.Time, days int) (string, string) {
	local := now.In(statsLocation())
	end := local.Format("2006-01-02")
	start := local.AddDate(0, 0, -(days - 1)).Format("2006-01-02")
	return start, end
}

func queryGroupStatsTotals(ctx context.Context, db *sql.DB, startDay, endDay string) (groupStatsTotals, error) {
	var totals groupStatsTotals
	err := db.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(messages),0), COALESCE(SUM(text_messages),0), COALESCE(SUM(media_messages),0),
		COALESCE(SUM(photo_messages),0), COALESCE(SUM(video_messages),0), COALESCE(SUM(file_messages),0),
		COALESCE(SUM(audio_messages),0), COALESCE(SUM(voice_messages),0),
		COALESCE(SUM(sticker_messages),0), COALESCE(SUM(other_messages),0), COUNT(DISTINCT user_id)
		FROM group_activity_daily WHERE activity_day BETWEEN ? AND ?`,
		startDay, endDay).Scan(&totals.Messages, &totals.Text, &totals.Media, &totals.Photos,
		&totals.Videos, &totals.Files, &totals.Audio, &totals.Voice, &totals.Stickers,
		&totals.Other, &totals.Active)
	if err != nil {
		return groupStatsTotals{}, err
	}
	err = db.QueryRowContext(ctx, `SELECT
		COALESCE(SUM(event_type='join'),0), COALESCE(SUM(event_type='leave'),0)
		FROM group_member_events WHERE event_day BETWEEN ? AND ?`, startDay, endDay).
		Scan(&totals.Joins, &totals.Leaves)
	return totals, err
}

func groupStatsTrackingLabel(ctx context.Context, db *sql.DB) string {
	raw := advancedSetting(ctx, NewModerationRepository(db), groupStatsTrackingSinceKey, "")
	unix, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || unix <= 0 {
		return msgGroupStatsTrackingNotStarted
	}
	return time.Unix(unix, 0).In(statsLocation()).Format("2006/01/02 15:04")
}

func decodeGroupStatsMemberCount(data []byte) (int64, error) {
	var response struct {
		Result int64 `json:"result"`
	}
	if err := json.Unmarshal(data, &response); err != nil {
		return 0, err
	}
	if response.Result < 0 {
		return 0, errors.New("Telegram returned a negative group member count")
	}
	return response.Result, nil
}

func (h *Handler) currentGroupStatsMemberCount(groupID int64) (int64, error) {
	data, err := h.bot.Raw("getChatMemberCount", map[string]string{
		"chat_id": strconv.FormatInt(groupID, 10),
	})
	if err != nil {
		return 0, err
	}
	return decodeGroupStatsMemberCount(data)
}

func groupStatsSummaryText(title, period string, totals groupStatsTotals, format, trackingSince string) string {
	var b strings.Builder
	fmt.Fprintf(&b, msgGroupStatsSummaryTitle, title)
	fmt.Fprintf(&b, msgGroupStatsSummaryPeriod, html.EscapeString(period))
	fmt.Fprintf(&b, msgGroupStatsSummaryMessages, persianDigits(strconv.FormatInt(totals.Messages, 10)))
	if totals.GroupMembersKnown {
		fmt.Fprintf(&b, msgGroupStatsSummaryGroupMembers, persianDigits(strconv.FormatInt(totals.GroupMembers, 10)))
	}
	fmt.Fprintf(&b, msgGroupStatsSummaryActive, persianDigits(strconv.FormatInt(totals.Active, 10)))
	fmt.Fprintf(&b, msgGroupStatsSummaryText, persianDigits(strconv.FormatInt(totals.Text, 10)))
	fmt.Fprintf(&b, msgGroupStatsSummaryMedia, persianDigits(strconv.FormatInt(totals.Media, 10)))
	if format == "full" {
		fmt.Fprintf(&b, msgGroupStatsSummaryPhotos, persianDigits(strconv.FormatInt(totals.Photos, 10)))
		fmt.Fprintf(&b, msgGroupStatsSummaryVideos, persianDigits(strconv.FormatInt(totals.Videos, 10)))
		fmt.Fprintf(&b, msgGroupStatsSummaryFiles, persianDigits(strconv.FormatInt(totals.Files, 10)))
		fmt.Fprintf(&b, msgGroupStatsSummaryAudio, persianDigits(strconv.FormatInt(totals.Audio, 10)))
		fmt.Fprintf(&b, msgGroupStatsSummaryVoice, persianDigits(strconv.FormatInt(totals.Voice, 10)))
		fmt.Fprintf(&b, msgGroupStatsSummaryStickers, persianDigits(strconv.FormatInt(totals.Stickers, 10)))
		fmt.Fprintf(&b, msgGroupStatsSummaryOther, persianDigits(strconv.FormatInt(totals.Other, 10)))
	}
	fmt.Fprintf(&b, msgGroupStatsSummaryJoins, persianDigits(strconv.FormatInt(totals.Joins, 10)))
	fmt.Fprintf(&b, msgGroupStatsSummaryLeaves, persianDigits(strconv.FormatInt(totals.Leaves, 10)))
	fmt.Fprintf(&b, msgGroupStatsSummaryTracking, html.EscapeString(trackingSince))
	return b.String()
}

func queryGroupStatsTopUsers(ctx context.Context, db *sql.DB, startDay, endDay string, limit int) ([]groupStatsMember, error) {
	rows, err := db.QueryContext(ctx, `SELECT user_id, MAX(username), MAX(display_name),
		SUM(messages), SUM(text_messages), SUM(media_messages)
		FROM group_activity_daily WHERE activity_day BETWEEN ? AND ?
		GROUP BY user_id ORDER BY SUM(messages) DESC, user_id ASC LIMIT ?`,
		startDay, endDay, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]groupStatsMember, 0, limit)
	for rows.Next() {
		var item groupStatsMember
		if err := rows.Scan(&item.UserID, &item.Username, &item.Name, &item.Messages, &item.Text, &item.Media); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

func groupStatsMemberName(member groupStatsMember) string {
	name := strings.TrimSpace(member.Name)
	if name == "" && member.Username != "" {
		name = "@" + strings.TrimPrefix(member.Username, "@")
	}
	if name == "" {
		name = fmt.Sprintf(msgGroupStatsUnknownMemberName, member.UserID)
	}
	return html.EscapeString(name)
}

func groupStatsTopUsersText(ctx context.Context, db *sql.DB, startDay, endDay string, limit int) (string, error) {
	members, err := queryGroupStatsTopUsers(ctx, db, startDay, endDay, limit)
	if err != nil {
		return "", err
	}
	if len(members) == 0 {
		return msgGroupStatsNoActivity, nil
	}
	var b strings.Builder
	b.WriteString(msgGroupStatsTopMembersHeading)
	for i, member := range members {
		fmt.Fprintf(&b, msgGroupStatsTopMemberRow,
			persianDigits(strconv.Itoa(i+1)), groupStatsMemberName(member),
			persianDigits(strconv.FormatInt(member.UserID, 10)),
			persianDigits(strconv.FormatInt(member.Messages, 10)),
			persianDigits(strconv.FormatInt(member.Text, 10)),
			persianDigits(strconv.FormatInt(member.Media, 10)))
	}
	return b.String(), nil
}

func queryGroupStatsInviters(ctx context.Context, db *sql.DB, startDay, endDay string, limit int) ([]groupStatsInviter, int64, error) {
	rows, err := db.QueryContext(ctx, `SELECT e.actor_id, COALESCE(MAX(m.username),''), COALESCE(MAX(m.display_name),''), COUNT(*) AS invited
		FROM group_member_events e
		LEFT JOIN members m ON m.telegram_id=e.actor_id
		WHERE e.event_type='join' AND e.actor_id>0 AND e.event_day BETWEEN ? AND ?
		GROUP BY e.actor_id ORDER BY invited DESC, e.actor_id ASC LIMIT ?`, startDay, endDay, limit)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	result := make([]groupStatsInviter, 0, limit)
	for rows.Next() {
		var item groupStatsInviter
		if err := rows.Scan(&item.UserID, &item.Username, &item.Name, &item.Count); err != nil {
			return nil, 0, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}
	var unknown int64
	err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_member_events
		WHERE event_type='join' AND actor_id=0 AND event_day BETWEEN ? AND ?`, startDay, endDay).Scan(&unknown)
	return result, unknown, err
}

func groupStatsInvitersText(ctx context.Context, db *sql.DB, startDay, endDay, period string) (string, error) {
	items, unknown, err := queryGroupStatsInviters(ctx, db, startDay, endDay, 10)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, msgGroupStatsInviteReportTitle, html.EscapeString(period))
	if len(items) == 0 {
		b.WriteString(msgGroupStatsInviteNoAttribution)
	} else {
		for i, item := range items {
			name := strings.TrimSpace(item.Name)
			if name == "" && item.Username != "" {
				name = "@" + strings.TrimPrefix(item.Username, "@")
			}
			if name == "" {
				name = fmt.Sprintf(msgGroupStatsUnknownMemberName, item.UserID)
			}
			fmt.Fprintf(&b, msgGroupStatsInviteRow,
				persianDigits(strconv.Itoa(i+1)), html.EscapeString(name),
				persianDigits(strconv.FormatInt(item.UserID, 10)),
				persianDigits(strconv.FormatInt(item.Count, 10)))
		}
	}
	fmt.Fprintf(&b, msgGroupStatsInviteUnknown,
		persianDigits(strconv.FormatInt(unknown, 10)))
	return b.String(), nil
}

func (h *Handler) groupStatsRolesText(ctx context.Context, db *sql.DB, groupID int64) (string, error) {
	repo := NewModerationRepository(db)
	var groupOwnerID int64
	if owner, err := h.owners.FindByGroupChatID(ctx, groupID); err == nil && owner.Active {
		groupOwnerID = owner.TelegramID
	}
	botOwners, err := repo.ListBotOwners(ctx, 500)
	if err != nil {
		return "", err
	}
	adminRows, err := db.QueryContext(ctx, `SELECT telegram_id FROM admins
		WHERE expires_at_unix IS NULL OR expires_at_unix>UNIX_TIMESTAMP()`)
	if err != nil {
		return "", err
	}
	adminIDs := make([]int64, 0)
	for adminRows.Next() {
		var id int64
		if err := adminRows.Scan(&id); err != nil {
			_ = adminRows.Close()
			return "", err
		}
		adminIDs = append(adminIDs, id)
	}
	if err := adminRows.Err(); err != nil {
		_ = adminRows.Close()
		return "", err
	}
	_ = adminRows.Close()
	specialRows, err := db.QueryContext(ctx, `SELECT telegram_id FROM special_members
		WHERE expires_at_unix IS NULL OR expires_at_unix>UNIX_TIMESTAMP()`)
	if err != nil {
		return "", err
	}
	specialIDs := make([]int64, 0)
	for specialRows.Next() {
		var id int64
		if err := specialRows.Scan(&id); err != nil {
			_ = specialRows.Close()
			return "", err
		}
		specialIDs = append(specialIDs, id)
	}
	if err := specialRows.Err(); err != nil {
		_ = specialRows.Close()
		return "", err
	}
	_ = specialRows.Close()

	unique := make(map[int64]struct{})
	add := func(id int64) {
		if id > 0 {
			unique[id] = struct{}{}
		}
	}
	add(groupOwnerID)
	if h.cfg.SuperOwnerID > 0 {
		add(h.cfg.SuperOwnerID)
	}
	for _, member := range botOwners {
		add(member.TelegramID)
	}
	for _, id := range adminIDs {
		add(id)
	}
	for _, id := range specialIDs {
		add(id)
	}
	return fmt.Sprintf(msgGroupStatsRolesReport,
		persianDigits(strconv.FormatInt(boolCount(groupOwnerID > 0), 10)),
		persianDigits(strconv.FormatInt(boolCount(h.cfg.SuperOwnerID > 0), 10)),
		persianDigits(strconv.Itoa(len(botOwners))), persianDigits(strconv.Itoa(len(adminIDs))),
		persianDigits(strconv.Itoa(len(specialIDs))), persianDigits(strconv.Itoa(len(unique)))), nil
}

func boolCount(value bool) int64 {
	if value {
		return 1
	}
	return 0
}

func (h *Handler) groupStatsUserText(ctx context.Context, db *sql.DB, user *tele.User, trackingSince string) (string, error) {
	if user == nil || user.IsBot {
		return msgGroupStatsUserReplyOnly, nil
	}
	start, end := groupStatsDayRange(time.Now(), 7)
	var item groupStatsMember
	var activeDays int64
	err := db.QueryRowContext(ctx, `SELECT COALESCE(SUM(messages),0), COALESCE(SUM(text_messages),0),
		COALESCE(SUM(media_messages),0), COUNT(DISTINCT activity_day),
		MAX(username), MAX(display_name)
		FROM group_activity_daily WHERE user_id=? AND activity_day BETWEEN ? AND ?`,
		user.ID, start, end).Scan(&item.Messages, &item.Text, &item.Media, &activeDays, &item.Username, &item.Name)
	if err != nil {
		return "", err
	}
	if item.Messages == 0 {
		return fmt.Sprintf(msgGroupStatsUserNoActivity,
			groupStatsMemberName(groupStatsMember{UserID: user.ID, Username: user.Username, Name: user.FirstName + " " + user.LastName}),
			html.EscapeString(trackingSince)), nil
	}
	var rank int64
	err = db.QueryRowContext(ctx, `SELECT COUNT(*)+1 FROM (
		SELECT user_id, SUM(messages) AS total_messages
		FROM group_activity_daily WHERE activity_day BETWEEN ? AND ?
		GROUP BY user_id
	) ranked WHERE ranked.total_messages > (
		SELECT COALESCE(SUM(messages),0) FROM group_activity_daily
		WHERE user_id=? AND activity_day BETWEEN ? AND ?
	)`, start, end, user.ID, start, end).Scan(&rank)
	if err != nil {
		return "", err
	}
	var invites int64
	err = db.QueryRowContext(ctx, `SELECT COUNT(*) FROM group_member_events
		WHERE event_type='join' AND actor_id=? AND event_day BETWEEN ? AND ?`, user.ID, start, end).Scan(&invites)
	if err != nil {
		return "", err
	}
	name := groupStatsMemberName(groupStatsMember{UserID: user.ID, Username: item.Username, Name: item.Name})
	return fmt.Sprintf(msgGroupStatsUserReport,
		name, persianDigits(strconv.FormatInt(user.ID, 10)),
		persianDigits(strconv.FormatInt(item.Messages, 10)), persianDigits(strconv.FormatInt(item.Text, 10)),
		persianDigits(strconv.FormatInt(item.Media, 10)), persianDigits(strconv.FormatInt(activeDays, 10)),
		persianDigits(strconv.FormatInt(rank, 10)), persianDigits(strconv.FormatInt(invites, 10)),
		html.EscapeString(trackingSince)), nil
}

func groupStatsDailyTrendText(ctx context.Context, db *sql.DB, startDay, endDay string) (string, error) {
	rows, err := db.QueryContext(ctx, `SELECT DATE_FORMAT(activity_day,'%Y-%m-%d'),
		COALESCE(SUM(messages),0), COUNT(DISTINCT user_id)
		FROM group_activity_daily WHERE activity_day BETWEEN ? AND ?
		GROUP BY activity_day ORDER BY activity_day`, startDay, endDay)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	type daily struct{ Messages, Active int64 }
	values := make(map[string]daily)
	for rows.Next() {
		var day string
		var item daily
		if err := rows.Scan(&day, &item.Messages, &item.Active); err != nil {
			return "", err
		}
		values[day] = item
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	start, err := time.ParseInLocation("2006-01-02", startDay, statsLocation())
	if err != nil {
		return "", err
	}
	end, err := time.ParseInLocation("2006-01-02", endDay, statsLocation())
	if err != nil {
		return "", err
	}
	weekdays := msgGroupStatsWeekdays[:]
	var b strings.Builder
	b.WriteString(msgGroupStatsTrendHeading)
	for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
		key := day.Format("2006-01-02")
		item := values[key]
		fmt.Fprintf(&b, msgGroupStatsTrendRow,
			weekdays[int(day.Weekday())], persianDigits(day.Format("2006/01/02")),
			persianDigits(strconv.FormatInt(item.Messages, 10)),
			persianDigits(strconv.FormatInt(item.Active, 10)))
	}
	return b.String(), nil
}

func (h *Handler) groupStatsReport(ctx context.Context, db *sql.DB, groupID int64, kind string, format string) (string, error) {
	now := time.Now().In(statsLocation())
	today := now.Format("2006-01-02")
	trackingSince := groupStatsTrackingLabel(ctx, db)
	var start, end, period, title string
	switch kind {
	case "today":
		start, end, period, title = today, today, now.Format("2006/01/02"), msgGroupStatsDailyTitle
	case "weekly", "top30":
		start, end = groupStatsDayRange(now, 7)
		period = fmt.Sprintf(msgGroupStatsPeriodRange, strings.ReplaceAll(start, "-", "/"), strings.ReplaceAll(end, "-", "/"))
		if kind == "weekly" {
			title = msgGroupStatsWeeklyTitle
		} else {
			title = msgGroupStatsTop30Title
		}
	case "total":
		raw := advancedSetting(ctx, NewModerationRepository(db), groupStatsTrackingSinceKey, "")
		since, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || since <= 0 {
			return "", errors.New(msgGroupStatsTrackingError)
		}
		start = time.Unix(since, 0).In(statsLocation()).Format("2006-01-02")
		end, period, title = today, msgGroupStatsPeriodToDate, msgGroupStatsTotalTitle
	default:
		return "", errors.New("unknown statistics report")
	}
	totals, err := queryGroupStatsTotals(ctx, db, start, end)
	if err != nil {
		return "", err
	}
	if kind == "today" {
		if memberCount, countErr := h.currentGroupStatsMemberCount(groupID); countErr == nil {
			totals.GroupMembers = memberCount
			totals.GroupMembersKnown = true
		} else if h.log != nil {
			h.log.Warn("get live Telegram group member count", "group_id", groupID, "error", countErr)
		}
	}
	if kind == "top30" {
		text, err := groupStatsTopUsersText(ctx, db, start, end, 30)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf(msgGroupStatsTop30Report, html.EscapeString(period), text, html.EscapeString(trackingSince)), nil
	}
	report := groupStatsSummaryText(title, period, totals, format, trackingSince)
	if kind == "weekly" {
		trend, trendErr := groupStatsDailyTrendText(ctx, db, start, end)
		if trendErr != nil {
			return "", trendErr
		}
		top, topErr := groupStatsTopUsersText(ctx, db, start, end, 5)
		if topErr != nil {
			return "", topErr
		}
		report = strings.Replace(report, "\n\n🐺 <b>WOLF SECURITY</b>", "\n\n"+trend+"\n"+top+"\n🐺 <b>WOLF SECURITY</b>", 1)
	} else if kind == "total" && format == "full" {
		top, topErr := groupStatsTopUsersText(ctx, db, start, end, 5)
		if topErr != nil {
			return "", topErr
		}
		report = strings.Replace(report, "\n\n🐺 <b>WOLF SECURITY</b>", "\n\n"+top+"\n🐺 <b>WOLF SECURITY</b>", 1)
	}
	return report, nil
}

func (h *Handler) groupStatsInvitesReport(ctx context.Context, db *sql.DB) (string, error) {
	now := time.Now().In(statsLocation())
	start7, end := groupStatsDayRange(now, 7)
	weekly, err := groupStatsInvitersText(ctx, db, start7, end, msgGroupStatsPeriodLastSevenDays)
	if err != nil {
		return "", err
	}
	sinceRaw := advancedSetting(ctx, NewModerationRepository(db), groupStatsTrackingSinceKey, "")
	since, err := strconv.ParseInt(sinceRaw, 10, 64)
	if err != nil || since <= 0 {
		return weekly, nil
	}
	startAll := time.Unix(since, 0).In(statsLocation()).Format("2006-01-02")
	all, err := groupStatsInvitersText(ctx, db, startAll, end, msgGroupStatsPeriodSinceStart)
	if err != nil {
		return "", err
	}
	return weekly + "\n\n━━━━━━━━━━━━━━\n\n" + all, nil
}

func groupStatsUsageText() string {
	return msgGroupStatsAutoUsage
}

func nextGroupStatsRun(schedule groupStatsSchedule, now time.Time) time.Time {
	localNow := now.In(statsLocation())
	target := time.Date(localNow.Year(), localNow.Month(), localNow.Day(),
		schedule.Hour, schedule.Minute, 0, 0, statsLocation())
	if schedule.Frequency == "daily" {
		if !target.After(localNow) {
			target = target.AddDate(0, 0, 1)
		}
		return target
	}
	daysUntilMonday := (int(time.Monday) - int(localNow.Weekday()) + 7) % 7
	if daysUntilMonday == 0 && !target.After(localNow) {
		daysUntilMonday = 7
	}
	return target.AddDate(0, 0, daysUntilMonday)
}

func (h *Handler) handleGroupStatsCommand(c tele.Context) (bool, error) {
	if c == nil || c.Chat() == nil || c.Sender() == nil || !isGroupChat(c.Chat()) || c.Message() == nil {
		return false, nil
	}
	command, matched := parseGroupStatsCommand(c.Message().Text)
	if !matched {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := h.groups.Open(ctx, c.Chat().ID)
	if err != nil {
		return true, h.replyGroup(c, msgGroupStatsDatabaseUnavailable)
	}
	if err := h.ensureGroupStatsTracking(ctx, c.Chat().ID, db); err != nil {
		if h.log != nil {
			h.log.Error("ensure group statistics schema", "group_id", c.Chat().ID, "error", err)
		}
		return true, h.replyGroup(c, msgGroupStatsPrepareUnavailable)
	}
	if command.OwnerOnly {
		role, roleErr := h.groupRole(ctx, c.Chat().ID, c.Sender().ID)
		if roleErr != nil || (role != groupRoleSuperOwner && role != groupRoleGroupOwner && role != groupRoleBotOwner) {
			return true, nil
		}
	}
	repo := NewModerationRepository(db)
	var report string
	switch command.Kind {
	case "today", "weekly", "total", "top30":
		format := "full"
		if command.Kind == "today" {
			format = "short"
		}
		report, err = h.groupStatsReport(ctx, db, c.Chat().ID, command.Kind, format)
	case "invites":
		report, err = h.groupStatsInvitesReport(ctx, db)
	case "roles":
		report, err = h.groupStatsRolesText(ctx, db, c.Chat().ID)
	case "user":
		if c.Message().ReplyTo == nil || c.Message().ReplyTo.Sender == nil {
			report = msgGroupStatsUserReplyInstruction
			break
		}
		report, err = h.groupStatsUserText(ctx, db, c.Message().ReplyTo.Sender, groupStatsTrackingLabel(ctx, db))
	case "set_auto":
		schedule, parseErr := parseGroupStatsSchedule(command.Args)
		if parseErr != nil {
			report = groupStatsUsageText() + "\n\n⚠️ " + html.EscapeString(parseErr.Error())
			break
		}
		schedules, loadErr := loadGroupStatsSchedules(ctx, repo)
		if loadErr != nil {
			err = loadErr
			break
		}
		if len(schedules) >= groupStatsMaxSchedules {
			report = msgGroupStatsScheduleMaxReached
			break
		}
		for _, existing := range schedules {
			if groupStatsScheduleKey(existing) == groupStatsScheduleKey(schedule) {
				report = msgGroupStatsScheduleAlreadySet
				break
			}
		}
		if report != "" {
			break
		}
		schedules = append(schedules, schedule)
		if err = saveGroupStatsSchedules(ctx, repo, schedules); err == nil {
			report = fmt.Sprintf(msgGroupStatsScheduleSaved, html.EscapeString(groupStatsScheduleLabel(schedule)))
		}
	case "remove_auto":
		if err = saveGroupStatsSchedules(ctx, repo, []groupStatsSchedule{}); err == nil {
			report = msgGroupStatsSchedulesRemoved
		}
	case "auto_status":
		schedules, loadErr := loadGroupStatsSchedules(ctx, repo)
		if loadErr != nil {
			err = loadErr
			break
		}
		if len(schedules) == 0 {
			report = msgGroupStatsAutoStatusDisabled
			break
		}
		var b strings.Builder
		b.WriteString(msgGroupStatsAutoStatusTitle + msgCentralized32D411FB2DF31C4D)
		for i, schedule := range schedules {
			next := nextGroupStatsRun(schedule, time.Now())
			fmt.Fprintf(&b, msgGroupStatsAutoStatusNext, persianDigits(strconv.Itoa(i+1)),
				html.EscapeString(groupStatsScheduleLabel(schedule)),
				persianDigits(next.Format("2006/01/02 - 15:04")))
		}
		b.WriteString(msgGroupStatsAutoStatusTimezone)
		report = b.String()
	}
	if err != nil {
		if h.log != nil {
			h.log.Warn("build group statistics report", "group_id", c.Chat().ID, "kind", command.Kind, "error", err)
		}
		return true, h.replyGroup(c, msgGroupStatsReportFailed)
	}
	if strings.TrimSpace(report) == "" {
		return true, nil
	}
	return true, c.Send(report, &tele.SendOptions{ParseMode: tele.ModeHTML})
}

func (h *Handler) processGroupStatsSchedules(ctx context.Context, groupID int64, now time.Time) {
	db, err := h.groups.Open(ctx, groupID)
	if err != nil {
		return
	}
	if err := ensureGroupStatsTables(ctx, db); err != nil {
		return
	}
	repo := NewModerationRepository(db)
	schedules, err := loadGroupStatsSchedules(ctx, repo)
	if err != nil || len(schedules) == 0 {
		return
	}
	localNow := now.In(statsLocation())
	for i := range schedules {
		schedule := schedules[i]
		target := time.Date(localNow.Year(), localNow.Month(), localNow.Day(), schedule.Hour, schedule.Minute, 0, 0, statsLocation())
		runKey := localNow.Format("2006-01-02")
		if schedule.Frequency == "weekly" {
			if localNow.Weekday() != time.Monday {
				continue
			}
			year, week := localNow.ISOWeek()
			runKey = fmt.Sprintf("%04d-W%02d", year, week)
		}
		if localNow.Before(target) || schedule.LastRun == runKey {
			continue
		}
		kind := "today"
		if schedule.Frequency == "weekly" {
			kind = "weekly"
		}
		report, reportErr := h.groupStatsReport(ctx, db, groupID, kind, schedule.Format)
		if reportErr != nil {
			if h.log != nil {
				h.log.Warn("build automatic group statistics", "group_id", groupID, "error", reportErr)
			}
			continue
		}
		if _, sendErr := h.bot.Send(&tele.Chat{ID: groupID}, report, &tele.SendOptions{ParseMode: tele.ModeHTML}); sendErr != nil {
			if h.log != nil {
				h.log.Warn("send automatic group statistics", "group_id", groupID, "error", sendErr)
			}
			continue
		}
		schedules[i].LastRun = runKey
		if saveErr := saveGroupStatsSchedules(ctx, repo, schedules); saveErr != nil && h.log != nil {
			h.log.Warn("save automatic statistics run marker", "group_id", groupID, "error", saveErr)
		}
	}
}

func (h *Handler) runGroupStatsScheduler(ctx context.Context) {
	ticker := time.NewTicker(groupStatsSchedulerEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			runCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			registered, regErr := h.owners.GroupChatIDs(runCtx)
			provisioned, provisionErr := h.groups.ProvisionedChatIDs()
			if regErr != nil && provisionErr != nil {
				if h.log != nil {
					h.log.Error("load groups for automatic statistics", "registered_error", regErr, "provisioned_error", provisionErr)
				}
				cancel()
				continue
			}
			for _, groupID := range mergeUniqueGroupIDs(registered, provisioned) {
				h.processGroupStatsSchedules(runCtx, groupID, now)
			}
			cancel()
		}
	}
}
