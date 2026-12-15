package qq

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func testClient(t *testing.T, handler http.Handler) (*Client, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	c := NewClient("app123", "secret456", nil)
	c.baseURL = srv.URL
	c.http = srv.Client()
	return c, srv
}

func TestSetCredentialsUpdatesStatusAndNotifies(t *testing.T) {
	c := NewClient("", "", nil)
	if c.Configured() {
		t.Fatal("empty client should not be configured")
	}

	c.SetCredentials(" app ", " secret ")
	if !c.Configured() {
		t.Fatal("client should be configured after SetCredentials")
	}
	if st := c.Status(); st.AppID != "app" || !st.Configured {
		t.Fatalf("status = %+v", st)
	}

	changed := c.credentialChanged()
	c.SetCredentials("app2", "secret2")
	select {
	case <-changed:
	default:
		t.Fatal("credential change should close the previous watch channel")
	}
	if st := c.Status(); st.AppID != "app2" {
		t.Fatalf("app id = %q", st.AppID)
	}
}

func TestSetCredentialsRefetchesToken(t *testing.T) {
	var tokenCalls int
	var lastAppID string
	mux := http.NewServeMux()
	mux.HandleFunc("/app/getAppAccessToken", func(w http.ResponseWriter, r *http.Request) {
		tokenCalls++
		var body map[string]string
		_ = json.NewDecoder(r.Body).Decode(&body)
		lastAppID = body["appId"]
		io.WriteString(w, `{"access_token":"TOKEN-`+body["appId"]+`","expires_in":"7200"}`)
	})
	mux.HandleFunc("/gateway", func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "QQBot TOKEN-"+lastAppID {
			t.Errorf("authorization = %q", got)
		}
		io.WriteString(w, `{"url":"wss://example.test"}`)
	})
	c, _ := testClient(t, mux)

	if _, err := c.GatewayURL(context.Background()); err != nil {
		t.Fatalf("GatewayURL: %v", err)
	}
	c.SetCredentials("app456", "secret789")
	if _, err := c.GatewayURL(context.Background()); err != nil {
		t.Fatalf("GatewayURL after change: %v", err)
	}
	if tokenCalls != 2 || lastAppID != "app456" {
		t.Fatalf("tokenCalls = %d, lastAppID = %q", tokenCalls, lastAppID)
	}
}

func TestParseExpiresIn(t *testing.T) {
	cases := map[string]time.Duration{
		`"7200"`: 7200 * time.Second,
		`3600`:   3600 * time.Second,
		`"abc"`:  7200 * time.Second,
		`0`:      7200 * time.Second,
	}
	for raw, want := range cases {
		if got := parseExpiresIn(json.RawMessage(raw)); got != want {
			t.Errorf("parseExpiresIn(%s) = %v, want %v", raw, got, want)
		}
	}
}

func TestClientAPIs(t *testing.T) {
	var tokenCalls int32
	mux := http.NewServeMux()
	mux.HandleFunc("/app/getAppAccessToken", func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&tokenCalls, 1)
		if r.Method != http.MethodPost {
			t.Errorf("token method = %s", r.Method)
		}
		var body map[string]string
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode token body: %v", err)
		}
		if body["appId"] != "app123" || body["clientSecret"] != "secret456" {
			t.Errorf("token body = %v", body)
		}
		io.WriteString(w, `{"access_token":"TOKEN1","expires_in":"7200"}`)
	})
	mux.HandleFunc("/v2/groups/G1/messages/M1", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("delete method = %s", r.Method)
		}
		if got := r.Header.Get("Authorization"); got != "QQBot TOKEN1" {
			t.Errorf("authorization = %q", got)
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/v2/groups/G1/restrict_chat_setting", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("mute method = %s", r.Method)
		}
		var body struct {
			Members []struct {
				Op           string `json:"op"`
				MemberOpenID string `json:"member_openid"`
				MuteExpireAt string `json:"mute_expire_at"`
			} `json:"members"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode mute body: %v", err)
		}
		if len(body.Members) != 1 || body.Members[0].Op != "add" ||
			body.Members[0].MemberOpenID != "M9" {
			t.Errorf("mute body = %+v", body)
		}
		if _, err := time.Parse(time.RFC3339, body.Members[0].MuteExpireAt); err != nil {
			t.Errorf("mute_expire_at = %q: %v", body.Members[0].MuteExpireAt, err)
		}
		io.WriteString(w, `{}`)
	})
	mux.HandleFunc("/v2/groups/G1/batch_remove_members", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("kick method = %s", r.Method)
		}
		var body struct {
			MemberOpenIDs []string `json:"member_openids"`
			Blacklist     bool     `json:"add_to_member_blacklist"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode kick body: %v", err)
		}
		wantBlacklist := len(body.MemberOpenIDs) == 1 && body.MemberOpenIDs[0] == "M10"
		if len(body.MemberOpenIDs) != 1 ||
			(body.MemberOpenIDs[0] != "M9" && body.MemberOpenIDs[0] != "M10") ||
			body.Blacklist != wantBlacklist {
			t.Errorf("kick body = %+v", body)
		}
		io.WriteString(w, `{}`)
	})
	mux.HandleFunc("/v2/groups/G1/messages", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("send method = %s", r.Method)
		}
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode send body: %v", err)
		}
		if body["msg_type"] == float64(2) {
			md, _ := body["markdown"].(map[string]any)
			if md["content"] != "# 状态" || body["msg_id"] != "M1" {
				t.Errorf("markdown body = %v", body)
			}
			io.WriteString(w, `{"id":"MD1"}`)
			return
		}
		if body["content"] != "请勿发广告" || body["msg_id"] != "M1" || body["msg_seq"] != float64(1) {
			t.Errorf("send body = %v", body)
		}
		io.WriteString(w, `{"id":"NEW1"}`)
	})

	c, _ := testClient(t, mux)
	ctx := context.Background()
	if err := c.DeleteGroupMessage(ctx, "G1", "M1"); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := c.SetMemberMute(ctx, "G1", "M9", time.Now().Add(10*time.Minute)); err != nil {
		t.Fatalf("mute: %v", err)
	}
	if err := c.KickGroupMember(ctx, "G1", "M9"); err != nil {
		t.Fatalf("kick: %v", err)
	}
	if err := c.KickGroupMemberAndBlacklist(ctx, "G1", "M10"); err != nil {
		t.Fatalf("kick with blacklist: %v", err)
	}
	if err := c.SendGroupMessage(ctx, "G1", "请勿发广告", "M1"); err != nil {
		t.Fatalf("send: %v", err)
	}
	if err := c.SendGroupMarkdown(ctx, "G1", "# 状态", "M1"); err != nil {
		t.Fatalf("send markdown: %v", err)
	}
	if got := atomic.LoadInt32(&tokenCalls); got != 1 {
		t.Errorf("token calls = %d, want 1 (cached)", got)
	}
}

func TestSendGroupImage(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/app/getAppAccessToken", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"access_token":"TOKEN1","expires_in":"7200"}`)
	})
	var uploaded bool
	mux.HandleFunc("/v2/groups/G1/files", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			FileType int    `json:"file_type"`
			FileName string `json:"file_name"`
			FileData string `json:"file_data"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode upload: %v", err)
		}
		if body.FileType != 1 || body.FileName != "status.png" {
			t.Errorf("upload body = %+v", body)
		}
		if body.FileData != base64.StdEncoding.EncodeToString([]byte("img")) {
			t.Errorf("file_data = %q", body.FileData)
		}
		uploaded = true
		io.WriteString(w, `{"file_info":"FI1"}`)
	})
	var sent bool
	mux.HandleFunc("/v2/groups/G1/messages", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			MsgType int    `json:"msg_type"`
			MsgID   string `json:"msg_id"`
			MsgSeq  int    `json:"msg_seq"`
			Media   struct {
				FileInfo string `json:"file_info"`
			} `json:"media"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode message: %v", err)
		}
		if body.MsgType != 7 || body.Media.FileInfo != "FI1" || body.MsgID != "M1" || body.MsgSeq != 2 {
			t.Errorf("message body = %+v", body)
		}
		sent = true
		io.WriteString(w, `{}`)
	})

	c, _ := testClient(t, mux)
	if err := c.SendGroupImage(context.Background(), "G1", []byte("img"), "status.png", "M1", 2); err != nil {
		t.Fatalf("send image: %v", err)
	}
	if !uploaded || !sent {
		t.Errorf("uploaded=%v sent=%v", uploaded, sent)
	}
}

func TestListGroupMembersPage(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/app/getAppAccessToken", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"access_token":"TOKEN1","expires_in":"7200"}`)
	})
	mux.HandleFunc("/v2/groups/G1/members", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("members method = %s", r.Method)
		}
		switch r.URL.Query().Get("cursor") {
		case "":
			io.WriteString(w, `{"members":[
				{"member_openid":"M1","username":"小明","member_role":"admin","bot":false,"joined_at":"2025-08-20T09:15:00+08:00"},
				{"member_openid":"M2","username":"小红","member_role":"member","bot":false}],"next_cursor":"C2"}`)
		case "C2":
			io.WriteString(w, `{"members":[
				{"member_openid":"M3","username":"bot","member_role":"member","bot":true}],"next_cursor":""}`)
		default:
			t.Errorf("unexpected cursor = %q", r.URL.Query().Get("cursor"))
		}
	})

	c, _ := testClient(t, mux)
	ctx := context.Background()
	page1, next, err := c.ListGroupMembersPage(ctx, "G1", "")
	if err != nil {
		t.Fatalf("page1: %v", err)
	}
	if len(page1) != 2 || next != "C2" {
		t.Fatalf("page1 = %+v next = %q", page1, next)
	}
	if page1[0].MemberOpenID != "M1" || page1[0].Username != "小明" || page1[0].MemberRole != "admin" {
		t.Errorf("member1 = %+v", page1[0])
	}
	page2, next, err := c.ListGroupMembersPage(ctx, "G1", next)
	if err != nil {
		t.Fatalf("page2: %v", err)
	}
	if len(page2) != 1 || !page2[0].Bot || next != "" {
		t.Fatalf("page2 = %+v next = %q", page2, next)
	}
}

func TestClientAPIError(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/app/getAppAccessToken", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"access_token":"TOKEN","expires_in":7200}`)
	})
	mux.HandleFunc("/v2/groups/G1/messages/M2", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"err_code":40064004,"message":"time limit","trace_id":"tr-1"}`)
	})
	c, _ := testClient(t, mux)
	err := c.DeleteGroupMessage(context.Background(), "G1", "M2")
	if err == nil {
		t.Fatal("expected error")
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("error type = %T", err)
	}
	if apiErr.Code != 40064004 || apiErr.TraceID != "tr-1" {
		t.Errorf("apiErr = %+v", apiErr)
	}
	if !strings.Contains(err.Error(), "2 分钟") {
		t.Errorf("error text = %q", err.Error())
	}
}

func TestClientRefreshesExpiredToken(t *testing.T) {
	var tokenCalls int32
	mux := http.NewServeMux()
	mux.HandleFunc("/app/getAppAccessToken", func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&tokenCalls, 1)
		if n == 1 {
			io.WriteString(w, `{"access_token":"OLD","expires_in":7200}`)
			return
		}
		io.WriteString(w, `{"access_token":"NEW","expires_in":7200}`)
	})
	mux.HandleFunc("/v2/groups/G1/messages/M3", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "QQBot OLD" {
			w.WriteHeader(http.StatusUnauthorized)
			io.WriteString(w, `{"code":11243,"message":"token expired"}`)
			return
		}
		if r.Header.Get("Authorization") != "QQBot NEW" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		w.WriteHeader(http.StatusNoContent)
	})
	c, _ := testClient(t, mux)
	if err := c.DeleteGroupMessage(context.Background(), "G1", "M3"); err != nil {
		t.Fatalf("delete after refresh: %v", err)
	}
	if got := atomic.LoadInt32(&tokenCalls); got != 2 {
		t.Errorf("token calls = %d, want 2", got)
	}
}

func TestInviteURL(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/app/getAppAccessToken", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"access_token":"T","expires_in":7200}`)
	})
	mux.HandleFunc("/users/@me", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"id":"B1","username":"群守","share_url":"https://q.qq.com/qqbot/share?bot=B1"}`)
	})
	c, _ := testClient(t, mux)
	link, err := c.InviteURL(context.Background())
	if err != nil {
		t.Fatalf("invite: %v", err)
	}
	if link != "https://q.qq.com/qqbot/share?bot=B1" {
		t.Errorf("link = %q", link)
	}

	mux2 := http.NewServeMux()
	mux2.HandleFunc("/app/getAppAccessToken", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"access_token":"T","expires_in":7200}`)
	})
	mux2.HandleFunc("/users/@me", func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"id":"B2","username":"群守"}`)
	})
	mux2.HandleFunc("/v2/generate_url_link", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("generate method = %s", r.Method)
		}
		io.WriteString(w, `{"data":{"url":"https://q.qq.com/qqbot/add?bot=B2"}}`)
	})
	c2, _ := testClient(t, mux2)
	link, err = c2.InviteURL(context.Background())
	if err != nil {
		t.Fatalf("invite fallback: %v", err)
	}
	if link != "https://q.qq.com/qqbot/add?bot=B2" {
		t.Errorf("fallback link = %q", link)
	}
}
