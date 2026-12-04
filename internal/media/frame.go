// Package media 负责从视频中截取首帧，交给 AI 视觉或本地 OCR 做内容审核。
package media

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

// FrameExtractor 下载视频并用 ffmpeg 截取第一帧（JPEG）。
type FrameExtractor struct {
	ffmpeg   string
	timeout  time.Duration
	maxBytes int64
	http     *http.Client
}

// NewFrameExtractor 创建首帧提取器。ffmpeg 留空时使用 PATH 中的 ffmpeg。
func NewFrameExtractor(ffmpeg string, timeout time.Duration, maxMB int) *FrameExtractor {
	if strings.TrimSpace(ffmpeg) == "" {
		ffmpeg = "ffmpeg"
	}
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	if maxMB <= 0 {
		maxMB = 30
	}
	return &FrameExtractor{
		ffmpeg:   ffmpeg,
		timeout:  timeout,
		maxBytes: int64(maxMB) << 20,
		http:     &http.Client{Timeout: 20 * time.Second},
	}
}

// Available 报告 ffmpeg 是否可用。
func (e *FrameExtractor) Available(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, e.ffmpeg, "-version").Run() == nil
}

// FirstFrame 下载视频并返回首帧 JPEG 字节。
func (e *FrameExtractor) FirstFrame(ctx context.Context, videoURL string) ([]byte, string, error) {
	videoURL = strings.TrimSpace(videoURL)
	if videoURL == "" {
		return nil, "", fmt.Errorf("视频地址为空")
	}
	data, err := e.download(ctx, videoURL)
	if err != nil {
		return nil, "", err
	}

	// ffmpeg 对 stdin 中的 MP4 支持不稳定（moov 可能在文件末尾），先落临时文件。
	tmp, err := os.CreateTemp("", "groupguard-video-*")
	if err != nil {
		return nil, "", fmt.Errorf("创建视频临时文件失败：%w", err)
	}
	path := tmp.Name()
	defer os.Remove(path)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return nil, "", fmt.Errorf("写入视频临时文件失败：%w", err)
	}
	if err := tmp.Close(); err != nil {
		return nil, "", fmt.Errorf("关闭视频临时文件失败：%w", err)
	}

	cmdCtx, cancel := context.WithTimeout(ctx, e.timeout)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, e.ffmpeg,
		"-hide_banner", "-loglevel", "error", "-y",
		"-i", path,
		"-frames:v", "1",
		"-f", "image2pipe", "-vcodec", "mjpeg", "pipe:1",
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if cmdCtx.Err() == context.DeadlineExceeded {
			return nil, "", fmt.Errorf("视频截帧超时")
		}
		msg := strings.TrimSpace(stderr.String())
		if i := strings.IndexByte(msg, '\n'); i >= 0 {
			msg = msg[:i]
		}
		if msg != "" {
			return nil, "", fmt.Errorf("视频截帧失败：%s", msg)
		}
		return nil, "", fmt.Errorf("视频截帧失败：%w", err)
	}
	if stdout.Len() == 0 {
		return nil, "", fmt.Errorf("视频没有可用的画面")
	}
	return stdout.Bytes(), "image/jpeg", nil
}

func (e *FrameExtractor) download(ctx context.Context, videoURL string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, videoURL, nil)
	if err != nil {
		return nil, fmt.Errorf("构造视频请求失败：%w", err)
	}
	resp, err := e.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("下载视频失败：%w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("下载视频失败：HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, e.maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取视频失败：%w", err)
	}
	if int64(len(data)) > e.maxBytes {
		return nil, fmt.Errorf("视频超过 %dMB 上限", e.maxBytes>>20)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("视频内容为空")
	}
	return data, nil
}
