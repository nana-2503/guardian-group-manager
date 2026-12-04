package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestEnsureAdminPasswordGeneratesAndPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	custom := `# 自定义配置
listen: "127.0.0.1:9000"
database: "data/custom.db"
admin:
  username: "boss"
  session_hours: 6
`
	if err := os.WriteFile(path, []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path, false)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	password, err := EnsureAdminPassword(path, &cfg)
	if err != nil {
		t.Fatalf("EnsureAdminPassword: %v", err)
	}
	if len(password) < 16 {
		t.Fatalf("generated password too short: %q", password)
	}
	if cfg.Admin.Password != password {
		t.Fatalf("cfg password not applied")
	}

	reloaded, err := Load(path, false)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if reloaded.Admin.Password != password {
		t.Fatalf("persisted password = %q", reloaded.Admin.Password)
	}
	if reloaded.Admin.Username != "boss" || reloaded.Admin.SessionHours != 6 {
		t.Fatalf("admin settings changed: %+v", reloaded.Admin)
	}
	if reloaded.Listen != "127.0.0.1:9000" || reloaded.Database != "data/custom.db" {
		t.Fatalf("other settings changed: %+v", reloaded)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "# 自定义配置") {
		t.Fatalf("comments lost:\n%s", raw)
	}
}

func TestEnsureAdminPasswordKeepsExisting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	cfg, err := Load(path, true)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if _, err := EnsureAdminPassword(path, &cfg); err != nil {
		t.Fatalf("first generate: %v", err)
	}
	first := cfg.Admin.Password

	password, err := EnsureAdminPassword(path, &cfg)
	if err != nil {
		t.Fatalf("second ensure: %v", err)
	}
	if password != "" || cfg.Admin.Password != first {
		t.Fatalf("password regenerated: returned %q", password)
	}
}

func TestSaveQQBotCredentialsPreservesOtherSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(defaultTemplate), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := SaveQQBotCredentials(path, "1024", "secret-value"); err != nil {
		t.Fatalf("SaveQQBotCredentials: %v", err)
	}

	cfg, err := Load(path, false)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.QQBot.AppID != "1024" || cfg.QQBot.AppSecret != "secret-value" {
		t.Fatalf("credentials = %q / %q", cfg.QQBot.AppID, cfg.QQBot.AppSecret)
	}
	if cfg.Listen != "0.0.0.0:8090" || cfg.Database != "data/groupguard.db" {
		t.Fatalf("other settings changed: %+v", cfg)
	}
	if cfg.QRBind.ScriptPath != defaultScriptPath {
		t.Fatalf("script path = %q", cfg.QRBind.ScriptPath)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, want := range []string{"# 守护者群管 配置文件", "listen:", "database:", "console_url:", "\nqq_bot:\n  app_id:"} {
		if !strings.Contains(text, want) {
			t.Errorf("saved config lost %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "app_secret: \"\"") {
		t.Errorf("app_secret was not written:\n%s", text)
	}
}

func TestSaveQQBotCredentialsCreatesMissingConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := SaveQQBotCredentials(path, "app-1", "sec-1"); err != nil {
		t.Fatalf("SaveQQBotCredentials: %v", err)
	}
	cfg, err := Load(path, false)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.QQBot.AppID != "app-1" || cfg.QQBot.AppSecret != "sec-1" {
		t.Fatalf("credentials = %q / %q", cfg.QQBot.AppID, cfg.QQBot.AppSecret)
	}
}

func TestSaveQQBotCredentialsKeepsCustomValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.yaml")
	custom := `# 自定义配置
listen: "127.0.0.1:9000" # 内网监听
database: "data/custom.db"
qq_bot:
  console_url: "https://example.com/console"
`
	if err := os.WriteFile(path, []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SaveQQBotCredentials(path, "42", "s3cret"); err != nil {
		t.Fatalf("SaveQQBotCredentials: %v", err)
	}
	cfg, err := Load(path, false)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Listen != "127.0.0.1:9000" || cfg.Database != "data/custom.db" {
		t.Fatalf("custom settings changed: %+v", cfg)
	}
	if cfg.QQBot.ConsoleURL != "https://example.com/console" {
		t.Fatalf("console url = %q", cfg.QQBot.ConsoleURL)
	}
	if cfg.QQBot.AppID != "42" || cfg.QQBot.AppSecret != "s3cret" {
		t.Fatalf("credentials = %q / %q", cfg.QQBot.AppID, cfg.QQBot.AppSecret)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "# 自定义配置") || !strings.Contains(string(raw), "# 内网监听") {
		t.Fatalf("comments lost:\n%s", raw)
	}
}
