package config

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"strings"

	"gopkg.in/yaml.v3"
)

type QQBot struct {
	AppID      string `yaml:"app_id"`
	AppSecret  string `yaml:"app_secret"`
	ConsoleURL string `yaml:"console_url"`
}

type QRBind struct {
	NodePath   string `yaml:"node_path"`   // Node.js 可执行文件，留空自动查找
	ScriptPath string `yaml:"script_path"` // 扫码辅助脚本（首次使用需 npm install）
}

type ImageModeration struct {
	Enabled        bool   `yaml:"enabled"`         // 图片广告识别总开关（需安装 tesseract）
	Action         string `yaml:"action"`          // recall | recall_warn | recall_mute
	Notice         string `yaml:"notice"`          // 命中后的提示文案
	TesseractPath  string `yaml:"tesseract_path"`  // Tesseract 可执行文件，留空自动查找
	Languages      string `yaml:"languages"`       // OCR 语言，默认 chi_sim+eng
	TimeoutSeconds int    `yaml:"timeout_seconds"` // 单张图片识别超时（秒）
	MaxMB          int    `yaml:"max_mb"`          // 图片下载体积上限（MB）
	MuteSeconds    int    `yaml:"mute_seconds"`    // recall_mute 时的禁言时长（秒）
}

type VideoModeration struct {
	FfmpegPath     string `yaml:"ffmpeg_path"`     // ffmpeg 可执行文件，留空自动查找
	TimeoutSeconds int    `yaml:"timeout_seconds"` // 单条视频截帧超时（秒）
	MaxMB          int    `yaml:"max_mb"`          // 视频下载体积上限（MB）
}

type Admin struct {
	Username     string `yaml:"username"`
	Password     string `yaml:"password"` // 明文或 bcrypt 哈希（$2a$/$2b$/$2y$ 开头）
	SessionHours int    `yaml:"session_hours"`
}

type Config struct {
	Listen   string          `yaml:"listen"`
	Database string          `yaml:"database"`
	Admin    Admin           `yaml:"admin"`
	QQBot    QQBot           `yaml:"qq_bot"`
	QRBind   QRBind          `yaml:"qr_bind"`
	ImageMod ImageModeration `yaml:"image_moderation"`
	VideoMod VideoModeration `yaml:"video_moderation"`

	// Path 是当前配置文件路径，不会写入 YAML。
	Path string `yaml:"-"`
}

const defaultScriptPath = "qrbind/index.mjs"

const (
	defaultAdminUsername = "admin"
	defaultSessionHours  = 12
)

const defaultTemplate = `# 守护者群管 配置文件
listen: "0.0.0.0:8090"         # Web 管理后台监听地址
database: "data/groupguard.db" # SQLite 数据库文件路径

# Web 管理后台登录账号（密码留空时首次启动自动生成随机密码）
admin:
  username: "admin"
  password: ""                 # 支持明文或 bcrypt 哈希（$2a$/$2b$/$2y$ 开头）
  session_hours: 12            # 登录有效期（小时）

# QQ 机器人开放平台 https://q.qq.com/qqbot/ 创建/绑定机器人后获取
qq_bot:
  app_id: ""                   # 机器人 AppID
  app_secret: ""               # 机器人 AppSecret
  console_url: "https://q.qq.com/qqbot/" # 管理后台「打开开放平台」按钮地址

# 扫码绑定机器人：需要 Node.js 18+，并在 qrbind 目录执行 npm install
qr_bind:
  node_path: ""                # Node.js 路径，留空自动查找（也可设 GROUPGUARD_NODE）
  script_path: "qrbind/index.mjs"

# 图片广告识别：对图片消息做本地 OCR（需安装 tesseract + 中文语言包），
# 识别出的文字同样走关键词/链接规则。默认撤回 + 警告。
image_moderation:
  enabled: true                # 总开关
  action: "recall_warn"         # recall | recall_warn | recall_mute
  notice: "图片广告已撤回，请勿发布" # 命中后的提示文案
  tesseract_path: "tesseract"  # Tesseract 可执行文件，留空自动查找
  languages: "chi_sim+eng"     # OCR 语言
  timeout_seconds: 20          # 单张图片识别超时（秒）
  max_mb: 5                    # 图片下载体积上限（MB）
  mute_seconds: 600            # recall_mute 时的禁言时长（秒）

# 视频首帧检测：需要 ffmpeg。开启「图片识别」与「AI 检测」的群会把视频首帧
# 交给视觉模型审核；本地 OCR 也会在 AI 失败时兜底。想直接禁止所有视频，
# 请在「群组」页开启「禁止视频」。
video_moderation:
  ffmpeg_path: "ffmpeg"        # ffmpeg 可执行文件，留空自动查找
  timeout_seconds: 20          # 单条视频截帧超时（秒）
  max_mb: 30                   # 视频下载体积上限（MB）
`

func Default() Config {
	return Config{
		Listen:   "0.0.0.0:8090",
		Database: "data/groupguard.db",
		Admin: Admin{
			Username:     defaultAdminUsername,
			SessionHours: defaultSessionHours,
		},
		QQBot: QQBot{
			ConsoleURL: "https://q.qq.com/qqbot/",
		},
		QRBind: QRBind{ScriptPath: defaultScriptPath},
		ImageMod: ImageModeration{
			Enabled:        true,
			Action:         "recall_warn",
			Notice:         "图片广告已撤回，请勿发布",
			TesseractPath:  "tesseract",
			Languages:      "chi_sim+eng",
			TimeoutSeconds: 20,
			MaxMB:          5,
			MuteSeconds:    600,
		},
		VideoMod: VideoModeration{
			FfmpegPath:     "ffmpeg",
			TimeoutSeconds: 20,
			MaxMB:          30,
		},
	}
}

func (c *Config) normalizeAdmin() {
	c.Admin.Username = strings.TrimSpace(c.Admin.Username)
	if c.Admin.Username == "" {
		c.Admin.Username = defaultAdminUsername
	}
	if c.Admin.SessionHours <= 0 {
		c.Admin.SessionHours = defaultSessionHours
	}
	if c.Admin.SessionHours > 720 {
		c.Admin.SessionHours = 720
	}
}

// Load reads the YAML config file. When the file is missing it is created
// with commented defaults, so first-run does not require any manual setup.
func Load(path string, allowCreate bool) (Config, error) {
	cfg := Default()
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) || !allowCreate {
			return cfg, fmt.Errorf("读取配置文件失败: %w", err)
		}
		if err := os.WriteFile(path, []byte(defaultTemplate), 0o644); err != nil {
			return cfg, fmt.Errorf("写入默认配置失败: %w", err)
		}
		data = []byte(defaultTemplate)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return cfg, fmt.Errorf("解析配置文件失败: %w", err)
	}
	def := Default()
	if cfg.Listen == "" {
		cfg.Listen = def.Listen
	}
	if cfg.Database == "" {
		cfg.Database = def.Database
	}
	if cfg.QQBot.ConsoleURL == "" {
		cfg.QQBot.ConsoleURL = def.QQBot.ConsoleURL
	}
	if cfg.QRBind.ScriptPath == "" {
		cfg.QRBind.ScriptPath = def.QRBind.ScriptPath
	}
	if cfg.ImageMod.Action == "" && cfg.ImageMod.Notice == "" && strings.TrimSpace(cfg.ImageMod.TesseractPath) == "" {
		cfg.ImageMod = def.ImageMod
	} else {
		switch cfg.ImageMod.Action {
		case "recall", "recall_warn", "recall_mute":
		default:
			cfg.ImageMod.Action = def.ImageMod.Action
		}
		if strings.TrimSpace(cfg.ImageMod.TesseractPath) == "" {
			cfg.ImageMod.TesseractPath = def.ImageMod.TesseractPath
		}
		if strings.TrimSpace(cfg.ImageMod.Languages) == "" {
			cfg.ImageMod.Languages = def.ImageMod.Languages
		}
		if cfg.ImageMod.TimeoutSeconds <= 0 {
			cfg.ImageMod.TimeoutSeconds = def.ImageMod.TimeoutSeconds
		}
		if cfg.ImageMod.MaxMB <= 0 {
			cfg.ImageMod.MaxMB = def.ImageMod.MaxMB
		}
		if cfg.ImageMod.MuteSeconds <= 0 {
			cfg.ImageMod.MuteSeconds = def.ImageMod.MuteSeconds
		}
	}
	if strings.TrimSpace(cfg.VideoMod.FfmpegPath) == "" {
		cfg.VideoMod.FfmpegPath = def.VideoMod.FfmpegPath
	}
	if cfg.VideoMod.TimeoutSeconds <= 0 {
		cfg.VideoMod.TimeoutSeconds = def.VideoMod.TimeoutSeconds
	}
	if cfg.VideoMod.MaxMB <= 0 {
		cfg.VideoMod.MaxMB = def.VideoMod.MaxMB
	}
	cfg.normalizeAdmin()
	cfg.Path = path
	return cfg, nil
}

// EnsureAdminPassword 在管理员密码为空时生成随机密码并写回配置文件。
// 返回生成的密码（未生成时为空字符串），调用方不应把密码写入日志。
func EnsureAdminPassword(path string, cfg *Config) (string, error) {
	cfg.normalizeAdmin()
	if cfg.Admin.Password != "" {
		return "", nil
	}
	raw := make([]byte, 18)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("生成管理员密码失败: %w", err)
	}
	password := base64.RawURLEncoding.EncodeToString(raw)
	if path != "" {
		if err := SaveAdminCredentials(path, cfg.Admin.Username, password); err != nil {
			return "", err
		}
	}
	cfg.Admin.Password = password
	return password, nil
}

// SaveAdminCredentials 把管理员账号密码写回配置文件，保留注释与其他配置项。
func SaveAdminCredentials(path, username, password string) error {
	return updateConfig(path, func(root *yaml.Node) error {
		admin := mappingValue(root, "admin")
		if admin == nil || admin.Kind != yaml.MappingNode {
			admin = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			setMappingValue(root, "admin", admin)
		}
		setMappingString(admin, "username", username)
		setMappingString(admin, "password", password)
		return nil
	})
}

// SaveQQBotCredentials 把扫码得到的凭据写回配置文件，保留注释与其他配置项。
func SaveQQBotCredentials(path, appID, appSecret string) error {
	return updateConfig(path, func(root *yaml.Node) error {
		qqBot := mappingValue(root, "qq_bot")
		if qqBot == nil || qqBot.Kind != yaml.MappingNode {
			qqBot = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			setMappingValue(root, "qq_bot", qqBot)
		}
		setMappingString(qqBot, "app_id", appID)
		setMappingString(qqBot, "app_secret", appSecret)
		return nil
	})
}

// updateConfig 读取 YAML 配置、交给 update 修改顶层映射后原子写回。
func updateConfig(path string, update func(root *yaml.Node) error) error {
	if path == "" {
		return fmt.Errorf("配置文件路径未知")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("读取配置文件失败: %w", err)
		}
		data = []byte(defaultTemplate)
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("解析配置文件失败: %w", err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) == 0 {
		return fmt.Errorf("配置文件内容为空")
	}
	root := doc.Content[0]
	if root.Kind != yaml.MappingNode {
		return fmt.Errorf("配置文件格式不正确：顶层必须是键值对")
	}
	if err := update(root); err != nil {
		return err
	}

	out, err := marshalDocument(&doc)
	if err != nil {
		return fmt.Errorf("生成配置文件失败: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, out, 0o600); err != nil {
		return fmt.Errorf("写入配置文件失败: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("保存配置文件失败: %w", err)
	}
	return nil
}

func marshalDocument(doc *yaml.Node) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func mappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

func setMappingValue(node *yaml.Node, key string, value *yaml.Node) {
	if node.Kind != yaml.MappingNode {
		node.Kind = yaml.MappingNode
		node.Tag = "!!map"
		node.Value = ""
		node.Style = 0
		node.Content = nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			node.Content[i+1] = value
			return
		}
	}
	node.Content = append(node.Content,
		&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
		value,
	)
}

func setMappingString(node *yaml.Node, key, value string) {
	existing := mappingValue(node, key)
	if existing == nil {
		setMappingValue(node, key, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value})
		return
	}
	existing.Kind = yaml.ScalarNode
	existing.Tag = "!!str"
	existing.Value = value
	existing.Style = 0
	existing.Content = nil
}
