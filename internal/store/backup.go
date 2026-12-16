package store

import (
	"encoding/base64"
	"errors"
	"fmt"
)

// 备份文件标识与格式版本。
const (
	BackupApp     = "groupguard"
	BackupVersion = 1
)

// ErrInvalidBackup 表示备份文件内容不合法或不受支持。
var ErrInvalidBackup = errors.New("备份文件无效")

// Backup 是导出的完整配置与可选日志快照。
type Backup struct {
	App         string            `json:"app"`
	Version     int               `json:"version"`
	ExportedAt  string            `json:"exported_at"`
	IncludeLogs bool              `json:"include_logs"`
	Rules       []Rule            `json:"rules"`
	Groups      []GroupConfig     `json:"groups"`
	Welcomes    []BackupWelcome   `json:"welcomes"`
	Settings    map[string]string `json:"settings"`
	Members     []MemberInfo      `json:"members"`
	Logs        []LogEntry        `json:"logs,omitempty"`
	AILogs      []AILog           `json:"ai_logs,omitempty"`
}

// BackupWelcome 是新人入群欢迎配置及其图片（base64）。
type BackupWelcome struct {
	GroupID        string `json:"group_id"`
	Enabled        bool   `json:"enabled"`
	Text           string `json:"text"`
	ImageMime      string `json:"image_mime"`
	ImageUpdatedAt string `json:"image_updated_at"`
	ImageFilename  string `json:"image_filename,omitempty"`
	ImageData      string `json:"image_data,omitempty"`
}

// ExportBackup 导出规则、群配置、欢迎配置、设置和成员缓存；includeLogs 为 true 时同时导出处理日志与 AI 日志。
func (s *Store) ExportBackup(includeLogs bool) (*Backup, error) {
	b := &Backup{
		App:        BackupApp,
		Version:    BackupVersion,
		ExportedAt: nowString(),
		Rules:      make([]Rule, 0),
		Groups:     make([]GroupConfig, 0),
		Welcomes:   make([]BackupWelcome, 0),
		Settings:   make(map[string]string),
		Members:    make([]MemberInfo, 0),
	}

	rules, err := s.ListRules()
	if err != nil {
		return nil, fmt.Errorf("读取规则失败: %w", err)
	}
	b.Rules = rules

	groups, err := s.ListGroups()
	if err != nil {
		return nil, fmt.Errorf("读取群配置失败: %w", err)
	}
	b.Groups = groups

	if err := s.exportWelcomes(b); err != nil {
		return nil, err
	}

	if err := s.exportSettings(b); err != nil {
		return nil, err
	}

	members, err := s.exportMembers()
	if err != nil {
		return nil, err
	}
	b.Members = members

	if includeLogs {
		b.IncludeLogs = true
		logs, err := s.exportLogs()
		if err != nil {
			return nil, err
		}
		b.Logs = logs
		aiLogs, err := s.exportAILogs()
		if err != nil {
			return nil, err
		}
		b.AILogs = aiLogs
	}
	return b, nil
}

func (s *Store) exportWelcomes(b *Backup) error {
	rows, err := s.db.Query(`SELECT w.group_id, w.enabled, w.text, w.image_mime, w.image_updated_at,
		COALESCE(i.mime, ''), COALESCE(i.filename, ''), i.data
		FROM group_welcome w LEFT JOIN welcome_images i ON i.group_id = w.group_id
		ORDER BY w.group_id`)
	if err != nil {
		return fmt.Errorf("读取欢迎配置失败: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var w BackupWelcome
		var enabled int
		var imageMime, filename string
		var data []byte
		if err := rows.Scan(&w.GroupID, &enabled, &w.Text, &w.ImageMime, &w.ImageUpdatedAt, &imageMime, &filename, &data); err != nil {
			return fmt.Errorf("读取欢迎配置失败: %w", err)
		}
		w.Enabled = enabled != 0
		if len(data) > 0 {
			if w.ImageMime == "" {
				w.ImageMime = imageMime
			}
			w.ImageFilename = filename
			w.ImageData = base64.StdEncoding.EncodeToString(data)
		}
		b.Welcomes = append(b.Welcomes, w)
	}
	return rows.Err()
}

func (s *Store) exportSettings(b *Backup) error {
	rows, err := s.db.Query(`SELECT key, value FROM settings ORDER BY key`)
	if err != nil {
		return fmt.Errorf("读取设置失败: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return fmt.Errorf("读取设置失败: %w", err)
		}
		b.Settings[k] = v
	}
	return rows.Err()
}

func (s *Store) exportMembers() ([]MemberInfo, error) {
	rows, err := s.db.Query(`SELECT group_id, member_openid, nickname, role, is_bot, joined_at FROM members ORDER BY group_id, member_openid`)
	if err != nil {
		return nil, fmt.Errorf("读取成员缓存失败: %w", err)
	}
	defer rows.Close()
	members := make([]MemberInfo, 0)
	for rows.Next() {
		var m MemberInfo
		var isBot int
		if err := rows.Scan(&m.GroupID, &m.MemberOpenID, &m.Nickname, &m.Role, &isBot, &m.JoinedAt); err != nil {
			return nil, fmt.Errorf("读取成员缓存失败: %w", err)
		}
		m.IsBot = isBot != 0
		members = append(members, m)
	}
	return members, rows.Err()
}

func (s *Store) exportLogs() ([]LogEntry, error) {
	rows, err := s.db.Query(`SELECT id, ts, group_id, group_name, user_id, nickname, kind, detail, message, action, ok, err_msg FROM logs ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("读取处理日志失败: %w", err)
	}
	defer rows.Close()
	logs := make([]LogEntry, 0)
	for rows.Next() {
		var l LogEntry
		var ok int
		if err := rows.Scan(&l.ID, &l.Ts, &l.GroupID, &l.GroupName, &l.UserID, &l.Nickname, &l.Kind, &l.Detail, &l.Message, &l.Action, &ok, &l.Error); err != nil {
			return nil, fmt.Errorf("读取处理日志失败: %w", err)
		}
		l.OK = ok != 0
		logs = append(logs, l)
	}
	return logs, rows.Err()
}

func (s *Store) exportAILogs() ([]AILog, error) {
	rows, err := s.db.Query(`SELECT id, ts, group_id, group_name, user_id, nickname, msg_id, kind,
		model, endpoint, status, duration_ms, request, response, is_ad, category, confidence, reason,
		action, ok, err_msg, message, content FROM ai_logs ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("读取 AI 日志失败: %w", err)
	}
	defer rows.Close()
	logs := make([]AILog, 0)
	for rows.Next() {
		var l AILog
		var isAd, ok int
		if err := rows.Scan(&l.ID, &l.Ts, &l.GroupID, &l.GroupName, &l.UserID, &l.Nickname, &l.MsgID, &l.Kind,
			&l.Model, &l.Endpoint, &l.Status, &l.DurationMS, &l.Request, &l.Response, &isAd, &l.Category,
			&l.Confidence, &l.Reason, &l.Action, &ok, &l.Error, &l.Message, &l.Content); err != nil {
			return nil, fmt.Errorf("读取 AI 日志失败: %w", err)
		}
		l.IsAd = isAd != 0
		l.OK = ok != 0
		logs = append(logs, l)
	}
	return logs, rows.Err()
}

// ImportBackup 用备份内容覆盖当前配置数据。备份包含日志时同时覆盖处理日志与 AI 日志。
func (s *Store) ImportBackup(b Backup) error {
	if b.App != BackupApp {
		return fmt.Errorf("%w：不是守护者群管的备份文件", ErrInvalidBackup)
	}
	if b.Version != BackupVersion {
		return fmt.Errorf("%w：不支持的备份版本 %d", ErrInvalidBackup, b.Version)
	}
	for i, r := range b.Rules {
		if r.MatchType == "" {
			b.Rules[i].MatchType = "contains"
		}
		if b.Rules[i].MatchType != "contains" && b.Rules[i].MatchType != "exact" && b.Rules[i].MatchType != "regex" {
			return fmt.Errorf("%w：第 %d 条规则的匹配方式不支持", ErrInvalidBackup, i+1)
		}
		if b.Rules[i].Pattern == "" {
			return fmt.Errorf("%w：第 %d 条规则的匹配内容为空", ErrInvalidBackup, i+1)
		}
		if b.Rules[i].Action == "" {
			b.Rules[i].Action = "recall"
		}
	}
	// 预先校验欢迎图片，避免事务中途失败。
	welcomeImages := make([][]byte, len(b.Welcomes))
	for i, w := range b.Welcomes {
		if w.GroupID == "" {
			return fmt.Errorf("%w：第 %d 条欢迎配置缺少群 ID", ErrInvalidBackup, i+1)
		}
		if w.ImageData == "" {
			continue
		}
		data, err := base64.StdEncoding.DecodeString(w.ImageData)
		if err != nil {
			return fmt.Errorf("%w：群 %s 的欢迎图片数据错误", ErrInvalidBackup, w.GroupID)
		}
		if len(data) > 5<<20 {
			return fmt.Errorf("%w：群 %s 的欢迎图片超过 5MB", ErrInvalidBackup, w.GroupID)
		}
		welcomeImages[i] = data
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for _, table := range []string{"rules", "groups", "group_welcome", "welcome_images", "members", "settings"} {
		if _, err := tx.Exec(`DELETE FROM ` + table); err != nil {
			return fmt.Errorf("清理 %s 失败: %w", table, err)
		}
	}
	if b.IncludeLogs {
		for _, table := range []string{"logs", "ai_logs"} {
			if _, err := tx.Exec(`DELETE FROM ` + table); err != nil {
				return fmt.Errorf("清理 %s 失败: %w", table, err)
			}
		}
	}

	for _, r := range b.Rules {
		if _, err := tx.Exec(`INSERT INTO rules(id, name, pattern, match_type, case_sensitive, action, notice, mute_seconds, enabled, created_at)
			VALUES(?,?,?,?,?,?,?,?,?,?)`,
			r.ID, r.Name, r.Pattern, r.MatchType, boolInt(r.CaseSensitive), r.Action, r.Notice, r.MuteSeconds, boolInt(r.Enabled), nowString()); err != nil {
			return fmt.Errorf("写入规则失败: %w", err)
		}
	}

	for _, g := range b.Groups {
		if g.GroupID == "" {
			return fmt.Errorf("%w：群配置缺少群 ID", ErrInvalidBackup)
		}
		if g.ViolationAction == "" {
			g.ViolationAction = "mute"
		}
		updatedAt := g.UpdatedAt
		if updatedAt == "" {
			updatedAt = nowString()
		}
		if _, err := tx.Exec(`INSERT INTO groups(group_id, name, enabled, checked_count, keyword_check, keyword_first, block_links, image_check, video_check, group_card_check, qzone_check, ai_check, nickname_check,
			flood_check, flood_window_seconds, flood_max_messages, flood_mute_minutes,
			exempt_admins, exempt_members, message_mode, updated_at,
			violation_limit, violation_action, violation_mute_seconds, violation_window_hours, kick_limit, command_admins, command_allow_group_admins)
			VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			g.GroupID, g.Name, boolInt(g.Enabled), g.CheckedCount, boolInt(g.KeywordCheck), boolInt(g.KeywordFirst), boolInt(g.BlockLinks),
			boolInt(g.ImageCheck), boolInt(g.VideoCheck), boolInt(g.GroupCardCheck), boolInt(g.QzoneCheck), boolInt(g.AICheck), boolInt(g.NicknameCheck),
			boolInt(g.FloodCheck), g.FloodWindowSeconds, g.FloodMaxMessages, g.FloodMuteMinutes,
			boolInt(g.ExemptAdmins), encodeOpenIDs(g.ExemptMembers), g.MessageMode, updatedAt,
			g.ViolationLimit, g.ViolationAction, g.ViolationMuteSeconds, g.ViolationWindowHours, g.KickLimit,
			encodeOpenIDs(g.CommandAdmins), boolInt(g.CommandAllowGroupAdmins)); err != nil {
			return fmt.Errorf("写入群配置失败: %w", err)
		}
	}

	for i, w := range b.Welcomes {
		imageMime := w.ImageMime
		updatedAt := w.ImageUpdatedAt
		if welcomeImages[i] != nil {
			if updatedAt == "" {
				updatedAt = nowString()
			}
		} else {
			imageMime = ""
			updatedAt = ""
		}
		if _, err := tx.Exec(`INSERT INTO group_welcome(group_id, enabled, text, image_mime, image_updated_at)
			VALUES(?,?,?,?,?)`,
			w.GroupID, boolInt(w.Enabled), w.Text, imageMime, updatedAt); err != nil {
			return fmt.Errorf("写入欢迎配置失败: %w", err)
		}
		if data := welcomeImages[i]; data != nil {
			filename := w.ImageFilename
			if filename == "" {
				filename = "welcome.png"
			}
			mime := imageMime
			if mime == "" {
				mime = "image/png"
			}
			if _, err := tx.Exec(`INSERT INTO welcome_images(group_id, mime, filename, data, updated_at)
				VALUES(?,?,?,?,?)`, w.GroupID, mime, filename, data, updatedAt); err != nil {
				return fmt.Errorf("写入欢迎图片失败: %w", err)
			}
		}
	}

	for _, m := range b.Members {
		if m.GroupID == "" || m.MemberOpenID == "" {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO members(group_id, member_openid, nickname, role, is_bot, joined_at, updated_at)
			VALUES(?,?,?,?,?,?,?)`,
			m.GroupID, m.MemberOpenID, m.Nickname, m.Role, boolInt(m.IsBot), m.JoinedAt, nowString()); err != nil {
			return fmt.Errorf("写入成员缓存失败: %w", err)
		}
	}

	for k, v := range b.Settings {
		if k == "" {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO settings(key, value) VALUES(?,?)
			ON CONFLICT(key) DO UPDATE SET value=excluded.value`, k, v); err != nil {
			return fmt.Errorf("写入设置失败: %w", err)
		}
	}

	if b.IncludeLogs {
		for _, l := range b.Logs {
			if _, err := tx.Exec(`INSERT INTO logs(id, ts, group_id, group_name, user_id, nickname, kind, detail, message, action, ok, err_msg)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
				l.ID, l.Ts, l.GroupID, l.GroupName, l.UserID, l.Nickname, l.Kind, l.Detail, l.Message, l.Action, boolInt(l.OK), l.Error); err != nil {
				return fmt.Errorf("写入处理日志失败: %w", err)
			}
		}
		for _, l := range b.AILogs {
			if _, err := tx.Exec(`INSERT INTO ai_logs(id, ts, group_id, group_name, user_id, nickname, msg_id, kind,
				model, endpoint, status, duration_ms, request, response, is_ad, category, confidence, reason,
				action, ok, err_msg, message, content)
				VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
				l.ID, l.Ts, l.GroupID, l.GroupName, l.UserID, l.Nickname, l.MsgID, l.Kind,
				l.Model, l.Endpoint, l.Status, l.DurationMS, l.Request, l.Response, boolInt(l.IsAd), l.Category,
				l.Confidence, l.Reason, l.Action, boolInt(l.OK), l.Error, l.Message, l.Content); err != nil {
				return fmt.Errorf("写入 AI 日志失败: %w", err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return err
	}
	return nil
}
