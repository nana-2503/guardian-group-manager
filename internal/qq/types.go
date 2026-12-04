package qq

import (
	"encoding/json"
	"sort"
	"strings"
)

// Envelope 是网关与 Webhook 共用的数据包结构。
type Envelope struct {
	ID string          `json:"id"`
	Op int             `json:"op"`
	S  int64           `json:"s"`
	T  string          `json:"t"`
	D  json.RawMessage `json:"d"`
}

type User struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Avatar   string `json:"avatar"`
	Bot      bool   `json:"bot"`
}

type Ready struct {
	Version   int    `json:"version"`
	SessionID string `json:"session_id"`
	User      User   `json:"user"`
	Shard     []int  `json:"shard"`
}

type GroupUser struct {
	ID             string `json:"id"`
	Username       string `json:"username"`
	Avatar         string `json:"avatar"`
	Bot            bool   `json:"bot"`
	MemberOpenID   string `json:"member_openid"`
	MemberRole     string `json:"member_role"` // member | admin | owner
	MemberNickname string `json:"member_nickname"`
}

// GroupMention 是群消息里被 @ 的成员。全量消息模式下用它判断是否 @ 了机器人。
type GroupMention struct {
	ID             string `json:"id"`
	Username       string `json:"username"`
	Bot            bool   `json:"bot"`
	MemberOpenID   string `json:"member_openid"`
	MemberRole     string `json:"member_role"`
	IsYou          bool   `json:"is_you"`
	Scope          string `json:"scope"` // all | single
	MemberNickname string `json:"member_nickname"`
}

type Attachment struct {
	URL         string `json:"url"`
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	VoiceWavURL string `json:"voice_wav_url"`
	ASRText     string `json:"asr_refer_text"`
}

type ARKData struct {
	Prompt  string         `json:"prompt"`
	ArkType string         `json:"ark_type"`
	ArkName string         `json:"ark_name"`
	Fields  map[string]any `json:"fields"`
}

func (a *ARKData) JumpURL() string {
	if a == nil {
		return ""
	}
	if v, ok := a.Fields["jump_url"].(string); ok {
		return v
	}
	return ""
}

func (a *ARKData) Title() string {
	if a == nil {
		return ""
	}
	for _, key := range []string{"title", "desc"} {
		if v, ok := a.Fields[key].(string); ok && strings.TrimSpace(v) != "" {
			return v
		}
	}
	return a.Prompt
}

// Text 汇总卡片里对审核有用的文字（标题、描述、群名片、昵称等）。
// 名片类卡片的广告文字可能出现在任意字段，因此扫描全部字符串字段，
// 只排除链接、图片、头像、ID 等技术字段。
func (a *ARKData) Text() string {
	if a == nil {
		return ""
	}
	skipKeys := map[string]bool{
		"jump_url": true, "url": true, "preview": true, "pic_url": true,
		"image_url": true, "img_url": true, "cover": true, "thumb_url": true,
		"avatar": true, "icon": true, "source_logo": true, "logo": true,
		"app_id": true, "appid": true, "ark_type": true, "type": true,
		"sub_type": true, "template_id": true, "template": true, "id": true,
		"uin": true, "openid": true, "member_openid": true, "file_id": true,
		"source": true, "ark_name": true,
	}

	seen := make(map[string]bool)
	parts := make([]string, 0, 8)
	add := func(v string) {
		v = strings.TrimSpace(v)
		if v == "" || seen[v] {
			return
		}
		if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
			return
		}
		seen[v] = true
		parts = append(parts, v)
	}

	add(a.ArkName)
	add(a.Prompt)

	keys := make([]string, 0, len(a.Fields))
	for key := range a.Fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if skipKeys[strings.ToLower(strings.TrimSpace(key))] {
			continue
		}
		if v, ok := a.Fields[key].(string); ok {
			add(v)
		}
	}
	return truncateText(strings.Join(parts, "\n"), 800)
}

// truncateText 按字符截断，避免异常长的卡片描述撑爆送审内容。
func truncateText(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit])
}

// PreviewURLs 返回卡片自带的预览图地址，用于视觉审核。
func (a *ARKData) PreviewURLs() []string {
	if a == nil {
		return nil
	}
	keys := []string{"preview", "pic_url", "image_url", "img_url", "cover", "thumb_url"}
	urls := make([]string, 0, len(keys))
	for _, key := range keys {
		v, ok := a.Fields[key].(string)
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
			urls = append(urls, v)
		}
	}
	return urls
}

type MsgElement struct {
	MsgIdx      string       `json:"msg_idx"`
	MessageType int          `json:"message_type"`
	Content     string       `json:"content"`
	Attachments []Attachment `json:"attachments"`
	ARKData     *ARKData     `json:"ark_data"`
	Elements    []MsgElement `json:"msg_elements"`
}

type GroupMessage struct {
	ID          string         `json:"id"`
	Author      GroupUser      `json:"author"`
	Content     string         `json:"content"`
	GroupOpenID string         `json:"group_openid"`
	Timestamp   string         `json:"timestamp"`
	MessageType int            `json:"message_type"`
	Attachments []Attachment   `json:"attachments"`
	ARKData     *ARKData       `json:"ark_data"`
	Elements    []MsgElement   `json:"msg_elements"`
	Mentions    []GroupMention `json:"mentions"`

	// EventType 由网关填充，用于区分全量消息和 @ 消息。
	EventType string `json:"-"`
}

// MentionedBot 报告全量消息是否 @ 了当前机器人。
// GROUP_AT_MESSAGE_CREATE 事件本身已经保证是 @ 机器人，不依赖该字段。
func (m *GroupMessage) MentionedBot() bool {
	for _, mention := range m.Mentions {
		if mention.IsYou {
			return true
		}
	}
	return false
}

// ModerationText 返回用于关键词检测的文本，包含正文、卡片文字与聊天记录/引用等嵌套元素。
func (m *GroupMessage) ModerationText() string {
	parts := make([]string, 0, 4)
	if t := strings.TrimSpace(m.Content); t != "" {
		parts = append(parts, t)
	}
	if t := m.ARKData.Text(); t != "" {
		parts = append(parts, t)
	}
	for _, el := range m.Elements {
		collectElementText(&el, &parts)
	}
	return strings.TrimSpace(strings.Join(parts, "\n"))
}

func collectElementText(el *MsgElement, parts *[]string) {
	if t := strings.TrimSpace(el.Content); t != "" {
		*parts = append(*parts, t)
	}
	if t := el.ARKData.Text(); t != "" {
		*parts = append(*parts, t)
	}
	for i := range el.Elements {
		collectElementText(&el.Elements[i], parts)
	}
}

// LinkText 返回用于链接检测的文本：正文、卡片跳转链接与嵌套元素。
// 不包含附件 URL，避免把 QQ 图片/文件的 CDN 地址误判为违规链接。
func (m *GroupMessage) LinkText() string {
	parts := make([]string, 0, 3)
	if t := strings.TrimSpace(m.Content); t != "" {
		parts = append(parts, t)
	}
	if u := m.ARKData.JumpURL(); u != "" {
		parts = append(parts, u)
	}
	for _, el := range m.Elements {
		collectElementLinks(&el, &parts)
	}
	return strings.Join(parts, "\n")
}

func collectElementLinks(el *MsgElement, parts *[]string) {
	if t := strings.TrimSpace(el.Content); t != "" {
		*parts = append(*parts, t)
	}
	if u := el.ARKData.JumpURL(); u != "" {
		*parts = append(*parts, u)
	}
	for i := range el.Elements {
		collectElementLinks(&el.Elements[i], parts)
	}
}

// HasImage 报告消息是否携带图片附件（顶层或嵌套元素）。
// 语音消息（voice_wav_url / 音频类型）和视频不算图片。
func (m *GroupMessage) HasImage() bool {
	return len(m.ImageURLs()) > 0
}

// ImageURLs 收集所有图片地址（附件 + 卡片预览图，去重）。
func (m *GroupMessage) ImageURLs() []string {
	var urls []string
	seen := make(map[string]struct{})
	add := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" {
			return
		}
		if _, ok := seen[u]; ok {
			return
		}
		seen[u] = struct{}{}
		urls = append(urls, u)
	}
	collect := func(atts []Attachment) {
		for _, a := range atts {
			if a.URL == "" {
				continue
			}
			if a.VoiceWavURL != "" {
				continue
			}
			ct := strings.ToLower(strings.TrimSpace(a.ContentType))
			if strings.HasPrefix(ct, "audio/") || strings.HasPrefix(ct, "voice") {
				continue
			}
			// 视频由单独的 VideoURLs 处理，避免把视频当图片送去视觉模型或 OCR。
			if isVideoAttachment(a) {
				continue
			}
			add(a.URL)
		}
	}
	collect(m.Attachments)
	for _, u := range m.ARKData.PreviewURLs() {
		add(u)
	}
	var walk func(el *MsgElement)
	walk = func(el *MsgElement) {
		collect(el.Attachments)
		for _, u := range el.ARKData.PreviewURLs() {
			add(u)
		}
		for i := range el.Elements {
			walk(&el.Elements[i])
		}
	}
	for i := range m.Elements {
		walk(&m.Elements[i])
	}
	return urls
}

// HasVideo 报告消息是否携带视频附件（顶层或嵌套元素）。
func (m *GroupMessage) HasVideo() bool {
	return len(m.VideoURLs()) > 0
}

// VideoURLs 收集所有视频附件地址（顶层与嵌套元素，去重）。
func (m *GroupMessage) VideoURLs() []string {
	var urls []string
	seen := make(map[string]struct{})
	add := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" {
			return
		}
		if _, ok := seen[u]; ok {
			return
		}
		seen[u] = struct{}{}
		urls = append(urls, u)
	}
	collect := func(atts []Attachment) {
		for _, a := range atts {
			if a.URL == "" || a.VoiceWavURL != "" || !isVideoAttachment(a) {
				continue
			}
			add(a.URL)
		}
	}
	collect(m.Attachments)
	var walk func(el *MsgElement)
	walk = func(el *MsgElement) {
		collect(el.Attachments)
		for i := range el.Elements {
			walk(&el.Elements[i])
		}
	}
	for i := range m.Elements {
		walk(&m.Elements[i])
	}
	return urls
}

// isVideoAttachment 根据 MIME 与文件扩展名判断是否为视频附件。
// QQ 官方接口的 content_type 可能是 video/mp4，也可能只给文件名。
func isVideoAttachment(a Attachment) bool {
	ct := strings.ToLower(strings.TrimSpace(a.ContentType))
	if strings.HasPrefix(ct, "video/") || strings.Contains(ct, "video") {
		return true
	}
	name := strings.ToLower(strings.TrimSpace(a.Filename))
	for _, ext := range []string{".mp4", ".mov", ".m4v", ".webm", ".avi", ".mkv", ".flv", ".3gp"} {
		if strings.HasSuffix(name, ext) {
			return true
		}
	}
	return false
}

// Summary 用于日志里展示的消息摘要。
func (m *GroupMessage) Summary() string {
	if t := m.ModerationText(); t != "" {
		return t
	}
	if t := m.ARKData.Title(); t != "" {
		return t
	}
	return ""
}

type GroupAddRobot struct {
	GroupOpenID    string `json:"group_openid"`
	OpMemberOpenID string `json:"op_member_openid"`
	Timestamp      int64  `json:"timestamp"`
}

const (
	EventGroupMessage   = "GROUP_MESSAGE_CREATE"
	EventGroupAtMessage = "GROUP_AT_MESSAGE_CREATE"
)

type BotInfo struct {
	ID       string `json:"id"`
	Username string `json:"username"`
	Avatar   string `json:"avatar"`
	Bot      bool   `json:"bot"`
	ShareURL string `json:"share_url"`
}

type Status struct {
	Configured bool   `json:"configured"`
	Connected  bool   `json:"connected"`
	AppID      string `json:"app_id"`
	BotID      string `json:"bot_id"`
	Username   string `json:"username"`
	LastError  string `json:"last_error"`
}
