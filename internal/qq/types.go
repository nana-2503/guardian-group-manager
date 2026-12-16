package qq

import (
	"encoding/json"
	"regexp"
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

// fieldString 读取卡片字段中的字符串值。
func (a *ARKData) fieldString(key string) string {
	if a == nil {
		return ""
	}
	if v, ok := a.Fields[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// IsGroupCard 报告卡片是否为群名片/推荐群。
// 群名片在不同版本里可能只给出 tag、prompt 或跳转地址，因此逐项判断。
func (a *ARKData) IsGroupCard() bool {
	if a == nil {
		return false
	}
	arkType := strings.ToLower(strings.TrimSpace(a.ArkType))
	tag := strings.ToLower(a.fieldString("tag"))

	if strings.Contains(tag, "群名片") || strings.Contains(tag, "推荐群") ||
		strings.Contains(tag, "群邀请") || strings.Contains(tag, "群聊名片") ||
		(strings.Contains(tag, "群") && (strings.Contains(tag, "名片") || strings.Contains(tag, "推荐") || strings.Contains(tag, "邀请"))) {
		return true
	}
	summary := strings.ToLower(strings.Join([]string{
		a.Prompt,
		a.ArkName,
		a.fieldString("title"),
		a.fieldString("desc"),
		a.fieldString("contact"),
	}, "\n"))
	if containsGroupCardMarker(summary) {
		return true
	}
	if strings.Contains(arkType, "group") && (strings.Contains(arkType, "card") ||
		strings.Contains(arkType, "contact") || strings.Contains(arkType, "invite")) {
		return true
	}
	jump := strings.ToLower(strings.Join([]string{
		a.JumpURL(),
		a.fieldString("pc_jump_url"),
		a.fieldString("legacy_url"),
		a.fieldString("qqdocurl"),
	}, "\n"))
	if strings.Contains(jump, "card_type=group") ||
		strings.Contains(jump, "groupwpa") ||
		strings.Contains(jump, "qunwpa") ||
		strings.Contains(jump, "groupuin=") ||
		strings.Contains(jump, "group_code=") ||
		strings.Contains(jump, "qun.qq.com") ||
		strings.Contains(jump, "qm.qq.com") {
		return true
	}
	// 群头像固定为 p.qlogo.cn/gh/<群号>/...，好友名片不会使用该路径。
	// 部分版本把头像放在其他字段或直接省略 tag，扫描全部字符串字段兜底。
	for _, v := range a.stringFields() {
		lower := strings.ToLower(v)
		if strings.Contains(lower, "qlogo.cn/gh/") {
			return true
		}
	}
	return false
}

// containsGroupCardMarker 判断一段摘要文字是否带有群名片/推荐群/群邀请特征。
func containsGroupCardMarker(s string) bool {
	s = strings.ToLower(s)
	for _, marker := range []string{
		"群名片", "群聊名片", "推荐群", "群聊推荐", "群邀请", "群聊邀请",
		"邀请加入群", "邀请你加入群", "邀请加群", "加入群聊",
	} {
		if strings.Contains(s, marker) {
			return true
		}
	}
	return false
}

// stringFields 返回卡片 fields 中的所有字符串值（排序后用于稳定遍历）。
func (a *ARKData) stringFields() []string {
	if a == nil || len(a.Fields) == 0 {
		return nil
	}
	keys := make([]string, 0, len(a.Fields))
	for key := range a.Fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, key := range keys {
		if v, ok := a.Fields[key].(string); ok {
			out = append(out, v)
		}
	}
	return out
}

// GroupCardInfo 返回群名片里的群名和群号，用于日志详情。
func (a *ARKData) GroupCardInfo() (name, uin string) {
	if a == nil {
		return "", ""
	}
	name = a.fieldString("nickname")
	if name == "" {
		name = a.fieldString("title")
	}
	if name == "" {
		name = cardNameFromPrompt(a.Prompt)
	}
	if name == "" {
		name = cardNameFromText(a.Prompt)
	}
	for _, src := range []string{a.JumpURL(), a.fieldString("pc_jump_url"), a.fieldString("avatar")} {
		if uin = groupUINFromText(src); uin != "" {
			break
		}
	}
	if uin == "" {
		uin = groupUINFromText(a.Prompt)
	}
	return strings.TrimSpace(name), uin
}

// IsQzoneShare 报告卡片是否为 QQ 空间分享（说说、相册、动态、访客等）。
// 当前群的“群相册”不算外部空间引流，避免误伤群内相册。
func (a *ARKData) IsQzoneShare() bool {
	if a == nil {
		return false
	}
	tag := strings.ToLower(a.fieldString("tag"))
	title := strings.ToLower(a.fieldString("title"))
	if strings.Contains(tag, "群相册") || strings.Contains(title, "群相册") {
		return false
	}
	jump := strings.ToLower(strings.Join([]string{
		a.JumpURL(), a.fieldString("pc_jump_url"), a.fieldString("legacy_url"),
	}, "\n"))
	if strings.Contains(jump, "groupalbum") || strings.Contains(jump, "groupphoto") {
		return false
	}

	markers := strings.ToLower(strings.Join([]string{
		a.Prompt, a.ArkName, tag, title,
		a.fieldString("desc"), a.fieldString("contact"),
	}, "\n"))
	for _, marker := range []string{
		"qq空间", "空间说说", "空间相册", "空间动态", "空间访客",
		"分享了一条说说", "的空间", "空间名片",
	} {
		if strings.Contains(markers, marker) {
			return true
		}
	}

	// 空间卡片常使用 mqqapi://qzoneschema 或 mqzone:// 内部协议，链接检测抓不到。
	if strings.Contains(jump, "qzone") {
		return true
	}
	preview := strings.ToLower(a.fieldString("preview") + "\n" + a.fieldString("tag_icon"))
	if strings.Contains(preview, "qzonestyle.gtimg.cn/qzone") ||
		strings.Contains(preview, "qzone-logo") {
		return true
	}
	return false
}

// QzoneTitle 返回空间分享卡片的标题，用于日志详情。
func (a *ARKData) QzoneTitle() string {
	if a == nil {
		return ""
	}
	for _, s := range []string{a.fieldString("title"), a.Prompt, a.ArkName, a.fieldString("desc")} {
		s = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(s), "[分享]"))
		if s != "" {
			return truncateText(s, 60)
		}
	}
	return ""
}

func cardNameFromPrompt(prompt string) string {
	p := strings.TrimSpace(prompt)
	for _, prefix := range []string{
		"群名片:", "群名片：", "推荐群聊:", "推荐群聊：",
		"群聊邀请:", "群聊邀请：", "群邀请:", "群邀请：",
	} {
		if strings.HasPrefix(p, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(p, prefix))
		}
	}
	return ""
}

var (
	cardNamePatterns = []*regexp.Regexp{
		regexp.MustCompile(`群名片[:：]\s*([^\n]+)`),
		regexp.MustCompile(`推荐群聊[:：]\s*([^\n]+)`),
		regexp.MustCompile(`群(?:聊)?邀请[:：]\s*([^\n]+)`),
	}
	groupUINPatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)[?&]uin=(\d{4,12})`),
		regexp.MustCompile(`(?i)qlogo\.cn/gh/(\d{4,12})/`),
		regexp.MustCompile(`(?i)group_?code=(\d{4,12})`),
		regexp.MustCompile(`群号[:：]?\s*(\d{4,12})`),
	}
)

func cardNameFromText(text string) string {
	for _, re := range cardNamePatterns {
		if m := re.FindStringSubmatch(text); len(m) > 1 {
			return strings.TrimSpace(m[1])
		}
	}
	return ""
}

func groupUINFromText(text string) string {
	for _, re := range groupUINPatterns {
		if m := re.FindStringSubmatch(text); len(m) > 1 {
			return m[1]
		}
	}
	return ""
}

// looksLikeGroupCardText 用于没有 ark_data 时，从结构化卡片摘要里识别群名片。
func looksLikeGroupCardText(text string) bool {
	s := strings.ToLower(text)
	return containsGroupCardMarker(s) || strings.Contains(s, "card_type=group")
}

// looksLikeCardSummary 判断文本是否像 QQ 结构化卡片摘要（而非普通聊天文本）。
func looksLikeCardSummary(text string) bool {
	return strings.Contains(text, "[卡片消息]") ||
		strings.Contains(text, "摘要:") ||
		strings.Contains(text, "摘要：")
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
	ID          string              `json:"id"`
	Author      GroupUser           `json:"author"`
	Content     string              `json:"content"`
	GroupOpenID string              `json:"group_openid"`
	Timestamp   string              `json:"timestamp"`
	MessageType int                 `json:"message_type"`
	Attachments []Attachment        `json:"attachments"`
	Mentions    []GroupMentionsUser `json:"mentions"`
	ARKData     *ARKData            `json:"ark_data"`
	Elements    []MsgElement        `json:"msg_elements"`

	// EventType 由网关填充，用于区分全量消息和 @ 消息。
	EventType string `json:"-"`
}

// GroupMentionsUser 是消息中 @ 的用户（content 里只剩 <@member_openid> 占位，真名在这里）。
type GroupMentionsUser struct {
	ID             string `json:"id"`
	Username       string `json:"username"`
	Bot            bool   `json:"bot"`
	MemberOpenID   string `json:"member_openid"`
	MemberRole     string `json:"member_role"`
	IsYou          bool   `json:"is_you"`
	Scope          string `json:"scope"`
	MemberNickname string `json:"member_nickname"`
}

// MentionText 返回 @ 目标的展示名（QQ 昵称 + 群名片），用于关键词/链接检测。
// 有人把广告藏在 @ 显示名里：@ 自己但显示名和自己本名不一样，content 里只有 <@openid> 占位，不扫这里就会漏检。
func (m *GroupMessage) MentionText() string {
	if len(m.Mentions) == 0 {
		return ""
	}
	seen := make(map[string]bool)
	parts := make([]string, 0, len(m.Mentions)*2)
	for _, u := range m.Mentions {
		if name := strings.TrimSpace(u.MemberNickname); name != "" && !seen[name] {
			seen[name] = true
			parts = append(parts, name)
		}
		if name := strings.TrimSpace(u.Username); name != "" && !seen[name] {
			seen[name] = true
			parts = append(parts, name)
		}
	}
	return strings.Join(parts, "\n")
}

// expandMentions 把 content 里的 <@member_openid> 占位替换成 @展示名，方便 AI/关键词理解。
func (m *GroupMessage) expandMentions(content string) string {
	if content == "" || len(m.Mentions) == 0 {
		return content
	}
	for _, u := range m.Mentions {
		if u.MemberOpenID == "" {
			continue
		}
		name := strings.TrimSpace(u.MemberNickname)
		if name == "" {
			name = strings.TrimSpace(u.Username)
		}
		if name == "" {
			continue
		}
		content = strings.ReplaceAll(content, "<@"+u.MemberOpenID+">", "@"+name)
	}
	return strings.ReplaceAll(content, "<@all>", "@全体成员")
}

// ModerationText 返回用于关键词检测的文本，包含正文、@目标展示名、卡片文字与聊天记录/引用等嵌套元素。
func (m *GroupMessage) ModerationText() string {
	parts := make([]string, 0, 5)
	if t := strings.TrimSpace(m.Content); t != "" {
		parts = append(parts, t)
	}
	if t := strings.TrimSpace(m.MentionText()); t != "" {
		parts = append(parts, t)
	}
	if t := m.ARKData.Text(); t != "" {
		parts = append(parts, t)
	}
	for _, el := range m.Elements {
		collectElementText(&el, &parts)
	}
	// 嵌套元素里也可能有 <@openid> 占位，统一展开成 @展示名。
	return strings.TrimSpace(m.expandMentions(strings.Join(parts, "\n")))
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

// GroupCard 返回消息中的群名片信息（含嵌套元素）。
// 部分版本只下发结构化摘要而没有 ark_data，此时按 message_type=3 兜底识别。
func (m *GroupMessage) GroupCard() (name, uin string, ok bool) {
	card := m.findGroupCard()
	if card == nil {
		return "", "", false
	}
	n, u := card.GroupCardInfo()
	return n, u, true
}

// HasGroupCard 报告消息是否包含群名片/推荐群卡片。
func (m *GroupMessage) HasGroupCard() bool {
	_, _, ok := m.GroupCard()
	return ok
}

func (m *GroupMessage) findGroupCard() *ARKData {
	if m.ARKData != nil && m.ARKData.IsGroupCard() {
		return m.ARKData
	}
	for i := range m.Elements {
		if card := elementGroupCard(&m.Elements[i]); card != nil {
			return card
		}
	}
	if (m.MessageType == 3 || looksLikeCardSummary(m.Content)) && looksLikeGroupCardText(m.Content) {
		return &ARKData{Prompt: m.Content}
	}
	return nil
}

func elementGroupCard(el *MsgElement) *ARKData {
	if el.ARKData != nil && el.ARKData.IsGroupCard() {
		return el.ARKData
	}
	if (el.MessageType == 3 || looksLikeCardSummary(el.Content)) && looksLikeGroupCardText(el.Content) {
		return &ARKData{Prompt: el.Content}
	}
	for i := range el.Elements {
		if card := elementGroupCard(&el.Elements[i]); card != nil {
			return card
		}
	}
	return nil
}

// QzoneShare 返回空间分享卡片信息（含嵌套元素）。
func (m *GroupMessage) QzoneShare() (title string, ok bool) {
	card := m.findQzoneCard()
	if card == nil {
		return "", false
	}
	return card.QzoneTitle(), true
}

// HasQzoneShare 报告消息是否包含 QQ 空间分享卡片。
func (m *GroupMessage) HasQzoneShare() bool {
	_, ok := m.QzoneShare()
	return ok
}

func (m *GroupMessage) findQzoneCard() *ARKData {
	if m.ARKData != nil && m.ARKData.IsQzoneShare() {
		return m.ARKData
	}
	for i := range m.Elements {
		if card := elementQzoneCard(&m.Elements[i]); card != nil {
			return card
		}
	}
	if m.MessageType == 3 && looksLikeQzoneText(m.Content) {
		return &ARKData{Prompt: m.Content}
	}
	return nil
}

func elementQzoneCard(el *MsgElement) *ARKData {
	if el.ARKData != nil && el.ARKData.IsQzoneShare() {
		return el.ARKData
	}
	if el.MessageType == 3 && looksLikeQzoneText(el.Content) {
		return &ARKData{Prompt: el.Content}
	}
	for i := range el.Elements {
		if card := elementQzoneCard(&el.Elements[i]); card != nil {
			return card
		}
	}
	return nil
}

func looksLikeQzoneText(text string) bool {
	s := strings.ToLower(text)
	return strings.Contains(s, "空间说说") ||
		strings.Contains(s, "空间相册") ||
		strings.Contains(s, "空间动态") ||
		strings.Contains(s, "空间访客") ||
		strings.Contains(s, "qq空间") ||
		strings.Contains(s, "qzone")
}

// LinkText 返回用于链接检测的文本：正文、@目标展示名、卡片跳转链接与嵌套元素。
// @ 显示名里也可能藏链接/微信号，一起送检。
func (m *GroupMessage) LinkText() string {
	parts := make([]string, 0, 4)
	if t := strings.TrimSpace(m.Content); t != "" {
		parts = append(parts, t)
	}
	if t := strings.TrimSpace(m.MentionText()); t != "" {
		parts = append(parts, t)
	}
	if u := m.ARKData.JumpURL(); u != "" {
		parts = append(parts, u)
	}
	for _, el := range m.Elements {
		collectElementLinks(&el, &parts)
	}
	return m.expandMentions(strings.Join(parts, "\n"))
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

// GroupMemberAdd 是群成员加入事件。
type GroupMemberAdd struct {
	Timestamp        int64  `json:"timestamp"`
	GroupOpenID      string `json:"group_openid"`
	MemberOpenID     string `json:"member_openid"`
	UnionGroupOpenID string `json:"union_group_openid"`
}

const (
	EventGroupMessage   = "GROUP_MESSAGE_CREATE"
	EventGroupAtMessage = "GROUP_AT_MESSAGE_CREATE"
	EventGroupMemberAdd = "GROUP_MEMBER_ADD"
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
