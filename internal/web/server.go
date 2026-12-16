package web

import (
	"context"
	"database/sql"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/skip2/go-qrcode"

	"groupguard/internal/ai"
	"groupguard/internal/config"
	"groupguard/internal/qq"
	"groupguard/internal/qrconnect"
	"groupguard/internal/rules"
	"groupguard/internal/store"
)

//go:embed static
var staticFiles embed.FS

var errNotConfigured = errors.New("尚未绑定机器人，请先扫码绑定或在 config.yaml 中填写 AppID/AppSecret")

type Server struct {
	store  *store.Store
	engine *rules.Engine
	api    *qq.Client
	cfg    config.Config
	log    *slog.Logger
	start  time.Time

	auth   *authStore
	qrBind *qrconnect.Manager
	ai     *ai.Manager

	shareMu  sync.Mutex
	shareURL string
	shareExp time.Time
}

func New(st *store.Store, engine *rules.Engine, api *qq.Client, cfg config.Config, log *slog.Logger) *Server {
	if log == nil {
		log = slog.Default()
	}
	ttl := time.Duration(cfg.Admin.SessionHours) * time.Hour
	if ttl <= 0 {
		ttl = 12 * time.Hour
	}
	return &Server{
		store:  st,
		engine: engine,
		api:    api,
		cfg:    cfg,
		log:    log,
		start:  time.Now(),
		auth:   newAuthStore(cfg.Admin.Username, cfg.Admin.Password, ttl),
	}
}

// EnableQRBind 启用网页扫码绑定机器人功能。
func (s *Server) EnableQRBind(m *qrconnect.Manager) {
	s.qrBind = m
}

// EnableAI 注入大模型审核管理器，保存设置后热更新。
func (s *Server) EnableAI(m *ai.Manager) {
	s.ai = m
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/auth/me", s.handleAuthMe)
	mux.HandleFunc("GET /api/overview", s.handleOverview)
	mux.HandleFunc("GET /api/bot/invite", s.handleInvite)
	mux.HandleFunc("GET /api/bot/qr", s.handleInviteQR)
	mux.HandleFunc("POST /api/bot/qr-bind/start", s.handleQRBindStart)
	mux.HandleFunc("GET /api/bot/qr-bind/status", s.handleQRBindStatus)
	mux.HandleFunc("POST /api/bot/qr-bind/cancel", s.handleQRBindCancel)
	mux.HandleFunc("GET /api/rules", s.handleRuleList)
	mux.HandleFunc("POST /api/rules", s.handleRuleCreate)
	mux.HandleFunc("PUT /api/rules/{id}", s.handleRuleUpdate)
	mux.HandleFunc("DELETE /api/rules/{id}", s.handleRuleDelete)
	mux.HandleFunc("GET /api/groups", s.handleGroupList)
	mux.HandleFunc("PUT /api/groups/{id}", s.handleGroupUpdate)
	mux.HandleFunc("PUT /api/groups/{id}/welcome", s.handleWelcomeUpdate)
	mux.HandleFunc("GET /api/groups/{id}/welcome/image", s.handleWelcomeImage)
	mux.HandleFunc("POST /api/groups/{id}/welcome/image", s.handleWelcomeImageUpload)
	mux.HandleFunc("DELETE /api/groups/{id}/welcome/image", s.handleWelcomeImageDelete)
	mux.HandleFunc("GET /api/groups/{id}/members", s.handleGroupMembers)
	mux.HandleFunc("POST /api/groups/{id}/members/{member}/kick", s.handleKickMember)
	mux.HandleFunc("GET /api/logs", s.handleLogs)
	mux.HandleFunc("GET /api/ai-logs", s.handleAILogs)
	mux.HandleFunc("GET /api/settings", s.handleSettingsGet)
	mux.HandleFunc("PUT /api/settings", s.handleSettingsSave)
	mux.HandleFunc("POST /api/settings/ai/test", s.handleAITest)
	mux.HandleFunc("POST /api/settings/ai/models", s.handleAIModels)
	mux.HandleFunc("GET /api/backup/export", s.handleBackupExport)
	mux.HandleFunc("POST /api/backup/import", s.handleBackupImport)

	sub, err := fs.Sub(staticFiles, "static")
	if err != nil {
		panic(err)
	}
	mux.Handle("GET /", http.FileServerFS(sub))

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
			if requiresAuth(r.URL.Path) && !s.auth.authenticated(r) {
				writeError(w, http.StatusUnauthorized, "请先登录管理后台")
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

func requiresAuth(path string) bool {
	switch path {
	case "/api/auth/login", "/api/auth/logout":
		return false
	}
	return true
}

// ---------- auth ----------

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if len([]rune(in.Username)) > 64 || len(in.Password) > 256 {
		writeError(w, http.StatusUnauthorized, errInvalidCredentials.Error())
		return
	}
	ip := clientIP(r)
	token, err := s.auth.login(ip, in.Username, in.Password)
	if err != nil {
		if errors.Is(err, errTooManyAttempts) {
			w.Header().Set("Retry-After", "600")
			writeError(w, http.StatusTooManyRequests, err.Error())
			return
		}
		if !errors.Is(err, errInvalidCredentials) {
			s.log.Error("管理员登录异常", "err", err)
			writeError(w, http.StatusInternalServerError, "登录失败，请查看服务日志")
			return
		}
		s.log.Warn("管理员登录失败", "ip", ip)
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	setSessionCookie(w, r, token, s.auth.ttl)
	s.log.Info("管理员登录成功", "username", s.auth.username, "ip", ip)
	writeJSON(w, http.StatusOK, map[string]string{"username": s.auth.username})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookieName); err == nil {
		s.auth.logout(cookie.Value)
	}
	clearSessionCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"username":      s.auth.username,
		"session_hours": int(s.auth.ttl.Hours()),
	})
}

// ---------- overview ----------

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	status := s.api.Status()
	now := time.Now()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix()
	ruleCount, groupCount, recalls, err := s.store.Counts(dayStart)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取统计数据失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"configured":     status.Configured,
		"connected":      status.Connected,
		"app_id":         status.AppID,
		"bot_id":         status.BotID,
		"nickname":       status.Username,
		"last_error":     status.LastError,
		"console_url":    s.cfg.QQBot.ConsoleURL,
		"qr_bind":        s.qrBind != nil,
		"rule_count":     ruleCount,
		"group_count":    groupCount,
		"today_recalls":  recalls,
		"uptime_seconds": int64(time.Since(s.start).Seconds()),
	})
}

func (s *Server) handleInvite(w http.ResponseWriter, r *http.Request) {
	if !s.api.Configured() {
		writeError(w, http.StatusConflict, errNotConfigured.Error())
		return
	}
	link, err := s.inviteURL(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, "获取邀请链接失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": link})
}

func (s *Server) handleInviteQR(w http.ResponseWriter, r *http.Request) {
	if !s.api.Configured() {
		writeError(w, http.StatusConflict, errNotConfigured.Error())
		return
	}
	link, err := s.inviteURL(r.Context())
	if err != nil {
		writeError(w, http.StatusBadGateway, "获取邀请链接失败："+err.Error())
		return
	}
	png, err := qrcode.Encode(link, qrcode.Medium, 420)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "生成二维码失败："+err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(png)
}

// ---------- QR 扫码绑定机器人 ----------

func (s *Server) handleQRBindStart(w http.ResponseWriter, r *http.Request) {
	if s.qrBind == nil {
		writeError(w, http.StatusNotImplemented, "扫码绑定组件未启用")
		return
	}
	status, err := s.qrBind.Start(func(appID, appSecret string) error {
		if s.cfg.Path == "" {
			return errors.New("配置文件路径未知，无法保存凭据")
		}
		if err := config.SaveQQBotCredentials(s.cfg.Path, appID, appSecret); err != nil {
			return err
		}
		s.api.SetCredentials(appID, appSecret)
		s.shareMu.Lock()
		s.shareURL = ""
		s.shareExp = time.Time{}
		s.shareMu.Unlock()
		s.log.Info("扫码绑定成功，机器人凭据已保存并应用", "app_id", appID)
		return nil
	})
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	writeQRBindStatus(w, status)
}

func (s *Server) handleQRBindStatus(w http.ResponseWriter, r *http.Request) {
	if s.qrBind == nil {
		writeError(w, http.StatusNotImplemented, "扫码绑定组件未启用")
		return
	}
	writeQRBindStatus(w, s.qrBind.Status())
}

func (s *Server) handleQRBindCancel(w http.ResponseWriter, r *http.Request) {
	if s.qrBind == nil {
		writeError(w, http.StatusNotImplemented, "扫码绑定组件未启用")
		return
	}
	s.qrBind.Cancel()
	writeJSON(w, http.StatusOK, map[string]string{"state": qrconnect.StateIdle})
}

func writeQRBindStatus(w http.ResponseWriter, status qrconnect.Status) {
	out := map[string]any{
		"state":  status.State,
		"app_id": status.AppID,
	}
	if status.Error != "" {
		out["error"] = status.Error
	}
	if status.URL != "" {
		if png, err := qrcode.Encode(status.URL, qrcode.Medium, 420); err == nil {
			out["qr"] = "data:image/png;base64," + base64.StdEncoding.EncodeToString(png)
		} else {
			out["error"] = "生成二维码失败：" + err.Error()
		}
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) inviteURL(ctx context.Context) (string, error) {
	s.shareMu.Lock()
	defer s.shareMu.Unlock()
	if s.shareURL != "" && time.Now().Before(s.shareExp) {
		return s.shareURL, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	link, err := s.api.InviteURL(ctx)
	if err != nil {
		return "", err
	}
	s.shareURL = link
	s.shareExp = time.Now().Add(30 * time.Minute)
	return link, nil
}

// ---------- rules ----------

type ruleInput struct {
	Name          string `json:"name"`
	Pattern       string `json:"pattern"`
	MatchType     string `json:"match_type"`
	CaseSensitive bool   `json:"case_sensitive"`
	Action        string `json:"action"`
	Notice        string `json:"notice"`
	MuteSeconds   int    `json:"mute_seconds"`
	Enabled       *bool  `json:"enabled"`
}

func (in *ruleInput) normalize() error {
	in.Name = strings.TrimSpace(in.Name)
	in.Pattern = strings.TrimSpace(in.Pattern)
	in.Notice = strings.TrimSpace(in.Notice)

	switch in.MatchType {
	case "", "contains":
		in.MatchType = "contains"
	case "exact", "regex":
	default:
		return fmt.Errorf("不支持的匹配方式: %s", in.MatchType)
	}
	switch in.Action {
	case "", "recall":
		in.Action = "recall"
	case "recall_warn", "recall_mute", "recall_kick":
	default:
		return fmt.Errorf("不支持的处理动作: %s", in.Action)
	}
	if in.MuteSeconds <= 0 {
		in.MuteSeconds = 600
	}
	if in.MuteSeconds > 30*24*3600 {
		in.MuteSeconds = 30 * 24 * 3600
	}
	if len([]rune(in.Notice)) > 200 {
		return errors.New("警告文案不能超过 200 字")
	}
	if links := rules.DetectLinks(in.Notice); len(links) > 0 {
		return errors.New("警告文案不能包含链接（官方机器人接口禁止发送 URL）")
	}
	return rules.ValidatePattern(in.MatchType, in.Pattern, in.CaseSensitive)
}

func (in *ruleInput) toRule(id int64) store.Rule {
	enabled := true
	if in.Enabled != nil {
		enabled = *in.Enabled
	}
	return store.Rule{
		ID:            id,
		Name:          in.Name,
		Pattern:       in.Pattern,
		MatchType:     in.MatchType,
		CaseSensitive: in.CaseSensitive,
		Action:        in.Action,
		Notice:        in.Notice,
		MuteSeconds:   in.MuteSeconds,
		Enabled:       enabled,
	}
}

func (s *Server) handleRuleList(w http.ResponseWriter, r *http.Request) {
	limit, offset := 20, 0
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			offset = n
		}
	}
	items, total, enabled, err := s.store.ListRulesPage(limit, offset)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取规则失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total, "enabled": enabled})
}

func (s *Server) handleRuleCreate(w http.ResponseWriter, r *http.Request) {
	var in ruleInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := in.normalize(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rule, err := s.store.CreateRule(in.toRule(0))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "保存规则失败："+err.Error())
		return
	}
	if err := s.reloadRules(); err != nil {
		writeError(w, http.StatusInternalServerError, "规则已保存，但加载失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) handleRuleUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in ruleInput
	if !decodeJSON(w, r, &in) {
		return
	}
	if err := in.normalize(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	rule := in.toRule(id)
	if err := s.store.UpdateRule(rule); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "规则不存在")
			return
		}
		writeError(w, http.StatusInternalServerError, "更新规则失败："+err.Error())
		return
	}
	if err := s.reloadRules(); err != nil {
		writeError(w, http.StatusInternalServerError, "规则已保存，但加载失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) handleRuleDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteRule(id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "规则不存在")
			return
		}
		writeError(w, http.StatusInternalServerError, "删除规则失败："+err.Error())
		return
	}
	if err := s.reloadRules(); err != nil {
		writeError(w, http.StatusInternalServerError, "规则已删除，但加载失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) reloadRules() error {
	list, err := s.store.ListRules()
	if err != nil {
		return err
	}
	return s.engine.Reload(list)
}

// ---------- groups ----------

type groupInput struct {
	Name                    string   `json:"name"`
	Enabled                 bool     `json:"enabled"`
	KeywordCheck            bool     `json:"keyword_check"`
	KeywordFirst            bool     `json:"keyword_first"`
	BlockLinks              bool     `json:"block_links"`
	ImageCheck              bool     `json:"image_check"`
	VideoCheck              bool     `json:"video_check"`
	GroupCardCheck          bool     `json:"group_card_check"`
	QzoneCheck              bool     `json:"qzone_check"`
	AICheck                 bool     `json:"ai_check"`
	NicknameCheck           bool     `json:"nickname_check"`
	FloodCheck              bool     `json:"flood_check"`
	FloodWindowSeconds      int      `json:"flood_window_seconds"`
	FloodMaxMessages        int      `json:"flood_max_messages"`
	FloodMuteMinutes        int      `json:"flood_mute_minutes"`
	ExemptAdmins            bool     `json:"exempt_admins"`
	ExemptMembers           []string `json:"exempt_members"`
	ViolationLimit          int      `json:"violation_limit"`
	ViolationAction         string   `json:"violation_action"`
	ViolationMuteSeconds    int      `json:"violation_mute_seconds"`
	ViolationWindowHours    int      `json:"violation_window_hours"`
	KickLimit               int      `json:"kick_limit"`
	CommandAdmins           []string `json:"command_admins"`
	CommandAllowGroupAdmins bool     `json:"command_allow_group_admins"`
}

func (s *Server) handleGroupList(w http.ResponseWriter, r *http.Request) {
	groups, err := s.store.ListGroups()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取群列表失败："+err.Error())
		return
	}
	for i := range groups {
		groups[i] = s.withWelcome(groups[i])
	}
	writeJSON(w, http.StatusOK, groups)
}

// withWelcome 把新人欢迎配置附加到群对象，供前端展示。
func (s *Server) withWelcome(g store.GroupConfig) store.GroupConfig {
	if welcome, found, err := s.store.GetWelcome(g.GroupID); err == nil && found {
		g.WelcomeEnabled = welcome.Enabled
		g.WelcomeText = welcome.Text
		g.WelcomeImageMime = welcome.ImageMime
		g.WelcomeImageUpdatedAt = welcome.ImageUpdatedAt
	}
	return g
}

func (s *Server) handleGroupUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathOpenID(w, r)
	if !ok {
		return
	}
	existing, found, err := s.store.GetGroup(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取群配置失败："+err.Error())
		return
	}
	if !found {
		writeError(w, http.StatusNotFound, "群不存在，请先把机器人添加到群聊")
		return
	}
	var in groupInput
	if !decodeJSON(w, r, &in) {
		return
	}
	name := strings.TrimSpace(in.Name)
	if len([]rune(name)) > 40 {
		writeError(w, http.StatusBadRequest, "群备注名不能超过 40 字")
		return
	}
	members, err := sanitizeOpenIDs(in.ExemptMembers)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	existing.Name = name
	existing.Enabled = in.Enabled
	existing.KeywordCheck = in.KeywordCheck
	existing.KeywordFirst = in.KeywordFirst
	existing.BlockLinks = in.BlockLinks
	existing.ImageCheck = in.ImageCheck
	existing.VideoCheck = in.VideoCheck
	existing.GroupCardCheck = in.GroupCardCheck
	existing.QzoneCheck = in.QzoneCheck
	existing.AICheck = in.AICheck
	existing.NicknameCheck = in.NicknameCheck
	floodWindow := in.FloodWindowSeconds
	if floodWindow <= 0 {
		floodWindow = 60
	}
	if floodWindow > 86400 {
		floodWindow = 86400
	}
	floodMax := in.FloodMaxMessages
	if floodMax <= 0 {
		floodMax = 5
	}
	if floodMax > 1000 {
		floodMax = 1000
	}
	floodMute := in.FloodMuteMinutes
	if floodMute <= 0 {
		floodMute = 10
	}
	if floodMute > 30*24*60 {
		floodMute = 30 * 24 * 60
	}
	existing.FloodCheck = in.FloodCheck
	existing.FloodWindowSeconds = floodWindow
	existing.FloodMaxMessages = floodMax
	existing.FloodMuteMinutes = floodMute
	existing.ExemptAdmins = in.ExemptAdmins
	existing.ExemptMembers = members

	limit := in.ViolationLimit
	if limit < 0 {
		limit = 0
	}
	if limit > 1000 {
		writeError(w, http.StatusBadRequest, "违规次数上限不能超过 1000")
		return
	}
	action := in.ViolationAction
	if action == "" {
		action = "mute"
	}
	if action != "mute" && action != "kick" {
		writeError(w, http.StatusBadRequest, "不支持的违规处置方式")
		return
	}
	muteSeconds := in.ViolationMuteSeconds
	if muteSeconds <= 0 {
		muteSeconds = 600
	}
	if muteSeconds > 30*24*3600 {
		muteSeconds = 30 * 24 * 3600
	}
	if muteSeconds < 60 {
		muteSeconds = 60
	}
	windowHours := in.ViolationWindowHours
	if windowHours < 0 {
		windowHours = 0
	}
	if windowHours > 24*365 {
		windowHours = 24 * 365
	}
	existing.ViolationLimit = limit
	existing.ViolationAction = action
	existing.ViolationMuteSeconds = muteSeconds
	existing.ViolationWindowHours = windowHours
	kickLimit := in.KickLimit
	if kickLimit < 0 {
		kickLimit = 0
	}
	if kickLimit > 1000 {
		writeError(w, http.StatusBadRequest, "移出群聊次数不能超过 1000")
		return
	}
	existing.KickLimit = kickLimit
	commandAdmins, err := sanitizeOpenIDs(in.CommandAdmins)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	existing.CommandAdmins = commandAdmins
	existing.CommandAllowGroupAdmins = in.CommandAllowGroupAdmins

	if err := s.store.UpdateGroup(existing); err != nil {
		writeError(w, http.StatusInternalServerError, "更新群配置失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, s.withWelcome(existing))
}

// ---------- welcome ----------

type welcomeInput struct {
	Enabled bool   `json:"enabled"`
	Text    string `json:"text"`
}

func (s *Server) handleWelcomeUpdate(w http.ResponseWriter, r *http.Request) {
	id, ok := pathOpenID(w, r)
	if !ok {
		return
	}
	if _, found, err := s.store.GetGroup(id); err != nil || !found {
		writeError(w, http.StatusNotFound, "群不存在，请先把机器人添加到群聊")
		return
	}
	var in welcomeInput
	if !decodeJSON(w, r, &in) {
		return
	}
	in.Text = strings.TrimSpace(in.Text)
	if len([]rune(in.Text)) > 500 {
		writeError(w, http.StatusBadRequest, "欢迎文字不能超过 500 字")
		return
	}
	if err := s.store.SaveWelcome(id, store.WelcomeConfig{Enabled: in.Enabled, Text: in.Text}); err != nil {
		writeError(w, http.StatusInternalServerError, "保存欢迎设置失败："+err.Error())
		return
	}
	welcome, _, _ := s.store.GetWelcome(id)
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":          welcome.Enabled,
		"text":             welcome.Text,
		"image_mime":       welcome.ImageMime,
		"image_updated_at": welcome.ImageUpdatedAt,
	})
}

func (s *Server) handleWelcomeImage(w http.ResponseWriter, r *http.Request) {
	id, ok := pathOpenID(w, r)
	if !ok {
		return
	}
	mime, _, data, found, err := s.store.GetWelcomeImage(id)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取欢迎图片失败："+err.Error())
		return
	}
	if !found || len(data) == 0 {
		writeError(w, http.StatusNotFound, "尚未上传欢迎图片")
		return
	}
	if mime != "image/png" && mime != "image/jpeg" {
		mime = http.DetectContentType(data)
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	w.Header().Set("Cache-Control", "private, max-age=60")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleWelcomeImageUpload(w http.ResponseWriter, r *http.Request) {
	id, ok := pathOpenID(w, r)
	if !ok {
		return
	}
	if _, found, err := s.store.GetGroup(id); err != nil || !found {
		writeError(w, http.StatusNotFound, "群不存在，请先把机器人添加到群聊")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 6<<20)
	if err := r.ParseMultipartForm(6 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "图片读取失败，请上传不超过 5MB 的 PNG/JPG")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	file, _, err := r.FormFile("image")
	if err != nil {
		writeError(w, http.StatusBadRequest, "请选择要上传的图片")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 5<<20+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "读取图片失败："+err.Error())
		return
	}
	if len(data) == 0 {
		writeError(w, http.StatusBadRequest, "图片内容为空")
		return
	}
	if len(data) > 5<<20 {
		writeError(w, http.StatusBadRequest, "图片不能超过 5MB")
		return
	}
	mime := http.DetectContentType(data)
	filename := "welcome.png"
	if mime == "image/jpeg" {
		filename = "welcome.jpg"
	} else if mime != "image/png" {
		writeError(w, http.StatusBadRequest, "仅支持 PNG/JPG 图片")
		return
	}
	if err := s.store.SaveWelcomeImage(id, mime, filename, data); err != nil {
		writeError(w, http.StatusInternalServerError, "保存欢迎图片失败："+err.Error())
		return
	}
	welcome, _, _ := s.store.GetWelcome(id)
	writeJSON(w, http.StatusOK, map[string]any{
		"mime":             welcome.ImageMime,
		"updated_at":       welcome.ImageUpdatedAt,
		"image_updated_at": welcome.ImageUpdatedAt,
	})
}

func (s *Server) handleWelcomeImageDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := pathOpenID(w, r)
	if !ok {
		return
	}
	if err := s.store.DeleteWelcomeImage(id); err != nil {
		writeError(w, http.StatusInternalServerError, "删除欢迎图片失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------- group members ----------

const (
	groupMembersMaxPages = 20 // 官方单页最多 30 人，上限拉取 600 人
	groupMembersTimeout  = 25 * time.Second
)

// handleGroupMembers 返回群成员列表（含成员 openid）。
// 优先调用官方接口（需白名单权限）；失败时降级返回本地发言记录。
func (s *Server) handleGroupMembers(w http.ResponseWriter, r *http.Request) {
	id, ok := pathOpenID(w, r)
	if !ok {
		return
	}
	if _, found, err := s.store.GetGroup(id); err != nil {
		writeError(w, http.StatusInternalServerError, "读取群配置失败："+err.Error())
		return
	} else if !found {
		writeError(w, http.StatusNotFound, "群不存在，请先把机器人添加到群聊")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), groupMembersTimeout)
	defer cancel()

	var all []qq.GroupMember
	cursor := ""
	for range groupMembersMaxPages {
		members, next, err := s.api.ListGroupMembersPage(ctx, id, cursor)
		if err != nil {
			s.log.Warn("官方群成员列表失败，降级使用本地记录", "group", id, "err", err)
			local, lerr := s.store.ListMembers(id)
			if lerr != nil {
				writeError(w, http.StatusInternalServerError, "读取本地成员记录失败："+lerr.Error())
				return
			}
			// 本地记录转为官方同构，便于前端统一展示。
			items := make([]qq.GroupMember, 0, len(local))
			for _, m := range local {
				items = append(items, qq.GroupMember{
					MemberOpenID: m.MemberOpenID,
					Username:     m.Nickname,
					MemberRole:   m.Role,
					Bot:          m.IsBot,
					JoinedAt:     m.JoinedAt,
				})
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"items":          items,
				"total":          len(items),
				"source":         "local",
				"official_error": err.Error(),
			})
			return
		}
		all = append(all, members...)
		if next == "" {
			break
		}
		cursor = next
	}

	// 同步官方结果到本地，便于下次降级使用。
	for _, m := range all {
		_ = s.store.UpsertMember(store.MemberInfo{
			GroupID:      id,
			MemberOpenID: m.MemberOpenID,
			Nickname:     m.Username,
			Role:         m.MemberRole,
			IsBot:        m.Bot,
			JoinedAt:     m.JoinedAt,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":  all,
		"total":  len(all),
		"source": "official",
	})
}

// handleKickMember 手动将成员移出群聊并加入黑名单（官方接口，需白名单权限）。
func (s *Server) handleKickMember(w http.ResponseWriter, r *http.Request) {
	groupID := strings.TrimSpace(r.PathValue("id"))
	memberID := strings.TrimSpace(r.PathValue("member"))
	if !validOpenID(groupID) || !validOpenID(memberID) {
		writeError(w, http.StatusBadRequest, "无效的群或成员 openid")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	if err := s.api.KickGroupMemberAndBlacklist(ctx, groupID, memberID); err != nil {
		writeError(w, http.StatusBadGateway, "移出群聊失败："+err.Error())
		return
	}

	groupName := ""
	if g, found, err := s.store.GetGroup(groupID); err == nil && found {
		groupName = g.Name
	}
	_ = s.store.AddLog(store.LogEntry{
		Ts:        time.Now().Unix(),
		GroupID:   groupID,
		GroupName: groupName,
		UserID:    memberID,
		Kind:      "system",
		Detail:    "管理员手动移出成员并加入黑名单",
		Action:    "system",
		OK:        true,
	})
	s.log.Info("管理员手动移出成员", "group", groupID, "member", memberID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---------- logs ----------

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	q := store.LogQuery{}
	if v := r.URL.Query().Get("limit"); v != "" {
		q.Limit, _ = strconv.Atoi(v)
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		q.Offset, _ = strconv.Atoi(v)
	}
	q.GroupID = strings.TrimSpace(r.URL.Query().Get("group_id"))
	q.Kind = r.URL.Query().Get("kind")

	items, total, err := s.store.ListLogs(q)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取日志失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// ---------- AI 请求日志 ----------

func (s *Server) handleAILogs(w http.ResponseWriter, r *http.Request) {
	q := store.AILogQuery{}
	if v := r.URL.Query().Get("limit"); v != "" {
		q.Limit, _ = strconv.Atoi(v)
	}
	if v := r.URL.Query().Get("offset"); v != "" {
		q.Offset, _ = strconv.Atoi(v)
	}
	q.Kind = r.URL.Query().Get("kind")
	q.GroupID = strings.TrimSpace(r.URL.Query().Get("group_id"))

	items, total, err := s.store.ListAILogs(q)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取 AI 日志失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

// ---------- backup ----------

const maxBackupUpload = 256 << 20

func (s *Server) handleBackupExport(w http.ResponseWriter, r *http.Request) {
	includeLogs := false
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("include_logs"))) {
	case "1", "true", "yes":
		includeLogs = true
	}
	backup, err := s.store.ExportBackup(includeLogs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "导出备份失败："+err.Error())
		return
	}
	raw, err := json.MarshalIndent(backup, "", "  ")
	if err != nil {
		writeError(w, http.StatusInternalServerError, "生成备份失败："+err.Error())
		return
	}
	filename := fmt.Sprintf("groupguard-backup-%s.json", time.Now().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(raw)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
	s.log.Info("已导出备份数据", "include_logs", includeLogs, "bytes", len(raw),
		"rules", len(backup.Rules), "groups", len(backup.Groups), "welcomes", len(backup.Welcomes),
		"logs", len(backup.Logs), "ai_logs", len(backup.AILogs))
}

func (s *Server) handleBackupImport(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBackupUpload)
	var backup store.Backup
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(&backup); err != nil {
		if strings.Contains(err.Error(), "request body too large") {
			writeError(w, http.StatusRequestEntityTooLarge, "备份文件过大（最大 256MB）")
			return
		}
		writeError(w, http.StatusBadRequest, "备份文件格式错误："+err.Error())
		return
	}
	if backup.App != store.BackupApp {
		writeError(w, http.StatusBadRequest, "不是守护者群管的备份文件")
		return
	}
	if backup.Version != store.BackupVersion {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("不支持的备份版本：%d", backup.Version))
		return
	}
	for i, rule := range backup.Rules {
		matchType := rule.MatchType
		if matchType == "" {
			matchType = "contains"
		}
		if err := rules.ValidatePattern(matchType, rule.Pattern, rule.CaseSensitive); err != nil {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("第 %d 条规则无效：%s", i+1, err.Error()))
			return
		}
	}
	if raw, ok := backup.Settings["link_whitelist"]; ok && raw != "" {
		var list []string
		if err := json.Unmarshal([]byte(raw), &list); err != nil {
			writeError(w, http.StatusBadRequest, "备份中的链接白名单格式错误")
			return
		}
	}
	if raw, ok := backup.Settings["ai_headers"]; ok && raw != "" {
		var headers []store.HeaderKV
		if err := json.Unmarshal([]byte(raw), &headers); err != nil {
			writeError(w, http.StatusBadRequest, "备份中的 AI 请求头格式错误")
			return
		}
	}
	if base := strings.TrimSpace(backup.Settings["ai_base_url"]); base != "" {
		if err := ai.ValidateBaseURL(base); err != nil {
			writeError(w, http.StatusBadRequest, "备份中的 AI 接口地址无效："+err.Error())
			return
		}
	}
	if err := s.store.ImportBackup(backup); err != nil {
		if errors.Is(err, store.ErrInvalidBackup) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeError(w, http.StatusInternalServerError, "导入备份失败："+err.Error())
		return
	}
	if err := s.reloadRules(); err != nil {
		s.log.Error("导入备份后重新加载规则失败", "err", err)
		writeError(w, http.StatusInternalServerError, "备份已导入，但重新加载规则失败："+err.Error())
		return
	}
	if settings, err := s.store.GetSettings(); err != nil {
		s.log.Warn("导入备份后读取设置失败", "err", err)
	} else if s.ai != nil {
		s.ai.Update(aiConfig(settings))
	}
	s.log.Info("已导入备份数据", "include_logs", backup.IncludeLogs,
		"rules", len(backup.Rules), "groups", len(backup.Groups), "welcomes", len(backup.Welcomes),
		"logs", len(backup.Logs), "ai_logs", len(backup.AILogs))
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"rules":        len(backup.Rules),
		"groups":       len(backup.Groups),
		"welcomes":     len(backup.Welcomes),
		"include_logs": backup.IncludeLogs,
		"logs":         len(backup.Logs),
		"ai_logs":      len(backup.AILogs),
	})
}

// ---------- settings ----------
func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetSettings()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取设置失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleSettingsSave(w http.ResponseWriter, r *http.Request) {
	var in store.Settings
	if !decodeJSON(w, r, &in) {
		return
	}
	in.LinkWhitelist = sanitizeWhitelist(in.LinkWhitelist)
	in.LinkNotice = strings.TrimSpace(in.LinkNotice)
	if len([]rune(in.LinkNotice)) > 200 {
		writeError(w, http.StatusBadRequest, "提示文案不能超过 200 字")
		return
	}
	if links := rules.DetectLinks(in.LinkNotice); len(links) > 0 {
		writeError(w, http.StatusBadRequest, "提示文案不能包含链接（官方机器人接口禁止发送 URL）")
		return
	}
	if err := sanitizeAISettings(&in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.SaveSettings(in); err != nil {
		writeError(w, http.StatusInternalServerError, "保存设置失败："+err.Error())
		return
	}
	if s.ai != nil {
		s.ai.Update(aiConfig(in))
	}
	writeJSON(w, http.StatusOK, in)
}

// sanitizeAISettings 校验并规整 AI 审核配置。
func sanitizeAISettings(in *store.Settings) error {
	in.AIBaseURL = strings.TrimSpace(in.AIBaseURL)
	in.AIAPIKey = strings.TrimSpace(in.AIAPIKey)
	in.AIModel = strings.TrimSpace(in.AIModel)
	in.AINotice = strings.TrimSpace(in.AINotice)
	if err := ai.ValidateBaseURL(in.AIBaseURL); err != nil {
		return err
	}
	if in.AIBaseURL == "" {
		in.AIBaseURL = "https://api.deepseek.com"
	}
	if in.AIModel == "" {
		in.AIModel = "deepseek-chat"
	}
	if len([]rune(in.AIModel)) > 64 {
		return errors.New("模型名不能超过 64 字")
	}
	in.AIVisionModel = strings.TrimSpace(in.AIVisionModel)
	if in.AIVisionModel == "" {
		in.AIVisionModel = "deepseek-flash"
	}
	if len([]rune(in.AIVisionModel)) > 64 {
		return errors.New("视觉模型名不能超过 64 字")
	}
	switch in.AIVisionDetail {
	case "low", "high", "original", "auto":
	case "":
		in.AIVisionDetail = "low"
	default:
		return errors.New("不支持的图片细节级别")
	}
	if in.AIMaxImageMB <= 0 {
		in.AIMaxImageMB = 5
	}
	if in.AIMaxImageMB > 32 {
		in.AIMaxImageMB = 32
	}
	if in.AIConcurrency <= 0 {
		in.AIConcurrency = 6
	}
	if in.AIConcurrency > 32 {
		in.AIConcurrency = 32
	}
	if in.AIQueueTimeout <= 0 {
		in.AIQueueTimeout = 20
	}
	if in.AIQueueTimeout > 120 {
		in.AIQueueTimeout = 120
	}
	headers, err := sanitizeAIHeaders(in.AIHeaders)
	if err != nil {
		return err
	}
	in.AIHeaders = headers
	switch in.AIAction {
	case "recall", "recall_warn", "recall_mute":
	case "":
		in.AIAction = "recall"
	default:
		return errors.New("不支持的 AI 处置动作")
	}
	if len([]rune(in.AINotice)) > 200 {
		return errors.New("提示文案不能超过 200 字")
	}
	if links := rules.DetectLinks(in.AINotice); len(links) > 0 {
		return errors.New("提示文案不能包含链接（官方机器人接口禁止发送 URL）")
	}
	if in.AITimeout <= 0 {
		in.AITimeout = 10
	}
	if in.AITimeout > 60 {
		in.AITimeout = 60
	}
	if in.AIMinLength <= 0 {
		in.AIMinLength = 4
	}
	if in.AIMinLength > 2000 {
		in.AIMinLength = 2000
	}
	if in.AIMinConfidence < 0 {
		in.AIMinConfidence = 0
	}
	if in.AIMinConfidence > 1 {
		in.AIMinConfidence = 1
	}
	if in.AIDailyLimit <= 0 {
		in.AIDailyLimit = 300
	}
	if in.AIDailyLimit > 100000 {
		in.AIDailyLimit = 100000
	}
	if in.AIMuteSeconds <= 0 {
		in.AIMuteSeconds = 600
	}
	if in.AIMuteSeconds > 30*24*3600 {
		in.AIMuteSeconds = 30 * 24 * 3600
	}
	return nil
}

func aiConfig(st store.Settings) ai.Config {
	headers := make(map[string]string, len(st.AIHeaders))
	for _, h := range st.AIHeaders {
		if h.Name != "" {
			headers[h.Name] = h.Value
		}
	}
	return ai.Config{
		Enabled:       true,
		BaseURL:       st.AIBaseURL,
		APIKey:        st.AIAPIKey,
		Model:         st.AIModel,
		Timeout:       time.Duration(st.AITimeout) * time.Second,
		MinLength:     st.AIMinLength,
		MinConfidence: st.AIMinConfidence,
		DailyLimit:    st.AIDailyLimit,
		VisionEnabled: st.AIVisionEnabled,
		VisionModel:   st.AIVisionModel,
		VisionDetail:  st.AIVisionDetail,
		MaxImageMB:    st.AIMaxImageMB,
		Headers:       headers,
	}
}

var headerNameRe = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// sanitizeAIHeaders 校验自定义请求头，禁止换行注入与覆盖鉴权头。
func sanitizeAIHeaders(in []store.HeaderKV) ([]store.HeaderKV, error) {
	out := make([]store.HeaderKV, 0, len(in))
	seen := make(map[string]bool, len(in))
	for _, h := range in {
		name := strings.TrimSpace(h.Name)
		value := strings.TrimSpace(h.Value)
		if name == "" && value == "" {
			continue
		}
		if !headerNameRe.MatchString(name) {
			return nil, fmt.Errorf("请求头名称不合法：%s", name)
		}
		lower := strings.ToLower(name)
		switch lower {
		case "authorization", "content-type", "content-length", "host":
			return nil, fmt.Errorf("请求头 %s 由系统设置，请勿自定义", name)
		}
		if strings.ContainsAny(value, "\r\n") {
			return nil, fmt.Errorf("请求头 %s 的值不能包含换行", name)
		}
		if len([]rune(value)) > 512 {
			return nil, fmt.Errorf("请求头 %s 的值过长", name)
		}
		if seen[lower] {
			continue
		}
		seen[lower] = true
		out = append(out, store.HeaderKV{Name: name, Value: value})
	}
	if len(out) > 20 {
		return nil, errors.New("自定义请求头不能超过 20 个")
	}
	return out, nil
}

// handleAIModels 拉取接口提供的模型列表，供后台下拉选择。
func (s *Server) handleAIModels(w http.ResponseWriter, r *http.Request) {
	var in struct {
		BaseURL string           `json:"base_url"`
		APIKey  string           `json:"api_key"`
		Headers []store.HeaderKV `json:"headers"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.APIKey) == "" {
		writeError(w, http.StatusBadRequest, "请先填写 API Key")
		return
	}
	if err := ai.ValidateBaseURL(in.BaseURL); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	headers, err := sanitizeAIHeaders(in.Headers)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	cfg := ai.Config{Enabled: true, BaseURL: in.BaseURL, APIKey: in.APIKey}
	cfg.Headers = make(map[string]string, len(headers))
	for _, h := range headers {
		cfg.Headers[h.Name] = h.Value
	}
	mgr := ai.NewManager(s.log)
	mgr.Update(cfg)
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()
	models, err := mgr.ListModels(ctx)
	if err != nil {
		writeError(w, http.StatusBadGateway, "拉取模型失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"models": models})
}

// handleAITest 用当前表单参数发一条示例广告，验证地址与 Key 是否可用。
func (s *Server) handleAITest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		BaseURL string           `json:"base_url"`
		APIKey  string           `json:"api_key"`
		Model   string           `json:"model"`
		Timeout int              `json:"timeout_seconds"`
		Text    string           `json:"text"`
		Headers []store.HeaderKV `json:"headers"`
	}
	if !decodeJSON(w, r, &in) {
		return
	}
	if strings.TrimSpace(in.APIKey) == "" {
		writeError(w, http.StatusBadRequest, "请先填写 API Key")
		return
	}
	if err := ai.ValidateBaseURL(in.BaseURL); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	headers, err := sanitizeAIHeaders(in.Headers)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	text := strings.TrimSpace(in.Text)
	if text == "" {
		text = "扫码加我微信 abc888，AI 中转站注册就送免费额度，GPT4 低价批发"
	}
	mgr := ai.NewManager(s.log)
	cfg := ai.Config{
		Enabled: true, BaseURL: in.BaseURL, APIKey: in.APIKey, Model: in.Model,
		Timeout: time.Duration(in.Timeout) * time.Second, MinLength: 1, DailyLimit: 100,
	}
	cfg.Headers = make(map[string]string, len(headers))
	for _, h := range headers {
		cfg.Headers[h.Name] = h.Value
	}
	mgr.Update(cfg)
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	verdict, _, err := mgr.Check(ctx, text)
	if err != nil {
		writeError(w, http.StatusBadGateway, "测试失败："+err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"is_ad":      verdict.IsAd,
		"category":   verdict.Category,
		"confidence": verdict.Confidence,
		"reason":     verdict.Reason,
	})
}

func sanitizeWhitelist(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, entry := range in {
		d := strings.ToLower(strings.TrimSpace(entry))
		d = strings.TrimPrefix(d, "http://")
		d = strings.TrimPrefix(d, "https://")
		if i := strings.IndexAny(d, "/?#"); i >= 0 {
			d = d[:i]
		}
		d = strings.TrimPrefix(d, "*.")
		if d == "" || strings.ContainsAny(d, " \t") || seen[d] {
			continue
		}
		seen[d] = true
		out = append(out, d)
	}
	return out
}

func sanitizeOpenIDs(in []string) ([]string, error) {
	seen := make(map[string]bool)
	out := make([]string, 0, len(in))
	for _, raw := range in {
		for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
			return r == ',' || unicode.IsSpace(r)
		}) {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			if !validOpenID(part) {
				return nil, fmt.Errorf("成员 openid 格式不正确：%s", part)
			}
			key := strings.ToUpper(part)
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, part)
		}
	}
	if len(out) > 200 {
		return nil, errors.New("豁免成员不能超过 200 个")
	}
	return out, nil
}

func validOpenID(s string) bool {
	if len(s) < 8 || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

// ---------- helpers ----------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "请求体格式错误："+err.Error())
		return false
	}
	return true
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, http.StatusBadRequest, "无效的 ID")
		return 0, false
	}
	return id, true
}

func pathOpenID(w http.ResponseWriter, r *http.Request) (string, bool) {
	id := strings.TrimSpace(r.PathValue("id"))
	if !validOpenID(id) {
		writeError(w, http.StatusBadRequest, "无效的群 openid")
		return "", false
	}
	return id, true
}
