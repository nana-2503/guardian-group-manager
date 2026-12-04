package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func openTest(t *testing.T) *Store {
	t.Helper()
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestGroupRoundTrip(t *testing.T) {
	st := openTest(t)
	g, err := st.EnsureGroup("GROUP_OPENID_1", "", "mention")
	if err != nil {
		t.Fatalf("ensure: %v", err)
	}
	if !g.Enabled || !g.KeywordCheck || g.BlockLinks || !g.ExemptAdmins || g.AICheck {
		t.Errorf("defaults = %+v", g)
	}
	if g.MessageMode != "mention" {
		t.Errorf("mode = %q", g.MessageMode)
	}

	g.Name = "测试群"
	g.BlockLinks = true
	g.ExemptAdmins = false
	g.ExemptMembers = []string{"MEMBER_OPENID_A", "MEMBER_OPENID_B"}
	g.ReplyMode = "mention"
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := st.SetMessageMode("GROUP_OPENID_1", "all"); err != nil {
		t.Fatalf("set mode: %v", err)
	}

	got, found, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil || !found {
		t.Fatalf("get: found=%v err=%v", found, err)
	}
	if got.Name != "测试群" || !got.BlockLinks || got.ExemptAdmins || got.MessageMode != "all" {
		t.Errorf("got = %+v", got)
	}
	if got.ReplyMode != "mention" {
		t.Errorf("reply mode = %q", got.ReplyMode)
	}
	if len(got.ExemptMembers) != 2 || got.ExemptMembers[1] != "MEMBER_OPENID_B" {
		t.Errorf("exempt = %v", got.ExemptMembers)
	}

	groups, err := st.ListGroups()
	if err != nil || len(groups) != 1 {
		t.Fatalf("list groups: len=%d err=%v", len(groups), err)
	}

	if _, err := st.EnsureGroup("GROUP_OPENID_1", "覆盖", ""); err != nil {
		t.Fatalf("ensure again: %v", err)
	}
	got, _, _ = st.GetGroup("GROUP_OPENID_1")
	if got.Name != "测试群" {
		t.Errorf("name overwritten: %q", got.Name)
	}
}

func TestMemberRoundTrip(t *testing.T) {
	st := openTest(t)
	if err := st.UpsertMember(MemberInfo{GroupID: "G1", MemberOpenID: "M2", Nickname: "小红", Role: "member"}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	if err := st.UpsertMember(MemberInfo{GroupID: "G1", MemberOpenID: "M1", Nickname: "小明", Role: "admin", JoinedAt: "2025-08-20"}); err != nil {
		t.Fatalf("upsert: %v", err)
	}
	members, err := st.ListMembers("G1")
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(members) != 2 || members[0].Nickname != "小明" || members[1].Nickname != "小红" {
		t.Fatalf("members = %+v", members)
	}
	// 更新昵称与角色，已有入群时间应保留。
	if err := st.UpsertMember(MemberInfo{GroupID: "G1", MemberOpenID: "M1", Nickname: "大明", Role: "owner"}); err != nil {
		t.Fatalf("upsert again: %v", err)
	}
	members, _ = st.ListMembers("G1")
	if members[0].Nickname != "大明" || members[0].Role != "owner" || members[0].JoinedAt != "2025-08-20" {
		t.Errorf("updated = %+v", members[0])
	}
	if got, err := st.ListMembers("NOBODY"); err != nil || len(got) != 0 {
		t.Errorf("empty group = %v err = %v", got, err)
	}
}

func TestAILogRoundTrip(t *testing.T) {
	st := openTest(t)
	entry := AILog{
		Ts: 1000, GroupID: "G1", GroupName: "测试群", UserID: "M1", Nickname: "小明",
		MsgID: "MSG1", Kind: "image", Model: "deepseek-flash", Endpoint: "https://x/chat/completions",
		Status: 200, DurationMS: 321, Request: `{"model":"deepseek-flash"}`,
		Response: `{"is_ad":true}`, IsAd: true, Category: "广告", Confidence: 0.9,
		Reason: "二维码引流", Action: "recall", OK: true, Message: "图片：https://cdn/x.png",
		Content: "扫码加微信",
	}
	if err := st.AddAILog(entry); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := st.AddAILog(AILog{Ts: 1001, Kind: "text", Action: "pass", OK: true}); err != nil {
		t.Fatalf("add text: %v", err)
	}

	logs, total, err := st.ListAILogs(AILogQuery{Limit: 10})
	if err != nil || total != 2 || len(logs) != 2 {
		t.Fatalf("list: total=%d len=%d err=%v", total, len(logs), err)
	}
	if logs[0].Kind != "text" {
		t.Errorf("newest first expected, got %+v", logs[0])
	}
	images, total, err := st.ListAILogs(AILogQuery{Kind: "image"})
	if err != nil || total != 1 || len(images) != 1 {
		t.Fatalf("filter: total=%d err=%v", total, err)
	}
	got := images[0]
	if !got.IsAd || !got.OK || got.Model != "deepseek-flash" || got.DurationMS != 321 ||
		got.Category != "广告" || got.Action != "recall" || got.MsgID != "MSG1" ||
		got.Content != "扫码加微信" {
		t.Errorf("entry = %+v", got)
	}
}

func TestGroupStats(t *testing.T) {
	st := openTest(t)
	if _, err := st.EnsureGroup("G_STATS", "", "all"); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	entries := []LogEntry{
		{Ts: 100, GroupID: "G_STATS", UserID: "M1", Kind: "keyword", OK: true},
		{Ts: 200, GroupID: "G_STATS", UserID: "M1", Kind: "link", OK: true},
		{Ts: 300, GroupID: "G_STATS", UserID: "M2", Kind: "image", OK: false},
		{Ts: 400, GroupID: "G_STATS", UserID: "M2", Kind: "ai", OK: true},
		{Ts: 500, GroupID: "G_STATS", UserID: "M2", Kind: "system", OK: true},
		{Ts: 600, GroupID: "OTHER", UserID: "M3", Kind: "keyword", OK: true},
	}
	for _, e := range entries {
		if err := st.AddLog(e); err != nil {
			t.Fatalf("add log: %v", err)
		}
	}
	stats, err := st.GroupStats("G_STATS", 250)
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	if stats.Total != 4 || stats.Recalls != 3 || stats.Today != 2 {
		t.Errorf("stats = %+v", stats)
	}
	if stats.Keyword != 1 || stats.Link != 1 || stats.Image != 1 || stats.AI != 1 {
		t.Errorf("kind counts = %+v", stats)
	}
}

func TestLogsAndCounts(t *testing.T) {
	st := openTest(t)
	if _, err := st.EnsureGroup("GROUP_OPENID_1", "", "all"); err != nil {
		t.Fatalf("ensure: %v", err)
	}
	for _, entry := range []LogEntry{
		{Ts: 1000, GroupID: "GROUP_OPENID_1", UserID: "MEMBER_OPENID_A", Kind: "keyword", OK: true},
		{Ts: 1001, GroupID: "GROUP_OPENID_1", UserID: "MEMBER_OPENID_A", Kind: "link", OK: false},
		{Ts: 1002, GroupID: "GROUP_OPENID_2", Kind: "system", OK: true},
	} {
		if err := st.AddLog(entry); err != nil {
			t.Fatalf("add log: %v", err)
		}
	}

	logs, total, err := st.ListLogs(LogQuery{GroupID: "GROUP_OPENID_1", Limit: 10})
	if err != nil || total != 2 || len(logs) != 2 {
		t.Fatalf("filtered logs: total=%d len=%d err=%v", total, len(logs), err)
	}
	if logs[0].Kind != "link" {
		t.Errorf("newest first expected, got %+v", logs[0])
	}

	logs, total, err = st.ListLogs(LogQuery{Kind: "system", Limit: 10})
	if err != nil || total != 1 || len(logs) != 1 {
		t.Fatalf("kind filter: total=%d err=%v", total, err)
	}

	_, groups, recalls, err := st.Counts(0)
	if err != nil {
		t.Fatalf("counts: %v", err)
	}
	if groups != 1 || recalls != 1 {
		t.Errorf("groups=%d recalls=%d", groups, recalls)
	}
}

func TestSettingsRoundTrip(t *testing.T) {
	st := openTest(t)
	stored, err := st.GetSettings()
	if err != nil {
		t.Fatalf("get defaults: %v", err)
	}
	if stored.LinkWhitelist == nil || len(stored.LinkWhitelist) != 0 {
		t.Errorf("default whitelist = %#v", stored.LinkWhitelist)
	}

	in := Settings{
		LinkWhitelist:         []string{"qq.com", "docs.python.org"},
		LinkNotice:            "请遵守群规",
		AIMinConfidence:       0.9,
		AIImageModel:          "gpt-image-1",
		AIImageBaseURL:        "https://api.openai.com/v1",
		AIImageAPIKey:         "sk-image",
		AIImageSize:           "1024x1024",
		AIChatDailyLimit:      321,
		AIChatCooldownSeconds: 7,
		AIChatMaxReplyChars:   450,
		AIChatMaxInputChars:   600,
	}
	if err := st.SaveSettings(in); err != nil {
		t.Fatalf("save: %v", err)
	}
	got, err := st.GetSettings()
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if len(got.LinkWhitelist) != 2 || got.LinkNotice != "请遵守群规" || got.AIMinConfidence != 0.9 {
		t.Errorf("settings = %+v", got)
	}
	if got.AIImageModel != "gpt-image-1" || got.AIImageBaseURL != "https://api.openai.com/v1" ||
		got.AIImageAPIKey != "sk-image" || got.AIImageSize != "1024x1024" ||
		got.AIChatDailyLimit != 321 || got.AIChatCooldownSeconds != 7 ||
		got.AIChatMaxReplyChars != 450 || got.AIChatMaxInputChars != 600 {
		t.Errorf("chat settings = %+v", got)
	}

	if err := st.SaveSettings(Settings{}); err != nil {
		t.Fatalf("save empty: %v", err)
	}
	got, err = st.GetSettings()
	if err != nil {
		t.Fatalf("get empty: %v", err)
	}
	if got.LinkWhitelist == nil || len(got.LinkWhitelist) != 0 || got.LinkNotice != "" {
		t.Errorf("empty settings = %+v", got)
	}
}

func TestMigrateLegacyIntegerGroups(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatalf("open raw: %v", err)
	}
	if _, err := db.Exec(`
		CREATE TABLE groups (
			group_id INTEGER PRIMARY KEY,
			name TEXT NOT NULL DEFAULT '',
			enabled INTEGER NOT NULL DEFAULT 1
		);
		CREATE TABLE logs (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			ts INTEGER NOT NULL DEFAULT 0
		);
		INSERT INTO groups(group_id, name, enabled) VALUES(123456, '旧群', 1);
		INSERT INTO logs(ts) VALUES(100);
	`); err != nil {
		t.Fatalf("seed legacy schema: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close raw: %v", err)
	}

	st, err := Open(path)
	if err != nil {
		t.Fatalf("open migrated store: %v", err)
	}
	defer st.Close()

	var groupCount int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM groups`).Scan(&groupCount); err != nil {
		t.Fatalf("count groups: %v", err)
	}
	if groupCount != 0 {
		t.Errorf("new groups table has %d rows", groupCount)
	}

	var legacyTable string
	if err := st.db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name LIKE 'groups_legacy_%'`).Scan(&legacyTable); err != nil {
		t.Fatalf("find legacy table: %v", err)
	}
	var name string
	if err := st.db.QueryRow(`SELECT name FROM ` + legacyTable + ` WHERE group_id=123456`).Scan(&name); err != nil {
		t.Fatalf("read legacy row: %v", err)
	}
	if name != "旧群" {
		t.Errorf("legacy name = %q", name)
	}

	var logsLegacy int
	if err := st.db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name LIKE 'logs_legacy_%'`).Scan(&logsLegacy); err != nil {
		t.Fatalf("find legacy logs: %v", err)
	}
	if logsLegacy != 1 {
		t.Errorf("legacy logs tables = %d", logsLegacy)
	}

	if _, err := st.EnsureGroup("GROUP_OPENID_NEW", "新群", "all"); err != nil {
		t.Fatalf("ensure after migration: %v", err)
	}
	var got string
	if err := st.db.QueryRow(`SELECT group_id FROM groups WHERE group_id='GROUP_OPENID_NEW'`).Scan(&got); err != nil {
		t.Fatalf("read new group: %v", err)
	}
	if got != "GROUP_OPENID_NEW" {
		t.Errorf("new group id = %q", got)
	}
}
