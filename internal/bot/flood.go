package bot

import (
	"context"
	"fmt"
	"time"

	"groupguard/internal/qq"
	"groupguard/internal/store"
)

// checkFlood 按群配置统计成员在窗口内的消息数，达到上限后禁言。
// 统计在内存中完成，触发后清空该成员的计数，避免连续重复禁言。
func (h *Handler) checkFlood(ev qq.GroupMessage, group store.GroupConfig) bool {
	if !group.FloodCheck || ev.Author.MemberOpenID == "" {
		return false
	}
	window := time.Duration(group.FloodWindowSeconds) * time.Second
	maxMessages := group.FloodMaxMessages
	if window <= 0 || maxMessages < 2 {
		return false
	}

	now := time.Now()
	key := group.GroupID + "|" + ev.Author.MemberOpenID
	cutoff := now.Add(-window)

	h.floodMu.Lock()
	list := h.flood[key]
	i := 0
	for i < len(list) && list[i].Before(cutoff) {
		i++
	}
	list = append(list[i:], now)
	if len(list) < maxMessages {
		h.flood[key] = list
		h.pruneFloodLocked(now)
		h.floodMu.Unlock()
		return false
	}
	delete(h.flood, key)
	count := len(list)
	h.floodMu.Unlock()

	go h.muteForFlood(ev, group, count, now)
	return true
}

// pruneFloodLocked 清理长期没有消息的成员记录；调用方需持有锁。
func (h *Handler) pruneFloodLocked(now time.Time) {
	if len(h.flood) <= 4096 {
		return
	}
	for key, list := range h.flood {
		if len(list) == 0 || list[len(list)-1].Before(now.Add(-24*time.Hour)) {
			delete(h.flood, key)
		}
	}
}

// muteForFlood 执行刷屏禁言并写入日志。
func (h *Handler) muteForFlood(ev qq.GroupMessage, group store.GroupConfig, count int, now time.Time) {
	minutes := group.FloodMuteMinutes
	if minutes <= 0 {
		minutes = 10
	}
	if minutes > 30*24*60 {
		minutes = 30 * 24 * 60
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	err := h.api.SetMemberMute(ctx, ev.GroupOpenID, ev.Author.MemberOpenID,
		now.Add(time.Duration(minutes)*time.Minute))

	entry := store.LogEntry{
		Ts:        time.Now().Unix(),
		GroupID:   ev.GroupOpenID,
		GroupName: group.Name,
		UserID:    ev.Author.MemberOpenID,
		Nickname:  displayName(ev),
		Kind:      "flood",
		Detail:    fmt.Sprintf("%d 秒内发送 %d 条消息，已禁言 %d 分钟", group.FloodWindowSeconds, count, minutes),
		Message:   truncateRunes(ev.Summary(), 200),
		Action:    "mute",
		OK:        err == nil,
	}
	if err != nil {
		entry.Error = err.Error()
		h.log.Warn("刷屏禁言失败", "group", ev.GroupOpenID, "member", ev.Author.MemberOpenID, "err", err)
	}
	if e := h.store.AddLog(entry); e != nil {
		h.log.Error("写入刷屏日志失败", "err", e)
	}
}
