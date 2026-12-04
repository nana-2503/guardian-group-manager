package ai

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestCheckParsesVerdict(t *testing.T) {
	var gotAuth, gotModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/chat/completions" {
			t.Errorf("path = %q", r.URL.Path)
		}
		gotAuth = r.Header.Get("Authorization")
		var body struct {
			Model     string `json:"model"`
			MaxTokens int    `json:"max_tokens"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel = body.Model
		if body.MaxTokens < 1000 {
			t.Errorf("max_tokens = %d, want room for reasoning output", body.MaxTokens)
		}
		io.WriteString(w, "{\"choices\":[{\"message\":{\"content\":\"```json\\n{\\\"is_ad\\\": true, \\\"category\\\": \\\"广告\\\", \\\"confidence\\\": 0.92, \\\"reason\\\": \\\"招揽加微信\\\"}\\n```\"}}]}")
	}))
	defer srv.Close()

	m := NewManager(nil)
	m.Update(Config{Enabled: true, BaseURL: srv.URL, APIKey: "sk-test", Model: "deepseek-chat", Timeout: 5 * time.Second})
	v, _, err := m.Check(context.Background(), "扫码加微信 abc888")
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if !v.IsAd || v.Category != "广告" || v.Reason != "招揽加微信" {
		t.Errorf("verdict = %+v", v)
	}
	if gotAuth != "Bearer sk-test" || gotModel != "deepseek-chat" {
		t.Errorf("auth = %q model = %q", gotAuth, gotModel)
	}
}

func TestCheckMinConfidence(t *testing.T) {
	confidence := 0.85
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"is_ad\":true,\"category\":\"广告\",\"confidence\":`+
			strconv.FormatFloat(confidence, 'f', 2, 64)+`,\"reason\":\"测试\"}"}}]}`)
	}))
	defer srv.Close()

	m := NewManager(nil)
	m.Update(Config{
		Enabled: true, BaseURL: srv.URL, APIKey: "sk", Model: "deepseek-chat",
		Timeout: 5 * time.Second, MinLength: 1, MinConfidence: 0.9,
	})

	v, _, err := m.Check(context.Background(), "测试消息")
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if v.IsAd {
		t.Errorf("confidence 0.85 should not be recalled: %+v", v)
	}

	confidence = 0.9
	v, _, err = m.Check(context.Background(), "测试消息")
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if !v.IsAd {
		t.Errorf("confidence 0.90 should be recalled: %+v", v)
	}

	confidence = 0.95
	m.Update(Config{
		Enabled: true, BaseURL: srv.URL, APIKey: "sk", Model: "deepseek-chat",
		Timeout: 5 * time.Second, MinLength: 1, MinConfidence: 0,
	})
	v, _, err = m.Check(context.Background(), "测试消息")
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	if !v.IsAd {
		t.Errorf("threshold 0 should recall anything: %+v", v)
	}
}

func TestChatAndImage(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/chat/completions":
			io.WriteString(w, `{"choices":[{"message":{"content":"{\"reply\":\"你好\",\"image_prompt\":\"\"}"}}]}`)
		case "/images/generations":
			b64 := base64.StdEncoding.EncodeToString([]byte("fake-image"))
			io.WriteString(w, `{"data":[{"b64_json":"`+b64+`"}]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	m := NewManager(nil)
	m.Update(Config{
		Enabled: true, BaseURL: srv.URL, APIKey: "sk", Model: "chat-model",
		Timeout: 5 * time.Second, MinLength: 1,
		ImageModel: "image-model", ImageSize: "1024x1024", ImageTimeout: 5 * time.Second,
		ChatDailyLimit: 10, ChatMaxReplyChars: 500, ChatMaxInputChars: 500,
	})

	result, _, err := m.Chat(context.Background(), "你好")
	if err != nil {
		t.Fatalf("chat: %v", err)
	}
	if result.Reply != "你好" || result.ImagePrompt != "" {
		t.Errorf("chat result = %+v", result)
	}

	data, _, _, err := m.GenerateImage(context.Background(), "一只猫")
	if err != nil {
		t.Fatalf("image: %v", err)
	}
	if string(data) != "fake-image" {
		t.Errorf("image data = %q", data)
	}
}

func TestChatDisabledAndImageDisabled(t *testing.T) {
	m := NewManager(nil)
	m.Update(Config{Enabled: false, APIKey: "sk", Model: "chat"})
	if _, _, err := m.Chat(context.Background(), "你好"); err != ErrDisabled {
		t.Errorf("chat disabled err = %v", err)
	}
	if _, _, _, err := m.GenerateImage(context.Background(), "猫"); err != ErrDisabled {
		t.Errorf("image disabled err = %v", err)
	}
}

func TestCheckDisabledAndShortText(t *testing.T) {
	m := NewManager(nil)
	m.Update(Config{Enabled: false, APIKey: "sk"})
	if _, _, err := m.Check(context.Background(), "扫码加微信"); err != ErrDisabled {
		t.Errorf("disabled err = %v", err)
	}

	m.Update(Config{Enabled: true, APIKey: "sk", MinLength: 10})
	if _, _, err := m.Check(context.Background(), "短"); err != ErrDisabled {
		t.Errorf("short text err = %v", err)
	}
}

func TestCheckDailyLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "{\"choices\":[{\"message\":{\"content\":\"{\\\"is_ad\\\":false}\"}}]}")
	}))
	defer srv.Close()

	m := NewManager(nil)
	m.Update(Config{Enabled: true, BaseURL: srv.URL, APIKey: "sk", DailyLimit: 2, MinLength: 1})
	for i := 0; i < 2; i++ {
		if _, _, err := m.Check(context.Background(), "正常消息"); err != nil {
			t.Fatalf("check %d: %v", i, err)
		}
	}
	if _, _, err := m.Check(context.Background(), "正常消息"); err == nil {
		t.Fatal("third call should exceed daily limit")
	}
	if used, limit := m.Usage(); used != 2 || limit != 2 {
		t.Errorf("usage = %d/%d", used, limit)
	}
}

func TestCheckAPIError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, `{"error":{"message":"Authentication Fails"}}`)
	}))
	defer srv.Close()

	m := NewManager(nil)
	m.Update(Config{Enabled: true, BaseURL: srv.URL, APIKey: "bad", MinLength: 1})
	_, _, err := m.Check(context.Background(), "扫码加微信")
	if err == nil || !strings.Contains(err.Error(), "Authentication Fails") {
		t.Fatalf("err = %v", err)
	}
}

func TestCheckImageUsesVisionModel(t *testing.T) {
	var gotModel string
	var gotContent []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model    string           `json:"model"`
			Messages []map[string]any `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel = body.Model
		if len(body.Messages) > 1 {
			if parts, ok := body.Messages[1]["content"].([]any); ok {
				for _, p := range parts {
					if m, ok := p.(map[string]any); ok {
						gotContent = append(gotContent, m)
					}
				}
			}
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"is_ad\":true,\"category\":\"广告\",\"confidence\":0.88,\"reason\":\"图中含二维码引流\"}"}}]}`)
	}))
	defer srv.Close()

	img := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("\x89PNG\r\n\x1a\n" + strings.Repeat("x", 64)))
	}))
	defer img.Close()

	m := NewManager(nil)
	m.Update(Config{
		Enabled: true, BaseURL: srv.URL, APIKey: "sk", MinLength: 1,
		VisionEnabled: true, VisionModel: "deepseek-flash", VisionDetail: "low", MaxImageMB: 2,
	})
	if !m.VisionEnabled() {
		t.Fatal("vision should be enabled")
	}
	v, _, err := m.CheckImage(context.Background(), img.URL)
	if err != nil {
		t.Fatalf("check image: %v", err)
	}
	if !v.IsAd || v.Reason != "图中含二维码引流" {
		t.Errorf("verdict = %+v", v)
	}
	if gotModel != "deepseek-flash" {
		t.Errorf("model = %q", gotModel)
	}
	var hasImage bool
	for _, part := range gotContent {
		if part["type"] == "image_url" {
			hasImage = true
			url, _ := part["image_url"].(map[string]any)
			if s, _ := url["url"].(string); !strings.HasPrefix(s, "data:image/png;base64,") {
				t.Errorf("image url = %q", s)
			}
			if detail, _ := url["detail"].(string); detail != "low" {
				t.Errorf("detail = %q", detail)
			}
		}
	}
	if !hasImage {
		t.Errorf("content blocks missing image_url: %+v", gotContent)
	}
}

func TestCheckImageDisabled(t *testing.T) {
	m := NewManager(nil)
	m.Update(Config{Enabled: true, APIKey: "sk", VisionEnabled: false})
	if _, _, err := m.CheckImage(context.Background(), "https://example.com/a.png"); err != ErrDisabled {
		t.Errorf("err = %v", err)
	}
}

func TestPromptsIncludeDisgustContent(t *testing.T) {
	var prompts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Messages []map[string]any `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if len(body.Messages) > 0 {
			if s, ok := body.Messages[0]["content"].(string); ok {
				prompts = append(prompts, s)
			}
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"is_ad\":false,\"category\":\"正常\"}"}}]}`)
	}))
	defer srv.Close()

	img := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("\x89PNG\r\n\x1a\n" + strings.Repeat("x", 64)))
	}))
	defer img.Close()

	m := NewManager(nil)
	m.Update(Config{
		Enabled: true, BaseURL: srv.URL, APIKey: "sk", MinLength: 1,
		VisionEnabled: true, VisionModel: "deepseek-flash", VisionDetail: "low",
	})
	if _, _, err := m.Check(context.Background(), "今天发个粑粑图片"); err != nil {
		t.Fatalf("check text: %v", err)
	}
	if _, _, err := m.CheckImage(context.Background(), img.URL); err != nil {
		t.Fatalf("check image: %v", err)
	}
	if len(prompts) != 2 {
		t.Fatalf("prompts = %d, want 2", len(prompts))
	}
	for i, p := range prompts {
		if !strings.Contains(p, "粪便") || !strings.Contains(p, "恶心") {
			t.Errorf("prompt %d missing disgust rules: %s", i, p)
		}
	}
}

func TestCustomHeadersAndModels(t *testing.T) {
	var gotSession, gotUA, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/openai/v1/chat/completions":
			gotSession = r.Header.Get("x-opencode-session")
			gotUA = r.Header.Get("User-Agent")
			io.WriteString(w, `{"choices":[{"message":{"content":"{\"is_ad\":false}"}}]}`)
		case "/v1/models":
			gotPath = r.URL.Path
			gotSession = r.Header.Get("x-opencode-session")
			io.WriteString(w, `{"data":[{"id":"deepseek-v4.1-flash"},{"id":"kimi-k3"}]}`)
		default:
			t.Errorf("unexpected path = %q", r.URL.Path)
		}
	}))
	defer srv.Close()

	m := NewManager(nil)
	m.Update(Config{
		Enabled: true, BaseURL: srv.URL + "/openai/v1", APIKey: "oc_sk_test",
		Model: "deepseek-v4.1-flash", MinLength: 1,
		Headers: map[string]string{
			"x-opencode-session": "ses_groupguard",
			"User-Agent":         "GroupGuard/1.0",
		},
	})
	if _, _, err := m.Check(context.Background(), "正常讨论"); err != nil {
		t.Fatalf("check: %v", err)
	}
	if gotSession != "ses_groupguard" || gotUA != "GroupGuard/1.0" {
		t.Errorf("session = %q ua = %q", gotSession, gotUA)
	}

	models, err := m.ListModels(context.Background())
	if err != nil {
		t.Fatalf("models: %v", err)
	}
	if gotPath != "/v1/models" {
		t.Errorf("models path = %q", gotPath)
	}
	if len(models) != 2 || models[0] != "deepseek-v4.1-flash" {
		t.Errorf("models = %v", models)
	}
}

func TestModelsEndpoint(t *testing.T) {
	cases := map[string]string{
		"https://api.deepseek.com":                   "https://api.deepseek.com/models",
		"https://api.deepseek.com/chat/completions":  "https://api.deepseek.com/models",
		"https://opencode.ai/inference/go/openai/v1": "https://opencode.ai/inference/go/v1/models",
		"https://api.deepseek.com/v1":                "https://api.deepseek.com/v1/models",
	}
	for in, want := range cases {
		if got := modelsEndpoint(in); got != want {
			t.Errorf("modelsEndpoint(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRedactDataURL(t *testing.T) {
	in := `{"messages":[{"content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,QUJDREVG"}}]}]}`
	out := redactDataURL(in)
	if strings.Contains(out, "QUJDREVG") {
		t.Fatalf("base64 not redacted: %s", out)
	}
	if !strings.Contains(out, "bytes omitted") {
		t.Fatalf("missing marker: %s", out)
	}
	if out == in {
		t.Fatal("output should differ")
	}
}

func TestEndpointAndValidate(t *testing.T) {
	cases := map[string]string{
		"https://api.deepseek.com":           "https://api.deepseek.com/chat/completions",
		"https://api.deepseek.com/":          "https://api.deepseek.com/chat/completions",
		"https://api.deepseek.com/v1":        "https://api.deepseek.com/v1/chat/completions",
		"https://x.test/v1/chat/completions": "https://x.test/v1/chat/completions",
	}
	for in, want := range cases {
		if got := endpoint(in); got != want {
			t.Errorf("endpoint(%q) = %q, want %q", in, got, want)
		}
	}
	if err := ValidateBaseURL("api.deepseek.com"); err == nil {
		t.Error("missing scheme should fail")
	}
	if err := ValidateBaseURL("https://api.deepseek.com"); err != nil {
		t.Errorf("valid url: %v", err)
	}
}
