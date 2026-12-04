package qq

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMentionedBot(t *testing.T) {
	var msg GroupMessage
	raw := `{"content":"<@BOT> 你好","mentions":[{"id":"BOT","is_you":true,"scope":"single"}]}`
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !msg.MentionedBot() {
		t.Error("message should mention bot")
	}

	var normal GroupMessage
	if err := json.Unmarshal([]byte(`{"content":"你好","mentions":[{"id":"OTHER"}]}`), &normal); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if normal.MentionedBot() {
		t.Error("normal message should not mention bot")
	}
}

func TestARKCardTextAndPreview(t *testing.T) {
	msg := GroupMessage{
		ARKData: &ARKData{
			Prompt:  "空间相册",
			ArkName: "空间相册",
			Fields: map[string]any{
				"title":    "在，卧，室",
				"desc":     "分享一个相册",
				"jump_url": "https://h5.qzone.qq.com/mqzone/detail?id=1",
				"preview":  "https://cdn.example.com/p.jpg",
			},
		},
	}
	text := msg.ModerationText()
	for _, want := range []string{"空间相册", "在，卧，室", "分享一个相册"} {
		if !strings.Contains(text, want) {
			t.Errorf("moderation text missing %q: %q", want, text)
		}
	}
	urls := msg.ImageURLs()
	if len(urls) != 1 || urls[0] != "https://cdn.example.com/p.jpg" {
		t.Errorf("image urls = %v", urls)
	}
	if !msg.HasImage() {
		t.Error("card preview should count as image")
	}
	// 链接检测仍然覆盖卡片跳转地址。
	if linkText := msg.LinkText(); !strings.Contains(linkText, "h5.qzone.qq.com") {
		t.Errorf("link text missing jump url: %q", linkText)
	}
}

func TestARKContactCardText(t *testing.T) {
	msg := GroupMessage{
		ARKData: &ARKData{
			Prompt: "好友名片",
			Fields: map[string]any{
				"title":    "好友名片",
				"desc":     "群名片: AI中转站注册送额度",
				"nickname": "加微信 abc888",
				"jump_url": "https://h5.qzone.qq.com/card?id=1",
				"avatar":   "https://cdn.example.com/avatar.jpg",
				"appid":    float64(12345),
			},
		},
	}
	text := msg.ModerationText()
	for _, want := range []string{"好友名片", "AI中转站注册送额度", "加微信 abc888"} {
		if !strings.Contains(text, want) {
			t.Errorf("moderation text missing %q: %q", want, text)
		}
	}
	if strings.Contains(text, "http://") || strings.Contains(text, "https://") {
		t.Errorf("moderation text should not contain urls: %q", text)
	}
	if strings.Contains(text, "12345") {
		t.Errorf("non-string fields should be ignored: %q", text)
	}
}

func TestImageURLs(t *testing.T) {
	msg := GroupMessage{
		Attachments: []Attachment{
			{URL: "https://cdn.example/a.png", ContentType: "image/png"},
			{URL: "https://cdn.example/a.png", ContentType: "image/png"},
			{URL: "https://cdn.example/v.wav", VoiceWavURL: "https://cdn.example/v.wav"},
			{URL: "https://cdn.example/clip.mp4", ContentType: "video/mp4"},
			{URL: "https://cdn.example/clip2", Filename: "clip2.MOV"},
		},
		Elements: []MsgElement{
			{Attachments: []Attachment{{URL: "https://cdn.example/b.jpg"}}},
		},
	}
	if !msg.HasImage() {
		t.Fatal("expected HasImage")
	}
	urls := msg.ImageURLs()
	if len(urls) != 2 {
		t.Fatalf("urls = %v, want 2", urls)
	}
	if !msg.HasVideo() {
		t.Fatal("expected HasVideo")
	}
	videos := msg.VideoURLs()
	if len(videos) != 2 || videos[0] != "https://cdn.example/clip.mp4" || videos[1] != "https://cdn.example/clip2" {
		t.Fatalf("videos = %v", videos)
	}

	voice := GroupMessage{
		Attachments: []Attachment{{URL: "https://cdn.example/v.mp3", ContentType: "audio/mpeg"}},
	}
	if voice.HasImage() {
		t.Fatal("voice should not count as image")
	}
	if voice.HasVideo() {
		t.Fatal("voice should not count as video")
	}
	var empty GroupMessage
	if empty.HasImage() {
		t.Fatal("empty message should not have image")
	}
	if empty.HasVideo() {
		t.Fatal("empty message should not have video")
	}
}
