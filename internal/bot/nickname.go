package bot

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"groupguard/internal/ai"
	"groupguard/internal/qq"
	"groupguard/internal/rules"
	"groupguard/internal/store"
)

const nicknameCheckTTL = 12 * time.Hour

type nicknameState struct {
	name string
	at   time.Time
}

// checkNickname 检测发言人的群昵称（为空时用 QQ 昵称）是否含广告。
// 同一昵称在 TTL 内只检测一次，避免每条消息重复调用。
func (h *Handler) checkNickname(ev qq.GroupMessage, group store.GroupConfig, settings store.Settings) {
	if !group.NicknameCheck {
		return
	}
	name := strings.TrimSpace(ev.Author.MemberNickname)
	if name == "" {
		name = strings.TrimSpace(ev.Author.Username)
	}
	if name == "" || ev.Author.MemberOpenID == "" {
		return
	}

	key := group.GroupID + "|" + ev.Author.MemberOpenID
	now := time.Now()
	h.nickMu.Lock()
	if st, ok := h.nickChecked[key]; ok && st.name == name && now.Sub(st.at) < nicknameCheckTTL {
		h.nickMu.Unlock()
		return
	}
	h.nickChecked[key] = nicknameState{name: name, at: now}
	if len(h.nickChecked) > 8192 {
		for k, st := range h.nickChecked {
			if now.Sub(st.at) > nicknameCheckTTL {
				delete(h.nickChecked, k)
			}
		}
	}
	h.nickMu.Unlock()

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		detail, hit := h.nicknameHit(ctx, ev, group, settings, name)
		if !hit {
			return
		}
		h.applyNicknameAction(ctx, ev, group, detail, name)
	}()
}

// nicknameHit 按群开关判断昵称是否为广告：链接 → AI → 本地关键词（AI 失败时兜底）。
func (h *Handler) nicknameHit(ctx context.Context, ev qq.GroupMessage, group store.GroupConfig,
	settings store.Settings, name string) (string, bool) {
	if group.BlockLinks {
		if links := rules.FindBlockedLinks(name, settings.LinkWhitelist); len(links) > 0 {
			return "昵称含违规链接 " + strings.Join(links, " , "), true
		}
	}

	if group.AICheck && h.ai != nil && h.ai.Enabled() {
		input := "群昵称：" + name
		verdict, trace, err := h.ai.Check(ctx, input)
		if err == nil {
			if verdict.IsAd {
				h.recordAIViolation(ev, group, "text", trace, verdict, input, name)
				return fmt.Sprintf("AI %s（置信度 %.2f）%s", verdict.Category, verdict.Confidence, verdict.Reason), true
			}
			return "", false
		}
		if !errors.Is(err, ai.ErrDisabled) {
			h.log.Warn("AI 昵称判定失败，将回退本地规则", "group", ev.GroupOpenID, "err", err)
		}
	}

	if group.KeywordCheck {
		if rule, hit := h.engine.Match(name); hit {
			return ruleDetail(rule), true
		}
	}
	return "", false
}

// applyNicknameAction 按群的违规处置方式禁言或移出，并写入日志。
func (h *Handler) applyNicknameAction(ctx context.Context, ev qq.GroupMessage, group store.GroupConfig, detail, name string) {
	action := group.ViolationAction
	if action != "kick" {
		action = "mute"
	}
	var err error
	if action == "kick" {
		err = h.api.KickGroupMemberAndBlacklist(ctx, ev.GroupOpenID, ev.Author.MemberOpenID)
	} else {
		seconds := group.ViolationMuteSeconds
		if seconds <= 0 {
			seconds = 600
		}
		if seconds > 30*24*3600 {
			seconds = 30 * 24 * 3600
		}
		err = h.api.SetMemberMute(ctx, ev.GroupOpenID, ev.Author.MemberOpenID, time.Now().Add(time.Duration(seconds)*time.Second))
	}
	// 昵称本身就是广告展示位：把触发消息一并撤回，避免广告昵称继续展示在群里。
	var failures []string
	if err != nil {
		failures = append(failures, err.Error())
		h.log.Warn("群昵称处置失败", "group", ev.GroupOpenID, "member", ev.Author.MemberOpenID, "action", action, "err", err)
	}
	if delErr := h.api.DeleteGroupMessage(ctx, ev.GroupOpenID, ev.ID); delErr != nil {
		failures = append(failures, "撤回失败："+delErr.Error())
		h.log.Warn("群昵称触发消息撤回失败", "group", ev.GroupOpenID, "member", ev.Author.MemberOpenID, "err", delErr)
	}
	entry := store.LogEntry{
		Ts:        time.Now().Unix(),
		GroupID:   ev.GroupOpenID,
		GroupName: group.Name,
		UserID:    ev.Author.MemberOpenID,
		Nickname:  displayName(ev),
		Kind:      "nickname",
		Detail:    "群昵称含广告：" + detail,
		Message:   truncateRunes(name, 200),
		Action:    action,
		OK:        len(failures) == 0,
		Error:     strings.Join(failures, "；"),
	}
	if e := h.store.AddLog(entry); e != nil {
		h.log.Error("写入群昵称日志失败", "err", e)
	}
}
