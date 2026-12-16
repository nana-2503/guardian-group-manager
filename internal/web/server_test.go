package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"groupguard/internal/config"
	"groupguard/internal/qq"
	"groupguard/internal/qrconnect"
	"groupguard/internal/rules"
	"groupguard/internal/store"
)

const (
	testAdminUser = "admin"
	testAdminPass = "test-password-123"
)

func newTestServer(t *testing.T) (*Server, *httptest.Server, *store.Store) {
	return newTestServerWithLogin(t, true)
}

func newTestServerWithLogin(t *testing.T, login bool) (*Server, *httptest.Server, *store.Store) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "web.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	engine := rules.New()
	api := qq.NewClient("", "", nil)
	cfg := config.Config{
		Admin: config.Admin{Username: testAdminUser, Password: testAdminPass, SessionHours: 1},
	}
	s := New(st, engine, api, cfg, nil)
	ts := httptest.NewServer(s.Handler())
	t.Cleanup(ts.Close)

	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatalf("cookie jar: %v", err)
	}
	ts.Client().Jar = jar
	if login {
		status, body := doJSONRequest(t, ts, http.MethodPost, "/api/auth/login", map[string]string{
			"username": testAdminUser,
			"password": testAdminPass,
		})
		if status != http.StatusOK {
			t.Fatalf("login status = %d, body = %s", status, body)
		}
	}
	return s, ts, st
}

func doJSONRequest(t *testing.T, ts *httptest.Server, method, path string, body any) (int, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, ts.URL+path, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, data
}

func TestAPIAuthFlow(t *testing.T) {
	_, ts, _ := newTestServerWithLogin(t, false)

	status, body := doJSONRequest(t, ts, http.MethodGet, "/api/overview", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("unauthorized overview status = %d, body = %s", status, body)
	}
	if !strings.Contains(string(body), "请先登录") {
		t.Errorf("unauthorized body = %s", body)
	}

	status, body = doJSONRequest(t, ts, http.MethodPost, "/api/auth/login", map[string]string{
		"username": testAdminUser,
		"password": "wrong-password",
	})
	if status != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d, body = %s", status, body)
	}

	status, body = doJSONRequest(t, ts, http.MethodPost, "/api/auth/login", map[string]string{
		"username": testAdminUser,
		"password": testAdminPass,
	})
	if status != http.StatusOK {
		t.Fatalf("login status = %d, body = %s", status, body)
	}
	if !strings.Contains(string(body), testAdminUser) {
		t.Errorf("login body = %s", body)
	}

	status, body = doJSONRequest(t, ts, http.MethodGet, "/api/auth/me", nil)
	if status != http.StatusOK || !strings.Contains(string(body), testAdminUser) {
		t.Fatalf("me status = %d, body = %s", status, body)
	}

	status, body = doJSONRequest(t, ts, http.MethodGet, "/api/overview", nil)
	if status != http.StatusOK {
		t.Fatalf("authenticated overview status = %d, body = %s", status, body)
	}

	status, body = doJSONRequest(t, ts, http.MethodPost, "/api/auth/logout", nil)
	if status != http.StatusOK {
		t.Fatalf("logout status = %d, body = %s", status, body)
	}
	status, body = doJSONRequest(t, ts, http.MethodGet, "/api/overview", nil)
	if status != http.StatusUnauthorized {
		t.Fatalf("overview after logout status = %d, body = %s", status, body)
	}
}

func TestGroupMembersFallbackToLocal(t *testing.T) {
	_, ts, st := newTestServer(t)
	if _, err := st.EnsureGroup("G_MEMBERS", "测试群", "all"); err != nil {
		t.Fatalf("ensure group: %v", err)
	}
	if err := st.UpsertMember(store.MemberInfo{
		GroupID: "G_MEMBERS", MemberOpenID: "M1", Nickname: "小明", Role: "admin",
	}); err != nil {
		t.Fatalf("upsert member: %v", err)
	}

	status, body := doJSONRequest(t, ts, http.MethodGet, "/api/groups/G_MEMBERS/members", nil)
	if status != http.StatusOK {
		t.Fatalf("members status = %d, body = %s", status, body)
	}
	var out struct {
		Items []struct {
			MemberOpenID string `json:"member_openid"`
			Username     string `json:"username"`
			MemberRole   string `json:"member_role"`
		} `json:"items"`
		Total  int    `json:"total"`
		Source string `json:"source"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode members: %v", err)
	}
	if out.Source != "local" || out.Total != 1 || len(out.Items) != 1 {
		t.Fatalf("out = %+v body = %s", out, body)
	}
	if out.Items[0].MemberOpenID != "M1" || out.Items[0].Username != "小明" || out.Items[0].MemberRole != "admin" {
		t.Errorf("item = %+v", out.Items[0])
	}

	status, _ = doJSONRequest(t, ts, http.MethodGet, "/api/groups/NOPE12345678/members", nil)
	if status != http.StatusNotFound {
		t.Fatalf("unknown group status = %d, want 404", status)
	}
}

func TestSettingsAIFieldsRoundTrip(t *testing.T) {
	_, ts, st := newTestServer(t)

	status, body := doJSONRequest(t, ts, http.MethodGet, "/api/settings", nil)
	if status != http.StatusOK {
		t.Fatalf("get settings status = %d, body = %s", status, body)
	}
	if !strings.Contains(string(body), `"ai_base_url":"https://api.deepseek.com"`) {
		t.Errorf("default ai_base_url missing: %s", body)
	}
	if !strings.Contains(string(body), `"ai_action":"recall"`) {
		t.Errorf("default ai_action missing: %s", body)
	}

	payload := map[string]any{
		"link_whitelist":     []string{"qq.com"},
		"link_notice":        "",
		"ai_base_url":        "https://api.deepseek.com/v1",
		"ai_api_key":         "sk-test-key",
		"ai_model":           "deepseek-chat",
		"ai_timeout_seconds": 8,
		"ai_min_length":      6,
		"ai_min_confidence":  0.9,
		"ai_daily_limit":     50,
		"ai_action":          "recall",
		"ai_notice":          "",
		"ai_mute_seconds":    600,
		"ai_vision_enabled":  true,
		"ai_vision_model":    "deepseek-flash",
		"ai_vision_detail":   "low",
		"ai_max_image_mb":    5,
	}
	status, body = doJSONRequest(t, ts, http.MethodPut, "/api/settings", payload)
	if status != http.StatusOK {
		t.Fatalf("save settings status = %d, body = %s", status, body)
	}

	saved, err := st.GetSettings()
	if err != nil {
		t.Fatalf("get saved settings: %v", err)
	}
	if saved.AIAPIKey != "sk-test-key" || saved.AITimeout != 8 ||
		saved.AIMinLength != 6 || saved.AIMinConfidence != 0.9 || saved.AIDailyLimit != 50 || saved.AIAction != "recall" ||
		!saved.AIVisionEnabled || saved.AIVisionModel != "deepseek-flash" || saved.AIMaxImageMB != 5 ||
		saved.AIConcurrency != 6 || saved.AIQueueTimeout != 20 {
		t.Errorf("saved = %+v", saved)
	}

	bad := map[string]any{"ai_base_url": "api.deepseek.com"}
	status, _ = doJSONRequest(t, ts, http.MethodPut, "/api/settings", bad)
	if status != http.StatusBadRequest {
		t.Errorf("invalid base url status = %d, want 400", status)
	}
}

func TestAITestEndpointRequiresKey(t *testing.T) {
	_, ts, _ := newTestServer(t)
	status, body := doJSONRequest(t, ts, http.MethodPost, "/api/settings/ai/test", map[string]any{
		"base_url": "https://api.deepseek.com",
		"api_key":  "",
	})
	if status != http.StatusBadRequest || !strings.Contains(string(body), "API Key") {
		t.Fatalf("status = %d body = %s", status, body)
	}
}

func TestAIHeadersValidationAndRoundTrip(t *testing.T) {
	_, ts, st := newTestServer(t)

	payload := map[string]any{
		"link_whitelist": []string{},
		"ai_base_url":    "https://opencode.ai/inference/go/openai/v1",
		"ai_api_key":     "oc_sk_test",
		"ai_model":       "deepseek-v4.1-flash",
		"ai_headers": []map[string]string{
			{"name": "x-opencode-session", "value": "ses_groupguard"},
			{"name": "User-Agent", "value": "GroupGuard/1.0"},
			{"name": "", "value": ""},
		},
	}
	status, body := doJSONRequest(t, ts, http.MethodPut, "/api/settings", payload)
	if status != http.StatusOK {
		t.Fatalf("save status = %d body = %s", status, body)
	}
	saved, err := st.GetSettings()
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}
	if len(saved.AIHeaders) != 2 || saved.AIHeaders[0].Name != "x-opencode-session" {
		t.Errorf("headers = %+v", saved.AIHeaders)
	}

	for _, bad := range []map[string]string{
		{"name": "x-test", "value": "a\r\nInjected: 1"},
		{"name": "Authorization", "value": "Bearer x"},
		{"name": "bad header", "value": "v"},
	} {
		payload["ai_headers"] = []map[string]string{bad}
		status, _ = doJSONRequest(t, ts, http.MethodPut, "/api/settings", payload)
		if status != http.StatusBadRequest {
			t.Errorf("header %+v status = %d, want 400", bad, status)
		}
	}
}

func TestAIModelsEndpointRequiresKey(t *testing.T) {
	_, ts, _ := newTestServer(t)
	status, body := doJSONRequest(t, ts, http.MethodPost, "/api/settings/ai/models", map[string]any{
		"base_url": "https://api.deepseek.com",
		"api_key":  "",
	})
	if status != http.StatusBadRequest || !strings.Contains(string(body), "API Key") {
		t.Fatalf("status = %d body = %s", status, body)
	}
}

func TestGroupAICheckRoundTrip(t *testing.T) {
	_, ts, st := newTestServer(t)
	if _, err := st.EnsureGroup("G_AI_TEST_1", "", "all"); err != nil {
		t.Fatalf("ensure group: %v", err)
	}

	payload := map[string]any{
		"name":                       "测试群",
		"enabled":                    true,
		"keyword_check":              true,
		"keyword_first":              true,
		"block_links":                false,
		"image_check":                true,
		"video_check":                true,
		"group_card_check":           true,
		"qzone_check":                true,
		"ai_check":                   true,
		"nickname_check":             true,
		"flood_check":                true,
		"flood_window_seconds":       180,
		"flood_max_messages":         8,
		"flood_mute_minutes":         15,
		"exempt_admins":              true,
		"exempt_members":             []string{},
		"violation_limit":            3,
		"violation_action":           "mute",
		"violation_mute_seconds":     1800,
		"violation_window_hours":     48,
		"kick_limit":                 5,
		"command_admins":             []string{"MEMBER_CMD"},
		"command_allow_group_admins": false,
	}
	status, body := doJSONRequest(t, ts, http.MethodPut, "/api/groups/G_AI_TEST_1", payload)
	if status != http.StatusOK {
		t.Fatalf("update status = %d body = %s", status, body)
	}
	g, found, err := st.GetGroup("G_AI_TEST_1")
	if err != nil || !found {
		t.Fatalf("get group: found=%v err=%v", found, err)
	}
	if !g.AICheck || g.ViolationLimit != 3 || g.ViolationAction != "mute" ||
		g.ViolationMuteSeconds != 1800 || g.ViolationWindowHours != 48 || g.KickLimit != 5 ||
		!g.NicknameCheck || !g.FloodCheck || g.FloodWindowSeconds != 180 ||
		g.FloodMaxMessages != 8 || g.FloodMuteMinutes != 15 || !g.VideoCheck || !g.GroupCardCheck || !g.QzoneCheck || !g.KeywordFirst {
		t.Errorf("saved group = %+v", g)
	}
	if len(g.CommandAdmins) != 1 || g.CommandAdmins[0] != "MEMBER_CMD" || g.CommandAllowGroupAdmins {
		t.Errorf("command admins = %+v", g.CommandAdmins)
	}
	if !strings.Contains(string(body), `"ai_check":true`) {
		t.Errorf("response missing ai_check: %s", body)
	}
}

func TestKickMemberValidatesIDs(t *testing.T) {
	_, ts, _ := newTestServer(t)
	status, body := doJSONRequest(t, ts, http.MethodPost, "/api/groups/bad/members/bad/kick", nil)
	if status != http.StatusBadRequest || !strings.Contains(string(body), "openid") {
		t.Fatalf("status = %d body = %s", status, body)
	}
}

func TestStaticPageNeedsNoLogin(t *testing.T) {
	_, ts, _ := newTestServerWithLogin(t, false)
	status, body := doJSONRequest(t, ts, http.MethodGet, "/", nil)
	if status != http.StatusOK || !strings.Contains(string(body), "守护者群管") {
		t.Fatalf("index status = %d", status)
	}
}

func TestInviteRequiresConfig(t *testing.T) {
	_, ts, _ := newTestServer(t)
	for _, path := range []string{"/api/bot/invite", "/api/bot/qr"} {
		status, body := doJSONRequest(t, ts, http.MethodGet, path, nil)
		if status != http.StatusConflict {
			t.Errorf("%s status = %d, body = %s", path, status, body)
		}
		if !strings.Contains(string(body), "尚未绑定") {
			t.Errorf("%s body = %s", path, body)
		}
	}
}

func TestQRBindDisabled(t *testing.T) {
	_, ts, _ := newTestServer(t)
	cases := []struct{ method, path string }{
		{http.MethodPost, "/api/bot/qr-bind/start"},
		{http.MethodGet, "/api/bot/qr-bind/status"},
		{http.MethodPost, "/api/bot/qr-bind/cancel"},
	}
	for _, tc := range cases {
		status, body := doJSONRequest(t, ts, tc.method, tc.path, nil)
		if status != http.StatusNotImplemented {
			t.Errorf("%s %s status = %d, body = %s", tc.method, tc.path, status, body)
		}
	}
}

func TestQRBindReportsMissingNode(t *testing.T) {
	s, ts, _ := newTestServer(t)
	s.EnableQRBind(qrconnect.New(filepath.Join(t.TempDir(), "missing-node.exe"), "qrbind/index.mjs", nil))
	status, body := doJSONRequest(t, ts, http.MethodPost, "/api/bot/qr-bind/start", nil)
	if status != http.StatusBadGateway {
		t.Fatalf("status = %d, body = %s", status, body)
	}
	if !strings.Contains(string(body), "Node.js") {
		t.Fatalf("body = %s", body)
	}
	if !strings.Contains(string(body), "路径不可用") {
		t.Fatalf("body = %s", body)
	}
}

func doMultipartRequest(t *testing.T, ts *httptest.Server, path, field, filename string, data []byte) (int, []byte) {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile(field, filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, ts.URL+path, &body)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("multipart request: %v", err)
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return resp.StatusCode, out
}

func TestWelcomeAPI(t *testing.T) {
	_, ts, st := newTestServer(t)
	const groupID = "GROUP_WELCOME_1"
	if _, err := st.EnsureGroup(groupID, "", "all"); err != nil {
		t.Fatalf("ensure group: %v", err)
	}

	status, body := doJSONRequest(t, ts, http.MethodPut, "/api/groups/"+groupID+"/welcome", map[string]any{
		"enabled": true,
		"text":    "欢迎加入本群",
	})
	if status != http.StatusOK {
		t.Fatalf("update welcome status = %d body = %s", status, body)
	}

	status, body = doJSONRequest(t, ts, http.MethodGet, "/api/groups", nil)
	if status != http.StatusOK {
		t.Fatalf("list groups status = %d body = %s", status, body)
	}
	var groups []store.GroupConfig
	if err := json.Unmarshal(body, &groups); err != nil {
		t.Fatalf("decode groups: %v", err)
	}
	var found bool
	for _, g := range groups {
		if g.GroupID == groupID {
			found = true
			if !g.WelcomeEnabled || g.WelcomeText != "欢迎加入本群" {
				t.Errorf("welcome fields = %+v", g)
			}
		}
	}
	if !found {
		t.Fatal("group not found in list")
	}

	pngData := []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0}
	status, body = doMultipartRequest(t, ts, "/api/groups/"+groupID+"/welcome/image", "image", "welcome.png", pngData)
	if status != http.StatusOK {
		t.Fatalf("upload image status = %d body = %s", status, body)
	}

	resp, err := ts.Client().Get(ts.URL + "/api/groups/" + groupID + "/welcome/image")
	if err != nil {
		t.Fatalf("get image: %v", err)
	}
	imageBody, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !bytes.Equal(imageBody, pngData) {
		t.Errorf("image status=%d body=%v", resp.StatusCode, imageBody)
	}
	if ct := resp.Header.Get("Content-Type"); ct != "image/png" {
		t.Errorf("content type = %q", ct)
	}

	status, body = doJSONRequest(t, ts, http.MethodDelete, "/api/groups/"+groupID+"/welcome/image", nil)
	if status != http.StatusOK {
		t.Fatalf("delete image status = %d body = %s", status, body)
	}
	resp, err = ts.Client().Get(ts.URL + "/api/groups/" + groupID + "/welcome/image")
	if err != nil {
		t.Fatalf("get deleted image: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("deleted image status = %d", resp.StatusCode)
	}
}

func TestRuleValidation(t *testing.T) {
	_, ts, st := newTestServer(t)

	status, body := doJSONRequest(t, ts, http.MethodPost, "/api/rules", map[string]any{
		"pattern": "http://x.com",
		"notice":  "请看 https://evil.com",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("notice with url status = %d, body = %s", status, body)
	}

	status, body = doJSONRequest(t, ts, http.MethodPost, "/api/rules", map[string]any{
		"pattern":      "加微信",
		"match_type":   "contains",
		"action":       "recall_warn",
		"notice":       "请勿发布广告",
		"mute_seconds": 120,
	})
	if status != http.StatusOK {
		t.Fatalf("create rule status = %d, body = %s", status, body)
	}
	if !strings.Contains(string(body), `"enabled":true`) {
		t.Errorf("created rule body = %s", body)
	}
	list, err := st.ListRules()
	if err != nil || len(list) != 1 {
		t.Fatalf("rules len=%d err=%v", len(list), err)
	}

	status, body = doJSONRequest(t, ts, http.MethodPost, "/api/rules", map[string]any{
		"pattern":    "姚晨晖",
		"match_type": "regex",
		"action":     "recall_kick",
		"enabled":    true,
	})
	if status != http.StatusOK {
		t.Fatalf("create recall_kick rule status = %d, body = %s", status, body)
	}
	list, err = st.ListRules()
	if err != nil || len(list) != 2 {
		t.Fatalf("rules len=%d err=%v", len(list), err)
	}
	foundKick := false
	for _, rule := range list {
		if rule.Action == "recall_kick" {
			foundKick = true
		}
	}
	if !foundKick {
		t.Errorf("recall_kick rule not saved: %+v", list)
	}
}

func TestRuleListPagination(t *testing.T) {
	_, ts, _ := newTestServer(t)
	for i := 1; i <= 3; i++ {
		status, body := doJSONRequest(t, ts, http.MethodPost, "/api/rules", map[string]any{
			"pattern": fmt.Sprintf("kw-%d", i),
			"action":  "recall_warn",
			"enabled": true,
		})
		if status != http.StatusOK {
			t.Fatalf("create rule %d status = %d, body = %s", i, status, body)
		}
	}

	type rulePage struct {
		Items   []store.Rule `json:"items"`
		Total   int64        `json:"total"`
		Enabled int64        `json:"enabled"`
	}
	readPage := func(path string) rulePage {
		t.Helper()
		status, body := doJSONRequest(t, ts, http.MethodGet, path, nil)
		if status != http.StatusOK {
			t.Fatalf("GET %s status = %d, body = %s", path, status, body)
		}
		var page rulePage
		if err := json.Unmarshal(body, &page); err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		return page
	}

	first := readPage("/api/rules?limit=2&offset=0")
	if len(first.Items) != 2 || first.Total != 3 || first.Enabled != 3 {
		t.Fatalf("first page = %+v", first)
	}
	if first.Items[0].Pattern != "kw-1" || first.Items[1].Pattern != "kw-2" {
		t.Fatalf("first page order = %q, %q", first.Items[0].Pattern, first.Items[1].Pattern)
	}

	last := readPage("/api/rules?limit=2&offset=2")
	if len(last.Items) != 1 || last.Items[0].Pattern != "kw-3" || last.Total != 3 {
		t.Fatalf("last page = %+v", last)
	}

	clamped := readPage("/api/rules?limit=0&offset=-5")
	if len(clamped.Items) != 3 || clamped.Total != 3 {
		t.Fatalf("clamped page = %+v", clamped)
	}
}

func TestGroupUpdateValidation(t *testing.T) {
	_, ts, st := newTestServer(t)
	const groupID = "GROUP_OPENID_1"
	if _, err := st.EnsureGroup(groupID, "", "all"); err != nil {
		t.Fatalf("ensure group: %v", err)
	}

	payload := map[string]any{
		"name":           "新群名",
		"enabled":        true,
		"keyword_check":  true,
		"block_links":    true,
		"exempt_admins":  false,
		"exempt_members": []string{"bad id!"},
	}
	status, body := doJSONRequest(t, ts, http.MethodPut, "/api/groups/"+groupID, payload)
	if status != http.StatusBadRequest {
		t.Fatalf("invalid openid status = %d, body = %s", status, body)
	}

	payload["exempt_members"] = []string{"MEMBER_OPENID_A", "member_openid_a"}
	status, body = doJSONRequest(t, ts, http.MethodPut, "/api/groups/"+groupID, payload)
	if status != http.StatusOK {
		t.Fatalf("valid update status = %d, body = %s", status, body)
	}

	g, _, err := st.GetGroup(groupID)
	if err != nil {
		t.Fatalf("get group: %v", err)
	}
	if g.Name != "新群名" || !g.BlockLinks || g.ExemptAdmins {
		t.Errorf("group = %+v", g)
	}
	if len(g.ExemptMembers) != 1 || g.ExemptMembers[0] != "MEMBER_OPENID_A" {
		t.Errorf("exempt members = %v", g.ExemptMembers)
	}

	if g.MessageMode != "all" {
		t.Errorf("message mode changed to %q", g.MessageMode)
	}
}

func TestSettingsValidationAndSanitizing(t *testing.T) {
	_, ts, st := newTestServer(t)

	status, body := doJSONRequest(t, ts, http.MethodPut, "/api/settings", map[string]any{
		"link_notice": "看这里 https://example.com",
	})
	if status != http.StatusBadRequest {
		t.Fatalf("url notice status = %d, body = %s", status, body)
	}

	status, body = doJSONRequest(t, ts, http.MethodPut, "/api/settings", map[string]any{
		"link_whitelist": []string{"https://Docs.Python.org/path", "*.qq.com", "", "docs.python.org"},
		"link_notice":    "请遵守群规",
	})
	if status != http.StatusOK {
		t.Fatalf("save settings status = %d, body = %s", status, body)
	}
	got, err := st.GetSettings()
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}
	want := []string{"docs.python.org", "qq.com"}
	if len(got.LinkWhitelist) != len(want) {
		t.Fatalf("whitelist = %v", got.LinkWhitelist)
	}
	for i := range want {
		if got.LinkWhitelist[i] != want[i] {
			t.Errorf("whitelist = %v, want %v", got.LinkWhitelist, want)
			break
		}
	}
	if got.LinkNotice != "请遵守群规" {
		t.Errorf("notice = %q", got.LinkNotice)
	}
}

func TestOverviewUnconfigured(t *testing.T) {
	_, ts, _ := newTestServer(t)
	status, body := doJSONRequest(t, ts, http.MethodGet, "/api/overview", nil)
	if status != http.StatusOK {
		t.Fatalf("overview status = %d", status)
	}
	var out map[string]any
	if err := json.Unmarshal(body, &out); err != nil {
		t.Fatalf("decode overview: %v", err)
	}
	if out["configured"] != false || out["connected"] != false {
		t.Errorf("overview = %v", out)
	}
}

func TestServesIndex(t *testing.T) {
	_, ts, _ := newTestServer(t)
	status, body := doJSONRequest(t, ts, http.MethodGet, "/", nil)
	if status != http.StatusOK {
		t.Fatalf("index status = %d", status)
	}
	if !strings.Contains(string(body), "守护者群管") {
		t.Errorf("index body does not contain brand, len=%d", len(body))
	}
}

func TestBackupExportImportEndpoints(t *testing.T) {
	s, ts, st := newTestServer(t)

	if _, err := st.CreateRule(store.Rule{
		Name: "备份规则", Pattern: "测试广告词", MatchType: "contains", Action: "recall", Enabled: true,
	}); err != nil {
		t.Fatalf("create rule: %v", err)
	}
	if _, err := st.EnsureGroup("G_BACKUP_WEB", "网页备份测试群", "all"); err != nil {
		t.Fatalf("ensure group: %v", err)
	}
	if err := st.SaveWelcome("G_BACKUP_WEB", store.WelcomeConfig{Enabled: true, Text: "欢迎"}); err != nil {
		t.Fatalf("save welcome: %v", err)
	}
	settings, err := st.GetSettings()
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}
	settings.AIAPIKey = "sk-backup-test"
	settings.LinkWhitelist = []string{"example.org"}
	if err := st.SaveSettings(settings); err != nil {
		t.Fatalf("save settings: %v", err)
	}

	resp, err := ts.Client().Get(ts.URL + "/api/backup/export?include_logs=1")
	if err != nil {
		t.Fatalf("export request: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		t.Fatalf("read export body: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("export status = %d, body = %s", resp.StatusCode, body)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Errorf("export content-type = %q", ct)
	}
	if cd := resp.Header.Get("Content-Disposition"); !strings.Contains(cd, "attachment") || !strings.Contains(cd, "groupguard-backup-") {
		t.Errorf("export content-disposition = %q", cd)
	}
	var backup store.Backup
	if err := json.Unmarshal(body, &backup); err != nil {
		t.Fatalf("decode export: %v", err)
	}
	if backup.App != store.BackupApp || backup.Version != store.BackupVersion || !backup.IncludeLogs {
		t.Fatalf("backup header = %+v", backup)
	}
	if len(backup.Rules) != 1 || len(backup.Groups) != 1 || len(backup.Welcomes) != 1 {
		t.Fatalf("backup counts = rules %d groups %d welcomes %d", len(backup.Rules), len(backup.Groups), len(backup.Welcomes))
	}

	// 修改当前数据后通过接口恢复。
	if _, err := st.CreateRule(store.Rule{Name: "临时规则", Pattern: "x", MatchType: "contains", Action: "recall", Enabled: true}); err != nil {
		t.Fatalf("create extra rule: %v", err)
	}
	settings.AIAPIKey = "sk-changed"
	if err := st.SaveSettings(settings); err != nil {
		t.Fatalf("save settings: %v", err)
	}

	status, respBody := doJSONRequest(t, ts, http.MethodPost, "/api/backup/import", backup)
	if status != http.StatusOK {
		t.Fatalf("import status = %d, body = %s", status, respBody)
	}
	if !strings.Contains(string(respBody), `"ok":true`) {
		t.Errorf("import body = %s", respBody)
	}
	rules, err := st.ListRules()
	if err != nil || len(rules) != 1 || rules[0].Name != "备份规则" {
		t.Fatalf("restored rules = %+v err=%v", rules, err)
	}
	if _, hit := s.engine.Match("这是测试广告词"); !hit {
		t.Errorf("engine was not reloaded with restored rules")
	}
	restored, err := st.GetSettings()
	if err != nil || restored.AIAPIKey != "sk-backup-test" || len(restored.LinkWhitelist) != 1 || restored.LinkWhitelist[0] != "example.org" {
		t.Fatalf("restored settings = %+v err=%v", restored, err)
	}

	status, respBody = doJSONRequest(t, ts, http.MethodPost, "/api/backup/import", map[string]any{"app": "other", "version": 1})
	if status != http.StatusBadRequest {
		t.Fatalf("invalid import status = %d, body = %s", status, respBody)
	}
	badRules := store.Backup{App: store.BackupApp, Version: store.BackupVersion, Rules: []store.Rule{{
		ID: 1, Name: "坏正则", Pattern: "[", MatchType: "regex", Action: "recall", Enabled: true,
	}}}
	status, respBody = doJSONRequest(t, ts, http.MethodPost, "/api/backup/import", badRules)
	if status != http.StatusBadRequest {
		t.Fatalf("invalid regex import status = %d, body = %s", status, respBody)
	}
}
