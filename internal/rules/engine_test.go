package rules

import (
	"reflect"
	"testing"

	"groupguard/internal/store"
)

func TestEngineMatch(t *testing.T) {
	engine := New()
	err := engine.Reload([]store.Rule{
		{ID: 1, Pattern: "代开发票", MatchType: "contains", Enabled: true},
		{ID: 2, Pattern: "BUY NOW", MatchType: "exact", Enabled: true},
		{ID: 3, Pattern: `1[3-9]\d{9}`, MatchType: "regex", Enabled: true},
	})
	if err != nil {
		t.Fatalf("加载规则失败: %v", err)
	}

	cases := []struct {
		text string
		want int64
		hit  bool
	}{
		{"有人要代开发票吗", 1, true},
		{"buy now", 2, true},
		{"buy now please", 0, false},
		{"联系 13812345678 谢谢", 3, true},
		{"普通聊天内容", 0, false},
	}
	for _, tc := range cases {
		rule, hit := engine.Match(tc.text)
		if hit != tc.hit {
			t.Fatalf("%q 命中结果 = %v, want %v", tc.text, hit, tc.hit)
		}
		if hit && rule.ID != tc.want {
			t.Fatalf("%q 命中规则 %d, want %d", tc.text, rule.ID, tc.want)
		}
	}
}

func TestEngineMatchFiltered(t *testing.T) {
	engine := New()
	if err := engine.Reload([]store.Rule{
		{ID: 1, Name: "一般规则", Pattern: "渗透", MatchType: "contains", Enabled: true},
		{ID: 2, Name: "高风险", Pattern: `渗\s*透\s*测\s*试`, MatchType: "regex", Enabled: true},
	}); err != nil {
		t.Fatalf("加载规则失败: %v", err)
	}

	rule, hit := engine.MatchFiltered("渗 透 测 试", func(r store.Rule) bool {
		return r.Name == "高风险"
	})
	if !hit || rule.ID != 2 {
		t.Fatalf("filtered match = %+v hit=%v", rule, hit)
	}

	if _, hit := engine.MatchFiltered("普通聊天", func(r store.Rule) bool {
		return r.Name == "高风险"
	}); hit {
		t.Fatal("non-matching text should not hit")
	}
}

func TestEngineSkipsDisabled(t *testing.T) {
	engine := New()
	if err := engine.Reload([]store.Rule{
		{ID: 1, Pattern: "广告", MatchType: "contains", Enabled: false},
	}); err != nil {
		t.Fatal(err)
	}
	if _, hit := engine.Match("广告"); hit {
		t.Fatal("禁用的规则不应命中")
	}
}

func TestEngineMatchesObfuscatedText(t *testing.T) {
	engine := New()
	if err := engine.Reload([]store.Rule{
		{ID: 1, Pattern: "加微信", MatchType: "contains", Enabled: true},
		{ID: 2, Pattern: "刷单", MatchType: "contains", Enabled: true},
		{ID: 3, Pattern: `1[3-9]\d{9}`, MatchType: "regex", Enabled: true},
	}); err != nil {
		t.Fatalf("加载规则失败: %v", err)
	}

	cases := []struct {
		text string
		want int64
		hit  bool
	}{
		{"加 微 信", 1, true},
		{"加.微.信", 1, true},
		{"加\u200b微\u200b信", 1, true},
		{"刷【单】", 2, true},
		{"１３８ １２３４ ５６７８", 3, true},
		{"刷新单号", 0, false},
		{"微 信 支付", 0, false},
	}
	for _, tc := range cases {
		rule, hit := engine.Match(tc.text)
		if hit != tc.hit {
			t.Fatalf("%q 命中结果 = %v, want %v", tc.text, hit, tc.hit)
		}
		if hit && rule.ID != tc.want {
			t.Fatalf("%q 命中规则 %d, want %d", tc.text, rule.ID, tc.want)
		}
	}
}

func TestObfuscationRulePatterns(t *testing.T) {
	engine := New()
	if err := engine.Reload([]store.Rule{
		{ID: 10, Name: "广告·微信变体", MatchType: "regex", Enabled: true,
			Pattern: `(?:加|＋|➕).{0,6}(?:微|薇|徽|v).{0,4}(?:信|芯|x|×)`},
		{ID: 11, Name: "广告·账号引流", MatchType: "regex", Enabled: true,
			Pattern: `(?:vx|v\s*[:：]|v信|v芯|薇信|徽信|微信)\s*[:：]?\s*(?:[a-z][-_a-z0-9]{4,}|[0-9]{5,})`},
		{ID: 12, Name: "诈骗·兼职刷单变体", MatchType: "regex", Enabled: true,
			Pattern: `(?:刷\s*[一二两三四五0-9]?\s*单|兼.{0,3}职).{0,8}(?:日结|日算|当天结|现结|一结|立返|返利|返现|佣金|垫付|返)`},
	}); err != nil {
		t.Fatalf("加载规则失败: %v", err)
	}

	cases := []struct {
		text string
		want int64
		hit  bool
	}{
		{"加 个 微 信", 10, true},
		{"加我一下 V X", 10, true},
		{"加❤薇❤信", 10, true},
		{"微信：abc123", 11, true},
		{"V:wechat_01", 11, true},
		{"兼职一单一结", 12, true},
		{"刷一单返5元", 12, true},
		{"私信我", 0, false},
		{"增加威信", 0, false},
		{"微信支付", 0, false},
		{"刷新单号返修", 0, false},
	}
	for _, tc := range cases {
		rule, hit := engine.Match(tc.text)
		if hit != tc.hit {
			t.Fatalf("%q 命中结果 = %v, want %v", tc.text, hit, tc.hit)
		}
		if hit && rule.ID != tc.want {
			t.Fatalf("%q 命中规则 %d, want %d", tc.text, rule.ID, tc.want)
		}
	}
}

func TestValidatePattern(t *testing.T) {
	if err := ValidatePattern("regex", "(", false); err == nil {
		t.Fatal("非法正则应报错")
	}
	if err := ValidatePattern("contains", "", false); err == nil {
		t.Fatal("空内容应报错")
	}
	if err := ValidatePattern("exact", "hello", false); err != nil {
		t.Fatalf("合法规则报错: %v", err)
	}
}

func TestDetectLinks(t *testing.T) {
	cases := []struct {
		text string
		want []string
	}{
		{"看这个 https://evil.com/a，别点", []string{"https://evil.com/a"}},
		{"www.bad.cn/path 和 b23.tv/xyz", []string{"www.bad.cn/path", "b23.tv/xyz"}},
		{"版本 1.2.3 发布于 2024.05.01", nil},
		{"纯文字消息，没有链接", nil},
		{"h\u200bttp://zero-width.com/x", []string{"http://zero-width.com/x"}},
		{"访问 abc . c o m 看看", []string{"abc.com"}},
		{"网址 abc点com", []string{"abc.com"}},
		{"ｗｗｗ．ｅｖｉｌ．ｃｏｍ", []string{"www.evil.com"}},
		{"h t t p s : / / evil . com / a", []string{"https://evil.com/a"}},
		{"abc.c😀o😀m", []string{"abc.com"}},
		{"abc c o m 是网址", []string{"abc.com"}},
		{"选 abc or g 都可以", nil},
	}
	for _, tc := range cases {
		got := DetectLinks(tc.text)
		if len(got) == 0 && len(tc.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%q 检测结果 = %#v, want %#v", tc.text, got, tc.want)
		}
	}
}

func TestFindBlockedLinks(t *testing.T) {
	whitelist := []string{"python.org", "https://docs.go.dev/", "*.qq.com"}

	cases := []struct {
		text string
		want []string
	}{
		{"看 https://docs.python.org/3/ 和 http://example.com/a", []string{"http://example.com/a"}},
		{"访问 v2.qq.com/x 或 example.com", []string{"example.com"}},
		{"https://docs.go.dev/ref 是白名单", nil},
		{"访问 docs . python . org 和 evil . com", []string{"evil.com"}},
		{"没有链接", nil},
	}
	for _, tc := range cases {
		got := FindBlockedLinks(tc.text, whitelist)
		if len(got) == 0 && len(tc.want) == 0 {
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("%q 拦截结果 = %#v, want %#v", tc.text, got, tc.want)
		}
	}
}
