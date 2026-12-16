package qq

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestGroupCardDetection(t *testing.T) {
	card := GroupMessage{
		MessageType: 3,
		ARKData: &ARKData{
			ArkType: "contact_card",
			ArkName: "好友名片",
			Prompt:  "群名片: 全网低价Ai订阅交流",
			Fields: map[string]any{
				"tag":      "群名片",
				"nickname": "全网低价Ai订阅交流",
				"avatar":   "https://p.qlogo.cn/gh/1136104132/1136104132_1/100",
				"jump_url": "mqqapi://card/show_pslcard?card_type=group&uin=1136104132",
			},
		},
	}
	name, uin, ok := card.GroupCard()
	if !ok {
		t.Fatal("group card should be detected")
	}
	if name != "全网低价Ai订阅交流" || uin != "1136104132" {
		t.Errorf("name=%q uin=%q", name, uin)
	}
	if !card.HasGroupCard() {
		t.Error("HasGroupCard should be true")
	}

	// 部分卡片只有结构化摘要，没有 ark_data。
	summary := GroupMessage{MessageType: 3, Content: "[卡片消息] 好友名片\n摘要: 群名片: 测试群\n群号: 123456789"}
	if name, uin, ok := summary.GroupCard(); !ok || name != "测试群" || uin != "123456789" {
		t.Errorf("summary card = %q %q %v", name, uin, ok)
	}

	// 嵌套元素里的群名片也要识别。
	nested := GroupMessage{
		MessageType: 102,
		Elements: []MsgElement{{
			MessageType: 3,
			ARKData: &ARKData{
				Prompt: "推荐群聊: 另一个群",
				Fields: map[string]any{
					"tag":      "群名片",
					"nickname": "另一个群",
					"jump_url": "https://qun.qq.com/cgi-bin/qunwpa?idkey=1",
				},
			},
		}},
	}
	if name, _, ok := nested.GroupCard(); !ok || name != "另一个群" {
		t.Errorf("nested card = %q %v", name, ok)
	}

	// 好友名片、普通文本和群相册不应误判。
	friend := GroupMessage{
		MessageType: 3,
		ARKData: &ARKData{
			Prompt: "推荐联系人：纱露朵",
			Fields: map[string]any{
				"tag":      "推荐好友",
				"nickname": "纱露朵",
				"avatar":   "http://thirdqq.qlogo.cn/g?b=oidb&k=x",
				"jump_url": "mqqapi://card/show_pslcard?uin=3783204291",
			},
		},
	}
	if friend.HasGroupCard() {
		t.Error("friend card should not be treated as group card")
	}
	plain := GroupMessage{Content: "群名片怎么改"}
	if plain.HasGroupCard() {
		t.Error("plain text should not be treated as group card")
	}
	album := GroupMessage{
		MessageType: 3,
		ARKData:     &ARKData{Prompt: "群相册", Fields: map[string]any{"tag": "群相册"}},
	}
	if album.HasGroupCard() {
		t.Error("album card should not be treated as group card")
	}
}

func TestGroupCardFromEventJSON(t *testing.T) {
	raw := `{
		"id": "CARD_EVENT_1",
		"group_openid": "G1",
		"message_type": 3,
		"content": "[卡片消息] 好友名片\n摘要: 群名片: 全网低价Ai订阅交流\ntype: contact\navatar: https://p.qlogo.cn/gh/1136104132/1136104132_1/100\ntag: 群名片\nnickname: 全网低价Ai订阅交流",
		"ark_data": {
			"ark_type": "contact_card",
			"ark_name": "好友名片",
			"prompt": "群名片: 全网低价Ai订阅交流",
			"fields": {
				"tag": "群名片",
				"nickname": "全网低价Ai订阅交流",
				"avatar": "https://p.qlogo.cn/gh/1136104132/1136104132_1/100",
				"jump_url": "mqqapi://card/show_pslcard?authSig=x&card_type=group&src_type=internal&uin=1136104132"
			}
		}
	}`
	var msg GroupMessage
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	name, uin, ok := msg.GroupCard()
	if !ok || name != "全网低价Ai订阅交流" || uin != "1136104132" {
		t.Errorf("card = %q %q %v", name, uin, ok)
	}
}

func TestQzoneShareDetection(t *testing.T) {
	// 空间说说：mqqapi 内部协议。
	share := GroupMessage{
		MessageType: 3,
		ARKData: &ARKData{
			Prompt: "[分享]空间说说",
			Fields: map[string]any{
				"tag":      "QQ空间",
				"title":    "分享了一条说说",
				"desc":     "今天出去玩",
				"jump_url": "mqqapi://qzoneschema/?schema=bXF6b25lOi8vYXJvdXNlL2RldGFpbA==",
			},
		},
	}
	if title, ok := share.QzoneShare(); !ok || title != "分享了一条说说" {
		t.Errorf("qzone share = %q %v", title, ok)
	}

	// 空间相册：h5.qzone.qq.com 地址。
	album := GroupMessage{
		MessageType: 3,
		ARKData: &ARKData{
			Prompt: "空间相册",
			Fields: map[string]any{
				"title":    "在，卧，室",
				"desc":     "分享一个相册",
				"jump_url": "https://h5.qzone.qq.com/mqzone/detail?id=1",
			},
		},
	}
	if !album.HasQzoneShare() {
		t.Error("qzone album should be detected")
	}

	// 只有空间图标、没有文字时也能识别。
	logo := GroupMessage{
		MessageType: 3,
		ARKData: &ARKData{
			Prompt: "您有新的访客",
			Fields: map[string]any{
				"preview": "https://qzonestyle.gtimg.cn/qzone/client/mqq/aio/Qzone-logo-ark.png",
			},
		},
	}
	if !logo.HasQzoneShare() {
		t.Error("qzone logo should be detected")
	}

	// 当前群的群相册不算外部空间引流。
	groupAlbum := GroupMessage{
		MessageType: 3,
		ARKData: &ARKData{
			Prompt: "群相册《群怪话》",
			Fields: map[string]any{
				"title":    "群相册《群怪话》",
				"tag":      "群相册",
				"jump_url": "mqzone://arouse/groupalbum/feeddetail?groupCode=545402644",
			},
		},
	}
	if groupAlbum.HasQzoneShare() {
		t.Error("current group album should not be treated as qzone share")
	}

	// 普通消息不应误判。
	plain := GroupMessage{Content: "我的空间怎么进不去"}
	if plain.HasQzoneShare() {
		t.Error("plain text should not be treated as qzone share")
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

func TestMentionAdText(t *testing.T) {
	// 有人 @ 自己但 @ 显示名和本人名称不一样，广告藏在 @ 显示名里：
	// content 只有 <@openid> 占位，真名在 mentions 中。
	raw := `{
		"id": "MENTION_EVENT_1",
		"group_openid": "G1",
		"content": "<@MEMBER_A> 快看",
		"author": {"member_openid": "MEMBER_A", "member_nickname": "小明", "username": "小明"},
		"mentions": [
			{"member_openid": "MEMBER_A", "member_nickname": "加微信 abc888", "username": "小明"}
		]
	}`
	var msg GroupMessage
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(msg.Mentions) != 1 || msg.Mentions[0].MemberNickname != "加微信 abc888" {
		t.Fatalf("mentions = %+v", msg.Mentions)
	}
	if got := msg.MentionText(); !strings.Contains(got, "加微信 abc888") {
		t.Errorf("mention text = %q", got)
	}
	if got := msg.ModerationText(); !strings.Contains(got, "加微信 abc888") {
		t.Errorf("moderation text = %q", got)
	}
	if got := msg.ModerationText(); !strings.Contains(got, "@加微信 abc888") {
		t.Errorf("mention placeholder should expand, got %q", got)
	}
	if got := msg.LinkText(); !strings.Contains(got, "加微信 abc888") {
		t.Errorf("link text = %q", got)
	}
	// @全体成员占位也要展开，避免 AI 看不懂。
	all := GroupMessage{Content: "<@all> 早上好", Mentions: []GroupMentionsUser{{Scope: "all"}}}
	if got := all.ModerationText(); !strings.Contains(got, "@全体成员") {
		t.Errorf("at-all should expand, got %q", got)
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

func TestGroupCardVariants(t *testing.T) {
	cases := []struct {
		name string
		msg  GroupMessage
	}{
		{
			name: "tag 群聊推荐",
			msg: GroupMessage{MessageType: 3, ARKData: &ARKData{
				Prompt: "推荐群聊：测试群", Fields: map[string]any{"tag": "群聊推荐", "nickname": "测试群"},
			}},
		},
		{
			name: "pc_jump_url 群邀请",
			msg: GroupMessage{MessageType: 3, ARKData: &ARKData{
				Prompt: "邀请你加入群聊", ArkName: "群邀请",
				Fields: map[string]any{"pc_jump_url": "https://qm.qq.com/cgi-bin/qm/qr?k=abc&group_code=123456789"},
			}},
		},
		{
			name: "只有群头像字段",
			msg: GroupMessage{MessageType: 3, ARKData: &ARKData{
				Prompt: "好友名片",
				Fields: map[string]any{"avatar": "https://p.qlogo.cn/gh/123456789/123456789_1/100"},
			}},
		},
		{
			name: "ark_type 为 group_card",
			msg:  GroupMessage{MessageType: 3, ARKData: &ARKData{ArkType: "group_card", Prompt: "分享群"}},
		},
		{
			name: "卡片摘要但 message_type=0",
			msg:  GroupMessage{MessageType: 0, Content: "[卡片消息] 好友名片\n摘要: 群名片: 测试群\n群号: 123456789"},
		},
		{
			name: "嵌套摘要卡片",
			msg: GroupMessage{MessageType: 103, Elements: []MsgElement{{
				MessageType: 103, Content: "[卡片消息] 好友名片\n摘要: 推荐群聊: 嵌套群",
			}}},
		},
	}
	for _, tc := range cases {
		if name, _, ok := tc.msg.GroupCard(); !ok {
			t.Errorf("%s: should be detected as group card", tc.name)
		} else if name == "" {
			t.Logf("%s: detected with empty name", tc.name)
		}
	}
}
