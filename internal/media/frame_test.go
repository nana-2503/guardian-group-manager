package media

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestFirstFrame(t *testing.T) {
	e := NewFrameExtractor("ffmpeg", 10*time.Second, 5)
	if !e.Available(context.Background()) {
		t.Skip("ffmpeg not available")
	}

	dir := t.TempDir()
	video := filepath.Join(dir, "clip.mp4")
	cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-y",
		"-f", "lavfi", "-i", "color=c=orange:s=64x64:d=1",
		"-frames:v", "1", "-pix_fmt", "yuv420p", video)
	if err := cmd.Run(); err != nil {
		t.Fatalf("generate video: %v", err)
	}
	data, err := os.ReadFile(video)
	if err != nil {
		t.Fatalf("read video: %v", err)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp4")
		w.Write(data)
	}))
	defer srv.Close()

	frame, mime, err := e.FirstFrame(context.Background(), srv.URL+"/clip.mp4")
	if err != nil {
		t.Fatalf("FirstFrame: %v", err)
	}
	if mime != "image/jpeg" {
		t.Errorf("mime = %q", mime)
	}
	if len(frame) < 2 || frame[0] != 0xff || frame[1] != 0xd8 {
		t.Errorf("frame is not JPEG: %x", frame[:min(4, len(frame))])
	}
}

func TestFirstFrameRejectsEmptyURL(t *testing.T) {
	e := NewFrameExtractor("ffmpeg", time.Second, 1)
	if _, _, err := e.FirstFrame(context.Background(), " "); err == nil {
		t.Fatal("empty url should fail")
	}
}
