package bot

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"groupguard/internal/ai"
	"groupguard/internal/config"
	"groupguard/internal/qq"
	"groupguard/internal/rules"
	"groupguard/internal/store"
)

var (
	chatCodeBlockRe = regexp.MustCompile("(?s)```.*?```")
	chatMdLinkRe    = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	chatURLRe       = regexp.MustCompile(`(?i)(?:https?://|www\.)\S+`)
	chatMentionRe   = regexp.MustCompile(`<@!?[^>]+>`)
)

type ModeratorAPI interface {
	DeleteGroupMessage(ctx context.Context, groupOpenID, messageID string) error
	SetMemberMute(ctx context.Context, groupOpenID, memberOpenID string, until time.Time) error
	KickGroupMember(ctx context.Context, groupOpenID, memberOpenID string) error
	SendGroupMessage(ctx context.Context, groupOpenID, content, replyTo string) error
	SendGroupMarkdown(ctx context.Context, groupOpenID, content, replyTo string) error
	SendGroupImage(ctx context.Context, groupOpenID string, image []byte, filename, replyTo string, sequence int) error
}

type ImageRecognizer interface {
	Download(ctx context.Context, imageURL string) ([]byte, error)
	Recognize(ctx context.Context, image []byte) (string, error)
}

// FrameExtractor 下载视频并截取首帧，供 AI 视觉或本地 OCR 审核。
type FrameExtractor interface {
	FirstFrame(ctx context.Context, videoURL string) ([]byte, string, error)
}

type Handler struct {
	store  *store.Store
	engine *rules.Engine
	api    ModeratorAPI
	log    *slog.Logger

	imageOCR    ImageRecognizer
	imageMod    config.ImageModeration
	videoFrames FrameExtractor

	ai    *ai.Manager
	aiLim *limiter

	startedAt time.Time

	nickMu      sync.Mutex
	nickChecked map[string]nicknameState

	floodMu sync.Mutex
	flood   map[string][]time.Time

	seenMu sync.Mutex
	seen   map[string]time.Time

	chatMu   sync.Mutex
	chatLast map[string]time.Time
}

func NewHandler(st *store.Store, engine *rules.Engine, api ModeratorAPI, log *slog.Logger) *Handler {
	if log == nil {
		log = slog.Default()
	}
	return &Handler{
		store:  st,
		engine: engine,
		api:    api,
		log:    log,
		aiLim:  newLimiter(defaultAIConcurrency),
		seen:   make(map[string]time.Time),

		startedAt: time.Now(),

		nickChecked: make(map[string]nicknameState),
		flood:       make(map[string][]time.Time),
		chatLast:    make(map[string]time.Time),
	}
}

// EnableImageOCR 启用图片广告识别：下载图片附件做本地 OCR，
// 识别出的文字同样走关键词/链接规则。ocr 为 nil 时关闭。
func (h *Handler) EnableImageOCR(r ImageRecognizer, mod config.ImageModeration) {
	h.imageOCR = r
	h.imageMod = mod
}

// EnableVideoFrames 启用视频首帧检测；extractor 为 nil 时关闭。
func (h *Handler) EnableVideoFrames(extractor FrameExtractor) {
	h.videoFrames = extractor
}

// EnableAI 启用大模型广告审核（配置可在后台热更新）。
func (h *Handler) EnableAI(m *ai.Manager) {
	h.ai = m
}

// defaultAIConcurrency 是未配置时的 AI 并发队列上限。
const defaultAIConcurrency = 6

// defaultAIQueueTimeout 是未配置时等待 AI 并发名额的默认上限。
const defaultAIQueueTimeout = 20 * time.Second

func (h *Handler) HandleGroupMessage(ev qq.GroupMessage) {
	if ev.Author.Bot || ev.GroupOpenID == "" || ev.ID == "" {
		return
	}
	if h.duplicate(ev.ID) {
		return
	}

	mode := ""
	switch ev.EventType {
	case qq.EventGroupMessage:
		mode = "all"
	case qq.EventGroupAtMessage:
		mode = "mention"
	}

	group, found, err := h.store.GetGroup(ev.GroupOpenID)
	if err != nil {
		h.log.Error("读取群配置失败", "group", ev.GroupOpenID, "err", err)
		return
	}
	if !found {
		group, err = h.store.EnsureGroup(ev.GroupOpenID, "", mode)
		if err != nil {
			h.log.Error("登记群失败", "group", ev.GroupOpenID, "err", err)
			return
		}
	} else if mode != "" && group.MessageMode != mode && (mode == "all" || group.MessageMode == "") {
		if err := h.store.SetMessageMode(ev.GroupOpenID, mode); err != nil {
			h.log.Warn("更新群消息模式失败", "group", ev.GroupOpenID, "err", err)
		} else {
			group.MessageMode = mode
		}
	}
	// 登记发言成员：官方成员列表需白名单权限，本地记录可作降级展示。
	if ev.Author.MemberOpenID != "" {
		_ = h.store.UpsertMember(store.MemberInfo{
			GroupID:      ev.GroupOpenID,
			MemberOpenID: ev.Author.MemberOpenID,
			Nickname:     displayName(ev),
			Role:         ev.Author.MemberRole,
			IsBot:        ev.Author.Bot,
		})
	}
	// 命令优先处理：#status 等管理命令不参与违规检测。
	if h.handleCommand(ev, group) {
		return
	}
	if !group.Enabled {
		return
	}

	settings, err := h.store.GetSettings()
	if err != nil {
		h.log.Warn("读取全局设置失败", "err", err)
	}
	replyWanted := h.shouldReply(ev, group)

	if group.ExemptAdmins && (ev.Author.MemberRole == "owner" || ev.Author.MemberRole == "admin") {
		if replyWanted {
			h.replyChat(ev, group, settings)
		}
		return
	}
	if isExempt(group.ExemptMembers, ev.Author.MemberOpenID) {
		if replyWanted {
			h.replyChat(ev, group, settings)
		}
		return
	}

	// 禁止视频：按群开关直接撤回视频消息，无需下载或截帧。
	if group.VideoCheck && ev.HasVideo() {
		h.handleViolation(ev, group, "video", "发送视频（本群已开启禁止视频）", "recall", "", 0)
		return
	}

	// 刷屏检测：窗口内消息数达到上限后自动禁言。
	if group.FloodCheck && h.checkFlood(ev, group) {
		return
	}

	// 群昵称检测：昵称为空时用 QQ 昵称，命中后按群处置方式处理。
	if group.NicknameCheck {
		h.checkNickname(ev, group, settings)
	}

	// 群开启 AI 检测后，全部内容优先交给模型；本地规则只在 AI 调用失败时兜底。
	if group.AICheck {
		h.moderateAI(ev, group, settings, replyWanted)
		return
	}
	if !h.moderateLocal(ev, group, settings, true, true) && replyWanted {
		h.replyChat(ev, group, settings)
	}
}

// moderateAI 优先用大模型完成文本与图片检测；调用失败的部分再用本地规则兜底。
// 异步执行并排队等待并发名额，避免突发消息被直接丢弃。
func (h *Handler) moderateAI(ev qq.GroupMessage, group store.GroupConfig, settings store.Settings, replyWanted bool) {
	if h.ai == nil || !h.ai.Enabled() {
		if !h.moderateLocal(ev, group, settings, true, true) && replyWanted {
			h.replyChat(ev, group, settings)
		}
		return
	}
	if settings.AIConcurrency > 0 {
		h.aiLim.SetLimit(settings.AIConcurrency)
	}
	queueWait := defaultAIQueueTimeout
	if settings.AIQueueTimeout > 0 {
		queueWait = time.Duration(settings.AIQueueTimeout) * time.Second
	}

	go func() {
		queueCtx, cancelQueue := context.WithTimeout(context.Background(), queueWait)
		defer cancelQueue()
		if !h.aiLim.Acquire(queueCtx) {
			h.log.Warn("AI 审核排队超时，改用本地规则", "group", ev.GroupOpenID)
			if !h.moderateLocal(ev, group, settings, true, true) && replyWanted {
				h.replyChat(ev, group, settings)
			}
			return
		}
		defer h.aiLim.Release()
		ctx, cancelRun := context.WithTimeout(context.Background(), 90*time.Second)
		defer cancelRun()

		text := strings.TrimSpace(ev.ModerationText())
		linkText := ev.LinkText()
		hasLinks := len(rules.DetectLinks(linkText)) > 0

		// 原文留档：消息文本 + 图片地址，仅在判定违规时保存。
		content := text
		if urls := ev.ImageURLs(); len(urls) > 0 {
			if content != "" {
				content += "\n"
			}
			content += "[图片] " + strings.Join(urls, " , ")
		}

		// 送审范围由该群已开启的检测项决定：
		// 关键词过滤 → 消息文本（含卡片文字）；禁止链接 → 额外附带卡片跳转地址。
		// 文本合并为一次请求，避免重复调用。
		var parts []string
		if text != "" && (group.KeywordCheck || (group.BlockLinks && hasLinks)) {
			parts = append(parts, text)
		}
		if group.BlockLinks && hasLinks {
			for _, link := range rules.DetectLinks(linkText) {
				if !strings.Contains(text, link) {
					parts = append(parts, link)
				}
			}
		}
		input := strings.Join(parts, "\n")

		textFailed := false
		if input != "" {
			verdict, trace, err := h.ai.Check(ctx, input)
			if err != nil {
				textFailed = true
				if !errors.Is(err, ai.ErrDisabled) {
					h.log.Warn("AI 文本判定失败，将回退本地规则", "group", ev.GroupOpenID, "err", err)
				}
			} else if verdict.IsAd {
				h.recordAIViolation(ev, group, "text", trace, verdict, input, content)
				h.recallAI(ev, group, settings, verdict, "AI")
				return
			}
		}

		imageFailed := false
		if group.ImageCheck && ev.HasImage() {
			if !h.ai.VisionEnabled() {
				imageFailed = true
			} else {
				urls := ev.ImageURLs()
				if len(urls) > 2 {
					urls = urls[:2]
				}
				for _, u := range urls {
					verdict, trace, err := h.ai.CheckImage(ctx, u)
					if err != nil {
						imageFailed = true
						if !errors.Is(err, ai.ErrDisabled) {
							h.log.Warn("AI 图片判定失败，将回退本地 OCR", "group", ev.GroupOpenID, "err", err)
						}
						break
					}
					if verdict.IsAd {
						h.recordAIViolation(ev, group, "image", trace, verdict, "图片："+u, content)
						h.recallAI(ev, group, settings, verdict, "AI 图片")
						return
					}
				}
			}
		}

		videoFailed := false
		if group.ImageCheck && ev.HasVideo() && h.videoFrames != nil {
			if !h.ai.VisionEnabled() {
				videoFailed = true
			} else if urls := ev.VideoURLs(); len(urls) > 0 {
				u := urls[0]
				frame, mime, err := h.videoFrames.FirstFrame(ctx, u)
				if err != nil {
					videoFailed = true
					h.log.Warn("视频截帧失败，将回退本地 OCR", "group", ev.GroupOpenID, "err", err)
				} else {
					verdict, trace, err := h.ai.CheckImageData(ctx, frame, mime)
					if err != nil {
						videoFailed = true
						if !errors.Is(err, ai.ErrDisabled) {
							h.log.Warn("AI 视频首帧判定失败，将回退本地 OCR", "group", ev.GroupOpenID, "err", err)
						}
					} else if verdict.IsAd {
						h.recordAIViolation(ev, group, "video", trace, verdict, "视频首帧："+u, content)
						h.recallAI(ev, group, settings, verdict, "AI 视频首帧")
						return
					}
				}
			}
		}

		if !textFailed && !imageFailed && !videoFailed {
			if replyWanted {
				h.replyChat(ev, group, settings)
			}
			return
		}
		if !h.moderateLocal(ev, group, settings, textFailed, imageFailed || videoFailed) && replyWanted {
			h.replyChat(ev, group, settings)
		}
	}()
}

// recallAI 按 AI 处置设置撤回，日志详情包含分类、置信度与原因。
func (h *Handler) recallAI(ev qq.GroupMessage, group store.GroupConfig, settings store.Settings, verdict ai.Verdict, label string) {
	detail := fmt.Sprintf("%s · %s（置信度 %.2f）%s", label, verdict.Category, verdict.Confidence, verdict.Reason)
	h.handleViolation(ev, group, "ai", strings.TrimSpace(detail),
		settings.AIAction, settings.AINotice, settings.AIMuteSeconds)
}

// recordAIViolation 记录一次 AI 判定违规的请求，保留请求体、模型返回与原文。
func (h *Handler) recordAIViolation(ev qq.GroupMessage, group store.GroupConfig, kind string, trace ai.Trace,
	verdict ai.Verdict, input, content string) {
	entry := store.AILog{
		Ts:         time.Now().Unix(),
		GroupID:    ev.GroupOpenID,
		GroupName:  group.Name,
		UserID:     ev.Author.MemberOpenID,
		Nickname:   displayName(ev),
		MsgID:      ev.ID,
		Kind:       kind,
		Model:      trace.Model,
		Endpoint:   trace.Endpoint,
		Status:     trace.Status,
		DurationMS: trace.Duration.Milliseconds(),
		Request:    trace.Request,
		Response:   trace.Response,
		IsAd:       true,
		Category:   verdict.Category,
		Confidence: verdict.Confidence,
		Reason:     verdict.Reason,
		Action:     "recall",
		OK:         true,
		Content:    truncateRunes(content, 4000),
		Message:    truncateRunes(input, 500),
	}
	if e := h.store.AddAILog(entry); e != nil {
		h.log.Error("写入 AI 违规日志失败", "err", e)
	}
}

// shouldReply 判断当前消息是否触发群聊助手。
func (h *Handler) shouldReply(ev qq.GroupMessage, group store.GroupConfig) bool {
	if !group.Enabled || h.ai == nil || !h.ai.Enabled() {
		return false
	}
	switch group.ReplyMode {
	case "all":
		return true
	case "mention":
		return ev.EventType == qq.EventGroupAtMessage || ev.MentionedBot()
	default:
		return false
	}
}

func chatInputText(ev qq.GroupMessage) string {
	text := chatMentionRe.ReplaceAllString(ev.ModerationText(), " ")
	return strings.TrimSpace(text)
}

// cleanChatReply 去掉代码块、链接等不适合直接发到群里的内容。
func cleanChatReply(text string) string {
	text = chatCodeBlockRe.ReplaceAllString(text, "")
	text = chatMdLinkRe.ReplaceAllString(text, "$1")
	text = chatURLRe.ReplaceAllString(text, "")
	for _, link := range rules.DetectLinks(text) {
		text = strings.ReplaceAll(text, link, "")
	}
	text = strings.ReplaceAll(text, "`", "")
	text = strings.TrimSpace(text)
	if len([]rune(text)) > 1200 {
		text = string([]rune(text)[:1200])
	}
	return text
}

func (h *Handler) allowChat(ev qq.GroupMessage, settings store.Settings) bool {
	cooldown := settings.AIChatCooldownSeconds
	if cooldown <= 0 {
		return true
	}
	key := ev.GroupOpenID + "|" + ev.Author.MemberOpenID
	now := time.Now()
	h.chatMu.Lock()
	defer h.chatMu.Unlock()
	if last, ok := h.chatLast[key]; ok && now.Sub(last) < time.Duration(cooldown)*time.Second {
		return false
	}
	h.chatLast[key] = now
	if len(h.chatLast) > 4096 {
		for k, at := range h.chatLast {
			if now.Sub(at) > 24*time.Hour {
				delete(h.chatLast, k)
			}
		}
	}
	return true
}

// replyChat 在后台生成并发送群聊回复，不阻塞消息处理。
// 模型没有工具权限，只能返回文本和图片提示词。
func (h *Handler) replyChat(ev qq.GroupMessage, group store.GroupConfig, settings store.Settings) {
	if h.ai == nil || !h.ai.Enabled() {
		return
	}
	input := chatInputText(ev)
	if input == "" {
		return
	}
	if !h.allowChat(ev, settings) {
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()

		result, _, err := h.ai.Chat(ctx, input)
		if err != nil {
			if !errors.Is(err, ai.ErrDisabled) {
				h.log.Warn("群聊助手生成回复失败", "group", ev.GroupOpenID, "err", err)
			}
			return
		}
		reply := cleanChatReply(result.Reply)
		imagePrompt := strings.TrimSpace(result.ImagePrompt)

		if imagePrompt != "" {
			if !h.ai.ImageEnabled() {
				if reply == "" {
					reply = "图片生成功能暂未开启。"
				}
				h.sendChatText(ctx, ev, reply)
				return
			}
			image, mime, _, err := h.ai.GenerateImage(ctx, imagePrompt)
			if err != nil {
				h.log.Warn("群聊助手生成图片失败", "group", ev.GroupOpenID, "err", err)
				if reply == "" {
					reply = "图片生成失败，请稍后再试。"
				}
				h.sendChatText(ctx, ev, reply)
				return
			}
			if reply != "" {
				h.sendChatText(ctx, ev, reply)
			}
			filename := "image.png"
			if strings.Contains(strings.ToLower(mime), "jpeg") {
				filename = "image.jpg"
			}
			if err := h.api.SendGroupImage(ctx, ev.GroupOpenID, image, filename, ev.ID, 2); err != nil {
				h.log.Warn("群聊助手发送图片失败", "group", ev.GroupOpenID, "err", err)
			}
			return
		}

		if reply != "" {
			h.sendChatText(ctx, ev, reply)
		}
	}()
}

func (h *Handler) sendChatText(ctx context.Context, ev qq.GroupMessage, text string) {
	if text == "" {
		return
	}
	if err := h.api.SendGroupMessage(ctx, ev.GroupOpenID, text, ev.ID); err != nil {
		h.log.Warn("群聊助手发送文本失败", "group", ev.GroupOpenID, "err", err)
	}
}

// moderateLocal 是本地检测流程：链接拦截、关键词、图片 OCR。
// checkText / checkImage 用于 AI 失败后的部分兜底。
func (h *Handler) moderateLocal(ev qq.GroupMessage, group store.GroupConfig, settings store.Settings, checkText, checkImage bool) bool {
	if checkText && group.BlockLinks {
		if links := rules.FindBlockedLinks(ev.LinkText(), settings.LinkWhitelist); len(links) > 0 {
			h.handleViolation(ev, group, "link", strings.Join(links, " , "), "recall", settings.LinkNotice, 0)
			return true
		}
	}

	text := ev.ModerationText()
	if checkText && text != "" && group.KeywordCheck {
		if rule, hit := h.engine.Match(text); hit {
			action := rule.Action
			if action == "" {
				action = "recall"
			}
			h.handleViolation(ev, group, "keyword", ruleDetail(rule), action, rule.Notice, rule.MuteSeconds)
			return true
		}
	}

	if checkImage && h.shouldCheckImageLocal(group, ev) {
		return h.checkImageLocal(ev, group, settings)
	}
	return false
}

// shouldCheckImageLocal 本地 OCR 的前置条件：逐群图片开关 + 消息带图/视频 + OCR 可用。
func (h *Handler) shouldCheckImageLocal(group store.GroupConfig, ev qq.GroupMessage) bool {
	if !group.ImageCheck || h.imageOCR == nil || !h.imageMod.Enabled {
		return false
	}
	return ev.HasImage() || (ev.HasVideo() && h.videoFrames != nil)
}

// checkImageLocal 用本地 OCR 识别图片文字，命中链接或关键词规则则按图片动作处置。
// 最多处理 2 张图片；视频只取首帧。
func (h *Handler) checkImageLocal(ev qq.GroupMessage, group store.GroupConfig, settings store.Settings) bool {
	urls := ev.ImageURLs()
	if len(urls) > 2 {
		urls = urls[:2]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	for _, u := range urls {
		data, err := h.imageOCR.Download(ctx, u)
		if err != nil {
			h.log.Warn("图片下载失败，已放行", "group", ev.GroupOpenID, "err", err)
			continue
		}
		if h.checkImageBytes(ctx, ev, group, settings, data, "image", "图片") {
			return true
		}
	}
	if !ev.HasVideo() || h.videoFrames == nil {
		return false
	}
	videos := ev.VideoURLs()
	if len(videos) == 0 {
		return false
	}
	frame, _, err := h.videoFrames.FirstFrame(ctx, videos[0])
	if err != nil {
		h.log.Warn("视频截帧失败，已放行", "group", ev.GroupOpenID, "err", err)
		return false
	}
	return h.checkImageBytes(ctx, ev, group, settings, frame, "video", "视频首帧")
}

// checkImageBytes 对图片或视频首帧做 OCR，命中时按给定 kind 记录日志。
func (h *Handler) checkImageBytes(ctx context.Context, ev qq.GroupMessage, group store.GroupConfig,
	settings store.Settings, data []byte, kind, label string) bool {
	text, err := h.imageOCR.Recognize(ctx, data)
	if err != nil {
		h.log.Warn(label+"识别失败，已放行", "group", ev.GroupOpenID, "err", err)
		return false
	}
	if strings.TrimSpace(text) == "" {
		return false
	}
	excerpt := truncateRunes(strings.Join(strings.Fields(text), " "), 100)
	if links := rules.FindBlockedLinks(text, settings.LinkWhitelist); len(links) > 0 {
		h.handleViolation(ev, group, kind, label+"含违规外链 "+strings.Join(links, " , ")+" · OCR：「"+excerpt+"」",
			h.imageMod.Action, h.imageMod.Notice, h.imageMod.MuteSeconds)
		return true
	}
	if rule, hit := h.engine.Match(text); hit {
		h.handleViolation(ev, group, kind, ruleDetail(rule)+" · "+label+" OCR：「"+excerpt+"」",
			h.imageMod.Action, h.imageMod.Notice, h.imageMod.MuteSeconds)
		return true
	}
	return false
}

func ruleDetail(rule store.Rule) string {
	if rule.Name == "" {
		return rule.Pattern
	}
	return rule.Name + " · " + rule.Pattern
}

func (h *Handler) handleViolation(ev qq.GroupMessage, group store.GroupConfig, kind, detail, action, notice string, muteSeconds int) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	var failures []string

	if action == "recall_mute" {
		seconds := muteSeconds
		if seconds <= 0 {
			seconds = 600
		}
		const maxMute = 30 * 24 * 3600
		if seconds > maxMute {
			seconds = maxMute
		}
		until := time.Now().Add(time.Duration(seconds) * time.Second)
		if err := h.api.SetMemberMute(ctx, ev.GroupOpenID, ev.Author.MemberOpenID, until); err != nil {
			h.log.Warn("禁言失败", "group", ev.GroupOpenID, "member", ev.Author.MemberOpenID, "err", err)
			failures = append(failures, "禁言失败："+err.Error())
		}
	}

	// 统计该成员在本群已发生的违规次数（含本次），用于判断是否触发累计处置。
	currentCount, escalate := h.violationCount(group, ev.Author.MemberOpenID)
	forceKick := group.KickLimit > 0 && currentCount >= int64(group.KickLimit)

	delErr := h.api.DeleteGroupMessage(ctx, ev.GroupOpenID, ev.ID)
	ok := delErr == nil
	if delErr != nil {
		failures = append(failures, "撤回失败："+delErr.Error())
	}

	entry := store.LogEntry{
		Ts:        time.Now().Unix(),
		GroupID:   ev.GroupOpenID,
		GroupName: group.Name,
		UserID:    ev.Author.MemberOpenID,
		Nickname:  displayName(ev),
		Kind:      kind,
		Detail:    detail,
		Message:   truncateRunes(ev.Summary(), 200),
		Action:    action,
		OK:        ok,
		Error:     strings.Join(failures, "；"),
	}
	if err := h.store.AddLog(entry); err != nil {
		h.log.Error("写入处理日志失败", "err", err)
	}

	if escalate || forceKick {
		h.applyEscalation(ctx, group, ev, currentCount, forceKick)
	}

	attrs := []any{"kind", kind, "group", ev.GroupOpenID, "member", ev.Author.MemberOpenID, "detail", detail, "ok", ok}
	if len(failures) > 0 {
		attrs = append(attrs, "errors", strings.Join(failures, "；"))
	}
	h.log.Info("处理违规消息", attrs...)
}

// violationCount 返回包含本次在内的窗口内违规次数，以及是否达到禁言/处置上限。
func (h *Handler) violationCount(group store.GroupConfig, memberOpenID string) (int64, bool) {
	if memberOpenID == "" || (group.ViolationLimit <= 0 && group.KickLimit <= 0) {
		return 0, false
	}
	since := int64(0)
	if group.ViolationWindowHours > 0 {
		since = time.Now().Add(-time.Duration(group.ViolationWindowHours) * time.Hour).Unix()
	}
	prior, err := h.store.CountMemberViolations(group.GroupID, memberOpenID, since)
	if err != nil {
		h.log.Warn("统计违规次数失败", "group", group.GroupID, "err", err)
		return 0, false
	}
	current := prior + 1
	escalate := group.ViolationLimit > 0 && current >= int64(group.ViolationLimit)
	return current, escalate
}

// applyEscalation 执行累计违规处置：禁言或移出群聊，并写入系统日志。
// forceKick 为 true 时无视群设置的动作，直接移出群聊（踢人阈值优先）。
func (h *Handler) applyEscalation(ctx context.Context, group store.GroupConfig, ev qq.GroupMessage, count int64, forceKick bool) {
	action := group.ViolationAction
	if action != "kick" {
		action = "mute"
	}
	if forceKick {
		action = "kick"
	}
	detail := ""
	var err error
	if action == "kick" {
		err = h.api.KickGroupMember(ctx, ev.GroupOpenID, ev.Author.MemberOpenID)
		detail = fmt.Sprintf("违规累计 %d 次，已移出群聊", count)
	} else {
		seconds := group.ViolationMuteSeconds
		if seconds <= 0 {
			seconds = 600
		}
		const maxMute = 30 * 24 * 3600
		if seconds > maxMute {
			seconds = maxMute
		}
		err = h.api.SetMemberMute(ctx, ev.GroupOpenID, ev.Author.MemberOpenID,
			time.Now().Add(time.Duration(seconds)*time.Second))
		detail = fmt.Sprintf("违规累计 %d 次，已禁言 %d 分钟", count, seconds/60)
	}
	if err != nil {
		h.log.Warn("累计违规处置失败", "group", ev.GroupOpenID, "member", ev.Author.MemberOpenID, "action", action, "err", err)
		detail += "（失败：" + err.Error() + "）"
	}
	if e := h.store.AddLog(store.LogEntry{
		Ts:        time.Now().Unix(),
		GroupID:   ev.GroupOpenID,
		GroupName: group.Name,
		UserID:    ev.Author.MemberOpenID,
		Nickname:  displayName(ev),
		Kind:      "system",
		Detail:    detail,
		Action:    "system",
		OK:        err == nil,
		Error:     errorString(err),
	}); e != nil {
		h.log.Error("写入处置日志失败", "err", e)
	}
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// validMentionID 限制 openid 字符集，避免拼接注入。
func validMentionID(id string) bool {
	if len(id) < 8 || len(id) > 64 {
		return false
	}
	for _, r := range id {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

func (h *Handler) HandleGroupAdded(ev qq.GroupAddRobot) {
	if ev.GroupOpenID == "" {
		return
	}
	if _, err := h.store.EnsureGroup(ev.GroupOpenID, "", ""); err != nil {
		h.log.Error("登记新群失败", "group", ev.GroupOpenID, "err", err)
		return
	}
	h.addSystemLog(ev.GroupOpenID, "机器人被添加到群聊，请尽快将其设为群管理员")
	h.log.Info("机器人加入群聊", "group", ev.GroupOpenID, "operator", ev.OpMemberOpenID)
}

func (h *Handler) HandleGroupRemoved(ev qq.GroupAddRobot) {
	if ev.GroupOpenID == "" {
		return
	}
	h.addSystemLog(ev.GroupOpenID, "机器人被移出群聊，已停止管理该群")
	h.log.Info("机器人退出群聊", "group", ev.GroupOpenID)
}

func (h *Handler) addSystemLog(groupOpenID, detail string) {
	name := ""
	if g, found, err := h.store.GetGroup(groupOpenID); err == nil && found {
		name = g.Name
	}
	if err := h.store.AddLog(store.LogEntry{
		Ts:        time.Now().Unix(),
		GroupID:   groupOpenID,
		GroupName: name,
		Kind:      "system",
		Detail:    detail,
		Action:    "system",
		OK:        true,
	}); err != nil {
		h.log.Error("写入系统日志失败", "err", err)
	}
}

// duplicate 过滤官方网关可能重复推送的同一条消息。
func (h *Handler) duplicate(id string) bool {
	now := time.Now()
	h.seenMu.Lock()
	defer h.seenMu.Unlock()

	if t, ok := h.seen[id]; ok && now.Sub(t) < 10*time.Minute {
		return true
	}
	if len(h.seen) > 4096 {
		for key, t := range h.seen {
			if now.Sub(t) > 10*time.Minute {
				delete(h.seen, key)
			}
		}
		if len(h.seen) > 8192 {
			h.seen = make(map[string]time.Time)
		}
	}
	h.seen[id] = now
	return false
}

func displayName(ev qq.GroupMessage) string {
	if ev.Author.MemberNickname != "" {
		return ev.Author.MemberNickname
	}
	return ev.Author.Username
}

func isExempt(ids []string, memberOpenID string) bool {
	for _, id := range ids {
		if strings.EqualFold(strings.TrimSpace(id), memberOpenID) {
			return true
		}
	}
	return false
}

func truncateRunes(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return fmt.Sprintf("%s…", string(runes[:limit]))
}
