package statusimage

import (
	"bytes"
	"image/png"
	"testing"
	"time"

	"groupguard/internal/store"
	"groupguard/internal/sysinfo"
)

func TestRender(t *testing.T) {
	data := Data{
		Now:       time.Date(2026, 12, 9, 13, 29, 4, 0, time.Local),
		StartedAt: time.Date(2026, 12, 8, 10, 0, 0, 0, time.Local),
		GroupName: "AI Agent & AIGC学习交流群",
		GroupID:   "GROUP_OPENID",
		Stats: store.GroupStats{
			Total: 1234, Recalls: 987, Today: 56,
			Keyword: 700, Link: 120, Image: 220, AI: 150, Nickname: 44,
		},
		Info: sysinfo.Info{
			CPUModel: "Test CPU", CPUCores: 8, CPUPercent: 43.6,
			Load1: 0.45, Load5: 0.48, Load15: 0.26,
			MemTotal: 16 << 30, MemAvailable: 8 << 30,
			MemFree: 2 << 30, MemCached: 6 << 30,
			ProcessRSS: 64 << 20,
			DiskTotal:  176 << 30, DiskUsed: 36 << 30,
			Uptime: 18 * 24 * time.Hour,
		},
	}

	out, err := Render(data)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	if !bytes.HasPrefix(out, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatal("output is not a PNG")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("decode config: %v", err)
	}
	if cfg.Width != canvasWidth || cfg.Height != canvasHeight {
		t.Errorf("size = %dx%d, want %dx%d", cfg.Width, cfg.Height, canvasWidth, canvasHeight)
	}
	if len(out) < 10_000 {
		t.Errorf("png too small: %d bytes", len(out))
	}
}

func TestRenderEmptyInfo(t *testing.T) {
	out, err := Render(Data{Now: time.Now()})
	if err != nil {
		t.Fatalf("render empty: %v", err)
	}
	if len(out) == 0 {
		t.Fatal("empty render returned no data")
	}
}
