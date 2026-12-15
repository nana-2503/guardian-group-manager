package qq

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
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	defaultAPIBase     = "https://api.bot.qq.com"
	intentsGroupAndC2C = 1 << 25
	intentsGroupMember = 1 << 24
)

// Client 封装 QQ 机器人官方 OpenAPI 与网关。
type Client struct {
	credMu    sync.RWMutex
	appID     string
	appSecret string
	credGen   uint64
	credCh    chan struct{}

	baseURL string
	http    *http.Client
	log     *slog.Logger

	tokenMu  sync.Mutex
	token    string
	tokenGen uint64
	tokenExp time.Time

	statusMu sync.RWMutex
	status   Status

	infoMu  sync.Mutex
	info    BotInfo
	infoExp time.Time

	jobs chan func()

	onMessage      func(GroupMessage)
	onGroupAdded   func(GroupAddRobot)
	onGroupRemoved func(GroupAddRobot)
	onMemberAdded  func(GroupMemberAdd)

	memberIntentOff atomic.Bool
}

func NewClient(appID, appSecret string, log *slog.Logger) *Client {
	if log == nil {
		log = slog.Default()
	}
	return &Client{
		appID:     strings.TrimSpace(appID),
		appSecret: strings.TrimSpace(appSecret),
		credCh:    make(chan struct{}),
		baseURL:   defaultAPIBase,
		http:      &http.Client{Timeout: 20 * time.Second},
		log:       log,
		jobs:      make(chan func(), 2048),
	}
}

func (c *Client) credentials() (appID, appSecret string, gen uint64, ok bool) {
	c.credMu.RLock()
	defer c.credMu.RUnlock()
	return c.appID, c.appSecret, c.credGen, c.appID != "" && c.appSecret != ""
}

func (c *Client) credentialChanged() <-chan struct{} {
	c.credMu.RLock()
	defer c.credMu.RUnlock()
	return c.credCh
}

// SetCredentials 热更新机器人凭据，网关会断开并用新凭据重新鉴权。
func (c *Client) SetCredentials(appID, appSecret string) {
	appID = strings.TrimSpace(appID)
	appSecret = strings.TrimSpace(appSecret)

	c.credMu.Lock()
	if c.appID == appID && c.appSecret == appSecret {
		c.credMu.Unlock()
		return
	}
	c.appID = appID
	c.appSecret = appSecret
	c.credGen++
	old := c.credCh
	c.credCh = make(chan struct{})
	c.credMu.Unlock()
	close(old)

	c.invalidateToken()
	c.infoMu.Lock()
	c.info = BotInfo{}
	c.infoExp = time.Time{}
	c.infoMu.Unlock()
	c.setStatus(func(st *Status) {
		st.Connected = false
		st.BotID = ""
		st.Username = ""
		st.LastError = ""
	})
	c.log.Info("机器人凭据已更新", "app_id", appID)
}

func (c *Client) Configured() bool {
	_, _, _, ok := c.credentials()
	return ok
}

func (c *Client) OnGroupMessage(fn func(GroupMessage))  { c.onMessage = fn }
func (c *Client) OnGroupAdded(fn func(GroupAddRobot))   { c.onGroupAdded = fn }
func (c *Client) OnGroupRemoved(fn func(GroupAddRobot)) { c.onGroupRemoved = fn }
func (c *Client) OnMemberAdded(fn func(GroupMemberAdd)) { c.onMemberAdded = fn }

// gatewayIntents 返回当前要订阅的网关事件位。群成员事件权限不足时，
// Run 会自动关闭该位并重连，避免整个机器人无法上线。
func (c *Client) gatewayIntents() int {
	intents := intentsGroupAndC2C
	if !c.memberIntentOff.Load() {
		intents |= intentsGroupMember
	}
	return intents
}

func (c *Client) Status() Status {
	c.statusMu.RLock()
	st := c.status
	c.statusMu.RUnlock()
	appID, _, _, ok := c.credentials()
	st.Configured = ok
	st.AppID = appID
	return st
}

func (c *Client) setStatus(fn func(*Status)) {
	c.statusMu.Lock()
	fn(&c.status)
	c.statusMu.Unlock()
}

type APIError struct {
	Status  int
	Code    int
	Message string
	TraceID string
}

func (e *APIError) Error() string {
	hint := apiErrorHint(e.Code)
	if hint != "" {
		return fmt.Sprintf("%s（%d）", hint, e.Code)
	}
	if e.Code != 0 {
		if e.Message != "" {
			return fmt.Sprintf("QQ 接口错误 %d：%s", e.Code, e.Message)
		}
		return fmt.Sprintf("QQ 接口错误 %d", e.Code)
	}
	if e.Message != "" {
		return fmt.Sprintf("QQ 接口错误 HTTP %d：%s", e.Status, e.Message)
	}
	return fmt.Sprintf("QQ 接口错误 HTTP %d", e.Status)
}

func apiErrorHint(code int) string {
	switch code {
	case 11253, 40012010:
		return "应用无接口权限（该接口仅白名单机器人可用）"
	case 11282:
		return "机器人缺少管理员权限，请在群里把机器人设为管理员"
	case 40062003:
		return "无撤回权限：请确认机器人是群管理员，且消息发送者是普通成员"
	case 40064004:
		return "消息发送已超过 2 分钟，官方接口不可撤回"
	case 40034101, 40054003:
		return "机器人不在该群，请重新邀请机器人进群"
	case 40054002:
		return "机器人被禁言，暂时无法发言"
	case 40054010:
		return "官方接口不允许机器人发送包含链接的文本"
	case 40103011:
		return "机器人已被关闭群操作权限：请在 QQ 开放平台检查群管理/成员管理权限是否开启，或确认机器人是否被平台限制"
	case 40034005, 40034128:
		return "被动回复已过期或超过回复次数"
	case 40054005:
		return "消息被去重（相同 msg_id 与 msg_seq）"
	case 50065001:
		return "撤回失败，请稍后重试"
	case 11241, 11243:
		return "AccessToken 无效或已过期"
	}
	return ""
}

func tokenErrorHint(code int) string {
	switch code {
	case 100001:
		return "请求过于频繁，请稍后重试"
	case 100007:
		return "AppID 无效，或机器人状态异常（封禁/已删除）"
	case 100016:
		return "AppID 或 AppSecret 不正确"
	case 10004:
		return "AppID 对应的机器人不存在"
	}
	return ""
}

func parseExpiresIn(raw json.RawMessage) time.Duration {
	s := strings.Trim(string(raw), `"`)
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 {
		return 7200 * time.Second
	}
	return time.Duration(n) * time.Second
}

func (c *Client) accessToken(ctx context.Context) (string, error) {
	appID, appSecret, gen, ok := c.credentials()
	if !ok {
		return "", errors.New("未配置 AppID/AppSecret")
	}

	c.tokenMu.Lock()
	defer c.tokenMu.Unlock()

	if c.token != "" && c.tokenGen == gen && time.Now().Before(c.tokenExp.Add(-60*time.Second)) {
		return c.token, nil
	}

	payload, _ := json.Marshal(map[string]string{
		"appId":        appID,
		"clientSecret": appSecret,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/app/getAppAccessToken", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求 AccessToken 失败：%w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("读取 AccessToken 响应失败：%w", err)
	}

	var out struct {
		AccessToken string          `json:"access_token"`
		ExpiresIn   json.RawMessage `json:"expires_in"`
		Code        int             `json:"code"`
		Message     string          `json:"message"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", fmt.Errorf("解析 AccessToken 响应失败（HTTP %d）：%w", resp.StatusCode, err)
	}
	if out.Code != 0 {
		hint := tokenErrorHint(out.Code)
		if hint == "" {
			hint = out.Message
		}
		if hint == "" {
			hint = "未知错误"
		}
		return "", fmt.Errorf("获取 AccessToken 失败：%s（%d）", hint, out.Code)
	}
	if out.AccessToken == "" {
		return "", fmt.Errorf("获取 AccessToken 失败：响应中没有 access_token（HTTP %d）", resp.StatusCode)
	}
	if _, _, currentGen, _ := c.credentials(); currentGen != gen {
		return "", errors.New("机器人凭据已更新，请稍后重试")
	}

	c.token = out.AccessToken
	c.tokenGen = gen
	c.tokenExp = time.Now().Add(parseExpiresIn(out.ExpiresIn))
	return c.token, nil
}

func (c *Client) invalidateToken() {
	c.tokenMu.Lock()
	c.token = ""
	c.tokenGen = 0
	c.tokenExp = time.Time{}
	c.tokenMu.Unlock()
}

func (c *Client) doJSON(ctx context.Context, method, path string, payload any) ([]byte, error) {
	for attempt := 0; ; attempt++ {
		token, err := c.accessToken(ctx)
		if err != nil {
			return nil, err
		}
		data, err := c.do(ctx, method, c.baseURL+path, payload, token)
		if err == nil {
			return data, nil
		}
		var apiErr *APIError
		if attempt == 0 && errors.As(err, &apiErr) &&
			(apiErr.Status == http.StatusUnauthorized || apiErr.Code == 11241 || apiErr.Code == 11243) {
			c.invalidateToken()
			continue
		}
		return nil, err
	}
}

func (c *Client) do(ctx context.Context, method, endpoint string, payload any, token string) ([]byte, error) {
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return nil, err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "QQBot "+token)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json; charset=utf-8")
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 QQ 接口失败：%w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, fmt.Errorf("读取 QQ 接口响应失败：%w", err)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		if resp.StatusCode >= http.StatusBadRequest {
			return nil, &APIError{Status: resp.StatusCode}
		}
		return nil, nil
	}

	var errBody struct {
		ErrCode int    `json:"err_code"`
		Code    int    `json:"code"`
		Message string `json:"message"`
		TraceID string `json:"trace_id"`
	}
	_ = json.Unmarshal(data, &errBody)
	if errBody.ErrCode != 0 || resp.StatusCode >= http.StatusBadRequest {
		code := errBody.ErrCode
		if code == 0 {
			code = errBody.Code
		}
		msg := errBody.Message
		if msg == "" {
			msg = strings.TrimSpace(string(data))
			if len([]rune(msg)) > 200 {
				msg = string([]rune(msg)[:200])
			}
		}
		return nil, &APIError{
			Status:  resp.StatusCode,
			Code:    code,
			Message: msg,
			TraceID: errBody.TraceID,
		}
	}
	return data, nil
}

func (c *Client) GatewayURL(ctx context.Context) (string, error) {
	data, err := c.doJSON(ctx, http.MethodGet, "/gateway", nil)
	if err != nil {
		return "", err
	}
	var out struct {
		URL string `json:"url"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", fmt.Errorf("解析网关地址失败：%w", err)
	}
	if out.URL == "" {
		return "", errors.New("网关地址为空")
	}
	return out.URL, nil
}

func (c *Client) BotInfo(ctx context.Context) (BotInfo, error) {
	c.infoMu.Lock()
	if time.Now().Before(c.infoExp) {
		info := c.info
		c.infoMu.Unlock()
		return info, nil
	}
	c.infoMu.Unlock()

	data, err := c.doJSON(ctx, http.MethodGet, "/users/@me", nil)
	if err != nil {
		return BotInfo{}, err
	}
	var info BotInfo
	if err := json.Unmarshal(data, &info); err != nil {
		return BotInfo{}, fmt.Errorf("解析机器人信息失败：%w", err)
	}
	c.infoMu.Lock()
	c.info = info
	c.infoExp = time.Now().Add(time.Hour)
	c.infoMu.Unlock()
	return info, nil
}

// InviteURL 返回可以分享给群主的机器人资料链接，用于扫码/点击添加。
func (c *Client) InviteURL(ctx context.Context) (string, error) {
	if info, err := c.BotInfo(ctx); err == nil && info.ShareURL != "" {
		return info.ShareURL, nil
	}
	data, err := c.doJSON(ctx, http.MethodPost, "/v2/generate_url_link", nil)
	if err != nil {
		return "", err
	}
	var out struct {
		Data struct {
			URL string `json:"url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", fmt.Errorf("解析分享链接失败：%w", err)
	}
	if out.Data.URL == "" {
		return "", errors.New("开放平台未返回机器人分享链接")
	}
	return out.Data.URL, nil
}

func (c *Client) DeleteGroupMessage(ctx context.Context, groupOpenID, messageID string) error {
	path := "/v2/groups/" + url.PathEscape(groupOpenID) + "/messages/" + url.PathEscape(messageID)
	_, err := c.doJSON(ctx, http.MethodDelete, path, nil)
	return err
}

func (c *Client) SetMemberMute(ctx context.Context, groupOpenID, memberOpenID string, until time.Time) error {
	maxUntil := time.Now().Add(30 * 24 * time.Hour)
	if until.After(maxUntil) {
		until = maxUntil
	}
	payload := map[string]any{
		"members": []map[string]string{{
			"op":             "add",
			"member_openid":  memberOpenID,
			"mute_expire_at": until.Format(time.RFC3339),
		}},
	}
	path := "/v2/groups/" + url.PathEscape(groupOpenID) + "/restrict_chat_setting"
	_, err := c.doJSON(ctx, http.MethodPost, path, payload)
	return err
}

// SendGroupMessage 发送文本消息。replyTo 非空时为被动回复（60 分钟窗口），
// 否则为主动消息（受频控限制）。
func (c *Client) SendGroupMessage(ctx context.Context, groupOpenID, content, replyTo string) error {
	payload := map[string]any{
		"msg_type": 0,
		"content":  content,
	}
	if replyTo != "" {
		payload["msg_id"] = replyTo
		payload["msg_seq"] = 1
	}
	path := "/v2/groups/" + url.PathEscape(groupOpenID) + "/messages"
	_, err := c.doJSON(ctx, http.MethodPost, path, payload)
	return err
}

// SendGroupMarkdown 发送 Markdown 消息（msg_type=2）。replyTo 非空时为被动回复。
func (c *Client) SendGroupMarkdown(ctx context.Context, groupOpenID, content, replyTo string) error {
	payload := map[string]any{
		"msg_type": 2,
		"markdown": map[string]string{"content": content},
	}
	if replyTo != "" {
		payload["msg_id"] = replyTo
		payload["msg_seq"] = 1
	}
	path := "/v2/groups/" + url.PathEscape(groupOpenID) + "/messages"
	_, err := c.doJSON(ctx, http.MethodPost, path, payload)
	return err
}

// SendGroupImage 上传图片并以富媒体消息发送。replyTo 非空时为被动回复。
func (c *Client) SendGroupImage(ctx context.Context, groupOpenID string, image []byte, filename, replyTo string, sequence int) error {
	if len(image) == 0 {
		return errors.New("图片内容为空")
	}
	// 官方二进制直传上限 5MB，超过时需改用分片上传。
	if len(image) > 5<<20 {
		return errors.New("图片超过 5MB，无法通过二进制上传")
	}
	if strings.TrimSpace(filename) == "" {
		filename = "image.png"
	}
	if sequence <= 0 {
		sequence = 1
	}
	upload := map[string]any{
		"file_type":    1,
		"file_name":    filename,
		"file_data":    base64.StdEncoding.EncodeToString(image),
		"srv_send_msg": false,
	}
	path := "/v2/groups/" + url.PathEscape(groupOpenID) + "/files"
	raw, err := c.doJSON(ctx, http.MethodPost, path, upload)
	if err != nil {
		return err
	}
	var uploadResp struct {
		FileInfo string `json:"file_info"`
		Data     struct {
			FileInfo string `json:"file_info"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &uploadResp); err != nil {
		return fmt.Errorf("解析图片上传响应失败：%w", err)
	}
	fileInfo := uploadResp.FileInfo
	if fileInfo == "" {
		fileInfo = uploadResp.Data.FileInfo
	}
	if fileInfo == "" {
		return errors.New("图片上传未返回 file_info")
	}

	payload := map[string]any{
		"msg_type": 7,
		"media":    map[string]string{"file_info": fileInfo},
	}
	if replyTo != "" {
		payload["msg_id"] = replyTo
		payload["msg_seq"] = sequence
	}
	path = "/v2/groups/" + url.PathEscape(groupOpenID) + "/messages"
	_, err = c.doJSON(ctx, http.MethodPost, path, payload)
	return err
}

// KickGroupMember 将成员移出群聊（官方接口，需白名单权限）。
func (c *Client) KickGroupMember(ctx context.Context, groupOpenID, memberOpenID string) error {
	return c.kickGroupMember(ctx, groupOpenID, memberOpenID, false)
}

// KickGroupMemberAndBlacklist 将成员移出群聊并加入群黑名单，禁止其再次入群。
func (c *Client) KickGroupMemberAndBlacklist(ctx context.Context, groupOpenID, memberOpenID string) error {
	return c.kickGroupMember(ctx, groupOpenID, memberOpenID, true)
}

func (c *Client) kickGroupMember(ctx context.Context, groupOpenID, memberOpenID string, addToBlacklist bool) error {
	payload := map[string]any{
		"member_openids":          []string{memberOpenID},
		"add_to_member_blacklist": addToBlacklist,
	}
	path := "/v2/groups/" + url.PathEscape(groupOpenID) + "/batch_remove_members"
	_, err := c.doJSON(ctx, http.MethodPost, path, payload)
	return err
}

// GroupMember 是群成员（官方接口返回）。
type GroupMember struct {
	MemberOpenID string `json:"member_openid"`
	Username     string `json:"username"`
	MemberRole   string `json:"member_role"`
	Bot          bool   `json:"bot"`
	JoinedAt     string `json:"joined_at"`
	UnionOpenID  string `json:"union_openid"`
}

// ListGroupMembersPage 分页拉取群成员（每次最多 30 条）。
// 返回成员列表与下一页游标（空串表示已到末页）。
// 注意：该接口仅白名单机器人可用，无权限时返回 11253 错误。
func (c *Client) ListGroupMembersPage(ctx context.Context, groupOpenID, cursor string) ([]GroupMember, string, error) {
	path := "/v2/groups/" + url.PathEscape(groupOpenID) + "/members"
	if cursor != "" {
		path += "?cursor=" + url.QueryEscape(cursor)
	}
	data, err := c.doJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, "", err
	}
	var out struct {
		Members    []GroupMember `json:"members"`
		NextCursor string        `json:"next_cursor"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, "", fmt.Errorf("解析群成员列表失败：%w", err)
	}
	if out.Members == nil {
		out.Members = []GroupMember{}
	}
	return out.Members, out.NextCursor, nil
}
