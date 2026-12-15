package bot

import (
	"context"
	"strings"
	"time"

	"groupguard/internal/qq"
	"groupguard/internal/store"
)

// HandleMemberAdded 处理群成员加入事件：按群配置发送 @ 欢迎文字和可选图片。
func (h *Handler) HandleMemberAdded(ev qq.GroupMemberAdd) {
	if ev.GroupOpenID == "" || ev.MemberOpenID == "" {
		return
	}
	h.log.Info("收到群成员加入事件", "group", ev.GroupOpenID, "member", ev.MemberOpenID)
	welcome, found, err := h.store.GetWelcome(ev.GroupOpenID)
	if err != nil {
		h.log.Warn("读取新人欢迎配置失败", "group", ev.GroupOpenID, "err", err)
		return
	}
	if !found || !welcome.Enabled {
		return
	}
	if !h.allowWelcome(ev) {
		return
	}
	go h.sendWelcome(ev, welcome)
}

// allowWelcome 过滤网关重复推送的同一成员入群事件。
func (h *Handler) allowWelcome(ev qq.GroupMemberAdd) bool {
	key := ev.GroupOpenID + "|" + ev.MemberOpenID
	now := time.Now()
	h.welcomeMu.Lock()
	defer h.welcomeMu.Unlock()
	if last, ok := h.welcomeSeen[key]; ok && now.Sub(last) < time.Hour {
		return false
	}
	h.welcomeSeen[key] = now
	if len(h.welcomeSeen) > 4096 {
		for k, at := range h.welcomeSeen {
			if now.Sub(at) > 24*time.Hour {
				delete(h.welcomeSeen, k)
			}
		}
	}
	return true
}

func (h *Handler) sendWelcome(ev qq.GroupMemberAdd, welcome store.WelcomeConfig) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	text := strings.TrimSpace(welcome.Text)
	mention := `<qqbot-at-user id="` + ev.MemberOpenID + `" />`
	// 文字留空时只 @ 对方，不补默认语；有图片时就是 @ + 图片。
	markdown := mention
	if text != "" {
		markdown = mention + " " + text
	}
	var failures []string

	if err := h.api.SendGroupMarkdown(ctx, ev.GroupOpenID, markdown, ""); err != nil {
		if text == "" {
			h.log.Warn("新人欢迎 @ 发送失败", "group", ev.GroupOpenID, "err", err)
			failures = append(failures, "@发送失败："+err.Error())
		} else {
			h.log.Warn("新人欢迎文字发送失败，尝试纯文本", "group", ev.GroupOpenID, "err", err)
			plain := strings.TrimSpace(stripAngleTags(markdown))
			if plain == "" {
				plain = text
			}
			if err2 := h.api.SendGroupMessage(ctx, ev.GroupOpenID, plain, ""); err2 != nil {
				failures = append(failures, "文字发送失败："+err.Error()+" / "+err2.Error())
			}
		}
	}

	if welcome.ImageMime != "" {
		_, filename, data, found, err := h.store.GetWelcomeImage(ev.GroupOpenID)
		switch {
		case err != nil:
			failures = append(failures, "读取欢迎图片失败："+err.Error())
		case !found || len(data) == 0:
			failures = append(failures, "欢迎图片不存在")
		default:
			if strings.TrimSpace(filename) == "" {
				filename = "welcome.png"
			}
			if err := h.api.SendGroupImage(ctx, ev.GroupOpenID, data, filename, "", 0); err != nil {
				h.log.Warn("新人欢迎图片发送失败", "group", ev.GroupOpenID, "err", err)
				failures = append(failures, "图片发送失败："+err.Error())
			}
		}
	}

	detail := "发送新人入群欢迎"
	if len(failures) > 0 {
		detail += "（" + strings.Join(failures, "；") + "）"
	}
	h.addSystemLog(ev.GroupOpenID, detail)
}
