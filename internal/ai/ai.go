package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// ErrDisabled 表示 AI 审核未启用或未配置。
var ErrDisabled = errors.New("AI 审核未启用")

// Config 是 DeepSeek（OpenAI 兼容）接口配置。
type Config struct {
	Enabled       bool
	BaseURL       string
	APIKey        string
	Model         string
	Timeout       time.Duration
	MinLength     int
	MinConfidence float64 // AI 判定违规所需的最低置信度，0 表示不限制
	DailyLimit    int
	VisionEnabled bool
	VisionModel   string
	VisionDetail  string
	MaxImageMB    int
	// Headers 是额外请求头（如 OpenCode Go 需要的 x-opencode-session）。
	Headers map[string]string
}

// Verdict 是模型返回的判定结果。
type Verdict struct {
	IsAd       bool    `json:"is_ad"`
	Category   string  `json:"category"`
	Confidence float64 `json:"confidence"`
	Reason     string  `json:"reason"`
}

// Trace 记录一次模型调用的请求与响应，供后台审计与排查。
type Trace struct {
	Model    string
	Endpoint string
	Request  string
	Response string
	Status   int
	Duration time.Duration
}

const systemPrompt = `你是 QQ 群消息审核助手，负责判断消息是否属于广告、恶心或其他违规内容。
判定违规（is_ad=true）的情形：
1. 广告营销：推销商品/服务、招揽交易、引流拉人、发布联系方式（微信/QQ/手机号/群号）、推广站点或小程序、分享的名片/群名片里带推广引流信息、拉人头返利、兼职刷单、代开发票办证、AI 中转站/账号倒卖、色情招嫖、赌博诈骗；推销或引流 Telegram/电报/纸飞机等境外聊天工具、VPN/梯子/翻墙/机场节点等翻墙工具、游戏外挂/作弊工具，同样算广告。
2. 恶心低俗：传播粪便、排泄物、粑粑/屎、呕吐物、污秽物等令人强烈不适的内容，或大量发送 💩 等排泄物表情刷屏。
3. 灰产违法：网络赌博/博彩/棋牌彩票、跑分洗钱与银行卡/手机卡买卖、毒品与迷药、枪支弹药与管制刀具、假证假币假货、个人信息查询买卖/开盒、贷款套现与征信修复、传销资金盘与空气币、账号买卖、色情引流、黑客盗号、走私与违禁品交易；有偿渗透测试/渗透网站/攻击网站、DDoS/CC 攻击、流量攻击等黑客攻击服务，或出售相关工具与教程。
不算违规（is_ad=false）：日常聊天、技术讨论、提问求助、分享经验、偶尔使用常规表情、正常提及产品或链接、对广告的批评或提醒。
只输出 JSON，不要解释，格式：
{"is_ad": false, "category": "正常", "confidence": 0.0, "reason": "简短中文原因"}
category 取值：广告、诈骗、色情、辱骂、恶心、灰产、正常。`

const visionPrompt = `请审核这张 QQ 群消息图片，判断是否属于广告、恶心或其他违规内容。
判定违规（is_ad=true）的情形：
1. 恶心内容：图片主体或明显元素是粪便、屎、粑粑、排泄物、马桶污物、呕吐物、污秽物，包括写实照片、卡通图、恶搞图和 💩 类表情包。
2. 广告营销：图片中推销商品/服务、招揽交易、引流拉人、展示联系方式（微信/QQ/手机号/群号/二维码）、推广站点或小程序、拉人头返利、兼职刷单、代开发票办证、AI 中转站/账号倒卖、色情招嫖、赌博诈骗；图片中的二维码或文字在推广 Telegram/电报/纸飞机、VPN/梯子/翻墙/机场节点、游戏外挂/作弊工具，同样算广告。
3. 色情低俗：裸露、性暗示、色情招嫖等内容。
4. 灰产违法：图片、二维码或文字指向网络赌博、跑分洗钱、毒品迷药、枪支管制刀具、假证假币、个人信息买卖、贷款套现、传销资金盘、账号买卖、色情引流、黑客盗号、走私违禁品等；有偿渗透测试/渗透网站/攻击网站、DDoS/CC 攻击、流量攻击等黑客攻击服务，或出售相关工具与教程。
不算违规（is_ad=false）：正常聊天截图、技术内容、与上述无关的普通表情包、没有推广或恶心内容的图片。
只输出 JSON，不要解释，不要提取或转写图片中的文字，格式：
{"is_ad": false, "category": "正常", "confidence": 0.0, "reason": "简短中文原因"}
category 取值：广告、诈骗、色情、辱骂、恶心、灰产、正常。`

// Manager 持有可变配置与当日调用计数，可被多个消息处理协程并发使用。
type Manager struct {
	log  *slog.Logger
	http *http.Client

	mu   sync.Mutex
	cfg  Config
	day  string
	used int
}

func NewManager(log *slog.Logger) *Manager {
	if log == nil {
		log = slog.Default()
	}
	return &Manager{log: log, http: &http.Client{}}
}

// Update 热更新配置（保存设置后调用）。
func (m *Manager) Update(cfg Config) {
	cfg.BaseURL = strings.TrimSpace(cfg.BaseURL)
	cfg.APIKey = strings.TrimSpace(cfg.APIKey)
	cfg.Model = strings.TrimSpace(cfg.Model)
	if cfg.BaseURL == "" {
		cfg.BaseURL = "https://api.deepseek.com"
	}
	if cfg.Model == "" {
		cfg.Model = "deepseek-chat"
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 10 * time.Second
	}
	if cfg.MinLength <= 0 {
		cfg.MinLength = 4
	}
	if cfg.DailyLimit <= 0 {
		cfg.DailyLimit = 300
	}
	if cfg.VisionModel == "" {
		cfg.VisionModel = "deepseek-flash"
	}
	if cfg.VisionDetail == "" {
		cfg.VisionDetail = "low"
	}
	if cfg.MaxImageMB <= 0 {
		cfg.MaxImageMB = 5
	}
	m.mu.Lock()
	m.cfg = cfg
	m.mu.Unlock()
}

func (m *Manager) config() Config {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cfg
}

func (m *Manager) Enabled() bool {
	cfg := m.config()
	return cfg.Enabled && cfg.APIKey != ""
}

// VisionEnabled 报告是否启用图片视觉审核。
func (m *Manager) VisionEnabled() bool {
	cfg := m.config()
	return cfg.Enabled && cfg.APIKey != "" && cfg.VisionEnabled
}

func (m *Manager) minLength() int {
	return m.config().MinLength
}

// reserve 占用一次当日额度；返回 false 表示已超限。
func (m *Manager) reserve() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	today := time.Now().Format("2006-01-02")
	if m.day != today {
		m.day = today
		m.used = 0
	}
	limit := m.cfg.DailyLimit
	if limit <= 0 {
		limit = 300
	}
	if m.used >= limit {
		return false
	}
	m.used++
	return true
}

// Usage 返回当日已用次数与上限。
func (m *Manager) Usage() (used, limit int) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.day != time.Now().Format("2006-01-02") {
		return 0, m.cfg.DailyLimit
	}
	return m.used, m.cfg.DailyLimit
}

// Check 调用模型判断文本是否为广告。ErrDisabled 之外的错误由调用方放行。
func (m *Manager) Check(ctx context.Context, text string) (Verdict, Trace, error) {
	cfg := m.config()
	if !cfg.Enabled || cfg.APIKey == "" {
		return Verdict{}, Trace{}, ErrDisabled
	}
	text = strings.TrimSpace(text)
	if len([]rune(text)) < cfg.MinLength {
		return Verdict{}, Trace{}, ErrDisabled
	}
	if !m.reserve() {
		return Verdict{}, Trace{}, errors.New("已达当日 AI 审核调用上限")
	}
	content := []map[string]any{{"type": "text", "text": text}}
	return m.chat(ctx, cfg, cfg.Model, systemPrompt, content)
}

// CheckImage 下载图片并调用视觉模型判断是否为违规内容。
func (m *Manager) CheckImage(ctx context.Context, imageURL string) (Verdict, Trace, error) {
	cfg := m.config()
	if !m.VisionEnabled() {
		return Verdict{}, Trace{}, ErrDisabled
	}
	if !m.reserve() {
		return Verdict{}, Trace{}, errors.New("已达当日 AI 审核调用上限")
	}

	imageURL = strings.TrimSpace(imageURL)
	if imageURL == "" {
		return Verdict{}, Trace{Model: cfg.VisionModel, Endpoint: endpoint(cfg.BaseURL)}, errors.New("图片地址为空")
	}
	dataURL := imageURL
	if !strings.HasPrefix(imageURL, "data:") {
		data, mime, err := m.download(ctx, cfg, imageURL)
		if err != nil {
			return Verdict{}, Trace{Model: cfg.VisionModel, Endpoint: endpoint(cfg.BaseURL)}, err
		}
		dataURL = "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
	}
	return m.checkImageDataURL(ctx, cfg, dataURL)
}

// CheckImageData 直接审核图片/视频首帧字节，避免再次下载。
func (m *Manager) CheckImageData(ctx context.Context, data []byte, mime string) (Verdict, Trace, error) {
	cfg := m.config()
	if !m.VisionEnabled() {
		return Verdict{}, Trace{}, ErrDisabled
	}
	if !m.reserve() {
		return Verdict{}, Trace{}, errors.New("已达当日 AI 审核调用上限")
	}
	if len(data) == 0 {
		return Verdict{}, Trace{Model: cfg.VisionModel, Endpoint: endpoint(cfg.BaseURL)}, errors.New("图片内容为空")
	}
	mime = strings.TrimSpace(mime)
	if mime == "" {
		mime = http.DetectContentType(data)
	}
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = mime[:i]
	}
	dataURL := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
	return m.checkImageDataURL(ctx, cfg, dataURL)
}

// checkImageDataURL 把已编码的 data URL 交给视觉模型。
func (m *Manager) checkImageDataURL(ctx context.Context, cfg Config, dataURL string) (Verdict, Trace, error) {
	content := []map[string]any{
		{"type": "text", "text": "请审核这张图片。"},
		{"type": "image_url", "image_url": map[string]any{"url": dataURL, "detail": cfg.VisionDetail}},
	}
	return m.chat(ctx, cfg, cfg.VisionModel, visionPrompt, content)
}

// chat 发送一次 OpenAI 兼容对话补全请求并解析判定。
func (m *Manager) chat(ctx context.Context, cfg Config, model, sysPrompt string, content []map[string]any) (verdict Verdict, trace Trace, err error) {
	if strings.TrimSpace(model) == "" {
		model = cfg.Model
	}
	payload := map[string]any{
		"model": model,
		"messages": []map[string]any{
			{"role": "system", "content": sysPrompt},
			{"role": "user", "content": content},
		},
		"temperature":     0,
		"max_tokens":      1200,
		"stream":          false,
		"response_format": map[string]string{"type": "json_object"},
	}
	raw, _ := json.Marshal(payload)
	trace = Trace{
		Model:    model,
		Endpoint: endpoint(cfg.BaseURL),
		Request:  redactDataURL(string(raw)),
	}
	started := time.Now()
	defer func() { trace.Duration = time.Since(started) }()

	ctx, cancel := context.WithTimeout(ctx, cfg.Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint(cfg.BaseURL), bytes.NewReader(raw))
	if err != nil {
		trace.Response = err.Error()
		return Verdict{}, trace, fmt.Errorf("构造 AI 请求失败：%w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	applyHeaders(req, cfg.Headers)

	resp, err := m.http.Do(req)
	if err != nil {
		trace.Response = err.Error()
		return Verdict{}, trace, fmt.Errorf("调用 AI 接口失败：%w", err)
	}
	defer resp.Body.Close()
	trace.Status = resp.StatusCode
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		trace.Response = err.Error()
		return Verdict{}, trace, fmt.Errorf("读取 AI 响应失败：%w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		trace.Response = briefError(body)
		return Verdict{}, trace, fmt.Errorf("AI 接口返回 HTTP %d：%s", resp.StatusCode, trace.Response)
	}

	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		trace.Response = string(body)
		return Verdict{}, trace, fmt.Errorf("解析 AI 响应失败：%w", err)
	}
	if out.Error != nil && out.Error.Message != "" {
		trace.Response = out.Error.Message
		return Verdict{}, trace, fmt.Errorf("AI 接口错误：%s", out.Error.Message)
	}
	if len(out.Choices) == 0 {
		trace.Response = string(body)
		return Verdict{}, trace, errors.New("AI 响应为空")
	}
	trace.Response = out.Choices[0].Message.Content
	verdict, err = parseVerdict(trace.Response)
	if err == nil && verdict.IsAd && verdict.Confidence < cfg.MinConfidence {
		// 低于配置的置信度时视为未命中，避免误撤回。
		verdict.IsAd = false
	}
	return verdict, trace, err
}

// redactDataURL 把内联图片的 base64 替换为长度说明，避免日志过大。
func redactDataURL(s string) string {
	const marker = "base64,"
	var b strings.Builder
	rest := s
	for {
		i := strings.Index(rest, marker)
		if i < 0 {
			b.WriteString(rest)
			return b.String()
		}
		after := i + len(marker)
		end := strings.IndexByte(rest[after:], '"')
		if end < 0 {
			b.WriteString(rest)
			return b.String()
		}
		b.WriteString(rest[:after])
		b.WriteString(fmt.Sprintf("<%d bytes omitted>", end))
		rest = rest[after+end:]
	}
}

// download 下载图片并限制体积，返回字节与推断的 MIME。
func (m *Manager) download(ctx context.Context, cfg Config, imageURL string) ([]byte, string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		return nil, "", fmt.Errorf("构造图片请求失败：%w", err)
	}
	resp, err := m.http.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("下载图片失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("下载图片失败：HTTP %d", resp.StatusCode)
	}
	limit := int64(cfg.MaxImageMB) << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, "", fmt.Errorf("读取图片失败：%w", err)
	}
	if int64(len(data)) > limit {
		return nil, "", fmt.Errorf("图片超过 %dMB 上限", cfg.MaxImageMB)
	}
	if len(data) == 0 {
		return nil, "", errors.New("图片内容为空")
	}
	mime := http.DetectContentType(data)
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = mime[:i]
	}
	switch mime {
	case "image/jpeg", "image/png", "image/gif", "image/webp":
	default:
		return nil, "", fmt.Errorf("不支持的图片格式：%s", mime)
	}
	return data, mime, nil
}

// endpoint 兼容三种写法：裸域名、以 /v1 结尾、完整 chat/completions 地址。
func endpoint(base string) string {
	u := strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.HasSuffix(u, "/chat/completions") {
		return u
	}
	return u + "/chat/completions"
}

// modelsEndpoint 由对话地址推导模型列表地址。
// OpenCode Go 的对话地址是 .../openai/v1/chat/completions，而模型列表在 .../v1/models。
func modelsEndpoint(base string) string {
	u := strings.TrimRight(strings.TrimSpace(base), "/")
	u = strings.TrimSuffix(u, "/chat/completions")
	if strings.HasSuffix(u, "/openai/v1") {
		u = strings.TrimSuffix(u, "/openai/v1") + "/v1"
	}
	return u + "/models"
}

// applyHeaders 写入自定义头；未指定 User-Agent 时使用项目标识，
// 部分网关（如 OpenCode Go）要求客户端声明自身而非通用 SDK 名称。
func applyHeaders(req *http.Request, headers map[string]string) {
	if len(headers) == 0 {
		if req.Header.Get("User-Agent") == "" {
			req.Header.Set("User-Agent", "GroupGuard/1.0")
		}
		return
	}
	hasUA := false
	for name, value := range headers {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if strings.EqualFold(name, "User-Agent") {
			hasUA = true
		}
		if strings.EqualFold(name, "Authorization") || strings.EqualFold(name, "Content-Type") {
			continue
		}
		req.Header.Set(name, value)
	}
	if !hasUA {
		req.Header.Set("User-Agent", "GroupGuard/1.0")
	}
}

// ListModels 拉取 OpenAI 兼容的模型列表。
func (m *Manager) ListModels(ctx context.Context) ([]string, error) {
	cfg := m.config()
	if cfg.APIKey == "" {
		return nil, errors.New("请先填写 API Key")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, modelsEndpoint(cfg.BaseURL), nil)
	if err != nil {
		return nil, fmt.Errorf("构造模型列表请求失败：%w", err)
	}
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	req.Header.Set("Accept", "application/json")
	applyHeaders(req, cfg.Headers)

	resp, err := m.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求模型列表失败：%w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, fmt.Errorf("读取模型列表失败：%w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("模型列表返回 HTTP %d：%s", resp.StatusCode, briefError(body))
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("解析模型列表失败：%w", err)
	}
	seen := make(map[string]bool)
	models := make([]string, 0, len(out.Data)+len(out.Models))
	for _, item := range out.Data {
		id := strings.TrimSpace(item.ID)
		if id != "" && !seen[id] {
			seen[id] = true
			models = append(models, id)
		}
	}
	for _, item := range out.Models {
		id := strings.TrimSpace(item.ID)
		if id == "" {
			id = strings.TrimSpace(item.Name)
		}
		if id != "" && !seen[id] {
			seen[id] = true
			models = append(models, id)
		}
	}
	if len(models) == 0 {
		return nil, errors.New("接口未返回任何模型")
	}
	return models, nil
}

// parseVerdict 容忍模型输出带的 ```json 代码块与多余文字。
func parseVerdict(content string) (Verdict, error) {
	s := strings.TrimSpace(content)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	s = strings.TrimSpace(s)
	start := strings.Index(s, "{")
	end := strings.LastIndex(s, "}")
	if start >= 0 && end > start {
		s = s[start : end+1]
	}
	var v Verdict
	if err := json.Unmarshal([]byte(s), &v); err != nil {
		return Verdict{}, fmt.Errorf("解析 AI 判定失败：%w", err)
	}
	v.Category = strings.TrimSpace(v.Category)
	v.Reason = strings.TrimSpace(v.Reason)
	if v.Confidence < 0 {
		v.Confidence = 0
	}
	if v.Confidence > 1 {
		v.Confidence = 1
	}
	return v, nil
}

func briefError(body []byte) string {
	var out struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
	}
	if json.Unmarshal(body, &out) == nil {
		if out.Error.Message != "" {
			return out.Error.Message
		}
		if out.Message != "" {
			return out.Message
		}
	}
	msg := strings.TrimSpace(string(body))
	if len([]rune(msg)) > 200 {
		msg = string([]rune(msg)[:200])
	}
	if msg == "" {
		msg = "无响应内容"
	}
	return msg
}

// ValidateBaseURL 校验后台填写的接口地址。
func ValidateBaseURL(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("接口地址格式不正确：%w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return errors.New("接口地址必须以 http:// 或 https:// 开头")
	}
	if u.Host == "" {
		return errors.New("接口地址缺少域名")
	}
	return nil
}
