package bot

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"groupguard/internal/ai"
	"groupguard/internal/config"
	"groupguard/internal/qq"
	"groupguard/internal/rules"
	"groupguard/internal/store"
	"groupguard/internal/sysinfo"
)

type muteCall struct {
	group  string
	member string
	until  time.Time
}

type sentCall struct {
	group   string
	content string
	replyTo string
}

type imageCall struct {
	group    string
	filename string
	replyTo  string
	sequence int
	size     int
}

type fakeAPI struct {
	mu        sync.Mutex
	deleted   []string
	muted     []muteCall
	kicked    []string
	sent      []sentCall
	markdown  []sentCall
	images    []imageCall
	deleteErr error
}

func (f *fakeAPI) DeleteGroupMessage(ctx context.Context, groupOpenID, messageID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, messageID)
	return f.deleteErr
}

func (f *fakeAPI) SetMemberMute(ctx context.Context, groupOpenID, memberOpenID string, until time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.muted = append(f.muted, muteCall{groupOpenID, memberOpenID, until})
	return nil
}

func (f *fakeAPI) SendGroupMessage(ctx context.Context, groupOpenID, content, replyTo string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.sent = append(f.sent, sentCall{groupOpenID, content, replyTo})
	return nil
}

func (f *fakeAPI) SendGroupMarkdown(ctx context.Context, groupOpenID, content, replyTo string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.markdown = append(f.markdown, sentCall{groupOpenID, content, replyTo})
	return nil
}

func (f *fakeAPI) SendGroupImage(ctx context.Context, groupOpenID string, image []byte, filename, replyTo string, sequence int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.images = append(f.images, imageCall{groupOpenID, filename, replyTo, sequence, len(image)})
	return nil
}

func (f *fakeAPI) imageCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.images)
}

func (f *fakeAPI) lastImage() (imageCall, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.images) == 0 {
		return imageCall{}, false
	}
	return f.images[len(f.images)-1], true
}

func (f *fakeAPI) markdownCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.markdown)
}

func (f *fakeAPI) lastMarkdown() (sentCall, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.markdown) == 0 {
		return sentCall{}, false
	}
	return f.markdown[len(f.markdown)-1], true
}

// noticeCount 统计所有提醒消息（Markdown + 纯文本）。
func (f *fakeAPI) noticeCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.markdown) + len(f.sent)
}

// lastNotice 返回最后一条提醒（优先 Markdown）。
func (f *fakeAPI) lastNotice() (sentCall, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.markdown) > 0 {
		return f.markdown[len(f.markdown)-1], true
	}
	if len(f.sent) > 0 {
		return f.sent[len(f.sent)-1], true
	}
	return sentCall{}, false
}

func (f *fakeAPI) KickGroupMemberAndBlacklist(ctx context.Context, groupOpenID, memberOpenID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.kicked = append(f.kicked, memberOpenID)
	return nil
}

func (f *fakeAPI) counts() (deleted, muted, sent int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.deleted), len(f.muted), len(f.sent)
}

func (f *fakeAPI) lastMute() (muteCall, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.muted) == 0 {
		return muteCall{}, false
	}
	return f.muted[len(f.muted)-1], true
}

func setupHandler(t *testing.T) (*Handler, *store.Store, *fakeAPI) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "handler.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	engine := rules.New()
	if _, err := st.CreateRule(store.Rule{
		Name: "广告", Pattern: "加微信", MatchType: "contains",
		Action: "recall_warn", Notice: "请勿发布广告", Enabled: true,
	}); err != nil {
		t.Fatalf("create rule: %v", err)
	}
	if _, err := st.CreateRule(store.Rule{
		Name: "刷单", Pattern: "刷单", MatchType: "contains",
		Action: "recall_mute", Notice: "已禁言", Enabled: true, MuteSeconds: 120,
	}); err != nil {
		t.Fatalf("create rule: %v", err)
	}
	list, err := st.ListRules()
	if err != nil {
		t.Fatalf("list rules: %v", err)
	}
	if err := engine.Reload(list); err != nil {
		t.Fatalf("reload: %v", err)
	}
	if err := st.SaveSettings(store.Settings{
		LinkWhitelist: []string{"example.com"},
		LinkNotice:    "本群禁止外链",
	}); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	if _, err := st.EnsureGroup("GROUP_OPENID_1", "测试群", "all"); err != nil {
		t.Fatalf("ensure group: %v", err)
	}

	api := &fakeAPI{}
	return NewHandler(st, engine, api, nil), st, api
}

func testMessage(id, content, role, member string) qq.GroupMessage {
	return qq.GroupMessage{
		ID:          id,
		GroupOpenID: "GROUP_OPENID_1",
		Content:     content,
		EventType:   qq.EventGroupMessage,
		Author: qq.GroupUser{
			MemberOpenID:   member,
			MemberRole:     role,
			MemberNickname: "小明",
		},
	}
}

func imageMessage(id, role, member string) qq.GroupMessage {
	ev := testMessage(id, "", role, member)
	ev.Attachments = []qq.Attachment{{URL: "https://example.com/a.png", ContentType: "image/png"}}
	return ev
}

func videoMessage(id, role, member string) qq.GroupMessage {
	ev := testMessage(id, "", role, member)
	ev.Attachments = []qq.Attachment{{URL: "https://example.com/a.mp4", ContentType: "video/mp4", Filename: "a.mp4"}}
	return ev
}

type fakeOCR struct {
	text string
	err  error
	urls []string
}

func (f *fakeOCR) Download(_ context.Context, imageURL string) ([]byte, error) {
	f.urls = append(f.urls, imageURL)
	if f.err != nil {
		return nil, f.err
	}
	return []byte("img"), nil
}

func (f *fakeOCR) Recognize(_ context.Context, _ []byte) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	return f.text, nil
}

type fakeFrames struct {
	data []byte
	mime string
	err  error
	urls []string
}

func (f *fakeFrames) FirstFrame(_ context.Context, videoURL string) ([]byte, string, error) {
	f.urls = append(f.urls, videoURL)
	if f.err != nil {
		return nil, "", f.err
	}
	return f.data, f.mime, nil
}

// setGroupAI 打开或关闭测试群的 AI 检测开关。
func setGroupAI(t *testing.T, st *store.Store, on bool) {
	t.Helper()
	g, found, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil || !found {
		t.Fatalf("get group: found=%v err=%v", found, err)
	}
	g.AICheck = on
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}
}

func enableTestImageOCR(h *Handler, text string) *fakeOCR {
	fake := &fakeOCR{text: text}
	h.EnableImageOCR(fake, config.ImageModeration{
		Enabled: true, Action: "recall_warn", Notice: "图片广告已撤回",
		MuteSeconds: 600,
	})
	return fake
}

func TestKeywordRecallWithWarning(t *testing.T) {
	h, st, api := setupHandler(t)
	ev := testMessage("MSG1", "有人加微信吗", "member", "MEMBER_OPENID_A")
	h.HandleGroupMessage(ev)

	deleted, muted, sent := api.counts()
	sent += api.markdownCount()
	if deleted != 1 || muted != 0 || sent != 0 {
		t.Fatalf("deleted=%d muted=%d notices=%d", deleted, muted, sent)
	}

	logs, total, err := st.ListLogs(store.LogQuery{Limit: 10})
	if err != nil {
		t.Fatalf("list logs: %v", err)
	}
	if total != 1 || len(logs) != 1 {
		t.Fatalf("logs total=%d len=%d", total, len(logs))
	}
	if logs[0].Kind != "keyword" || logs[0].GroupID != "GROUP_OPENID_1" ||
		logs[0].UserID != "MEMBER_OPENID_A" || !logs[0].OK {
		t.Errorf("log = %+v", logs[0])
	}

	// 重复推送的同一 msg_id 不应重复处理。
	h.HandleGroupMessage(ev)
	if deleted, _, _ := api.counts(); deleted != 1 {
		t.Errorf("duplicate handled again: deleted=%d", deleted)
	}
}

func TestMentionNicknameAdRecall(t *testing.T) {
	h, _, api := setupHandler(t)
	// 发送者本名干净，但 @ 自己时显示名是广告（content 只有占位，真名在 mentions 里）。
	// 修之前 ModerationText 扫不到 mentions，这条会漏网。
	ev := testMessage("MSG_MENTION_AD", "<@MEMBER_OPENID_A> 快看", "member", "MEMBER_OPENID_A")
	ev.Author.MemberNickname = "小明"
	ev.Author.Username = "小明"
	ev.Mentions = []qq.GroupMentionsUser{{
		MemberOpenID:   "MEMBER_OPENID_A",
		MemberNickname: "加微信 abc888",
		Username:       "小明",
		Scope:          "single",
	}}
	h.HandleGroupMessage(ev)

	if deleted, _, _ := api.counts(); deleted != 1 {
		t.Fatalf("mention ad should be recalled: deleted=%d", deleted)
	}
}

func TestSpeakerRecordedForMemberRoster(t *testing.T) {
	h, st, _ := setupHandler(t)
	h.HandleGroupMessage(testMessage("SPK1", "大家好", "admin", "MEMBER_OPENID_Z"))

	members, err := st.ListMembers("GROUP_OPENID_1")
	if err != nil {
		t.Fatalf("list members: %v", err)
	}
	if len(members) != 1 {
		t.Fatalf("members = %+v", members)
	}
	if members[0].MemberOpenID != "MEMBER_OPENID_Z" || members[0].Nickname != "小明" || members[0].Role != "admin" {
		t.Errorf("member = %+v", members[0])
	}
}

func TestAdminAndMemberExemption(t *testing.T) {
	h, st, api := setupHandler(t)
	h.HandleGroupMessage(testMessage("MSG2", "加微信", "admin", "MEMBER_OPENID_A"))
	h.HandleGroupMessage(testMessage("MSG3", "加微信", "owner", "MEMBER_OPENID_B"))

	g, _, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil {
		t.Fatalf("get group: %v", err)
	}
	g.ExemptMembers = []string{"MEMBER_OPENID_C"}
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}
	h.HandleGroupMessage(testMessage("MSG4", "加微信", "member", "MEMBER_OPENID_C"))

	if deleted, _, _ := api.counts(); deleted != 0 {
		t.Errorf("exempt messages deleted=%d, want 0", deleted)
	}
}

func TestLinkBlockingUsesWhitelist(t *testing.T) {
	h, st, api := setupHandler(t)
	g, _, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil {
		t.Fatalf("get group: %v", err)
	}
	g.BlockLinks = true
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}

	h.HandleGroupMessage(testMessage("MSG5", "看 https://example.com/doc 和 https://evil.org/x", "member", "MEMBER_OPENID_A"))
	deleted, _, sent := api.counts()
	sent += api.markdownCount()
	if deleted != 1 || sent != 0 {
		t.Fatalf("deleted=%d notices=%d", deleted, sent)
	}

	h.HandleGroupMessage(testMessage("MSG6", "白名单链接 https://docs.example.com/a", "member", "MEMBER_OPENID_A"))
	if deleted, _, _ := api.counts(); deleted != 1 {
		t.Errorf("whitelisted link was deleted: %d", deleted)
	}
}

func TestRecallKickAction(t *testing.T) {
	h, st, api := setupHandler(t)
	if _, err := st.CreateRule(store.Rule{
		Name: "直接移出", Pattern: "恶劣词", MatchType: "contains",
		Action: "recall_kick", Enabled: true,
	}); err != nil {
		t.Fatalf("create rule: %v", err)
	}
	list, err := st.ListRules()
	if err != nil {
		t.Fatalf("list rules: %v", err)
	}
	if err := h.engine.Reload(list); err != nil {
		t.Fatalf("reload: %v", err)
	}

	h.HandleGroupMessage(testMessage("KICK1", "恶劣词", "member", "MEMBER_RULE_KICK"))

	deleted, muted, _ := api.counts()
	api.mu.Lock()
	kicked := append([]string(nil), api.kicked...)
	api.mu.Unlock()
	if deleted != 1 || muted != 0 {
		t.Errorf("deleted=%d muted=%d", deleted, muted)
	}
	if len(kicked) != 1 || kicked[0] != "MEMBER_RULE_KICK" {
		t.Errorf("kicked = %v", kicked)
	}

	entries, _, err := st.ListLogs(store.LogQuery{Kind: "keyword", Limit: 10})
	if err != nil || len(entries) != 1 {
		t.Fatalf("keyword logs = %+v err=%v", entries, err)
	}
	if entries[0].Action != "recall_kick" {
		t.Errorf("log action = %q", entries[0].Action)
	}
	if systemLogs, _, _ := st.ListLogs(store.LogQuery{Kind: "system", Limit: 10}); len(systemLogs) != 0 {
		t.Errorf("rule kick should not also trigger escalation, system logs=%+v", systemLogs)
	}
}

func TestRecallMute(t *testing.T) {
	h, _, api := setupHandler(t)
	before := time.Now()
	h.HandleGroupMessage(testMessage("MSG7", "刷单兼职", "member", "MEMBER_OPENID_A"))

	deleted, muted, sent := api.counts()
	sent += api.markdownCount()
	if deleted != 1 || muted != 1 || sent != 0 {
		t.Fatalf("deleted=%d muted=%d notices=%d", deleted, muted, sent)
	}
	call, ok := api.lastMute()
	if !ok || call.member != "MEMBER_OPENID_A" || call.group != "GROUP_OPENID_1" {
		t.Fatalf("mute call = %+v", call)
	}
	if d := call.until.Sub(before); d < 110*time.Second || d > 130*time.Second {
		t.Errorf("mute duration = %v, want ~120s", d)
	}
}

func TestImageOCRKeywordViolation(t *testing.T) {
	h, st, api := setupHandler(t)
	enableTestImageOCR(h, "扫码加微信领取优惠")

	h.HandleGroupMessage(imageMessage("IMG1", "member", "MEMBER_OPENID_A"))

	if deleted, _, sent := api.counts(); deleted != 1 || sent+api.markdownCount() != 0 {
		t.Fatalf("deleted=%d notices=%d, want 1/0", deleted, sent+api.markdownCount())
	}
	logs, total, err := st.ListLogs(store.LogQuery{Limit: 10})
	if err != nil {
		t.Fatalf("list logs: %v", err)
	}
	if total != 1 || logs[0].Kind != "image" || !logs[0].OK {
		t.Errorf("log = %+v total=%d", logs, total)
	}
}

func TestImageOCRCleanPasses(t *testing.T) {
	h, _, api := setupHandler(t)
	enableTestImageOCR(h, "今天天气不错适合出游")

	h.HandleGroupMessage(imageMessage("IMG2", "member", "MEMBER_OPENID_A"))

	if deleted, _, sent := api.counts(); deleted != 0 || sent != 0 {
		t.Errorf("clean image handled: deleted=%d sent=%d", deleted, sent)
	}
}

func TestImageOCRErrorFailOpen(t *testing.T) {
	h, _, api := setupHandler(t)
	fake := &fakeOCR{err: staticErr("ocr boom")}
	h.EnableImageOCR(fake, config.ImageModeration{Enabled: true, Action: "recall_warn", MuteSeconds: 600})

	h.HandleGroupMessage(imageMessage("IMG3", "member", "MEMBER_OPENID_A"))

	if deleted, _, sent := api.counts(); deleted != 0 || sent != 0 {
		t.Errorf("ocr error should fail open: deleted=%d sent=%d", deleted, sent)
	}
}

func TestImageCheckDisabledPerGroup(t *testing.T) {
	h, st, api := setupHandler(t)
	enableTestImageOCR(h, "加微信")
	g, _, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil {
		t.Fatalf("get group: %v", err)
	}
	g.ImageCheck = false
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}

	h.HandleGroupMessage(imageMessage("IMG4", "member", "MEMBER_OPENID_A"))

	if deleted, _, sent := api.counts(); deleted != 0 || sent != 0 {
		t.Errorf("image check disabled but handled: deleted=%d sent=%d", deleted, sent)
	}
}

func TestAIAdVerdictRecalls(t *testing.T) {
	h, st, api := setupHandler(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer sk-test" {
			t.Errorf("authorization = %q", got)
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"is_ad\":true,\"category\":\"广告\",\"confidence\":0.9,\"reason\":\"招揽加微信\"}"}}]}`)
	}))
	defer srv.Close()

	mgr := ai.NewManager(nil)
	mgr.Update(ai.Config{Enabled: true, BaseURL: srv.URL, APIKey: "sk-test", Model: "deepseek-chat", MinLength: 1, DailyLimit: 10})
	h.EnableAI(mgr)

	settings, err := st.GetSettings()
	if err != nil {
		t.Fatalf("get settings: %v", err)
	}
	settings.AIAction = "recall"
	settings.AITimeout = 5
	settings.AIMinLength = 1
	if err := st.SaveSettings(settings); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	setGroupAI(t, st, true)

	h.HandleGroupMessage(testMessage("AI1", "有没有便宜的 GPT 账号渠道", "member", "MEMBER_OPENID_A"))

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if deleted, _, _ := api.counts(); deleted == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if deleted, muted, sent := api.counts(); deleted != 1 || muted != 0 || sent+api.markdownCount() != 0 {
		t.Fatalf("deleted=%d muted=%d notices=%d", deleted, muted, sent+api.markdownCount())
	}
	logs, total, err := st.ListLogs(store.LogQuery{Limit: 10})
	if err != nil {
		t.Fatalf("list logs: %v", err)
	}
	if total != 1 || logs[0].Kind != "ai" || !logs[0].OK {
		t.Errorf("logs = %+v total=%d", logs, total)
	}
}

func TestAIOnSkipsLocalRules(t *testing.T) {
	h, st, api := setupHandler(t)
	// 模型判定正常；消息本身含本地关键词规则「加微信」，AI 模式下不应触发本地规则。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"is_ad\":false,\"category\":\"正常\",\"confidence\":0.8,\"reason\":\"正常讨论\"}"}}]}`)
	}))
	defer srv.Close()
	mgr := ai.NewManager(nil)
	mgr.Update(ai.Config{Enabled: true, BaseURL: srv.URL, APIKey: "sk", MinLength: 1})
	h.EnableAI(mgr)
	setGroupAI(t, st, true)

	h.HandleGroupMessage(testMessage("AI3", "有人说加微信是诈骗手段，注意防范", "member", "MEMBER_OPENID_A"))
	time.Sleep(300 * time.Millisecond)

	if deleted, _, _ := api.counts(); deleted != 0 {
		t.Errorf("local rule should be skipped when AI succeeds: deleted=%d", deleted)
	}
	if _, total, err := st.ListAILogs(store.AILogQuery{Limit: 10}); err != nil || total != 0 {
		t.Errorf("normal verdict should not create AI log: total=%d err=%v", total, err)
	}
}

func TestAIFailureFallsBackToLocal(t *testing.T) {
	h, st, api := setupHandler(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		io.WriteString(w, `{"error":{"message":"upstream boom"}}`)
	}))
	defer srv.Close()
	mgr := ai.NewManager(nil)
	mgr.Update(ai.Config{Enabled: true, BaseURL: srv.URL, APIKey: "sk", MinLength: 1})
	h.EnableAI(mgr)
	setGroupAI(t, st, true)

	h.HandleGroupMessage(testMessage("AI4", "有人加微信吗", "member", "MEMBER_OPENID_A"))

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if deleted, _, _ := api.counts(); deleted == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if deleted, _, _ := api.counts(); deleted != 1 {
		t.Fatalf("fallback local rule should recall: deleted=%d", deleted)
	}
	if _, total, err := st.ListAILogs(store.AILogQuery{Limit: 10}); err != nil || total != 0 {
		t.Errorf("failed AI call should not create AI log: total=%d err=%v", total, err)
	}
	logs, _, err := st.ListLogs(store.LogQuery{Limit: 10})
	if err != nil || len(logs) != 1 {
		t.Fatalf("logs = %+v err = %v", logs, err)
	}
	if logs[0].Kind != "keyword" {
		t.Errorf("fallback kind = %q, want keyword", logs[0].Kind)
	}
}

func TestAIDisabledSkipsCall(t *testing.T) {
	h, _, api := setupHandler(t)
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"is_ad\":true}"}}]}`)
	}))
	defer srv.Close()

	mgr := ai.NewManager(nil)
	mgr.Update(ai.Config{Enabled: true, BaseURL: srv.URL, APIKey: "sk", MinLength: 1})
	h.EnableAI(mgr)

	// 群未开启 AI 检测（默认关闭）。
	h.HandleGroupMessage(testMessage("AI2", "正常讨论技术问题", "member", "MEMBER_OPENID_A"))
	time.Sleep(150 * time.Millisecond)
	if atomic.LoadInt32(&calls) != 0 {
		t.Errorf("AI called while group AI check off: %d", calls)
	}
	if deleted, _, _ := api.counts(); deleted != 0 {
		t.Errorf("deleted = %d", deleted)
	}
}

func TestVideoCheckRecallsVideo(t *testing.T) {
	h, st, api := setupHandler(t)

	// 默认关闭时不处理视频。
	h.HandleGroupMessage(videoMessage("VIDEO_OFF", "member", "MEMBER_OPENID_A"))
	if deleted, _, _ := api.counts(); deleted != 0 {
		t.Fatalf("video recalled while switch off: %d", deleted)
	}

	g, found, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil || !found {
		t.Fatalf("get group: found=%v err=%v", found, err)
	}
	g.VideoCheck = true
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}

	h.HandleGroupMessage(videoMessage("VIDEO_ON", "member", "MEMBER_OPENID_A"))
	if deleted, muted, sent := api.counts(); deleted != 1 || muted != 0 || sent+api.markdownCount() != 0 {
		t.Fatalf("deleted=%d muted=%d notices=%d", deleted, muted, sent+api.markdownCount())
	}
	logs, total, err := st.ListLogs(store.LogQuery{Limit: 10, Kind: "video"})
	if err != nil || total != 1 || len(logs) != 1 {
		t.Fatalf("logs: total=%d err=%v", total, err)
	}
	if logs[0].Kind != "video" || !logs[0].OK || logs[0].Action != "recall" {
		t.Errorf("log = %+v", logs[0])
	}
}

func TestVideoFirstFrameAICheck(t *testing.T) {
	h, st, api := setupHandler(t)
	frames := &fakeFrames{data: []byte("fake-jpeg"), mime: "image/jpeg"}
	h.EnableVideoFrames(frames)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"is_ad\":true,\"category\":\"恶心\",\"confidence\":0.9,\"reason\":\"视频首帧为粪便图片\"}"}}]}`)
	}))
	defer srv.Close()
	mgr := ai.NewManager(nil)
	mgr.Update(ai.Config{
		Enabled: true, BaseURL: srv.URL, APIKey: "sk", Model: "deepseek-chat",
		VisionEnabled: true, VisionModel: "deepseek-flash", VisionDetail: "low",
		MinLength: 1, DailyLimit: 10,
	})
	h.EnableAI(mgr)

	settings, _ := st.GetSettings()
	settings.AIAction = "recall"
	settings.AITimeout = 5
	if err := st.SaveSettings(settings); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	setGroupAI(t, st, true)

	ev := videoMessage("VIDEO_FRAME", "member", "MEMBER_OPENID_A")
	ev.Attachments[0].URL = "https://example.com/poop.mp4"
	h.HandleGroupMessage(ev)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if deleted, _, _ := api.counts(); deleted == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if deleted, muted, sent := api.counts(); deleted != 1 || muted != 0 || sent+api.markdownCount() != 0 {
		t.Fatalf("deleted=%d muted=%d notices=%d", deleted, muted, sent+api.markdownCount())
	}
	if len(frames.urls) != 1 || frames.urls[0] != ev.Attachments[0].URL {
		t.Errorf("frame urls = %v", frames.urls)
	}
	aiLogs, total, err := st.ListAILogs(store.AILogQuery{Kind: "video"})
	if err != nil || total != 1 || len(aiLogs) != 1 {
		t.Fatalf("ai logs: total=%d err=%v", total, err)
	}
	if rec := aiLogs[0]; rec.Category != "恶心" || !rec.IsAd {
		t.Errorf("ai log = %+v", rec)
	}
}

func TestGroupCardRecalls(t *testing.T) {
	h, st, api := setupHandler(t)
	g, found, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil || !found {
		t.Fatalf("get group: found=%v err=%v", found, err)
	}
	g.GroupCardCheck = true
	g.AICheck = false
	g.KeywordCheck = false
	g.BlockLinks = false
	g.ImageCheck = false
	g.NicknameCheck = false
	g.FloodCheck = false
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}

	card := testMessage("CARD1", "", "member", "MEMBER_OPENID_A")
	card.MessageType = 3
	card.ARKData = &qq.ARKData{
		ArkType: "contact_card",
		ArkName: "好友名片",
		Prompt:  "群名片: 全网低价Ai订阅交流",
		Fields: map[string]any{
			"tag":      "群名片",
			"nickname": "全网低价Ai订阅交流",
			"avatar":   "https://p.qlogo.cn/gh/1136104132/1136104132_1/100",
			"jump_url": "mqqapi://card/show_pslcard?card_type=group&uin=1136104132",
		},
	}
	h.HandleGroupMessage(card)

	api.mu.Lock()
	if len(api.deleted) != 1 || api.deleted[0] != "CARD1" {
		t.Errorf("deleted = %v", api.deleted)
	}
	api.mu.Unlock()

	entry, _, err := st.ListLogs(store.LogQuery{Kind: "card", Limit: 10})
	if err != nil {
		t.Fatalf("list logs: %v", err)
	}
	if len(entry) != 1 || entry[0].Kind != "card" || !strings.Contains(entry[0].Detail, "全网低价Ai订阅交流") ||
		!strings.Contains(entry[0].Detail, "1136104132") {
		t.Errorf("log = %+v", entry)
	}

	// 关闭开关后不再拦截。
	g.GroupCardCheck = false
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}
	second := testMessage("CARD2", "", "member", "MEMBER_OPENID_B")
	second.MessageType = 3
	second.Content = "[卡片消息] 好友名片\n摘要: 群名片: 测试群"
	h.HandleGroupMessage(second)
	api.mu.Lock()
	defer api.mu.Unlock()
	if len(api.deleted) != 1 {
		t.Errorf("card should not be recalled when disabled, deleted=%v", api.deleted)
	}
}

func TestImageVisionRecallsWithoutOCR(t *testing.T) {
	h, st, api := setupHandler(t)
	// 不启用本地 OCR，仅靠 AI 视觉。
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"is_ad\":true,\"category\":\"广告\",\"confidence\":0.9,\"reason\":\"图中含引流二维码\"}"}}]}`)
	}))
	defer srv.Close()
	mgr := ai.NewManager(nil)
	mgr.Update(ai.Config{
		Enabled: true, BaseURL: srv.URL, APIKey: "sk", Model: "deepseek-chat",
		VisionEnabled: true, VisionModel: "deepseek-flash", VisionDetail: "low",
		MinLength: 1, DailyLimit: 10,
	})
	h.EnableAI(mgr)

	imgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("\x89PNG\r\n\x1a\n" + strings.Repeat("x", 64)))
	}))
	defer imgSrv.Close()

	settings, _ := st.GetSettings()
	settings.AIAction = "recall"
	settings.AITimeout = 5
	if err := st.SaveSettings(settings); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	setGroupAI(t, st, true)

	ev := imageMessage("IMG_AI", "member", "MEMBER_OPENID_A")
	ev.Attachments[0].URL = imgSrv.URL + "/a.png"
	h.HandleGroupMessage(ev)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if deleted, _, _ := api.counts(); deleted == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if deleted, muted, sent := api.counts(); deleted != 1 || muted != 0 || sent+api.markdownCount() != 0 {
		t.Fatalf("deleted=%d muted=%d notices=%d", deleted, muted, sent+api.markdownCount())
	}
	logs, _, err := st.ListLogs(store.LogQuery{Limit: 10})
	if err != nil || len(logs) != 1 {
		t.Fatalf("logs = %+v err = %v", logs, err)
	}
	if logs[0].Kind != "ai" || !logs[0].OK {
		t.Errorf("log = %+v", logs[0])
	}
	aiLogs, total, err := st.ListAILogs(store.AILogQuery{Kind: "image"})
	if err != nil || total != 1 || len(aiLogs) != 1 {
		t.Fatalf("ai logs: total=%d err=%v", total, err)
	}
	rec := aiLogs[0]
	if rec.Action != "recall" || !rec.IsAd || !rec.OK || rec.Model != "deepseek-flash" {
		t.Errorf("ai log = %+v", rec)
	}
	if !strings.Contains(rec.Request, "bytes omitted") {
		t.Errorf("request should redact image base64: %s", rec.Request)
	}
	if rec.Content == "" {
		t.Errorf("violation should record original message content")
	}
}

func TestImageVisionRecallsDisgustingImage(t *testing.T) {
	h, st, api := setupHandler(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"is_ad\":true,\"category\":\"恶心\",\"confidence\":0.95,\"reason\":\"图中为粪便/排泄物\"}"}}]}`)
	}))
	defer srv.Close()
	mgr := ai.NewManager(nil)
	mgr.Update(ai.Config{
		Enabled: true, BaseURL: srv.URL, APIKey: "sk", Model: "deepseek-chat",
		VisionEnabled: true, VisionModel: "deepseek-flash", VisionDetail: "low",
		MinLength: 1, DailyLimit: 10,
	})
	h.EnableAI(mgr)

	imgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		w.Write([]byte("\x89PNG\r\n\x1a\n" + strings.Repeat("x", 64)))
	}))
	defer imgSrv.Close()

	settings, _ := st.GetSettings()
	settings.AIAction = "recall"
	settings.AITimeout = 5
	if err := st.SaveSettings(settings); err != nil {
		t.Fatalf("save settings: %v", err)
	}
	setGroupAI(t, st, true)

	ev := imageMessage("IMG_DISGUST", "member", "MEMBER_OPENID_A")
	ev.Attachments[0].URL = imgSrv.URL + "/poop.png"
	h.HandleGroupMessage(ev)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if deleted, _, _ := api.counts(); deleted == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if deleted, muted, sent := api.counts(); deleted != 1 || muted != 0 || sent+api.markdownCount() != 0 {
		t.Fatalf("deleted=%d muted=%d notices=%d", deleted, muted, sent+api.markdownCount())
	}
	aiLogs, total, err := st.ListAILogs(store.AILogQuery{Kind: "image"})
	if err != nil || total != 1 || len(aiLogs) != 1 {
		t.Fatalf("ai logs: total=%d err=%v", total, err)
	}
	if rec := aiLogs[0]; rec.Category != "恶心" || !rec.IsAd {
		t.Errorf("ai log = %+v", rec)
	}
	logs, _, err := st.ListLogs(store.LogQuery{Limit: 10})
	if err != nil || len(logs) != 1 {
		t.Fatalf("logs = %+v err = %v", logs, err)
	}
	if logs[0].Kind != "ai" || !strings.Contains(logs[0].Detail, "恶心") {
		t.Errorf("log = %+v", logs[0])
	}
}

func TestAIRespectsDisabledScopes(t *testing.T) {
	h, st, api := setupHandler(t)
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"is_ad\":true,\"category\":\"广告\",\"confidence\":0.9,\"reason\":\"测试\"}"}}]}`)
	}))
	defer srv.Close()
	mgr := ai.NewManager(nil)
	mgr.Update(ai.Config{Enabled: true, BaseURL: srv.URL, APIKey: "sk", MinLength: 1,
		VisionEnabled: true, VisionModel: "deepseek-flash"})
	h.EnableAI(mgr)
	setGroupAI(t, st, true)

	// 关闭图片检测：图片不应送审，也不应撤回。
	g, _, _ := st.GetGroup("GROUP_OPENID_1")
	g.ImageCheck = false
	g.KeywordCheck = false
	g.BlockLinks = false
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}
	h.HandleGroupMessage(imageMessage("AI_SCOPE_1", "member", "MEMBER_OPENID_A"))
	time.Sleep(150 * time.Millisecond)
	if deleted, _, _ := api.counts(); deleted != 0 {
		t.Errorf("image scope off but deleted=%d", deleted)
	}

	// 文本与链接检测都关闭：文本不应送审。
	h.HandleGroupMessage(testMessage("AI_SCOPE_2", "扫码加微信 abc123", "member", "MEMBER_OPENID_A"))
	time.Sleep(150 * time.Millisecond)
	if deleted, _, _ := api.counts(); deleted != 0 {
		t.Errorf("text scope off but deleted=%d", deleted)
	}
	if got := atomic.LoadInt32(&calls); got != 0 {
		t.Errorf("AI called with all scopes off: %d", got)
	}

	// 打开关键词检测：恢复送审。
	g.KeywordCheck = true
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}
	h.HandleGroupMessage(testMessage("AI_SCOPE_3", "扫码加微信 abc123", "member", "MEMBER_OPENID_A"))
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if deleted, _, _ := api.counts(); deleted == 1 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if deleted, _, _ := api.counts(); deleted != 1 {
		t.Fatalf("keyword scope on but deleted=%d", deleted)
	}
}

func TestViolationCountEscalatesToMute(t *testing.T) {
	h, st, api := setupHandler(t)
	g, _, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil {
		t.Fatalf("get group: %v", err)
	}
	g.ViolationLimit = 2
	g.ViolationAction = "mute"
	g.ViolationMuteSeconds = 120
	g.ViolationWindowHours = 24
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}

	// 第 1 次违规：仅提醒与撤回，不触发禁言。
	h.HandleGroupMessage(testMessage("ESC1", "有人加微信吗", "member", "MEMBER_ESC"))
	if _, muted, _ := api.counts(); muted != 0 {
		t.Fatalf("first violation should not mute, muted=%d", muted)
	}

	// 第 2 次违规：达到上限，触发禁言。
	h.HandleGroupMessage(testMessage("ESC2", "有人加微信吗", "member", "MEMBER_ESC"))
	deleted, muted, sent := api.counts()
	sent += api.markdownCount()
	if deleted != 2 || muted != 1 || sent != 0 {
		t.Fatalf("deleted=%d muted=%d notices=%d", deleted, muted, sent)
	}

	logs, _, err := st.ListLogs(store.LogQuery{Kind: "system", Limit: 10})
	if err != nil || len(logs) != 1 {
		t.Fatalf("system logs = %+v err=%v", logs, err)
	}
	if !strings.Contains(logs[0].Detail, "违规累计 2 次") || !logs[0].OK {
		t.Errorf("system log = %+v", logs[0])
	}
}

func TestViolationCountEscalatesToKick(t *testing.T) {
	h, st, api := setupHandler(t)
	g, _, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil {
		t.Fatalf("get group: %v", err)
	}
	g.ViolationLimit = 1
	g.ViolationAction = "kick"
	g.ViolationWindowHours = 24
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}

	h.HandleGroupMessage(testMessage("KICK1", "有人加微信吗", "member", "MEMBER_KICK"))

	if len(api.kicked) != 1 || api.kicked[0] != "MEMBER_KICK" {
		t.Fatalf("kicked = %v", api.kicked)
	}
	logs, _, err := st.ListLogs(store.LogQuery{Kind: "system", Limit: 10})
	if err != nil || len(logs) != 1 || !strings.Contains(logs[0].Detail, "已移出群聊") {
		t.Fatalf("system logs = %+v err=%v", logs, err)
	}
}

func TestStatusCommandNameParsing(t *testing.T) {
	cases := map[string]string{
		"#status":                              statusCommand,
		"  #STATUS  ":                          statusCommand,
		"<@!BOT> #status":                      statusCommand,
		"<qqbot-at-user id=\"BOT\" /> #status": statusCommand,
		"#status 看看":                           statusCommand,
		"帮我看下 #status":                         "",
		"普通聊天":                                 "",
	}
	for input, want := range cases {
		if got := commandName(input); got != want {
			t.Errorf("commandName(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestStatusCommandForCommandAdmin(t *testing.T) {
	h, st, api := setupHandler(t)
	g, _, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil {
		t.Fatalf("get group: %v", err)
	}
	g.CommandAdmins = []string{"MEMBER_STATUS"}
	g.CommandAllowGroupAdmins = false
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}

	h.HandleGroupMessage(testMessage("CMD1", "#status", "member", "MEMBER_STATUS"))

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if api.imageCount() > 0 || api.markdownCount() > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if img, ok := api.lastImage(); ok {
		if img.replyTo != "CMD1" || img.sequence != 1 || img.filename != "status.png" || img.size < 1000 {
			t.Errorf("status image = %+v", img)
		}
		return
	}
	msg, ok := api.lastMarkdown()
	if !ok {
		t.Fatal("status command should reply with image or markdown")
	}
	for _, want := range []string{"守护者群管运行状态", "运行时长", "本群检测", "撤回", "服务器", "CPU", "内存", "磁盘"} {
		if !strings.Contains(msg.content, want) {
			t.Errorf("markdown missing %q", want)
		}
	}
	if strings.Contains(msg.content, "\n# ") {
		t.Errorf("markdown should avoid oversized headings: %s", msg.content)
	}
	for _, line := range strings.Split(strings.TrimSpace(msg.content), "\n") {
		if line != "" && !strings.HasPrefix(line, ">") {
			t.Errorf("all status lines should be blockquoted, got %q", line)
		}
	}
	if msg.replyTo != "CMD1" {
		t.Errorf("replyTo = %q", msg.replyTo)
	}
}

func TestBuildStatusMarkdown(t *testing.T) {
	now := time.Date(2026, 12, 9, 13, 29, 4, 0, time.Local)
	group := store.GroupConfig{Name: "测试群"}
	stats := store.GroupStats{Total: 100, Recalls: 80, Today: 12, Keyword: 50, Link: 20, Image: 10, AI: 15, Nickname: 5}
	info := sysinfo.Info{
		CPUModel: "Test CPU", CPUCores: 8, CPUPercent: 12.5,
		Load1: 0.4, Load5: 0.5, Load15: 0.6,
		MemTotal: 16 << 30, MemAvailable: 8 << 30,
		DiskTotal: 100 << 30, DiskUsed: 40 << 30,
		Uptime: 48 * time.Hour,
	}
	md := buildStatusMarkdown(now.Add(-24*time.Hour), now, group, stats, info)
	for _, want := range []string{"守护者群管运行状态", "运行时长", "本群检测", "撤回成功", "服务器", "CPU", "内存", "磁盘"} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q", want)
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(md), "\n") {
		if line != "" && !strings.HasPrefix(line, ">") {
			t.Errorf("all status lines should be blockquoted, got %q", line)
		}
	}
}

func TestStatusCommandDeniedForNormalMember(t *testing.T) {
	h, st, api := setupHandler(t)
	g, _, _ := st.GetGroup("GROUP_OPENID_1")
	g.CommandAdmins = []string{"MEMBER_STATUS"}
	g.CommandAllowGroupAdmins = false
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}

	h.HandleGroupMessage(testMessage("CMD2", "#status", "member", "MEMBER_NORMAL"))

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, _, sent := api.counts(); sent > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	notice, ok := api.lastNotice()
	if !ok {
		t.Fatal("non-admin should receive permission notice")
	}
	if !strings.Contains(notice.content, "仅本群管理员") {
		t.Errorf("notice = %q", notice.content)
	}
}

func TestStatusCommandAllowsGroupAdminRole(t *testing.T) {
	h, _, api := setupHandler(t)
	h.HandleGroupMessage(testMessage("CMD3", "#status", "admin", "MEMBER_UNKNOWN"))

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if api.imageCount() > 0 || api.markdownCount() > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if api.imageCount() == 0 && api.markdownCount() == 0 {
		t.Fatal("group admin should be allowed by default")
	}
}

func TestMemberAddedWelcome(t *testing.T) {
	h, st, api := setupHandler(t)
	const groupID = "GROUP_OPENID_1"
	if err := st.SaveWelcome(groupID, store.WelcomeConfig{Enabled: true, Text: "欢迎加入本群"}); err != nil {
		t.Fatalf("save welcome: %v", err)
	}

	h.HandleMemberAdded(qq.GroupMemberAdd{GroupOpenID: groupID, MemberOpenID: "NEW_MEMBER_1"})
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if api.markdownCount() > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	msg, ok := api.lastMarkdown()
	if !ok {
		t.Fatal("member should receive welcome markdown")
	}
	if msg.replyTo != "" {
		t.Errorf("welcome should be active message, replyTo=%q", msg.replyTo)
	}
	if !strings.Contains(msg.content, `<qqbot-at-user id="NEW_MEMBER_1" />`) ||
		!strings.Contains(msg.content, "欢迎加入本群") {
		t.Errorf("welcome content = %q", msg.content)
	}

	// 同一成员重复事件不应重复欢迎。
	h.HandleMemberAdded(qq.GroupMemberAdd{GroupOpenID: groupID, MemberOpenID: "NEW_MEMBER_1"})
	time.Sleep(120 * time.Millisecond)
	if got := api.markdownCount(); got != 1 {
		t.Errorf("duplicate welcome count = %d", got)
	}

	// 带图片的欢迎。
	if err := st.SaveWelcomeImage(groupID, "image/png", "welcome.png", []byte("welcome-image")); err != nil {
		t.Fatalf("save welcome image: %v", err)
	}
	h.HandleMemberAdded(qq.GroupMemberAdd{GroupOpenID: groupID, MemberOpenID: "NEW_MEMBER_2"})
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if api.imageCount() > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	img, ok := api.lastImage()
	if !ok || img.filename != "welcome.png" || img.replyTo != "" || img.size != len("welcome-image") {
		t.Errorf("welcome image = %+v ok=%v", img, ok)
	}

	// 文字留空但有图片时，只发 @ + 图片，不补默认语。
	if err := st.SaveWelcome(groupID, store.WelcomeConfig{Enabled: true, Text: "  "}); err != nil {
		t.Fatalf("save empty welcome: %v", err)
	}
	h.HandleMemberAdded(qq.GroupMemberAdd{GroupOpenID: groupID, MemberOpenID: "NEW_MEMBER_EMPTY"})
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if api.markdownCount() > 2 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	msg, ok = api.lastMarkdown()
	if !ok {
		t.Fatal("empty text should still send mention")
	}
	if msg.content != `<qqbot-at-user id="NEW_MEMBER_EMPTY" />` {
		t.Errorf("empty welcome content = %q", msg.content)
	}
	if got := api.imageCount(); got != 2 {
		t.Errorf("empty text image count = %d", got)
	}

	// 关闭欢迎后不再发送。
	if err := st.SaveWelcome(groupID, store.WelcomeConfig{Enabled: false, Text: "欢迎加入本群"}); err != nil {
		t.Fatalf("disable welcome: %v", err)
	}
	h.HandleMemberAdded(qq.GroupMemberAdd{GroupOpenID: groupID, MemberOpenID: "NEW_MEMBER_3"})
	time.Sleep(150 * time.Millisecond)
	if got := api.markdownCount(); got != 3 {
		t.Errorf("disabled welcome markdown count = %d", got)
	}
	if got := api.imageCount(); got != 2 {
		t.Errorf("disabled welcome image count = %d", got)
	}
}

func TestAICardMessageCombinesTextAndLink(t *testing.T) {
	h, st, api := setupHandler(t)
	var calls int32
	var payload string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		var body struct {
			Messages []struct {
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		if len(body.Messages) > 1 {
			payload = string(body.Messages[1].Content)
		}
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"is_ad\":false,\"category\":\"正常\"}"}}]}`)
	}))
	defer srv.Close()

	mgr := ai.NewManager(nil)
	mgr.Update(ai.Config{Enabled: true, BaseURL: srv.URL, APIKey: "sk", MinLength: 1})
	h.EnableAI(mgr)

	g, _, _ := st.GetGroup("GROUP_OPENID_1")
	g.AICheck = true
	g.KeywordCheck = true
	g.BlockLinks = true
	g.ImageCheck = false
	g.QzoneCheck = false // 本用例验证卡片文字送审，关闭空间硬检测
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}

	ev := testMessage("CARD1", "", "member", "MEMBER_OPENID_A")
	ev.ARKData = &qq.ARKData{
		Prompt:  "空间相册",
		ArkName: "空间相册",
		Fields: map[string]any{
			"title":    "在，卧，室",
			"desc":     "分享一个相册",
			"jump_url": "https://example.com/album/1",
			"preview":  "https://cdn.example.com/p.jpg",
		},
	}
	h.HandleGroupMessage(ev)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if atomic.LoadInt32(&calls) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if atomic.LoadInt32(&calls) != 1 {
		t.Fatalf("card text should be sent in one request, calls=%d", calls)
	}
	for _, want := range []string{"空间相册", "在，卧，室", "example.com"} {
		if !strings.Contains(payload, want) {
			t.Errorf("AI input missing %q: %s", want, payload)
		}
	}
	if deleted, _, _ := api.counts(); deleted != 0 {
		t.Errorf("normal card should not be recalled, deleted=%d", deleted)
	}
}

func TestQzoneShareRecalls(t *testing.T) {
	h, st, api := setupHandler(t)
	g, found, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil || !found {
		t.Fatalf("get group: found=%v err=%v", found, err)
	}
	g.QzoneCheck = true
	g.GroupCardCheck = false
	g.AICheck = false
	g.KeywordCheck = false
	g.BlockLinks = false
	g.ImageCheck = false
	g.NicknameCheck = false
	g.FloodCheck = false
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}

	// 空间说说：跳转地址是 mqqapi 内部协议，普通链接检测抓不到。
	share := testMessage("QZONE1", "[分享]空间说说", "member", "MEMBER_OPENID_A")
	share.MessageType = 3
	share.ARKData = &qq.ARKData{
		Prompt: "[分享]空间说说",
		Fields: map[string]any{
			"tag":      "QQ空间",
			"title":    "分享了一条说说",
			"desc":     "今天出去玩",
			"jump_url": "mqqapi://qzoneschema/?schema=bXF6b25lOi8vYXJvdXNlL2RldGFpbD9hcHBpZD0zMTE=",
		},
	}
	h.HandleGroupMessage(share)

	// 空间相册：h5.qzone.qq.com 地址。
	album := testMessage("QZONE2", "", "member", "MEMBER_OPENID_B")
	album.MessageType = 3
	album.ARKData = &qq.ARKData{
		Prompt: "空间相册",
		Fields: map[string]any{
			"title":    "在，卧，室",
			"desc":     "分享一个相册",
			"jump_url": "https://h5.qzone.qq.com/mqzone/detail?id=1",
		},
	}
	h.HandleGroupMessage(album)

	api.mu.Lock()
	if len(api.deleted) != 2 || api.deleted[0] != "QZONE1" || api.deleted[1] != "QZONE2" {
		t.Errorf("deleted = %v", api.deleted)
	}
	api.mu.Unlock()

	entry, _, err := st.ListLogs(store.LogQuery{Kind: "qzone", Limit: 10})
	if err != nil {
		t.Fatalf("list logs: %v", err)
	}
	if len(entry) != 2 || !strings.Contains(entry[0].Detail, "QQ 空间") {
		t.Errorf("qzone logs = %+v", entry)
	}

	// 关闭开关后不再拦截。
	g.QzoneCheck = false
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}
	third := testMessage("QZONE3", "[分享]空间说说", "member", "MEMBER_OPENID_C")
	third.MessageType = 3
	h.HandleGroupMessage(third)
	api.mu.Lock()
	defer api.mu.Unlock()
	if len(api.deleted) != 2 {
		t.Errorf("qzone share should not be recalled when disabled, deleted=%v", api.deleted)
	}
}

func TestLinkBlockedEvenWhenAINormal(t *testing.T) {
	h, st, api := setupHandler(t)
	var aiCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&aiCalls, 1)
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"is_ad\":false,\"category\":\"正常\",\"confidence\":0.2,\"reason\":\"正常分享链接\"}"}}]}`)
	}))
	defer srv.Close()
	mgr := ai.NewManager(nil)
	mgr.Update(ai.Config{
		Enabled: true, BaseURL: srv.URL, APIKey: "sk", Model: "chat-model",
		Timeout: 5 * time.Second, MinLength: 1,
	})
	h.EnableAI(mgr)

	g, found, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil || !found {
		t.Fatalf("get group: found=%v err=%v", found, err)
	}
	g.AICheck = true
	g.BlockLinks = true
	g.KeywordCheck = false
	g.ImageCheck = false
	g.NicknameCheck = false
	g.FloodCheck = false
	g.GroupCardCheck = false
	g.QzoneCheck = false
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}

	// AI 认为只是普通链接时，「禁止链接」仍应硬性撤回。
	h.HandleGroupMessage(testMessage("ZHLINK", "https://www.zhihu.com/question/2106319206799127555", "member", "MEMBER_OPENID_A"))
	api.mu.Lock()
	deleted := len(api.deleted)
	api.mu.Unlock()
	if deleted != 1 {
		t.Fatalf("blocked link should be recalled before AI, deleted=%d", deleted)
	}
	if got := atomic.LoadInt32(&aiCalls); got != 0 {
		t.Errorf("AI should not be called for a blocked link, calls=%d", got)
	}

	entries, _, err := st.ListLogs(store.LogQuery{Kind: "link", Limit: 10})
	if err != nil || len(entries) != 1 || !strings.Contains(entries[0].Detail, "zhihu.com") {
		t.Errorf("link log = %+v err=%v", entries, err)
	}
}

func TestSecurityKeywordFollowsSwitch(t *testing.T) {
	h, st, api := setupHandler(t)
	if _, err := st.CreateRule(store.Rule{
		Name: "灰产-渗透测试", Pattern: `(渗\s*透\s*(测\s*试|教\s*程))`,
		MatchType: "regex", Action: "recall", Enabled: true,
	}); err != nil {
		t.Fatalf("create rule: %v", err)
	}
	list, err := st.ListRules()
	if err != nil {
		t.Fatalf("list rules: %v", err)
	}
	if err := h.engine.Reload(list); err != nil {
		t.Fatalf("reload: %v", err)
	}

	var aiCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&aiCalls, 1)
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"is_ad\":false,\"category\":\"正常\"}"}}]}`)
	}))
	defer srv.Close()
	mgr := ai.NewManager(nil)
	mgr.Update(ai.Config{Enabled: true, BaseURL: srv.URL, APIKey: "sk", Model: "chat", Timeout: 5 * time.Second, MinLength: 1})
	h.EnableAI(mgr)

	g, found, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil || !found {
		t.Fatalf("get group: found=%v err=%v", found, err)
	}
	g.AICheck = true
	g.KeywordCheck = true
	g.KeywordFirst = false
	g.BlockLinks = false
	g.ImageCheck = false
	g.NicknameCheck = false
	g.FloodCheck = false
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}

	// 开关关闭：关键词跟随原逻辑，交给 AI，AI 判正常则不撤回。
	h.HandleGroupMessage(testMessage("PENTEST1", "内网渗透教程", "member", "MEMBER_OPENID_A"))
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if atomic.LoadInt32(&aiCalls) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	if deleted, _, _ := api.counts(); deleted != 0 {
		t.Errorf("switch off should not block before AI, deleted=%d", deleted)
	}
	if got := atomic.LoadInt32(&aiCalls); got != 1 {
		t.Fatalf("AI calls = %d, want 1", got)
	}

	// 开关打开：同一关键词立即撤回，不再调用 AI。
	g.KeywordFirst = true
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}
	h.HandleGroupMessage(testMessage("PENTEST2", "内网渗透教程", "member", "MEMBER_OPENID_B"))
	if deleted, _, _ := api.counts(); deleted != 1 {
		t.Errorf("switch on should recall keyword before AI, deleted=%d", deleted)
	}
	if got := atomic.LoadInt32(&aiCalls); got != 1 {
		t.Errorf("AI should not be called when switch is on, calls=%d", got)
	}
	entries, _, err := st.ListLogs(store.LogQuery{Kind: "keyword", Limit: 10})
	if err != nil || len(entries) == 0 || !strings.Contains(entries[0].Detail, "灰产-渗透测试") {
		t.Errorf("keyword log = %+v err=%v", entries, err)
	}
}

func TestKeywordFirstBeforeAI(t *testing.T) {
	h, st, api := setupHandler(t)
	var aiCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&aiCalls, 1)
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"is_ad\":false,\"category\":\"正常\"}"}}]}`)
	}))
	defer srv.Close()
	mgr := ai.NewManager(nil)
	mgr.Update(ai.Config{Enabled: true, BaseURL: srv.URL, APIKey: "sk", Model: "chat", Timeout: 5 * time.Second, MinLength: 1})
	h.EnableAI(mgr)

	g, found, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil || !found {
		t.Fatalf("get group: found=%v err=%v", found, err)
	}
	g.AICheck = true
	g.KeywordCheck = true
	g.KeywordFirst = true
	g.BlockLinks = false
	g.ImageCheck = false
	g.NicknameCheck = false
	g.FloodCheck = false
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}

	// 普通关键词在开关开启后也应先于 AI 执行。
	h.HandleGroupMessage(testMessage("KWF1", "加微信 abc123", "member", "MEMBER_OPENID_A"))
	if deleted, _, _ := api.counts(); deleted != 1 {
		t.Fatalf("keyword should be recalled before AI, deleted=%d", deleted)
	}
	if got := atomic.LoadInt32(&aiCalls); got != 0 {
		t.Errorf("AI should not be called when keyword matched first, calls=%d", got)
	}
	entries, _, err := st.ListLogs(store.LogQuery{Kind: "keyword", Limit: 10})
	if err != nil || len(entries) == 0 || !strings.Contains(entries[0].Detail, "广告") {
		t.Errorf("keyword log = %+v err=%v", entries, err)
	}
}

func TestKeywordAfterAIWhenNotFirst(t *testing.T) {
	h, st, api := setupHandler(t)
	var aiCalls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&aiCalls, 1)
		io.WriteString(w, `{"choices":[{"message":{"content":"{\"is_ad\":false,\"category\":\"正常\"}"}}]}`)
	}))
	defer srv.Close()
	mgr := ai.NewManager(nil)
	mgr.Update(ai.Config{Enabled: true, BaseURL: srv.URL, APIKey: "sk", Model: "chat", Timeout: 5 * time.Second, MinLength: 1})
	h.EnableAI(mgr)

	g, found, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil || !found {
		t.Fatalf("get group: found=%v err=%v", found, err)
	}
	g.AICheck = true
	g.KeywordCheck = true
	g.KeywordFirst = false
	g.BlockLinks = false
	g.ImageCheck = false
	g.NicknameCheck = false
	g.FloodCheck = false
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}

	h.HandleGroupMessage(testMessage("KWA1", "加微信 abc123", "member", "MEMBER_OPENID_A"))
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if atomic.LoadInt32(&aiCalls) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	if deleted, _, _ := api.counts(); deleted != 0 {
		t.Errorf("keyword should wait for AI when switch is off, deleted=%d", deleted)
	}
	if got := atomic.LoadInt32(&aiCalls); got != 1 {
		t.Errorf("AI calls = %d, want 1", got)
	}
}

func TestKickLimitRemovesMember(t *testing.T) {
	h, st, api := setupHandler(t)
	g, _, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil {
		t.Fatalf("get group: %v", err)
	}
	g.ViolationLimit = 0 // 关闭常规处置
	g.ViolationAction = "mute"
	g.KickLimit = 2 // 第 2 次直接踢
	g.ViolationWindowHours = 24
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}

	h.HandleGroupMessage(testMessage("KL1", "有人加微信吗", "member", "MEMBER_KL"))
	if len(api.kicked) != 0 {
		t.Fatalf("first violation should not kick: %v", api.kicked)
	}
	h.HandleGroupMessage(testMessage("KL2", "有人加微信吗", "member", "MEMBER_KL"))
	if len(api.kicked) != 1 || api.kicked[0] != "MEMBER_KL" {
		t.Fatalf("second violation should kick: %v", api.kicked)
	}
	if _, muted, _ := api.counts(); muted != 0 {
		t.Errorf("kick limit should not mute, muted=%d", muted)
	}
	logs, _, err := st.ListLogs(store.LogQuery{Kind: "system", Limit: 10})
	if err != nil || len(logs) != 1 || !strings.Contains(logs[0].Detail, "已移出群聊") {
		t.Fatalf("system logs = %+v err=%v", logs, err)
	}
}

func TestNicknameAdTriggersAction(t *testing.T) {
	h, st, api := setupHandler(t)
	g, _, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil {
		t.Fatalf("get group: %v", err)
	}
	g.NicknameCheck = true
	g.ViolationAction = "mute"
	g.ViolationMuteSeconds = 120
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}

	ev := testMessage("NICK1", "普通聊天", "member", "MEMBER_NICK")
	ev.Author.MemberNickname = "加微信 abc888"
	h.HandleGroupMessage(ev)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, muted, _ := api.counts(); muted > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, muted, _ := api.counts(); muted != 1 {
		t.Fatalf("nickname ad should mute once, muted=%d", muted)
	}
	if deleted, _, _ := api.counts(); deleted != 1 {
		t.Errorf("nickname ad should also recall the triggering message, deleted=%d", deleted)
	}
	logs, _, err := st.ListLogs(store.LogQuery{Kind: "nickname", Limit: 10})
	if err != nil || len(logs) != 1 {
		t.Fatalf("nickname logs = %+v err=%v", logs, err)
	}
	if logs[0].Action != "mute" || !logs[0].OK || !strings.Contains(logs[0].Detail, "加微信") {
		t.Errorf("log = %+v", logs[0])
	}

	// 同一昵称在缓存有效期内不重复处置。
	ev2 := testMessage("NICK2", "普通聊天", "member", "MEMBER_NICK")
	ev2.Author.MemberNickname = "加微信 abc888"
	h.HandleGroupMessage(ev2)
	time.Sleep(300 * time.Millisecond)
	if _, muted, _ := api.counts(); muted != 1 {
		t.Errorf("same nickname should not be handled twice, muted=%d", muted)
	}
}

func TestNicknameFallsBackToQQName(t *testing.T) {
	h, st, api := setupHandler(t)
	g, _, _ := st.GetGroup("GROUP_OPENID_1")
	g.NicknameCheck = true
	g.ViolationAction = "mute"
	g.ViolationMuteSeconds = 60
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}

	ev := testMessage("NICK3", "普通聊天", "member", "MEMBER_NICK2")
	ev.Author.MemberNickname = ""
	ev.Author.Username = "刷单兼职日结"
	h.HandleGroupMessage(ev)

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, muted, _ := api.counts(); muted > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, muted, _ := api.counts(); muted != 1 {
		t.Fatalf("QQ name fallback should mute, muted=%d", muted)
	}
}

func TestFloodMute(t *testing.T) {
	h, st, api := setupHandler(t)
	g, _, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil {
		t.Fatalf("get group: %v", err)
	}
	g.FloodCheck = true
	g.FloodWindowSeconds = 10
	g.FloodMaxMessages = 3
	g.FloodMuteMinutes = 2
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}

	h.HandleGroupMessage(testMessage("FL1", "普通消息", "member", "MEMBER_FLOOD"))
	h.HandleGroupMessage(testMessage("FL2", "普通消息", "member", "MEMBER_FLOOD"))
	time.Sleep(150 * time.Millisecond)
	if _, muted, _ := api.counts(); muted != 0 {
		t.Fatalf("below threshold should not mute, muted=%d", muted)
	}

	h.HandleGroupMessage(testMessage("FL3", "普通消息", "member", "MEMBER_FLOOD"))
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, muted, _ := api.counts(); muted > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, muted, _ := api.counts(); muted != 1 {
		t.Fatalf("flood should mute once, muted=%d", muted)
	}
	if deleted, _, _ := api.counts(); deleted != 0 {
		t.Errorf("flood should not recall messages, deleted=%d", deleted)
	}
	logs, _, err := st.ListLogs(store.LogQuery{Kind: "flood", Limit: 10})
	if err != nil || len(logs) != 1 {
		t.Fatalf("flood logs = %+v err=%v", logs, err)
	}
	if !strings.Contains(logs[0].Detail, "已禁言 2 分钟") || !logs[0].OK {
		t.Errorf("flood log = %+v", logs[0])
	}
}

func TestBotMessageIgnored(t *testing.T) {
	h, _, api := setupHandler(t)
	ev := testMessage("MSG8", "加微信", "member", "MEMBER_OPENID_A")
	ev.Author.Bot = true
	h.HandleGroupMessage(ev)
	if deleted, _, sent := api.counts(); deleted != 0 || sent != 0 {
		t.Errorf("bot message handled: deleted=%d sent=%d", deleted, sent)
	}
}

func TestRecallFailureLogged(t *testing.T) {
	h, st, api := setupHandler(t)
	api.deleteErr = errDelete
	h.HandleGroupMessage(testMessage("MSG9", "加微信", "member", "MEMBER_OPENID_A"))

	logs, _, err := st.ListLogs(store.LogQuery{Limit: 10})
	if err != nil {
		t.Fatalf("list logs: %v", err)
	}
	if len(logs) != 1 || logs[0].OK || !strings.Contains(logs[0].Error, "撤回失败") {
		t.Errorf("log = %+v", logs)
	}
}

type staticErr string

func (e staticErr) Error() string { return string(e) }

const errDelete = staticErr("delete failed")

func TestGroupCheckedCount(t *testing.T) {
	h, st, _ := setupHandler(t)
	g, found, err := st.GetGroup("GROUP_OPENID_1")
	if err != nil || !found {
		t.Fatalf("get group: found=%v err=%v", found, err)
	}
	g.AICheck = false
	g.ExemptAdmins = true
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}
	checked := func() int64 {
		got, _, err := st.GetGroup("GROUP_OPENID_1")
		if err != nil {
			t.Fatalf("get group: %v", err)
		}
		return got.CheckedCount
	}

	h.HandleGroupMessage(testMessage("COUNT1", "普通消息", "member", "MEMBER_A"))
	if got := checked(); got != 1 {
		t.Fatalf("checked after normal message = %d, want 1", got)
	}

	h.HandleGroupMessage(testMessage("COUNT2", "管理员消息", "admin", "ADMIN_A"))
	if got := checked(); got != 1 {
		t.Fatalf("checked after exempt admin = %d, want 1", got)
	}

	g.ExemptMembers = []string{"EXEMPT1"}
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}
	h.HandleGroupMessage(testMessage("COUNT3", "豁免成员消息", "member", "EXEMPT1"))
	if got := checked(); got != 1 {
		t.Fatalf("checked after exempt member = %d, want 1", got)
	}

	g.Enabled = false
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}
	h.HandleGroupMessage(testMessage("COUNT4", "关闭管理时的消息", "member", "MEMBER_B"))
	if got := checked(); got != 1 {
		t.Fatalf("checked after disabled group = %d, want 1", got)
	}

	g.Enabled = true
	if err := st.UpdateGroup(g); err != nil {
		t.Fatalf("update group: %v", err)
	}
	h.HandleGroupMessage(testMessage("COUNT5", "恢复后消息", "member", "MEMBER_B"))
	if got := checked(); got != 2 {
		t.Fatalf("checked after re-enabled message = %d, want 2", got)
	}
}
