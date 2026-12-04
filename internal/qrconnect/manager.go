package qrconnect

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	StateIdle    = "idle"
	StateWaiting = "waiting"
	StateSuccess = "success"
	StateError   = "error"
)

// Status 描述一次扫码绑定会话。URL 不出现在 JSON 中，由 Web 层转成二维码图片。
type Status struct {
	State string `json:"state"`
	URL   string `json:"-"`
	Error string `json:"error,omitempty"`
	AppID string `json:"app_id,omitempty"`
}

// Manager 管理扫码绑定 QQ 机器人的辅助 Node.js 子进程。
type Manager struct {
	log        *slog.Logger
	nodePath   string
	scriptPath string

	mu        sync.Mutex
	session   uint64
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	first     chan struct{}
	status    Status
	onSuccess func(appID, appSecret string) error
}

func New(nodePath, scriptPath string, log *slog.Logger) *Manager {
	if log == nil {
		log = slog.Default()
	}
	return &Manager{log: log, nodePath: nodePath, scriptPath: scriptPath}
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

// Start 启动一次扫码会话，返回首个二维码或错误状态。
// onSuccess 在扫码成功后调用，用于保存凭据；其返回错误会显示在状态里。
func (m *Manager) Start(onSuccess func(appID, appSecret string) error) (Status, error) {
	node, err := findNode(m.nodePath)
	if err != nil {
		return m.failStart(err), err
	}
	script, err := resolveScript(m.scriptPath)
	if err != nil {
		return m.failStart(err), err
	}
	if err := checkDependencies(script); err != nil {
		return m.failStart(err), err
	}

	m.mu.Lock()
	m.stopLocked()
	m.session++
	id := m.session
	first := make(chan struct{})
	m.first = first
	m.status = Status{State: StateWaiting}
	m.onSuccess = onSuccess

	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, node, script)
	cmd.Dir = filepath.Dir(script)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		m.status = Status{State: StateError, Error: "启动扫码组件失败：" + err.Error()}
		m.first = nil
		m.mu.Unlock()
		return m.status, err
	}
	stderr := &tailBuffer{max: 4096}
	cmd.Stderr = stderr
	stdin, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		m.status = Status{State: StateError, Error: "启动扫码组件失败：" + err.Error()}
		m.first = nil
		m.mu.Unlock()
		return m.status, err
	}
	if err := cmd.Start(); err != nil {
		cancel()
		m.status = Status{State: StateError, Error: "启动扫码组件失败：" + err.Error()}
		m.first = nil
		m.mu.Unlock()
		return m.status, fmt.Errorf("启动扫码组件失败：%w", err)
	}
	m.cmd = cmd
	m.stdin = stdin
	m.mu.Unlock()

	go m.consume(id, cmd, stdout, stderr, cancel)

	timer := time.NewTimer(20 * time.Second)
	defer timer.Stop()
	select {
	case <-first:
	case <-timer.C:
		m.mu.Lock()
		if m.session == id && m.status.State == StateWaiting && m.status.URL == "" {
			m.stopLocked()
			m.status.State = StateError
			m.status.Error = "扫码组件启动超时，请检查 Node.js 与网络后重试"
			m.signalFirstLocked()
		}
		m.mu.Unlock()
	}
	return m.Status(), nil
}

func (m *Manager) Cancel() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopLocked()
	m.session++
	m.status = Status{State: StateIdle}
	m.onSuccess = nil
	m.first = nil
}

func (m *Manager) stopLocked() {
	if m.stdin != nil {
		_ = m.stdin.Close()
		m.stdin = nil
	}
	if m.cmd != nil && m.cmd.Process != nil {
		_ = m.cmd.Process.Kill()
	}
	m.cmd = nil
	if m.first != nil {
		close(m.first)
		m.first = nil
	}
}

func (m *Manager) signalFirstLocked() {
	if m.first != nil {
		close(m.first)
		m.first = nil
	}
}

func (m *Manager) failStart(err error) Status {
	status := Status{State: StateError, Error: err.Error()}
	m.mu.Lock()
	m.status = status
	m.mu.Unlock()
	return status
}

func (m *Manager) setError(id uint64, msg string) {
	m.mu.Lock()
	if m.session == id {
		m.status = Status{State: StateError, Error: msg}
		m.signalFirstLocked()
	}
	m.mu.Unlock()
}

type connectorEvent struct {
	Event     string `json:"event"`
	URL       string `json:"url"`
	AppID     string `json:"app_id"`
	AppSecret string `json:"app_secret"`
	Message   string `json:"message"`
}

func (m *Manager) consume(id uint64, cmd *exec.Cmd, stdout io.Reader, stderr *tailBuffer, cancel context.CancelFunc) {
	defer cancel()

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64<<10), 1<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		if !m.handleEvent(id, line) {
			break
		}
	}
	waitErr := cmd.Wait()
	m.finish(id, waitErr, stderr)
}

func (m *Manager) handleEvent(id uint64, line string) bool {
	var ev connectorEvent
	if err := json.Unmarshal([]byte(line), &ev); err != nil {
		m.log.Debug("忽略扫码组件输出", "line", line)
		return true
	}

	m.mu.Lock()
	if m.session != id {
		m.mu.Unlock()
		return false
	}
	var callback func(string, string) error
	var appID, appSecret string
	keep := true

	switch ev.Event {
	case "qr":
		if ev.URL != "" {
			m.status.URL = ev.URL
			m.status.State = StateWaiting
			m.status.Error = ""
			m.signalFirstLocked()
		}
	case "expired":
		m.status.URL = ""
	case "success":
		callback = m.onSuccess
		m.onSuccess = nil
		appID = strings.TrimSpace(ev.AppID)
		appSecret = strings.TrimSpace(ev.AppSecret)
		if appID == "" || appSecret == "" {
			m.status = Status{State: StateError, Error: "扫码组件未返回有效的 AppID/AppSecret"}
		} else {
			m.status = Status{State: StateSuccess, AppID: appID}
		}
		m.signalFirstLocked()
		keep = false
	case "error":
		msg := strings.TrimSpace(ev.Message)
		if msg == "" {
			msg = "扫码绑定失败"
		}
		m.status = Status{State: StateError, Error: msg}
		m.onSuccess = nil
		m.signalFirstLocked()
		keep = false
	}
	m.mu.Unlock()

	if callback != nil && appID != "" && appSecret != "" {
		if err := callback(appID, appSecret); err != nil {
			m.setError(id, "保存机器人凭据失败："+err.Error())
		}
	}
	return keep
}

func (m *Manager) finish(id uint64, waitErr error, stderr *tailBuffer) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.session != id {
		return
	}
	m.cmd = nil
	m.stdin = nil
	m.onSuccess = nil
	if m.status.State == StateWaiting || m.status.State == StateIdle {
		m.status.State = StateError
		m.status.URL = ""
		if m.status.Error == "" {
			m.status.Error = processError(stderr, waitErr)
		}
		m.signalFirstLocked()
	}
}

func processError(stderr *tailBuffer, waitErr error) string {
	if text := strings.TrimSpace(stderr.String()); text != "" {
		line := text
		if i := strings.IndexAny(line, "\r\n"); i >= 0 {
			line = line[:i]
		}
		line = strings.TrimSpace(line)
		if len([]rune(line)) > 300 {
			line = string([]rune(line)[:300])
		}
		return "扫码组件异常：" + line
	}
	if waitErr != nil {
		return "扫码组件已退出：" + waitErr.Error()
	}
	return "扫码组件已退出"
}

func findNode(configured string) (string, error) {
	explicit := strings.TrimSpace(configured)
	if explicit == "" {
		explicit = strings.TrimSpace(os.Getenv("GROUPGUARD_NODE"))
	}
	if explicit != "" {
		if p, err := exec.LookPath(explicit); err == nil {
			return absPath(p), nil
		}
		if p, err := filepath.Abs(explicit); err == nil {
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}
		return "", fmt.Errorf("配置的 Node.js 路径不可用：%s", explicit)
	}

	candidates := []string{"node"}
	if runtime.GOOS == "windows" {
		if pf := os.Getenv("ProgramFiles"); pf != "" {
			candidates = append(candidates, filepath.Join(pf, "nodejs", "node.exe"))
		}
		if pf := os.Getenv("ProgramFiles(x86)"); pf != "" {
			candidates = append(candidates, filepath.Join(pf, "nodejs", "node.exe"))
		}
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			candidates = append(candidates, filepath.Join(local, "Programs", "nodejs", "node.exe"))
		}
	}
	for _, candidate := range candidates {
		if p, err := exec.LookPath(candidate); err == nil {
			return absPath(p), nil
		}
		if p, err := filepath.Abs(candidate); err == nil {
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}
	}
	return "", errors.New("未找到 Node.js（需要 18 或更高版本）：请安装 Node.js 后重启，或在 config.yaml 的 qr_bind.node_path 填写 node 可执行文件路径")
}

func absPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return p
}

func resolveScript(path string) (string, error) {
	if path == "" {
		return "", errors.New("未配置扫码绑定脚本 qr_bind.script_path")
	}
	if filepath.IsAbs(path) {
		if _, err := os.Stat(path); err != nil {
			return "", fmt.Errorf("扫码绑定脚本不存在：%s", path)
		}
		return path, nil
	}
	tried := make([]string, 0, 2)
	if abs, err := filepath.Abs(path); err == nil {
		tried = append(tried, abs)
		if _, err := os.Stat(abs); err == nil {
			return abs, nil
		}
	}
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), path)
		tried = append(tried, candidate)
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("扫码绑定脚本不存在（已尝试 %s）", strings.Join(tried, "、"))
}

func checkDependencies(script string) error {
	pkg := filepath.Join(filepath.Dir(script), "node_modules", "@tencent-connect", "qqbot-connector", "package.json")
	if _, err := os.Stat(pkg); err != nil {
		return fmt.Errorf("未安装扫码组件：请先在 %s 目录执行 npm install（需要 Node.js 18+）", filepath.Dir(script))
	}
	return nil
}

type tailBuffer struct {
	mu  sync.Mutex
	buf []byte
	max int
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if t.max > 0 && len(t.buf) > t.max {
		t.buf = t.buf[len(t.buf)-t.max:]
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}
