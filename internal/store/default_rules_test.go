package store

import (
	"regexp"
	"testing"
)

func TestBuiltinPatternsCompile(t *testing.T) {
	for _, r := range builtinRules {
		if r.MatchType != "regex" {
			continue
		}
		if _, err := regexp.Compile("(?i)" + r.Pattern); err != nil {
			t.Errorf("规则 %q 正则无效: %v", r.Name, err)
		}
	}
	if len(builtinRules) == 0 {
		t.Fatal("builtin rules should not be empty")
	}
}

func TestBuiltinRulesSamples(t *testing.T) {
	compile := func(name string) *regexp.Regexp {
		for _, r := range builtinRules {
			if r.Name == name {
				re, err := regexp.Compile("(?i)" + r.Pattern)
				if err != nil {
					t.Fatalf("compile %q: %v", name, err)
				}
				return re
			}
		}
		t.Fatalf("rule %q not found", name)
		return nil
	}

	tg := compile("敏感-电报TG")
	for _, text := range []string{"电报群怎么进", "纸飞机下载", "Telegram 交流群", "飞机号多少", "tg群拉我"} {
		if !tg.MatchString(text) {
			t.Errorf("TG rule should match %q", text)
		}
	}
	for _, text := range []string{"我明天坐飞机去北京", "这个飞机模型不错"} {
		if tg.MatchString(text) {
			t.Errorf("TG rule should not match %q", text)
		}
	}

	cheat := compile("敏感-外挂作弊")
	for _, text := range []string{"出个游戏外挂", "透视自瞄稳不稳", "无后坐脚本", "这个私服好玩"} {
		if !cheat.MatchString(text) {
			t.Errorf("cheat rule should match %q", text)
		}
	}
	for _, text := range []string{"透视原理是什么", "写了个自动化脚本", "这个功能起辅助作用"} {
		if cheat.MatchString(text) {
			t.Errorf("cheat rule should not match %q", text)
		}
	}

	vpn := compile("敏感-梯子VPN")
	for _, text := range []string{"求个稳定的梯子", "VPN 推荐一下", "机场节点分享", "v2ray 怎么配置", "clash 订阅地址"} {
		if !vpn.MatchString(text) {
			t.Errorf("VPN rule should match %q", text)
		}
	}
	for _, text := range []string{"首都机场怎么走", "Clash Royale 真好玩"} {
		if vpn.MatchString(text) {
			t.Errorf("VPN rule should not match %q", text)
		}
	}
}

func TestGrayIndustryRulesSamples(t *testing.T) {
	compile := func(name string) *regexp.Regexp {
		for _, r := range builtinRules {
			if r.Name == name {
				re, err := regexp.Compile("(?i)" + r.Pattern)
				if err != nil {
					t.Fatalf("compile %q: %v", name, err)
				}
				return re
			}
		}
		t.Fatalf("rule %q not found", name)
		return nil
	}

	cases := []struct {
		rule  string
		text  string
		match bool
	}{
		{"灰产-赌博博彩", "网赌平台充值上分", true},
		{"灰产-赌博博彩", "六合彩内部资料", true},
		{"灰产-赌博博彩", "棋牌游戏开发", false},
		{"灰产-赌博博彩", "周末去棋牌室打牌", false},

		{"灰产-诈骗跑分", "高价收银行卡四件套", true},
		{"灰产-诈骗跑分", "杀猪盘话术", true},
		{"灰产-诈骗跑分", "四件套床上用品", false},
		{"灰产-诈骗跑分", "手机跑分测试", false},

		{"灰产-毒品违禁", "出大麻", true},
		{"灰产-毒品违禁", "上头电子烟", true},
		{"灰产-毒品违禁", "大麻纤维面料", false},

		{"灰产-枪爆管制", "出气枪", true},
		{"灰产-枪爆管制", "游戏里弹药不足", false},
		{"灰产-枪爆管制", "CS 手枪局", false},

		{"灰产-假证假币", "办假证", true},
		{"灰产-假证假币", "高仿币", true},
		{"灰产-假证假币", "假设证明一下", false},

		{"灰产-个人信息", "查开房记录", true},
		{"灰产-个人信息", "社工库查询", true},
		{"灰产-个人信息", "开盒测评", false},

		{"灰产-贷款套现", "信用卡套现", true},
		{"灰产-贷款套现", "征信修复", true},

		{"灰产-传销资金盘", "资金盘项目", true},
		{"灰产-传销资金盘", "USDT 交易", true},
		{"灰产-传销资金盘", "我在学习区块链技术", false},

		{"灰产-账号交易", "出售微信号", true},
		{"灰产-账号交易", "账号交易平台", true},
		{"灰产-账号交易", "我的微信号是 abc123", false},

		{"灰产-色情引流", "同城上门服务", true},
		{"灰产-色情引流", "全国空降", true},

		{"灰产-黑客盗号", "有偿破解", true},
		{"灰产-黑客盗号", "盗号教程", true},
		{"灰产-黑客盗号", "特洛伊木马", false},

		{"灰产-违禁品交易", "出售电子烟", true},
		{"灰产-违禁品交易", "电子烟的危害", false},
		{"灰产-违禁品交易", "偷渡", true},

		{"灰产-假冒商品", "高仿名牌包", true},
		{"灰产-假冒商品", "莆田鞋", true},

		{"灰产-渗透测试", "接单渗透测试", true},
		{"灰产-渗透测试", "有偿渗透网站", true},
		{"灰产-渗透测试", "内网渗透教程", true},
		{"灰产-渗透测试", "Web 渗透实战", true},
		{"灰产-渗透测试", "渗透压是什么", false},
		{"灰产-渗透测试", "文化渗透的危害", false},

		{"灰产-DDoS/CC攻击", "接单DDoS攻击", true},
		{"灰产-DDoS/CC攻击", "CC 攻击服务", true},
		{"灰产-DDoS/CC攻击", "分布式拒绝服务攻击", true},
		{"灰产-DDoS/CC攻击", "流量攻击平台", true},
		{"灰产-DDoS/CC攻击", "打瘫网站", true},
		{"灰产-DDoS/CC攻击", "CC 直播", false},
		{"灰产-DDoS/CC攻击", "DDoS 防护方案", false},
		{"灰产-DDoS/CC攻击", "怎么做压力测试", false},

		{"灰产-代办办证-学安途", "学安途归国材料 strom", true},
		{"灰产-代办办证-学安途", "[泠崖的聊天记录] 学安途归国材料", true},
		{"灰产-代办办证-学安途", "今天去学车", false},

		{"敏感-人名-姚晨晖/姚晨辉", "姚晨晖", true},
		{"敏感-人名-姚晨晖/姚晨辉", "姚晨辉", true},
		{"敏感-人名-姚晨晖/姚晨辉", "姚 晨 晖", true},
		{"敏感-人名-姚晨晖/姚晨辉", "姚-晨-辉", true},
		{"敏感-人名-姚晨晖/姚晨辉", "姚·晨·晖", true},
		{"敏感-人名-姚晨晖/姚晨辉", "姚\u200b晨\u200b晖", true},
		{"敏感-人名-姚晨晖/姚晨辉", "姚😀晨😀晖", true},
		{"敏感-人名-姚晨晖/姚晨辉", "姚晨", false},
		{"敏感-人名-姚晨晖/姚晨辉", "姚晨光", false},
		{"敏感-人名-姚晨晖/姚晨辉", "姚 晨 光", false},
	}
	for _, c := range cases {
		re := compile(c.rule)
		if got := re.MatchString(c.text); got != c.match {
			t.Errorf("%s: match(%q) = %v, want %v", c.rule, c.text, got, c.match)
		}
	}
}

func TestSeedDefaultRules(t *testing.T) {
	st := openTest(t)
	if err := st.SeedDefaultRules(); err != nil {
		t.Fatalf("seed: %v", err)
	}
	list, err := st.ListRules()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(list) != len(builtinRules) {
		t.Fatalf("rules len = %d, want %d", len(list), len(builtinRules))
	}

	// 重复调用不应产生重复规则。
	if err := st.SeedDefaultRules(); err != nil {
		t.Fatalf("seed again: %v", err)
	}
	again, err := st.ListRules()
	if err != nil {
		t.Fatalf("list again: %v", err)
	}
	if len(again) != len(builtinRules) {
		t.Fatalf("rules len after reseed = %d, want %d", len(again), len(builtinRules))
	}
}

func TestSeedDefaultRulesKeepsExisting(t *testing.T) {
	st := openTest(t)
	const name = "广告-加微信(兜底)"
	created, err := st.CreateRule(Rule{
		Name: name, Pattern: "自定义内容", MatchType: "contains",
		Action: "recall_warn", Notice: "保留我", Enabled: true,
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if err := st.SeedDefaultRules(); err != nil {
		t.Fatalf("seed: %v", err)
	}
	list, err := st.ListRules()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	found := false
	for _, r := range list {
		if r.ID != created.ID {
			continue
		}
		found = true
		if r.Pattern != "自定义内容" || r.Action != "recall_warn" || r.Notice != "保留我" {
			t.Errorf("existing rule overwritten: %+v", r)
		}
	}
	if !found {
		t.Fatal("existing rule missing after seed")
	}
}

func TestSeedDefaultRulesDoesNotResurrectDeleted(t *testing.T) {
	st := openTest(t)
	if err := st.SeedDefaultRules(); err != nil {
		t.Fatalf("seed: %v", err)
	}
	list, err := st.ListRules()
	if err != nil || len(list) == 0 {
		t.Fatalf("list: len=%d err=%v", len(list), err)
	}
	if err := st.DeleteRule(list[0].ID); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if err := st.SeedDefaultRules(); err != nil {
		t.Fatalf("seed again: %v", err)
	}
	after, err := st.ListRules()
	if err != nil {
		t.Fatalf("list after: %v", err)
	}
	if len(after) != len(builtinRules)-1 {
		t.Fatalf("deleted rule resurrected: len=%d", len(after))
	}
}
