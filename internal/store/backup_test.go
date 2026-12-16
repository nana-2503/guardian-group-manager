package store

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupExportImportRoundTrip(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "backup.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	rule, err := st.CreateRule(Rule{
		Name: "测试规则", Pattern: "广告词", MatchType: "contains",
		Action: "recall_mute", Notice: "请勿发广告", MuteSeconds: 120, Enabled: true,
	})
	if err != nil {
		t.Fatalf("create rule: %v", err)
	}
	if _, err := st.EnsureGroup("G_BACKUP_1", "备份测试群", "all"); err != nil {
		t.Fatalf("ensure group: %v", err)
	}
	g, _, _ := st.GetGroup("G_BACKUP_1")
	g.BlockLinks = true
	g.KeywordFirst = true
	g.ExemptMembers = []string{"MEMBER_A"}
	g.ViolationLimit = 3
	g.KickLimit = 5
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}
	if err := st.IncrementGroupChecked("G_BACKUP_1"); err != nil {
		t.Fatalf("increment checked: %v", err)
	}
	if err := st.IncrementGroupChecked("G_BACKUP_1"); err != nil {
		t.Fatalf("increment checked: %v", err)
	}
	if err := st.SaveWelcome("G_BACKUP_1", WelcomeConfig{Enabled: true, Text: "欢迎新人"}); err != nil {
		t.Fatalf("save welcome: %v", err)
	}
	img := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 1, 2, 3}
	if err := st.SaveWelcomeImage("G_BACKUP_1", "image/png", "welcome.png", img); err != nil {
		t.Fatalf("save welcome image: %v", err)
	}
	settings, err := st.GetSettings()
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}
	settings.LinkWhitelist = []string{"example.com"}
	settings.LinkNotice = "不要发链接"
	settings.AIBaseURL = "https://api.deepseek.com"
	settings.AIAPIKey = "sk-test"
	settings.AIModel = "deepseek-chat"
	settings.AIMinConfidence = 0.8
	if err := st.SaveSettings(settings); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	if err := st.UpsertMember(MemberInfo{GroupID: "G_BACKUP_1", MemberOpenID: "MEMBER_A", Nickname: "小明", Role: "admin"}); err != nil {
		t.Fatalf("upsert member: %v", err)
	}
	if err := st.AddLog(LogEntry{Ts: 1000, GroupID: "G_BACKUP_1", GroupName: "备份测试群", UserID: "U1", Nickname: "坏人", Kind: "keyword", Detail: "测试规则", Message: "广告词", Action: "recall", OK: true}); err != nil {
		t.Fatalf("add log: %v", err)
	}
	if err := st.AddAILog(AILog{Ts: 2000, GroupID: "G_BACKUP_1", Kind: "text", Model: "deepseek-chat", IsAd: true, Category: "广告", Confidence: 0.9, Reason: "测试", Action: "recall", OK: true, Message: "广告词", Content: "原文"}); err != nil {
		t.Fatalf("add ai log: %v", err)
	}

	backup, err := st.ExportBackup(true)
	if err != nil {
		t.Fatalf("export backup: %v", err)
	}
	if backup.App != BackupApp || backup.Version != BackupVersion || !backup.IncludeLogs {
		t.Fatalf("backup header = %+v", backup)
	}
	if len(backup.Rules) != 1 || backup.Rules[0].ID != rule.ID || backup.Rules[0].Name != "测试规则" {
		t.Fatalf("backup rules = %+v", backup.Rules)
	}
	if len(backup.Groups) != 1 || backup.Groups[0].GroupID != "G_BACKUP_1" || !backup.Groups[0].BlockLinks || backup.Groups[0].CheckedCount != 2 {
		t.Fatalf("backup groups = %+v", backup.Groups)
	}
	if len(backup.Welcomes) != 1 || backup.Welcomes[0].ImageData == "" || backup.Welcomes[0].Text != "欢迎新人" {
		t.Fatalf("backup welcomes = %+v", backup.Welcomes)
	}
	if len(backup.Logs) != 1 || len(backup.AILogs) != 1 {
		t.Fatalf("backup logs = %d, ai logs = %d", len(backup.Logs), len(backup.AILogs))
	}

	// 破坏当前数据后再恢复。
	if _, err := st.CreateRule(Rule{Name: "临时规则", Pattern: "x", MatchType: "contains", Action: "recall", Enabled: true}); err != nil {
		t.Fatalf("create extra rule: %v", err)
	}
	g.BlockLinks = false
	g.KickLimit = 0
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}
	if err := st.DeleteWelcomeImage("G_BACKUP_1"); err != nil {
		t.Fatalf("delete welcome image: %v", err)
	}
	if err := st.SaveWelcome("G_BACKUP_1", WelcomeConfig{Enabled: false, Text: "changed"}); err != nil {
		t.Fatalf("save welcome: %v", err)
	}
	settings.LinkWhitelist = []string{"changed.example"}
	if err := st.SaveSettings(settings); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	if err := st.AddLog(LogEntry{Ts: 3000, Kind: "system", Message: "extra"}); err != nil {
		t.Fatalf("add extra log: %v", err)
	}

	if err := st.ImportBackup(*backup); err != nil {
		t.Fatalf("import backup: %v", err)
	}

	rules, err := st.ListRules()
	if err != nil {
		t.Fatalf("list rules: %v", err)
	}
	if len(rules) != 1 || rules[0].ID != rule.ID || rules[0].Pattern != "广告词" {
		t.Fatalf("restored rules = %+v", rules)
	}
	restoredGroup, _, err := st.GetGroup("G_BACKUP_1")
	if err != nil {
		t.Fatalf("get group: %v", err)
	}
	if !restoredGroup.BlockLinks || !restoredGroup.KeywordFirst || restoredGroup.KickLimit != 5 || restoredGroup.CheckedCount != 2 ||
		len(restoredGroup.ExemptMembers) != 1 || restoredGroup.ExemptMembers[0] != "MEMBER_A" {
		t.Fatalf("restored group = %+v", restoredGroup)
	}
	welcome, found, err := st.GetWelcome("G_BACKUP_1")
	if err != nil || !found {
		t.Fatalf("get welcome: found=%v err=%v", found, err)
	}
	if !welcome.Enabled || welcome.Text != "欢迎新人" || welcome.ImageMime != "image/png" {
		t.Fatalf("restored welcome = %+v", welcome)
	}
	_, _, restoredImg, found, err := st.GetWelcomeImage("G_BACKUP_1")
	if err != nil || !found || !bytes.Equal(restoredImg, img) {
		t.Fatalf("restored welcome image: found=%v err=%v data=%v", found, err, restoredImg)
	}
	restoredSettings, err := st.GetSettings()
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}
	if len(restoredSettings.LinkWhitelist) != 1 || restoredSettings.LinkWhitelist[0] != "example.com" ||
		restoredSettings.LinkNotice != "不要发链接" || restoredSettings.AIAPIKey != "sk-test" ||
		restoredSettings.AIMinConfidence != 0.8 {
		t.Fatalf("restored settings = %+v", restoredSettings)
	}
	members, err := st.ListMembers("G_BACKUP_1")
	if err != nil || len(members) != 1 || members[0].MemberOpenID != "MEMBER_A" {
		t.Fatalf("restored members = %+v err=%v", members, err)
	}
	logs, total, err := st.ListLogs(LogQuery{Limit: 50})
	if err != nil || total != 1 || len(logs) != 1 || logs[0].ID != 1 || logs[0].Message != "广告词" {
		t.Fatalf("restored logs = %+v total=%d err=%v", logs, total, err)
	}
	aiLogs, aiTotal, err := st.ListAILogs(AILogQuery{Limit: 50})
	if err != nil || aiTotal != 1 || len(aiLogs) != 1 || aiLogs[0].ID != 1 || aiLogs[0].Content != "原文" {
		t.Fatalf("restored ai logs = %+v total=%d err=%v", aiLogs, aiTotal, err)
	}
}

func TestBackupWithoutLogsKeepsExistingLogs(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "backup.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	if _, err := st.CreateRule(Rule{Name: "规则A", Pattern: "abc", MatchType: "contains", Action: "recall", Enabled: true}); err != nil {
		t.Fatalf("create rule: %v", err)
	}
	if err := st.AddLog(LogEntry{Ts: 1000, Kind: "system", Message: "保留日志"}); err != nil {
		t.Fatalf("add log: %v", err)
	}
	backup, err := st.ExportBackup(false)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if backup.IncludeLogs || len(backup.Logs) != 0 || len(backup.AILogs) != 0 {
		t.Fatalf("backup should not include logs: %+v", backup)
	}
	if _, err := st.CreateRule(Rule{Name: "规则B", Pattern: "def", MatchType: "contains", Action: "recall", Enabled: true}); err != nil {
		t.Fatalf("create rule: %v", err)
	}
	if err := st.ImportBackup(*backup); err != nil {
		t.Fatalf("import: %v", err)
	}
	rules, err := st.ListRules()
	if err != nil || len(rules) != 1 || rules[0].Name != "规则A" {
		t.Fatalf("rules = %+v err=%v", rules, err)
	}
	logs, total, err := st.ListLogs(LogQuery{Limit: 50})
	if err != nil || total != 1 || len(logs) != 1 || logs[0].Message != "保留日志" {
		t.Fatalf("logs = %+v total=%d err=%v", logs, total, err)
	}
}

func TestImportBackupValidation(t *testing.T) {
	st, err := Open(filepath.Join(t.TempDir(), "backup.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	cases := []struct {
		name   string
		backup Backup
	}{
		{"wrong app", Backup{App: "other", Version: 1}},
		{"wrong version", Backup{App: BackupApp, Version: 99}},
		{"bad match type", Backup{App: BackupApp, Version: 1, Rules: []Rule{{Pattern: "x", MatchType: "fuzzy"}}}},
		{"empty pattern", Backup{App: BackupApp, Version: 1, Rules: []Rule{{MatchType: "contains"}}}},
		{"bad image base64", Backup{App: BackupApp, Version: 1, Welcomes: []BackupWelcome{{GroupID: "G1", ImageData: "!!!not-base64!!!"}}}},
	}
	for _, tc := range cases {
		err := st.ImportBackup(tc.backup)
		if err == nil || !strings.Contains(err.Error(), ErrInvalidBackup.Error()) {
			t.Errorf("%s: err = %v, want invalid backup", tc.name, err)
		}
	}
}
