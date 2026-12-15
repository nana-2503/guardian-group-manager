package bot

import (
	"context"
	"fmt"
	"strings"
	"time"

	"groupguard/internal/qq"
	"groupguard/internal/statusimage"
	"groupguard/internal/store"
	"groupguard/internal/sysinfo"
)

// statusCommand 是查看运行状态的命令。
const statusCommand = "#status"

// handleCommand 处理管理命令；返回 true 表示该消息已被命令消费。
func (h *Handler) handleCommand(ev qq.GroupMessage, group store.GroupConfig) bool {
	cmd := commandName(ev.Content)
	if cmd != statusCommand {
		return false
	}

	if !canUseCommand(group, ev) {
		go h.replyText(ev, "仅本群管理员可使用该命令")
		return true
	}

	go h.replyStatus(ev, group)
	return true
}

// commandName 解析命令：支持“#status”以及“@机器人 #status”两种写法。
func commandName(content string) string {
	s := stripAngleTags(content)
	fields := strings.Fields(s)
	if len(fields) == 0 {
		return ""
	}
	if strings.EqualFold(fields[0], statusCommand) {
		return statusCommand
	}
	if len(fields) > 1 && (strings.HasPrefix(fields[0], "@") || strings.HasPrefix(fields[0], "＠")) &&
		strings.EqualFold(fields[1], statusCommand) {
		return statusCommand
	}
	return ""
}

// stripAngleTags 去掉 <@!xxx>、<qqbot-at-user .../> 这类标记。
func stripAngleTags(s string) string {
	var b strings.Builder
	depth := 0
	for _, r := range s {
		switch r {
		case '<':
			depth++
		case '>':
			if depth > 0 {
				depth--
			}
		default:
			if depth == 0 {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}

// canUseCommand 判断成员是否有权使用管理命令。
func canUseCommand(group store.GroupConfig, ev qq.GroupMessage) bool {
	member := strings.TrimSpace(ev.Author.MemberOpenID)
	if member == "" {
		return false
	}
	if group.CommandAllowGroupAdmins &&
		(ev.Author.MemberRole == "owner" || ev.Author.MemberRole == "admin") {
		return true
	}
	for _, id := range group.CommandAdmins {
		if strings.EqualFold(strings.TrimSpace(id), member) {
			return true
		}
	}
	return false
}

// replyText 发送纯文本提醒。
func (h *Handler) replyText(ev qq.GroupMessage, text string) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	msg := text
	if id := strings.TrimSpace(ev.Author.MemberOpenID); validMentionID(id) {
		msg = `<qqbot-at-user id="` + id + `" /> ` + text
	}
	if err := h.sendMentionNotice(ctx, ev, msg); err != nil {
		h.log.Warn("发送命令提示失败", "group", ev.GroupOpenID, "err", err)
	}
}

// sendMentionNotice 发送带 @ 的提示。
// QQ 群只有 Markdown 消息会渲染 <qqbot-at-user />，纯文本会原样显示标签，
// 因此含 @ 标签时优先走 Markdown，失败后去掉标签用纯文本兜底。
func (h *Handler) sendMentionNotice(ctx context.Context, ev qq.GroupMessage, message string) error {
	if strings.Contains(message, "<qqbot-at-user") {
		if err := h.api.SendGroupMarkdown(ctx, ev.GroupOpenID, message, ev.ID); err == nil {
			return nil
		} else {
			h.log.Warn("Markdown 提醒发送失败，改用纯文本", "group", ev.GroupOpenID, "err", err)
		}
		message = strings.TrimSpace(stripAngleTags(message))
	}
	return h.api.SendGroupMessage(ctx, ev.GroupOpenID, message, ev.ID)
}

// replyStatus 汇总机器人、本群与服务器状态并回复 Markdown。
func (h *Handler) replyStatus(ev qq.GroupMessage, group store.GroupConfig) {
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	now := time.Now()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).Unix()
	stats, err := h.store.GroupStats(group.GroupID, dayStart)
	if err != nil {
		h.log.Warn("读取群统计失败", "group", group.GroupID, "err", err)
	}
	info := sysinfo.Collect(ctx)

	image, imageErr := statusimage.Render(statusimage.Data{
		Now:       now,
		StartedAt: h.startedAt,
		GroupName: group.Name,
		GroupID:   group.GroupID,
		Stats:     stats,
		Info:      info,
	})
	if imageErr == nil {
		if err := h.api.SendGroupImage(ctx, ev.GroupOpenID, image, "status.png", ev.ID, 1); err == nil {
			return
		} else {
			h.log.Warn("状态图片发送失败，改用 Markdown", "group", ev.GroupOpenID, "err", err)
		}
	} else {
		h.log.Warn("状态图片生成失败，改用 Markdown", "group", ev.GroupOpenID, "err", imageErr)
	}

	markdown := buildStatusMarkdown(h.startedAt, now, group, stats, info)
	if err := h.api.SendGroupMarkdown(ctx, ev.GroupOpenID, markdown, ev.ID); err != nil {
		h.log.Warn("Markdown 状态发送失败，改用纯文本", "group", ev.GroupOpenID, "err", err)
		plain := buildStatusPlain(h.startedAt, now, group, stats, info)
		if err2 := h.api.SendGroupMessage(ctx, ev.GroupOpenID, plain, ev.ID); err2 != nil {
			h.log.Warn("状态回复失败", "group", ev.GroupOpenID, "err", err2)
		}
	}
}

func buildStatusMarkdown(startedAt, now time.Time, group store.GroupConfig, stats store.GroupStats, info sysinfo.Info) string {
	name := group.Name
	if strings.TrimSpace(name) == "" {
		name = group.GroupID
	}
	var b strings.Builder
	writeLine := func(line string) {
		if line == "" {
			b.WriteString(">\n")
			return
		}
		b.WriteString("> ")
		b.WriteString(line)
		b.WriteString("\n")
	}

	cpuModel := info.CPUModel
	if cpuModel == "" {
		cpuModel = "未知型号"
	}

	writeLine("**守护者群管运行状态**")
	writeLine("")
	writeLine("**机器人**")
	writeLine(fmt.Sprintf("- 运行时长：**%s**", humanDuration(now.Sub(startedAt))))
	writeLine(fmt.Sprintf("- 当前群：%s", name))
	writeLine(fmt.Sprintf("- 数据时间：%s", now.Format("2006-01-02 15:04:05")))
	writeLine("")
	writeLine("**本群检测**")
	writeLine(fmt.Sprintf("- 检测总数：**%d** 条", stats.Total))
	writeLine(fmt.Sprintf("- 撤回成功：**%d** 条", stats.Recalls))
	writeLine(fmt.Sprintf("- 今日检测：**%d** 条", stats.Today))
	writeLine(fmt.Sprintf("- 分类统计：关键词 %d · 链接 %d · 图片 %d · AI %d · 昵称 %d",
		stats.Keyword, stats.Link, stats.Image, stats.AI, stats.Nickname))
	writeLine("")
	writeLine("**服务器**")
	writeLine(fmt.Sprintf("- CPU：%s", truncateRunes(cpuModel, 48)))
	writeLine(fmt.Sprintf("- 使用率：**%.1f%%** · 负载 %.2f / %.2f / %.2f",
		info.CPUPercent, info.Load1, info.Load5, info.Load15))
	if info.MemTotal > 0 {
		used := info.MemTotal - info.MemAvailable
		writeLine(fmt.Sprintf("- 内存：%s / %s（**%.1f%%**）",
			humanBytes(used), humanBytes(info.MemTotal), percent(used, info.MemTotal)))
	}
	if info.ProcessRSS > 0 {
		writeLine(fmt.Sprintf("- 进程内存：%s", humanBytes(info.ProcessRSS)))
	}
	if info.DiskTotal > 0 {
		writeLine(fmt.Sprintf("- 磁盘：%s / %s（**%.1f%%**）",
			humanBytes(info.DiskUsed), humanBytes(info.DiskTotal), percent(info.DiskUsed, info.DiskTotal)))
	}
	writeLine(fmt.Sprintf("- 系统运行：%s", humanDuration(info.Uptime)))
	return truncateRunes(b.String(), 3500)
}

func buildStatusPlain(startedAt, now time.Time, group store.GroupConfig, stats store.GroupStats, info sysinfo.Info) string {
	name := group.Name
	if strings.TrimSpace(name) == "" {
		name = group.GroupID
	}
	var b strings.Builder
	b.WriteString("【守护者群管运行状态】")
	b.WriteString(now.Format("01-02 15:04"))
	b.WriteString("\n")
	fmt.Fprintf(&b, "运行时长 %s ｜ 群 %s\n", humanDuration(now.Sub(startedAt)), name)
	fmt.Fprintf(&b, "检测 %d ｜ 撤回 %d ｜ 今日 %d\n", stats.Total, stats.Recalls, stats.Today)
	fmt.Fprintf(&b, "分类：关键词 %d / 链接 %d / 图片 %d / AI %d / 昵称 %d\n",
		stats.Keyword, stats.Link, stats.Image, stats.AI, stats.Nickname)
	plainCPU := info.CPUModel
	if plainCPU == "" {
		plainCPU = "未知型号"
	}
	fmt.Fprintf(&b, "CPU %s ｜ 使用率 %.1f%% ｜ 负载 %.2f / %.2f / %.2f\n",
		truncateRunes(plainCPU, 48), info.CPUPercent, info.Load1, info.Load5, info.Load15)
	if info.MemTotal > 0 {
		used := info.MemTotal - info.MemAvailable
		line := fmt.Sprintf("内存 %s / %s（%.1f%%）", humanBytes(used), humanBytes(info.MemTotal), percent(used, info.MemTotal))
		if info.ProcessRSS > 0 {
			line += fmt.Sprintf("｜ 进程 %s", humanBytes(info.ProcessRSS))
		}
		b.WriteString(line + "\n")
	}
	if info.DiskTotal > 0 {
		fmt.Fprintf(&b, "磁盘 %s / %s（%.1f%%）\n", humanBytes(info.DiskUsed), humanBytes(info.DiskTotal), percent(info.DiskUsed, info.DiskTotal))
	}
	fmt.Fprintf(&b, "系统运行 %s", humanDuration(info.Uptime))
	return truncateRunes(b.String(), 1500)
}

func humanDuration(d time.Duration) string {
	if d <= 0 {
		return "未知"
	}
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	minutes := int(d.Minutes()) % 60
	var parts []string
	if days > 0 {
		parts = append(parts, fmt.Sprintf("%d 天", days))
	}
	if hours > 0 || days > 0 {
		parts = append(parts, fmt.Sprintf("%d 小时", hours))
	}
	parts = append(parts, fmt.Sprintf("%d 分钟", minutes))
	return strings.Join(parts, " ")
}

func humanBytes(n uint64) string {
	const unit = 1024.0
	value := float64(n)
	units := []string{"B", "KB", "MB", "GB", "TB", "PB"}
	i := 0
	for value >= unit && i < len(units)-1 {
		value /= unit
		i++
	}
	if i == 0 {
		return fmt.Sprintf("%d %s", n, units[i])
	}
	return fmt.Sprintf("%.1f %s", value, units[i])
}

func percent(part, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return float64(part) / float64(total) * 100
}
