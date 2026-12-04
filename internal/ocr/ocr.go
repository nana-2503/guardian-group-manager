package ocr

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"time"
)

// Recognizer 用本地 Tesseract 命令行识别图片文字。
// Tesseract 不存在或识别失败时返回错误，调用方应放行（fail-open），只记日志。
type Recognizer struct {
	tesseract string
	languages string
	timeout   time.Duration
	maxBytes  int64
	http      *http.Client
}

func New(tesseract, languages string, timeout time.Duration, maxMB int) *Recognizer {
	if strings.TrimSpace(tesseract) == "" {
		tesseract = "tesseract"
	}
	if strings.TrimSpace(languages) == "" {
		languages = "chi_sim+eng"
	}
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	if maxMB <= 0 {
		maxMB = 5
	}
	return &Recognizer{
		tesseract: tesseract,
		languages: languages,
		timeout:   timeout,
		maxBytes:  int64(maxMB) << 20,
		http:      &http.Client{Timeout: 15 * time.Second},
	}
}

// Available 报告 Tesseract 是否可用。
func (r *Recognizer) Available(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, r.tesseract, "--version").Run() == nil
}

// Download 下载图片，限制最大体积，避免大文件拖慢处理。
func (r *Recognizer) Download(ctx context.Context, imageURL string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		return nil, fmt.Errorf("构造图片请求失败: %w", err)
	}
	resp, err := r.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("下载图片失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("下载图片失败: HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, r.maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取图片失败: %w", err)
	}
	if int64(len(data)) > r.maxBytes {
		return nil, fmt.Errorf("图片超过 %dMB 上限", r.maxBytes>>20)
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("图片内容为空")
	}
	return data, nil
}

// Recognize 对图片字节做 OCR，返回识别出的文字（可能为空字符串）。
func (r *Recognizer) Recognize(ctx context.Context, image []byte) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.tesseract, "stdin", "stdout", "-l", r.languages)
	cmd.Stdin = bytes.NewReader(image)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("OCR 识别超时")
		}
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return "", fmt.Errorf("OCR 识别失败: %s", firstLine(msg))
		}
		return "", fmt.Errorf("OCR 识别失败: %w", err)
	}
	return strings.TrimSpace(stdout.String()), nil
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}
