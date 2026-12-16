package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

type Rule struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Pattern       string `json:"pattern"`
	MatchType     string `json:"match_type"` // contains | exact | regex
	CaseSensitive bool   `json:"case_sensitive"`
	Action        string `json:"action"` // recall | recall_warn | recall_mute | recall_kick
	Notice        string `json:"notice"`
	MuteSeconds   int    `json:"mute_seconds"`
	Enabled       bool   `json:"enabled"`
}

type GroupConfig struct {
	GroupID string `json:"group_id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
	// CheckedCount 是该群累计进入检测流程的消息总数（不含命令、豁免成员和关闭管理时的消息）。
	CheckedCount int64 `json:"checked_count"`
	KeywordCheck bool  `json:"keyword_check"`
	// KeywordFirst 开启后所有关键词规则先于 AI 执行，命中直接处置。
	KeywordFirst bool `json:"keyword_first"`
	BlockLinks   bool `json:"block_links"`
	ImageCheck   bool `json:"image_check"`
	VideoCheck   bool `json:"video_check"`
	// GroupCardCheck 开启后直接撤回群名片/推荐群卡片，避免借名片引流。
	GroupCardCheck bool `json:"group_card_check"`
	// QzoneCheck 开启后直接撤回空间说说、相册等分享卡片。
	QzoneCheck    bool     `json:"qzone_check"`
	AICheck       bool     `json:"ai_check"`
	NicknameCheck bool     `json:"nickname_check"`
	ExemptAdmins  bool     `json:"exempt_admins"`
	ExemptMembers []string `json:"exempt_members"`
	MessageMode   string   `json:"message_mode"` // all | mention | ""
	UpdatedAt     string   `json:"updated_at"`

	// 刷屏检测：时间窗口内消息数达到上限即禁言。
	FloodCheck         bool `json:"flood_check"`
	FloodWindowSeconds int  `json:"flood_window_seconds"`
	FloodMaxMessages   int  `json:"flood_max_messages"`
	FloodMuteMinutes   int  `json:"flood_mute_minutes"`

	// 违规累计处置：达到次数上限后禁言或移出群聊。
	ViolationLimit       int    `json:"violation_limit"`        // 0 = 关闭
	ViolationAction      string `json:"violation_action"`       // mute | kick
	ViolationMuteSeconds int    `json:"violation_mute_seconds"` // 禁言时长（秒）
	ViolationWindowHours int    `json:"violation_window_hours"` // 统计窗口（小时），0 = 累计全部
	KickLimit            int    `json:"kick_limit"`             // 达到次数直接移出群聊，0 = 关闭

	// 命令权限：每个群单独设置可使用 #status 等命令的成员。
	CommandAdmins           []string `json:"command_admins"`
	CommandAllowGroupAdmins bool     `json:"command_allow_group_admins"`

	// 新人入群欢迎：由 Web 层从 group_welcome 表填充，不属于 groups 表。
	WelcomeEnabled        bool   `json:"welcome_enabled"`
	WelcomeText           string `json:"welcome_text"`
	WelcomeImageMime      string `json:"welcome_image_mime"`
	WelcomeImageUpdatedAt string `json:"welcome_image_updated_at"`
}

type LogEntry struct {
	ID        int64  `json:"id"`
	Ts        int64  `json:"ts"`
	GroupID   string `json:"group_id"`
	GroupName string `json:"group_name"`
	UserID    string `json:"user_id"`
	Nickname  string `json:"nickname"`
	Kind      string `json:"kind"` // keyword | link | system
	Detail    string `json:"detail"`
	Message   string `json:"message"`
	Action    string `json:"action"`
	OK        bool   `json:"ok"`
	Error     string `json:"error"`
}

type LogQuery struct {
	Limit   int
	Offset  int
	GroupID string
	Kind    string
}

type Settings struct {
	LinkWhitelist []string `json:"link_whitelist"`
	LinkNotice    string   `json:"link_notice"`

	// AI 广告识别（DeepSeek 等 OpenAI 兼容接口）。开关在群组页逐群设置。
	AIBaseURL   string `json:"ai_base_url"`
	AIAPIKey    string `json:"ai_api_key"`
	AIModel     string `json:"ai_model"`
	AITimeout   int    `json:"ai_timeout_seconds"`
	AIMinLength int    `json:"ai_min_length"`
	// AIMinConfidence 是 AI 判定违规所需的最低置信度，0 表示不限制。
	AIMinConfidence float64 `json:"ai_min_confidence"`
	AIDailyLimit    int     `json:"ai_daily_limit"`
	AIAction        string  `json:"ai_action"` // recall | recall_warn | recall_mute
	AINotice        string  `json:"ai_notice"`
	AIMuteSeconds   int     `json:"ai_mute_seconds"`

	AIVisionEnabled bool   `json:"ai_vision_enabled"`
	AIVisionModel   string `json:"ai_vision_model"`
	AIVisionDetail  string `json:"ai_vision_detail"`
	AIMaxImageMB    int    `json:"ai_max_image_mb"`
	AIConcurrency   int    `json:"ai_concurrency"`
	AIQueueTimeout  int    `json:"ai_queue_timeout_seconds"`
	// AIHeaders 是调用网关时的额外请求头，例如 OpenCode Go 需要的 x-opencode-session。
	AIHeaders []HeaderKV `json:"ai_headers"`
}

// HeaderKV 是一个自定义请求头。
type HeaderKV struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

const schema = `
CREATE TABLE IF NOT EXISTS rules (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    name           TEXT    NOT NULL DEFAULT '',
    pattern        TEXT    NOT NULL,
    match_type     TEXT    NOT NULL DEFAULT 'contains',
    case_sensitive INTEGER NOT NULL DEFAULT 0,
    action         TEXT    NOT NULL DEFAULT 'recall',
    notice         TEXT    NOT NULL DEFAULT '',
    mute_seconds   INTEGER NOT NULL DEFAULT 600,
    enabled        INTEGER NOT NULL DEFAULT 1,
    created_at     TEXT    NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS groups (
    group_id       TEXT PRIMARY KEY,
    name           TEXT    NOT NULL DEFAULT '',
    enabled        INTEGER NOT NULL DEFAULT 1,
    checked_count  INTEGER NOT NULL DEFAULT 0,
    keyword_check  INTEGER NOT NULL DEFAULT 1,
    keyword_first  INTEGER NOT NULL DEFAULT 0,
    block_links    INTEGER NOT NULL DEFAULT 0,
    image_check    INTEGER NOT NULL DEFAULT 1,
    video_check    INTEGER NOT NULL DEFAULT 0,
    group_card_check INTEGER NOT NULL DEFAULT 1,
    qzone_check    INTEGER NOT NULL DEFAULT 1,
    ai_check       INTEGER NOT NULL DEFAULT 0,
    nickname_check INTEGER NOT NULL DEFAULT 0,
    flood_check INTEGER NOT NULL DEFAULT 0,
    flood_window_seconds INTEGER NOT NULL DEFAULT 60,
    flood_max_messages INTEGER NOT NULL DEFAULT 5,
    flood_mute_minutes INTEGER NOT NULL DEFAULT 10,
    exempt_admins  INTEGER NOT NULL DEFAULT 1,
    exempt_members TEXT    NOT NULL DEFAULT '',
    message_mode   TEXT    NOT NULL DEFAULT '',
    updated_at     TEXT    NOT NULL DEFAULT '',
    violation_limit        INTEGER NOT NULL DEFAULT 0,
    violation_action       TEXT    NOT NULL DEFAULT 'mute',
    violation_mute_seconds INTEGER NOT NULL DEFAULT 600,
    violation_window_hours INTEGER NOT NULL DEFAULT 24,
    kick_limit             INTEGER NOT NULL DEFAULT 0,
    command_admins         TEXT    NOT NULL DEFAULT '',
    command_allow_group_admins INTEGER NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS group_welcome (
    group_id         TEXT PRIMARY KEY,
    enabled          INTEGER NOT NULL DEFAULT 0,
    text             TEXT    NOT NULL DEFAULT '',
    image_mime       TEXT    NOT NULL DEFAULT '',
    image_updated_at TEXT    NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS welcome_images (
    group_id   TEXT PRIMARY KEY,
    mime       TEXT NOT NULL DEFAULT '',
    filename   TEXT NOT NULL DEFAULT '',
    data       BLOB NOT NULL,
    updated_at TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS logs (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    ts         INTEGER NOT NULL,
    group_id   TEXT    NOT NULL DEFAULT '',
    group_name TEXT    NOT NULL DEFAULT '',
    user_id    TEXT    NOT NULL DEFAULT '',
    nickname   TEXT    NOT NULL DEFAULT '',
    kind       TEXT    NOT NULL DEFAULT '',
    detail     TEXT    NOT NULL DEFAULT '',
    message    TEXT    NOT NULL DEFAULT '',
    action     TEXT    NOT NULL DEFAULT '',
    ok         INTEGER NOT NULL DEFAULT 0,
    err_msg    TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_logs_ts ON logs(ts);

CREATE TABLE IF NOT EXISTS settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS members (
    group_id      TEXT NOT NULL,
    member_openid TEXT NOT NULL,
    nickname      TEXT NOT NULL DEFAULT '',
    role          TEXT NOT NULL DEFAULT '',
    is_bot        INTEGER NOT NULL DEFAULT 0,
    joined_at     TEXT NOT NULL DEFAULT '',
    updated_at    TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (group_id, member_openid)
);
CREATE INDEX IF NOT EXISTS idx_members_group ON members(group_id);

CREATE TABLE IF NOT EXISTS ai_logs (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    ts          INTEGER NOT NULL,
    group_id    TEXT    NOT NULL DEFAULT '',
    group_name  TEXT    NOT NULL DEFAULT '',
    user_id     TEXT    NOT NULL DEFAULT '',
    nickname    TEXT    NOT NULL DEFAULT '',
    msg_id      TEXT    NOT NULL DEFAULT '',
    kind        TEXT    NOT NULL DEFAULT '',
    model       TEXT    NOT NULL DEFAULT '',
    endpoint    TEXT    NOT NULL DEFAULT '',
    status      INTEGER NOT NULL DEFAULT 0,
    duration_ms INTEGER NOT NULL DEFAULT 0,
    request     TEXT    NOT NULL DEFAULT '',
    response    TEXT    NOT NULL DEFAULT '',
    is_ad       INTEGER NOT NULL DEFAULT 0,
    category    TEXT    NOT NULL DEFAULT '',
    confidence  REAL    NOT NULL DEFAULT 0,
    reason      TEXT    NOT NULL DEFAULT '',
    action      TEXT    NOT NULL DEFAULT '',
    ok          INTEGER NOT NULL DEFAULT 0,
    err_msg     TEXT    NOT NULL DEFAULT '',
    message     TEXT    NOT NULL DEFAULT '',
    content     TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_ai_logs_ts ON ai_logs(ts);
`

func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("创建数据目录失败: %w", err)
		}
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("打开数据库失败: %w", err)
	}
	// 单连接即可满足本应用负载，同时避免 SQLite 写锁竞争。
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	for _, pragma := range []string{"PRAGMA journal_mode=WAL", "PRAGMA busy_timeout=5000"} {
		if _, err := db.Exec(pragma); err != nil {
			db.Close()
			return nil, fmt.Errorf("设置数据库参数失败: %w", err)
		}
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("初始化数据库失败: %w", err)
	}
	s := &Store{db: db}
	if err := s.ensureImageCheckColumn(); err != nil {
		db.Close()
		return nil, fmt.Errorf("迁移图片识别字段失败: %w", err)
	}
	if err := s.ensureAICheckColumn(); err != nil {
		db.Close()
		return nil, fmt.Errorf("迁移 AI 检测字段失败: %w", err)
	}
	if err := s.ensureAILogContentColumn(); err != nil {
		db.Close()
		return nil, fmt.Errorf("迁移 AI 日志字段失败: %w", err)
	}
	if err := s.ensureViolationColumns(); err != nil {
		db.Close()
		return nil, fmt.Errorf("迁移违规处置字段失败: %w", err)
	}
	if err := s.migrateLegacy(); err != nil {
		db.Close()
		return nil, fmt.Errorf("迁移旧版数据失败: %w", err)
	}
	// 旧版 logs 表缺少 group_id/user_id，索引需在新表就绪后再建。
	if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_logs_member ON logs(group_id, user_id, ts)`); err != nil {
		db.Close()
		return nil, fmt.Errorf("创建日志索引失败: %w", err)
	}
	return s, nil
}

// ensureImageCheckColumn 给存量数据库补上图片识别开关字段。
func (s *Store) ensureImageCheckColumn() error {
	var name string
	err := s.db.QueryRow(`SELECT name FROM pragma_table_info('groups') WHERE name='image_check'`).Scan(&name)
	if err == nil {
		return nil
	}
	if err != sql.ErrNoRows {
		return err
	}
	_, err = s.db.Exec(`ALTER TABLE groups ADD COLUMN image_check INTEGER NOT NULL DEFAULT 1`)
	return err
}

// ensureAICheckColumn 给存量数据库补上逐群 AI 检测开关字段。
func (s *Store) ensureAICheckColumn() error {
	var name string
	err := s.db.QueryRow(`SELECT name FROM pragma_table_info('groups') WHERE name='ai_check'`).Scan(&name)
	if err == nil {
		return nil
	}
	if err != sql.ErrNoRows {
		return err
	}
	_, err = s.db.Exec(`ALTER TABLE groups ADD COLUMN ai_check INTEGER NOT NULL DEFAULT 0`)
	return err
}

// ensureAILogContentColumn 给存量 ai_logs 表补上原文列，并清理旧版本记录的正常/失败条目。
func (s *Store) ensureAILogContentColumn() error {
	var name string
	err := s.db.QueryRow(`SELECT name FROM pragma_table_info('ai_logs') WHERE name='content'`).Scan(&name)
	if err == sql.ErrNoRows {
		if _, err := s.db.Exec(`ALTER TABLE ai_logs ADD COLUMN content TEXT NOT NULL DEFAULT ''`); err != nil {
			return err
		}
	} else if err != nil {
		return err
	}
	// 新版本只记录违规；清掉历史遗留的放行/失败记录。
	if _, err := s.db.Exec(`DELETE FROM ai_logs WHERE is_ad = 0`); err != nil {
		return err
	}
	// 旧记录没有原文列，尽量用当时的送审内容回填。
	if _, err := s.db.Exec(`UPDATE ai_logs SET content = message WHERE content = '' AND is_ad = 1`); err != nil {
		return err
	}
	return nil
}

// ensureViolationColumns 给存量 groups 表补上违规处置字段。
func (s *Store) ensureViolationColumns() error {
	secondsExisted := s.hasColumn("groups", "flood_window_seconds")
	cols := []struct{ name, ddl string }{
		{"violation_limit", `ALTER TABLE groups ADD COLUMN violation_limit INTEGER NOT NULL DEFAULT 0`},
		{"keyword_first", `ALTER TABLE groups ADD COLUMN keyword_first INTEGER NOT NULL DEFAULT 0`},
		{"violation_action", `ALTER TABLE groups ADD COLUMN violation_action TEXT NOT NULL DEFAULT 'mute'`},
		{"violation_mute_seconds", `ALTER TABLE groups ADD COLUMN violation_mute_seconds INTEGER NOT NULL DEFAULT 600`},
		{"violation_window_hours", `ALTER TABLE groups ADD COLUMN violation_window_hours INTEGER NOT NULL DEFAULT 24`},
		{"kick_limit", `ALTER TABLE groups ADD COLUMN kick_limit INTEGER NOT NULL DEFAULT 0`},
		{"video_check", `ALTER TABLE groups ADD COLUMN video_check INTEGER NOT NULL DEFAULT 0`},
		{"group_card_check", `ALTER TABLE groups ADD COLUMN group_card_check INTEGER NOT NULL DEFAULT 1`},
		{"qzone_check", `ALTER TABLE groups ADD COLUMN qzone_check INTEGER NOT NULL DEFAULT 1`},
		{"command_admins", `ALTER TABLE groups ADD COLUMN command_admins TEXT NOT NULL DEFAULT ''`},
		{"command_allow_group_admins", `ALTER TABLE groups ADD COLUMN command_allow_group_admins INTEGER NOT NULL DEFAULT 1`},
		{"nickname_check", `ALTER TABLE groups ADD COLUMN nickname_check INTEGER NOT NULL DEFAULT 0`},
		{"flood_check", `ALTER TABLE groups ADD COLUMN flood_check INTEGER NOT NULL DEFAULT 0`},
		{"flood_window_seconds", `ALTER TABLE groups ADD COLUMN flood_window_seconds INTEGER NOT NULL DEFAULT 60`},
		{"flood_max_messages", `ALTER TABLE groups ADD COLUMN flood_max_messages INTEGER NOT NULL DEFAULT 5`},
		{"flood_mute_minutes", `ALTER TABLE groups ADD COLUMN flood_mute_minutes INTEGER NOT NULL DEFAULT 10`},
		{"checked_count", `ALTER TABLE groups ADD COLUMN checked_count INTEGER NOT NULL DEFAULT 0`},
	}
	for _, col := range cols {
		var name string
		err := s.db.QueryRow(`SELECT name FROM pragma_table_info('groups') WHERE name=?`, col.name).Scan(&name)
		if err == nil {
			continue
		}
		if err != sql.ErrNoRows {
			return err
		}
		if _, err := s.db.Exec(col.ddl); err != nil {
			return err
		}
	}
	// 旧版本用「分钟」作为刷屏窗口，首次升级时换算为秒。
	if !secondsExisted && s.hasColumn("groups", "flood_window_minutes") {
		if _, err := s.db.Exec(`UPDATE groups SET flood_window_seconds = CASE WHEN flood_window_minutes > 0 THEN flood_window_minutes * 60 ELSE 60 END`); err != nil {
			return err
		}
	}
	return nil
}

// hasColumn 判断表中是否存在指定列。
func (s *Store) hasColumn(table, column string) bool {
	var name string
	err := s.db.QueryRow(`SELECT name FROM pragma_table_info(?) WHERE name=?`, table, column).Scan(&name)
	return err == nil
}

// migrateLegacy 处理早期 NapCat 版本使用 QQ 号（INTEGER）作为主键的表结构。
// 官方机器人使用 openid 字符串，旧数据已无对应关系，保留为 *_legacy_* 备份表。
func (s *Store) migrateLegacy() error {
	var columnType string
	err := s.db.QueryRow(`SELECT type FROM pragma_table_info('groups') WHERE name='group_id'`).Scan(&columnType)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil
		}
		return err
	}
	if !strings.EqualFold(columnType, "INTEGER") {
		return nil
	}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	for _, stmt := range []string{
		`DROP INDEX IF EXISTS idx_logs_ts`,
		`ALTER TABLE logs RENAME TO logs_legacy_` + suffix,
		`ALTER TABLE groups RENAME TO groups_legacy_` + suffix,
	} {
		if _, err := s.db.Exec(stmt); err != nil {
			return err
		}
	}
	if _, err := s.db.Exec(schema); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "[store] 检测到旧版 NapCat 数据结构，已备份为 groups_legacy_%s / logs_legacy_%s\n", suffix, suffix)
	return nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func nowString() string {
	return time.Now().Format("2006-01-02 15:04:05")
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ---------- rules ----------

const ruleColumns = `id, name, pattern, match_type, case_sensitive, action, notice, mute_seconds, enabled`

func scanRule(scanner interface{ Scan(...any) error }) (Rule, error) {
	var r Rule
	var cs, en int
	err := scanner.Scan(&r.ID, &r.Name, &r.Pattern, &r.MatchType, &cs, &r.Action, &r.Notice, &r.MuteSeconds, &en)
	r.CaseSensitive = cs != 0
	r.Enabled = en != 0
	return r, err
}

func (s *Store) ListRules() ([]Rule, error) {
	rows, err := s.db.Query(`SELECT ` + ruleColumns + ` FROM rules ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rules := make([]Rule, 0)
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}
	return rules, rows.Err()
}

func (s *Store) ListRulesPage(limit, offset int) ([]Rule, int64, int64, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}

	var total, enabled int64
	if err := s.db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(enabled),0) FROM rules`).Scan(&total, &enabled); err != nil {
		return nil, 0, 0, err
	}

	rows, err := s.db.Query(`SELECT `+ruleColumns+` FROM rules ORDER BY id LIMIT ? OFFSET ?`, limit, offset)
	if err != nil {
		return nil, 0, 0, err
	}
	defer rows.Close()
	rules := make([]Rule, 0, limit)
	for rows.Next() {
		r, err := scanRule(rows)
		if err != nil {
			return nil, 0, 0, err
		}
		rules = append(rules, r)
	}
	return rules, total, enabled, rows.Err()
}

func (s *Store) CreateRule(r Rule) (Rule, error) {
	res, err := s.db.Exec(`INSERT INTO rules(name, pattern, match_type, case_sensitive, action, notice, mute_seconds, enabled, created_at)
		VALUES(?,?,?,?,?,?,?,?,?)`,
		r.Name, r.Pattern, r.MatchType, boolInt(r.CaseSensitive), r.Action, r.Notice, r.MuteSeconds, boolInt(r.Enabled), nowString())
	if err != nil {
		return Rule{}, err
	}
	r.ID, err = res.LastInsertId()
	return r, err
}

func (s *Store) UpdateRule(r Rule) error {
	res, err := s.db.Exec(`UPDATE rules SET name=?, pattern=?, match_type=?, case_sensitive=?, action=?, notice=?, mute_seconds=?, enabled=? WHERE id=?`,
		r.Name, r.Pattern, r.MatchType, boolInt(r.CaseSensitive), r.Action, r.Notice, r.MuteSeconds, boolInt(r.Enabled), r.ID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) DeleteRule(id int64) error {
	res, err := s.db.Exec(`DELETE FROM rules WHERE id=?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

// ---------- groups ----------

const groupColumns = `group_id, name, enabled, checked_count, keyword_check, keyword_first, block_links, image_check, video_check, group_card_check, qzone_check, ai_check, nickname_check,
	flood_check, flood_window_seconds, flood_max_messages, flood_mute_minutes,
	exempt_admins, exempt_members, message_mode, updated_at,
	violation_limit, violation_action, violation_mute_seconds, violation_window_hours, kick_limit, command_admins, command_allow_group_admins`

func scanGroup(scanner interface{ Scan(...any) error }) (GroupConfig, error) {
	var g GroupConfig
	var en, kc, kf, bl, ic, vc, gc, qz, ac, nc, fc, ea, allowGroupAdmins int
	var members, commandAdmins string
	if err := scanner.Scan(&g.GroupID, &g.Name, &en, &g.CheckedCount, &kc, &kf, &bl, &ic, &vc, &gc, &qz, &ac, &nc,
		&fc, &g.FloodWindowSeconds, &g.FloodMaxMessages, &g.FloodMuteMinutes,
		&ea, &members, &g.MessageMode, &g.UpdatedAt,
		&g.ViolationLimit, &g.ViolationAction, &g.ViolationMuteSeconds, &g.ViolationWindowHours, &g.KickLimit,
		&commandAdmins, &allowGroupAdmins); err != nil {
		return GroupConfig{}, err
	}
	g.Enabled = en != 0
	g.KeywordCheck = kc != 0
	g.KeywordFirst = kf != 0
	g.BlockLinks = bl != 0
	g.ImageCheck = ic != 0
	g.VideoCheck = vc != 0
	g.GroupCardCheck = gc != 0
	g.QzoneCheck = qz != 0
	g.AICheck = ac != 0
	g.NicknameCheck = nc != 0
	g.FloodCheck = fc != 0
	g.ExemptAdmins = ea != 0
	g.ExemptMembers = decodeOpenIDs(members)
	g.CommandAdmins = decodeOpenIDs(commandAdmins)
	g.CommandAllowGroupAdmins = allowGroupAdmins != 0
	if g.ViolationAction == "" {
		g.ViolationAction = "mute"
	}
	if g.ViolationMuteSeconds <= 0 {
		g.ViolationMuteSeconds = 600
	}
	return g, nil
}

func (s *Store) GetGroup(groupID string) (GroupConfig, bool, error) {
	row := s.db.QueryRow(`SELECT `+groupColumns+` FROM groups WHERE group_id=?`, groupID)
	g, err := scanGroup(row)
	if err != nil {
		if err == sql.ErrNoRows {
			return GroupConfig{}, false, nil
		}
		return GroupConfig{}, false, err
	}
	return g, true, nil
}

// EnsureGroup creates a group row with default settings when it is first seen.
func (s *Store) EnsureGroup(groupID, name, messageMode string) (GroupConfig, error) {
	if groupID == "" {
		return GroupConfig{}, fmt.Errorf("群 openid 不能为空")
	}
	if _, err := s.db.Exec(`INSERT OR IGNORE INTO groups(group_id, name, enabled, keyword_check, keyword_first, block_links, image_check, video_check, group_card_check, qzone_check, ai_check, nickname_check,
		flood_check, flood_window_seconds, flood_max_messages, flood_mute_minutes,
		exempt_admins, exempt_members, message_mode, updated_at,
		violation_limit, violation_action, violation_mute_seconds, violation_window_hours, kick_limit, command_admins, command_allow_group_admins)
		VALUES(?,?,1,1,0,0,1,0,1,1,0,0,0,60,5,10,1,'',?,?,0,'mute',600,24,0,'',1)`, groupID, name, messageMode, nowString()); err != nil {
		return GroupConfig{}, err
	}
	if name != "" {
		if _, err := s.db.Exec(`UPDATE groups SET name=? WHERE group_id=? AND name=''`, name, groupID); err != nil {
			return GroupConfig{}, err
		}
	}
	g, ok, err := s.GetGroup(groupID)
	if err != nil {
		return GroupConfig{}, err
	}
	if !ok {
		return GroupConfig{}, fmt.Errorf("群 %s 不存在", groupID)
	}
	return g, nil
}

func (s *Store) ListGroups() ([]GroupConfig, error) {
	rows, err := s.db.Query(`SELECT ` + groupColumns + ` FROM groups ORDER BY updated_at DESC, group_id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := make([]GroupConfig, 0)
	for rows.Next() {
		g, err := scanGroup(rows)
		if err != nil {
			return nil, err
		}
		groups = append(groups, g)
	}
	return groups, rows.Err()
}

func (s *Store) UpdateGroup(g GroupConfig) error {
	res, err := s.db.Exec(`UPDATE groups SET name=?, enabled=?, keyword_check=?, keyword_first=?, block_links=?, image_check=?, video_check=?, group_card_check=?, qzone_check=?, ai_check=?, nickname_check=?,
		flood_check=?, flood_window_seconds=?, flood_max_messages=?, flood_mute_minutes=?,
		exempt_admins=?, exempt_members=?, message_mode=?, updated_at=?,
		violation_limit=?, violation_action=?, violation_mute_seconds=?, violation_window_hours=?, kick_limit=?,
		command_admins=?, command_allow_group_admins=? WHERE group_id=?`,
		g.Name, boolInt(g.Enabled), boolInt(g.KeywordCheck), boolInt(g.KeywordFirst), boolInt(g.BlockLinks), boolInt(g.ImageCheck), boolInt(g.VideoCheck), boolInt(g.GroupCardCheck), boolInt(g.QzoneCheck), boolInt(g.AICheck), boolInt(g.NicknameCheck),
		boolInt(g.FloodCheck), g.FloodWindowSeconds, g.FloodMaxMessages, g.FloodMuteMinutes,
		boolInt(g.ExemptAdmins),
		encodeOpenIDs(g.ExemptMembers), g.MessageMode, nowString(),
		g.ViolationLimit, g.ViolationAction, g.ViolationMuteSeconds, g.ViolationWindowHours, g.KickLimit,
		encodeOpenIDs(g.CommandAdmins), boolInt(g.CommandAllowGroupAdmins), g.GroupID)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) SetMessageMode(groupID, mode string) error {
	_, err := s.db.Exec(`UPDATE groups SET message_mode=?, updated_at=? WHERE group_id=?`, mode, nowString(), groupID)
	return err
}

// IncrementGroupChecked 累加该群已检测消息总数。
func (s *Store) IncrementGroupChecked(groupID string) error {
	if groupID == "" {
		return nil
	}
	_, err := s.db.Exec(`UPDATE groups SET checked_count = checked_count + 1 WHERE group_id=?`, groupID)
	return err
}

// ---------- welcome ----------

// WelcomeConfig 是新人入群欢迎的文字与图片配置。
type WelcomeConfig struct {
	Enabled        bool
	Text           string
	ImageMime      string
	ImageUpdatedAt string
}

// GetWelcome 读取群的欢迎配置；未配置时 found=false。
func (s *Store) GetWelcome(groupID string) (WelcomeConfig, bool, error) {
	row := s.db.QueryRow(`SELECT enabled, text, image_mime, image_updated_at
		FROM group_welcome WHERE group_id=?`, groupID)
	var enabled int
	var out WelcomeConfig
	if err := row.Scan(&enabled, &out.Text, &out.ImageMime, &out.ImageUpdatedAt); err != nil {
		if err == sql.ErrNoRows {
			return WelcomeConfig{}, false, nil
		}
		return WelcomeConfig{}, false, err
	}
	out.Enabled = enabled != 0
	return out, true, nil
}

// SaveWelcome 保存欢迎开关与文字，保留已有图片信息。
func (s *Store) SaveWelcome(groupID string, cfg WelcomeConfig) error {
	_, err := s.db.Exec(`INSERT INTO group_welcome(group_id, enabled, text) VALUES(?,?,?)
		ON CONFLICT(group_id) DO UPDATE SET enabled=excluded.enabled, text=excluded.text`,
		groupID, boolInt(cfg.Enabled), cfg.Text)
	return err
}

// SaveWelcomeImage 保存欢迎图片并更新群配置里的图片标记。
func (s *Store) SaveWelcomeImage(groupID, mime, filename string, data []byte) error {
	if len(data) == 0 {
		return fmt.Errorf("欢迎图片内容为空")
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := nowString()
	if _, err := tx.Exec(`INSERT INTO group_welcome(group_id) VALUES(?)
		ON CONFLICT(group_id) DO NOTHING`, groupID); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO welcome_images(group_id, mime, filename, data, updated_at)
		VALUES(?,?,?,?,?)
		ON CONFLICT(group_id) DO UPDATE SET mime=excluded.mime, filename=excluded.filename,
			data=excluded.data, updated_at=excluded.updated_at`,
		groupID, mime, filename, data, now); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE group_welcome SET image_mime=?, image_updated_at=? WHERE group_id=?`,
		mime, now, groupID); err != nil {
		return err
	}
	return tx.Commit()
}

// GetWelcomeImage 读取群的欢迎图片。
func (s *Store) GetWelcomeImage(groupID string) (mime, filename string, data []byte, found bool, err error) {
	row := s.db.QueryRow(`SELECT mime, filename, data FROM welcome_images WHERE group_id=?`, groupID)
	if err := row.Scan(&mime, &filename, &data); err != nil {
		if err == sql.ErrNoRows {
			return "", "", nil, false, nil
		}
		return "", "", nil, false, err
	}
	return mime, filename, data, true, nil
}

// DeleteWelcomeImage 删除群的欢迎图片。
func (s *Store) DeleteWelcomeImage(groupID string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM welcome_images WHERE group_id=?`, groupID); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE group_welcome SET image_mime='', image_updated_at='' WHERE group_id=?`, groupID); err != nil {
		return err
	}
	return tx.Commit()
}

// ---------- members ----------

type MemberInfo struct {
	GroupID      string `json:"group_id"`
	MemberOpenID string `json:"member_openid"`
	Nickname     string `json:"nickname"`
	Role         string `json:"role"`
	IsBot        bool   `json:"is_bot"`
	JoinedAt     string `json:"joined_at"`
}

// UpsertMember 新增或更新群成员（发言时登记 / 官方列表同步）。
func (s *Store) UpsertMember(m MemberInfo) error {
	if m.GroupID == "" || m.MemberOpenID == "" {
		return fmt.Errorf("群 openid 与成员 openid 不能为空")
	}
	_, err := s.db.Exec(`INSERT INTO members(group_id, member_openid, nickname, role, is_bot, joined_at, updated_at)
		VALUES(?,?,?,?,?,?,?)
		ON CONFLICT(group_id, member_openid) DO UPDATE SET
			nickname=excluded.nickname, role=excluded.role, is_bot=excluded.is_bot,
			joined_at=CASE WHEN excluded.joined_at='' THEN members.joined_at ELSE excluded.joined_at END,
			updated_at=excluded.updated_at`,
		m.GroupID, m.MemberOpenID, m.Nickname, m.Role, boolInt(m.IsBot), m.JoinedAt, nowString())
	return err
}

func (s *Store) ListMembers(groupID string) ([]MemberInfo, error) {
	rows, err := s.db.Query(`SELECT group_id, member_openid, nickname, role, is_bot, joined_at
		FROM members WHERE group_id=? ORDER BY (nickname=''), nickname, member_openid`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	members := make([]MemberInfo, 0)
	for rows.Next() {
		var m MemberInfo
		var isBot int
		if err := rows.Scan(&m.GroupID, &m.MemberOpenID, &m.Nickname, &m.Role, &isBot, &m.JoinedAt); err != nil {
			return nil, err
		}
		m.IsBot = isBot != 0
		members = append(members, m)
	}
	return members, rows.Err()
}

func encodeOpenIDs(ids []string) string {
	seen := make(map[string]bool, len(ids))
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		parts = append(parts, id)
	}
	return strings.Join(parts, ",")
}

func decodeOpenIDs(s string) []string {
	ids := make([]string, 0)
	for _, part := range strings.Split(s, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			ids = append(ids, part)
		}
	}
	return ids
}

// ---------- logs ----------

func (s *Store) AddLog(l LogEntry) error {
	_, err := s.db.Exec(`INSERT INTO logs(ts, group_id, group_name, user_id, nickname, kind, detail, message, action, ok, err_msg)
		VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		l.Ts, l.GroupID, l.GroupName, l.UserID, l.Nickname, l.Kind, l.Detail, l.Message, l.Action, boolInt(l.OK), l.Error)
	return err
}

func (s *Store) ListLogs(q LogQuery) ([]LogEntry, int64, error) {
	conds := []string{"1=1"}
	args := make([]any, 0, 4)
	if q.GroupID != "" {
		conds = append(conds, "group_id=?")
		args = append(args, q.GroupID)
	}
	if q.Kind != "" {
		conds = append(conds, "kind=?")
		args = append(args, q.Kind)
	}
	cond := strings.Join(conds, " AND ")

	var total int64
	if err := s.db.QueryRow("SELECT COUNT(*) FROM logs WHERE "+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	limit := q.Limit
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}

	rows, err := s.db.Query(`SELECT id, ts, group_id, group_name, user_id, nickname, kind, detail, message, action, ok, err_msg
		FROM logs WHERE `+cond+` ORDER BY id DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	logs := make([]LogEntry, 0, limit)
	for rows.Next() {
		var l LogEntry
		var ok int
		if err := rows.Scan(&l.ID, &l.Ts, &l.GroupID, &l.GroupName, &l.UserID, &l.Nickname, &l.Kind, &l.Detail, &l.Message, &l.Action, &ok, &l.Error); err != nil {
			return nil, 0, err
		}
		l.OK = ok != 0
		logs = append(logs, l)
	}
	return logs, total, rows.Err()
}

// GroupStats 是单个群的检测统计。
type GroupStats struct {
	Total    int64 `json:"total"`
	Recalls  int64 `json:"recalls"`
	Today    int64 `json:"today"`
	Keyword  int64 `json:"keyword"`
	Link     int64 `json:"link"`
	Image    int64 `json:"image"`
	AI       int64 `json:"ai"`
	Nickname int64 `json:"nickname"`
}

// GroupStats 汇总某个群的违规检测记录。
func (s *Store) GroupStats(groupID string, todayStart int64) (GroupStats, error) {
	var out GroupStats
	err := s.db.QueryRow(`SELECT
		COUNT(*),
		COALESCE(SUM(CASE WHEN ok=1 THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN ts>=? THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='keyword' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='link' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='image' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='ai' THEN 1 ELSE 0 END),0),
		COALESCE(SUM(CASE WHEN kind='nickname' THEN 1 ELSE 0 END),0)
		FROM logs WHERE group_id=? AND kind IN ('keyword','link','image','ai','nickname')`,
		todayStart, groupID).Scan(&out.Total, &out.Recalls, &out.Today,
		&out.Keyword, &out.Link, &out.Image, &out.AI, &out.Nickname)
	return out, err
}

// CountMemberViolations 统计某成员在指定时间之后被判定违规的次数。
func (s *Store) CountMemberViolations(groupID, userID string, since int64) (int64, error) {
	var count int64
	err := s.db.QueryRow(`SELECT COUNT(*) FROM logs
		WHERE group_id=? AND user_id=? AND ts>=? AND kind IN ('keyword','link','image','ai','nickname')`,
		groupID, userID, since).Scan(&count)
	return count, err
}

func (s *Store) Counts(todayStart int64) (rules, groups, recalls int64, err error) {
	err = s.db.QueryRow(`SELECT
		(SELECT COUNT(*) FROM rules),
		(SELECT COUNT(*) FROM groups),
		(SELECT COUNT(*) FROM logs WHERE ts>=? AND ok=1 AND kind IN ('keyword','link','image','ai'))`, todayStart).Scan(&rules, &groups, &recalls)
	return
}

// ---------- AI 请求日志 ----------

// AILog 记录一次 AI 检测请求、模型返回与处理结果。
type AILog struct {
	ID         int64   `json:"id"`
	Ts         int64   `json:"ts"`
	GroupID    string  `json:"group_id"`
	GroupName  string  `json:"group_name"`
	UserID     string  `json:"user_id"`
	Nickname   string  `json:"nickname"`
	MsgID      string  `json:"msg_id"`
	Kind       string  `json:"kind"` // text | image
	Model      string  `json:"model"`
	Endpoint   string  `json:"endpoint"`
	Status     int     `json:"status"`
	DurationMS int64   `json:"duration_ms"`
	Request    string  `json:"request"`
	Response   string  `json:"response"`
	IsAd       bool    `json:"is_ad"`
	Category   string  `json:"category"`
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
	Action     string  `json:"action"` // recall | pass | fallback
	OK         bool    `json:"ok"`
	Error      string  `json:"error"`
	Message    string  `json:"message"`
	Content    string  `json:"content"`
}

type AILogQuery struct {
	Limit   int
	Offset  int
	Kind    string
	GroupID string
}

func (s *Store) AddAILog(l AILog) error {
	_, err := s.db.Exec(`INSERT INTO ai_logs(ts, group_id, group_name, user_id, nickname, msg_id, kind,
		model, endpoint, status, duration_ms, request, response, is_ad, category, confidence, reason,
		action, ok, err_msg, message, content)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		l.Ts, l.GroupID, l.GroupName, l.UserID, l.Nickname, l.MsgID, l.Kind,
		l.Model, l.Endpoint, l.Status, l.DurationMS, truncateField(l.Request, 20000), truncateField(l.Response, 8000),
		boolInt(l.IsAd), l.Category, l.Confidence, l.Reason, l.Action, boolInt(l.OK), l.Error,
		truncateField(l.Message, 1000), truncateField(l.Content, 12000))
	return err
}

func truncateField(s string, limit int) string {
	if len(s) <= limit {
		return s
	}
	return s[:limit] + "…"
}

func (s *Store) ListAILogs(q AILogQuery) ([]AILog, int64, error) {
	conds := []string{"1=1"}
	args := make([]any, 0, 3)
	if q.Kind != "" {
		conds = append(conds, "kind=?")
		args = append(args, q.Kind)
	}
	if q.GroupID != "" {
		conds = append(conds, "group_id=?")
		args = append(args, q.GroupID)
	}
	cond := strings.Join(conds, " AND ")

	var total int64
	if err := s.db.QueryRow("SELECT COUNT(*) FROM ai_logs WHERE "+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	limit := q.Limit
	if limit <= 0 {
		limit = 30
	}
	if limit > 200 {
		limit = 200
	}
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}

	rows, err := s.db.Query(`SELECT id, ts, group_id, group_name, user_id, nickname, msg_id, kind,
		model, endpoint, status, duration_ms, request, response, is_ad, category, confidence, reason,
		action, ok, err_msg, message, content
		FROM ai_logs WHERE `+cond+` ORDER BY id DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	logs := make([]AILog, 0, limit)
	for rows.Next() {
		var l AILog
		var isAd, ok int
		if err := rows.Scan(&l.ID, &l.Ts, &l.GroupID, &l.GroupName, &l.UserID, &l.Nickname, &l.MsgID, &l.Kind,
			&l.Model, &l.Endpoint, &l.Status, &l.DurationMS, &l.Request, &l.Response, &isAd, &l.Category,
			&l.Confidence, &l.Reason, &l.Action, &ok, &l.Error, &l.Message, &l.Content); err != nil {
			return nil, 0, err
		}
		l.IsAd = isAd != 0
		l.OK = ok != 0
		logs = append(logs, l)
	}
	return logs, total, rows.Err()
}

// ---------- settings ----------

func (s *Store) getSetting(key string) (string, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key=?`, key).Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return v, err
}

func (s *Store) GetSettings() (Settings, error) {
	st := Settings{LinkWhitelist: []string{}}
	if raw, err := s.getSetting("link_whitelist"); err != nil {
		return st, err
	} else if raw != "" {
		if err := json.Unmarshal([]byte(raw), &st.LinkWhitelist); err != nil {
			return st, fmt.Errorf("解析链接白名单失败: %w", err)
		}
		if st.LinkWhitelist == nil {
			st.LinkWhitelist = []string{}
		}
	}
	notice, err := s.getSetting("link_notice")
	if err != nil {
		return st, err
	}
	st.LinkNotice = notice
	if err := s.loadAISettings(&st); err != nil {
		return st, err
	}
	return st, nil
}

// loadAISettings 读取 AI 审核相关键值，未配置时套用默认值。
func (s *Store) loadAISettings(st *Settings) error {
	get := func(key string) (string, error) { return s.getSetting(key) }
	str := func(key string) (string, error) {
		v, err := get(key)
		return v, err
	}

	if v, err := get("ai_enabled"); err != nil {
		return err
	} else {
		_ = v // 兼容旧版本写入的键，开关已改为逐群设置
	}
	var err error
	if st.AIBaseURL, err = str("ai_base_url"); err != nil {
		return err
	}
	if st.AIAPIKey, err = str("ai_api_key"); err != nil {
		return err
	}
	if st.AIModel, err = str("ai_model"); err != nil {
		return err
	}
	if st.AIAction, err = str("ai_action"); err != nil {
		return err
	}
	if st.AINotice, err = str("ai_notice"); err != nil {
		return err
	}
	if st.AIVisionModel, err = str("ai_vision_model"); err != nil {
		return err
	}
	if st.AIVisionDetail, err = str("ai_vision_detail"); err != nil {
		return err
	}
	// 未写入过时默认开启图片视觉审核。
	if raw, err := get("ai_vision_enabled"); err != nil {
		return err
	} else if raw == "" {
		st.AIVisionEnabled = true
	} else {
		st.AIVisionEnabled = raw == "1"
	}
	if raw, err := get("ai_headers"); err != nil {
		return err
	} else if raw != "" {
		if err := json.Unmarshal([]byte(raw), &st.AIHeaders); err != nil {
			return fmt.Errorf("解析 AI 请求头失败: %w", err)
		}
	}
	if st.AIHeaders == nil {
		st.AIHeaders = []HeaderKV{}
	}
	if raw, err := get("ai_min_confidence"); err != nil {
		return err
	} else if raw != "" {
		if v, err := strconv.ParseFloat(raw, 64); err == nil {
			st.AIMinConfidence = v
		}
	}
	if st.AIMinConfidence < 0 {
		st.AIMinConfidence = 0
	}
	if st.AIMinConfidence > 1 {
		st.AIMinConfidence = 1
	}
	ints := []struct {
		key string
		dst *int
		def int
	}{
		{"ai_timeout_seconds", &st.AITimeout, 10},
		{"ai_min_length", &st.AIMinLength, 4},
		{"ai_daily_limit", &st.AIDailyLimit, 300},
		{"ai_mute_seconds", &st.AIMuteSeconds, 600},
		{"ai_max_image_mb", &st.AIMaxImageMB, 5},
		{"ai_concurrency", &st.AIConcurrency, 6},
		{"ai_queue_timeout_seconds", &st.AIQueueTimeout, 20},
	}
	for _, item := range ints {
		raw, err := get(item.key)
		if err != nil {
			return err
		}
		if raw == "" {
			*item.dst = item.def
			continue
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			n = item.def
		}
		*item.dst = n
	}

	if st.AIBaseURL == "" {
		st.AIBaseURL = "https://api.deepseek.com"
	}
	if st.AIModel == "" {
		st.AIModel = "deepseek-chat"
	}
	if st.AIVisionModel == "" {
		st.AIVisionModel = "deepseek-flash"
	}
	switch st.AIVisionDetail {
	case "low", "high", "original", "auto":
	default:
		st.AIVisionDetail = "low"
	}
	switch st.AIAction {
	case "recall", "recall_warn", "recall_mute":
	default:
		st.AIAction = "recall"
	}
	if st.AITimeout <= 0 {
		st.AITimeout = 10
	}
	if st.AIMinLength <= 0 {
		st.AIMinLength = 4
	}
	if st.AIDailyLimit <= 0 {
		st.AIDailyLimit = 300
	}
	if st.AIMuteSeconds <= 0 {
		st.AIMuteSeconds = 600
	}
	if st.AIMaxImageMB <= 0 {
		st.AIMaxImageMB = 5
	}
	if st.AIConcurrency <= 0 {
		st.AIConcurrency = 6
	}
	if st.AIQueueTimeout <= 0 {
		st.AIQueueTimeout = 20
	}
	return nil
}

func (s *Store) SaveSettings(st Settings) error {
	if st.LinkWhitelist == nil {
		st.LinkWhitelist = []string{}
	}
	raw, err := json.Marshal(st.LinkWhitelist)
	if err != nil {
		return err
	}
	if st.AIHeaders == nil {
		st.AIHeaders = []HeaderKV{}
	}
	headersRaw, err := json.Marshal(st.AIHeaders)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	kv := [][2]string{
		{"link_whitelist", string(raw)},
		{"link_notice", st.LinkNotice},
		{"ai_base_url", st.AIBaseURL},
		{"ai_api_key", st.AIAPIKey},
		{"ai_model", st.AIModel},
		{"ai_action", st.AIAction},
		{"ai_notice", st.AINotice},
		{"ai_timeout_seconds", strconv.Itoa(st.AITimeout)},
		{"ai_min_length", strconv.Itoa(st.AIMinLength)},
		{"ai_min_confidence", strconv.FormatFloat(st.AIMinConfidence, 'f', -1, 64)},
		{"ai_daily_limit", strconv.Itoa(st.AIDailyLimit)},
		{"ai_mute_seconds", strconv.Itoa(st.AIMuteSeconds)},
		{"ai_vision_enabled", boolStr(st.AIVisionEnabled)},
		{"ai_vision_model", st.AIVisionModel},
		{"ai_vision_detail", st.AIVisionDetail},
		{"ai_max_image_mb", strconv.Itoa(st.AIMaxImageMB)},
		{"ai_concurrency", strconv.Itoa(st.AIConcurrency)},
		{"ai_queue_timeout_seconds", strconv.Itoa(st.AIQueueTimeout)},
		{"ai_headers", string(headersRaw)},
	}
	for _, item := range kv {
		if _, err := tx.Exec(`INSERT INTO settings(key, value) VALUES(?,?)
			ON CONFLICT(key) DO UPDATE SET value=excluded.value`, item[0], item[1]); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func boolStr(b bool) string {
	if b {
		return "1"
	}
	return "0"
}
