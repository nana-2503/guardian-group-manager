package qq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
)

// Run 连接官方网关并在断线后自动重连。调用前应先注册事件回调。
// 未配置凭据时会等待扫码绑定完成，配置变更后自动用新凭据重连。
func (c *Client) Run(ctx context.Context) {
	for i := 0; i < 8; i++ {
		go c.worker(ctx)
	}

	var session string
	var seq int64
	backoff := time.Second
	warnedUnconfigured := false
	for {
		if ctx.Err() != nil {
			return
		}
		_, _, gen, ok := c.credentials()
		if !ok {
			c.setStatus(func(st *Status) {
				st.Connected = false
				st.LastError = "未配置 AppID/AppSecret，请扫码绑定或在 config.yaml 中填写后重启"
			})
			if !warnedUnconfigured {
				c.log.Warn("未配置 QQ 机器人 AppID/AppSecret，等待扫码绑定")
				warnedUnconfigured = true
			}
			select {
			case <-ctx.Done():
				return
			case <-c.credentialChanged():
				backoff = time.Second
			}
			continue
		}
		warnedUnconfigured = false

		watch := c.credentialChanged()
		ready, err := c.runOnce(ctx, &session, &seq, watch)
		if ctx.Err() != nil {
			return
		}
		if _, _, currentGen, _ := c.credentials(); currentGen != gen {
			session = ""
			seq = 0
			backoff = time.Second
			c.setStatus(func(st *Status) {
				st.Connected = false
				st.LastError = ""
			})
			continue
		}

		c.setStatus(func(st *Status) { st.Connected = false })
		if err != nil {
			msg := err.Error()
			// 群成员事件权限不足时，退回只订阅群消息，保证机器人仍能上线。
			if !c.memberIntentOff.Load() && strings.Contains(msg, "intents") {
				c.memberIntentOff.Store(true)
				c.log.Warn("群成员事件权限不足，已关闭入群欢迎事件订阅；请在 QQ 开放平台开通群成员事件权限后重启")
				c.setStatus(func(st *Status) { st.LastError = msg })
				session = ""
				seq = 0
				backoff = time.Second
				continue
			}
			c.setStatus(func(st *Status) { st.LastError = msg })
			c.log.Warn("网关连接中断", "err", msg, "retry_in", backoff)
		}
		if ready {
			backoff = time.Second
		}

		watch = c.credentialChanged()
		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		case <-watch:
			session = ""
			seq = 0
			backoff = time.Second
			c.setStatus(func(st *Status) { st.LastError = "" })
			continue
		}
		if backoff < 60*time.Second {
			backoff *= 2
		}
	}
}

func (c *Client) worker(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case job := <-c.jobs:
			func() {
				defer func() {
					if r := recover(); r != nil {
						c.log.Error("事件处理发生 panic", "panic", r)
					}
				}()
				job()
			}()
		}
	}
}

func (c *Client) dispatch(fn func()) {
	select {
	case c.jobs <- fn:
	default:
		c.log.Warn("事件处理队列已满，丢弃事件")
	}
}

func (c *Client) runOnce(ctx context.Context, session *string, seq *int64, watch <-chan struct{}) (bool, error) {
	gwURL, err := c.GatewayURL(ctx)
	if err != nil {
		return false, fmt.Errorf("获取网关地址失败：%w", err)
	}

	dialer := *websocket.DefaultDialer
	dialer.HandshakeTimeout = 15 * time.Second
	conn, _, err := dialer.DialContext(ctx, gwURL, nil)
	if err != nil {
		return false, fmt.Errorf("连接网关失败：%w", err)
	}
	defer conn.Close()
	conn.SetReadLimit(1 << 20)

	var writeMu sync.Mutex
	send := func(v any) error {
		writeMu.Lock()
		defer writeMu.Unlock()
		return conn.WriteJSON(v)
	}

	conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	_, helloRaw, err := conn.ReadMessage()
	if err != nil {
		return false, fmt.Errorf("读取网关握手失败：%w", err)
	}
	conn.SetReadDeadline(time.Time{})

	var hello Envelope
	if err := json.Unmarshal(helloRaw, &hello); err != nil {
		return false, fmt.Errorf("解析网关握手失败：%w", err)
	}
	if hello.Op != 10 {
		return false, fmt.Errorf("网关握手异常：op=%d", hello.Op)
	}
	var helloData struct {
		HeartbeatInterval int `json:"heartbeat_interval"`
	}
	if err := json.Unmarshal(hello.D, &helloData); err != nil || helloData.HeartbeatInterval <= 0 {
		helloData.HeartbeatInterval = 45000
	}
	interval := time.Duration(helloData.HeartbeatInterval) * time.Millisecond

	token, err := c.accessToken(ctx)
	if err != nil {
		return false, err
	}

	resumeSent := *session != ""
	ready := false
	defer func() {
		if resumeSent && !ready {
			// 恢复失败时下一次改用全新鉴权，避免反复使用失效会话。
			*session = ""
		}
	}()

	if resumeSent {
		err = send(map[string]any{
			"op": 6,
			"d": map[string]any{
				"token":      "QQBot " + token,
				"session_id": *session,
				"seq":        atomic.LoadInt64(seq),
			},
		})
	} else {
		err = send(map[string]any{
			"op": 2,
			"d": map[string]any{
				"token":   "QQBot " + token,
				"intents": c.gatewayIntents(),
				"shard":   []int{0, 1},
				"properties": map[string]string{
					"$os":      runtime.GOOS,
					"$browser": "GroupGuard",
					"$device":  "GroupGuard",
				},
			},
		})
	}
	if err != nil {
		return false, fmt.Errorf("发送网关鉴权失败：%w", err)
	}

	done := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-done:
				return
			case <-ticker.C:
				var d any
				if s := atomic.LoadInt64(seq); s > 0 {
					d = s
				}
				if err := send(map[string]any{"op": 1, "d": d}); err != nil {
					return
				}
			}
		}
	}()
	defer func() {
		close(done)
		wg.Wait()
	}()

	stop := make(chan struct{})
	defer close(stop)
	go func() {
		select {
		case <-ctx.Done():
			conn.Close()
		case <-watch:
			conn.Close()
		case <-stop:
		}
	}()

	readTimeout := interval*2 + 30*time.Second
	for {
		if ctx.Err() != nil {
			return ready, ctx.Err()
		}
		conn.SetReadDeadline(time.Now().Add(readTimeout))
		_, raw, err := conn.ReadMessage()
		if err != nil {
			return ready, formatGatewayError(err)
		}

		var env Envelope
		if err := json.Unmarshal(raw, &env); err != nil {
			c.log.Warn("忽略无法解析的网关消息", "err", err)
			continue
		}
		if env.S != 0 {
			atomic.StoreInt64(seq, env.S)
		}

		switch env.Op {
		case 0:
			c.handleDispatch(env, &ready, session)
		case 7:
			return ready, errors.New("服务端要求重连")
		case 9:
			*session = ""
			atomic.StoreInt64(seq, 0)
			return ready, errors.New("会话失效，需要重新鉴权")
		}
	}
}

func (c *Client) handleDispatch(env Envelope, ready *bool, session *string) {
	switch env.T {
	case "READY":
		var d Ready
		if err := json.Unmarshal(env.D, &d); err != nil {
			c.log.Warn("解析 READY 失败", "err", err)
			return
		}
		*session = d.SessionID
		*ready = true
		c.setStatus(func(st *Status) {
			st.Connected = true
			st.BotID = d.User.ID
			st.Username = d.User.Username
			st.LastError = ""
		})
		c.log.Info("机器人已连接", "bot", d.User.Username, "bot_id", d.User.ID)
	case "RESUMED":
		*ready = true
		c.setStatus(func(st *Status) {
			st.Connected = true
			st.LastError = ""
		})
		c.log.Info("机器人网关已恢复")
	case EventGroupMessage, EventGroupAtMessage:
		var msg GroupMessage
		if err := json.Unmarshal(env.D, &msg); err != nil {
			c.log.Warn("解析群消息事件失败", "type", env.T, "err", err)
			return
		}
		msg.EventType = env.T
		c.dispatch(func() {
			if c.onMessage != nil {
				c.onMessage(msg)
			}
		})
	case EventGroupMemberAdd:
		var d GroupMemberAdd
		if err := json.Unmarshal(env.D, &d); err != nil {
			c.log.Warn("解析群成员加入事件失败", "err", err)
			return
		}
		c.dispatch(func() {
			if c.onMemberAdded != nil {
				c.onMemberAdded(d)
			}
		})
	case "GROUP_ADD_ROBOT":
		var d GroupAddRobot
		if err := json.Unmarshal(env.D, &d); err != nil {
			c.log.Warn("解析入群事件失败", "err", err)
			return
		}
		c.dispatch(func() {
			if c.onGroupAdded != nil {
				c.onGroupAdded(d)
			}
		})
	case "GROUP_DEL_ROBOT":
		var d GroupAddRobot
		if err := json.Unmarshal(env.D, &d); err != nil {
			c.log.Warn("解析退群事件失败", "err", err)
			return
		}
		c.dispatch(func() {
			if c.onGroupRemoved != nil {
				c.onGroupRemoved(d)
			}
		})
	}
}

func formatGatewayError(err error) error {
	var closeErr *websocket.CloseError
	if errors.As(err, &closeErr) {
		hint := gatewayCloseHint(closeErr.Code)
		if hint == "" {
			hint = closeErr.Text
		}
		if hint == "" {
			hint = "连接被关闭"
		}
		return fmt.Errorf("%s（关闭码 %d）", hint, closeErr.Code)
	}
	return err
}

func gatewayCloseHint(code int) string {
	switch code {
	case 4004:
		return "AccessToken 无效，请检查 AppID/AppSecret"
	case 4013:
		return "intents 无权限：请在开放平台开通群消息事件权限"
	case 4014:
		return "intents 权限不足"
	case 4914:
		return "机器人已下架或未上线"
	case 4915:
		return "机器人已被封禁"
	case 4916:
		return "机器人已过期"
	}
	return ""
}
