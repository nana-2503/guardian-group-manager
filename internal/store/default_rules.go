package store

// 内置敏感词规则。首次启动或内置规则版本升级时补齐缺失项，
// 已存在同名规则不会被覆盖，避免冲掉管理员调整过的动作或文案。

const defaultRulesVersion = "2026-12-15.1"

type builtinRule struct {
	Name        string
	Pattern     string
	MatchType   string
	Action      string
	MuteSeconds int
}

var builtinRules = []builtinRule{
	{
		Name:      "广告-联系方式(模糊)",
		Pattern:   `(加\s*微|加\s*V|加\s*Q|加\s*扣|薇\s*信|V\s*信|扣\s*扣|企\s*鹅|私\s*(聊|信)\s*(我|领|发|加|拿|要|购)|私\s*我|加\s*群|进\s*群|扫\s*码|二\s*维\s*码|联\s*系\s*我|推\s*广|招\s*代\s*理|做\s*代\s*理|代\s*理\s*商|代\s*理\s*(加盟|招募|加|费|赚)|招\s*商|加盟|微\s*信\s*号)`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "广告-赚钱兼职(模糊)",
		Pattern:   `(兼\s*职|刷\s*单|日\s*结|日\s*赚|月\s*入|高\s*佣|返\s*利|赚\s*钱|投\s*资|理\s*财|彩\s*票|博\s*彩|赌\s*博|贷\s*款|套\s*现|提\s*现|中\s*奖|领\s*奖|充\s*值|提\s*成)`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "广告-证件发票",
		Pattern:   `(办\s*证|刻\s*章|发\s*票|文\s*凭|学\s*历|身\s*份\s*证)`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "广告-QQ号",
		Pattern:   `(?i)(?:q\s*q|扣\s*扣|企\s*鹅|qq\s*号)[号:：\s]*\d{5,11}`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "广告-微信号ID",
		Pattern:   `(?i)(?:微\s*信|薇\s*信|V\s*信|VX|v\s*x)[号\s:：]*[a-zA-Z0-9_\-]{5,30}`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "广告-手机号(防空格横杠)",
		Pattern:   `1[3-9]\d[\s\-—–]*\d{4}[\s\-—–]*\d{4}`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "广告-混淆网址(dot/点)",
		Pattern:   `(?i)(?:[a-z0-9](?:[\s.\-_\[\]\(\)（）【】{}:：·•●○]*[a-z0-9]){1,30}?\s*(?:\.|dot|点|點|。)\s*(?:c\s*o\s*m|n\s*e\s*t|o\s*r\s*g|c\s*n|i\s*o|m\s*e|t\s*v|c\s*c|t\s*o\s*p|x\s*y\s*z|s\s*i\s*t\s*e|c\s*l\s*u\s*b|v\s*i\s*p|l\s*i\s*n\s*k))`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "广告-混淆http",
		Pattern:   `(?i)h\s*t\s*t\s*p[s]?\s*[:：]\s*/\s*/`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "广告-加微信(兜底)",
		Pattern:   `加微信`,
		MatchType: "contains",
		Action:    "recall",
	},
	{
		Name:      "广告-微信号(兜底)",
		Pattern:   `微信号`,
		MatchType: "contains",
		Action:    "recall",
	},
	{
		Name:      "AI中转-站点类型",
		Pattern:   `(中\s*转\s*站|A\s*P\s*I\s*中\s*转|中\s*转\s*A\s*P\s*I|接\s*口\s*转\s*发|模\s*型\s*转\s*发|一\s*站\s*式\s*A\s*P\s*I|全\s*模\s*型|G\s*P\s*T\s*中\s*转|C\s*l\s*a\s*u\s*d\s*e\s*中\s*转|M\s*J\s*中\s*转)`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "AI中转-营销话术",
		Pattern:   `(免\s*费\s*额\s*度|免\s*费\s*t\s*o\s*k\s*e\s*n|注\s*册\s*送|邀\s*请\s*码|优\s*惠\s*码|卡\s*密|按\s*量\s*计\s*费|t\s*o\s*k\s*e\s*n\s*计\s*费|低\s*价\s*A\s*P\s*I|A\s*P\s*I\s*批\s*发|免\s*费\s*体\s*验\s*额|充\s*值\s*送|新\s*用\s*户\s*送)`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "AI中转-模型交易组合",
		Pattern:   `(?i)(?:GPT|Claude|Gemini|Midjourney|\bMJ\b|Sora|Suno|DALL|文心|通义|豆包|Kimi|DeepSeek).{0,10}(?:出售|批发|充值|额度|邀请码|优惠码|中转|API|\bkey\b|卡密)|(?:GPT|Claude|Gemini|Midjourney|\bMJ\b|Sora|Suno|DALL|文心|通义|豆包|Kimi|DeepSeek).{0,3}(?:免费|低价|便宜|cheap|free)|(?:出售|批发|充值|cheap|free).{0,10}(?:GPT|Claude|Gemini|Midjourney|API|DeepSeek)`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "AI中转-兜底中转站",
		Pattern:   `中转站`,
		MatchType: "contains",
		Action:    "recall",
	},
	{
		Name:      "辱骂-重度",
		Pattern:   `(傻\s*逼|傻\s*B|\bSB\b|\bTMD\b|操\s*你\s*妈|草\s*泥\s*马|日\s*你\s*妈|操\s*蛋|杂\s*种|杂\s*碎|王\s*八\s*蛋|狗\s*东\s*西|龟\s*孙|畜\s*生|贱\s*人|贱\s*货|婊\s*子|绿\s*茶\s*婊|白\s*痴|脑\s*残|智\s*障|神\s*经\s*病|死\s*全\s*家|你\s*全\s*家|闭\s*嘴|去\s*死|杀\s*了\s*你|弄\s*死\s*你|滚\s*(出|蛋|粗|犊子)|给\s*(我|老子)\s*滚)`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "辱骂-指向性",
		Pattern:   `(你\s*妈\s*(的|逼)?|你\s*全\s*家|你\s*有\s*病|他\s*妈\s*的|特\s*么\s*的|你\s*\S{0,2}\s*个\s*(废\s*物|垃\s*圾|智\s*障|脑\s*残))`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "辱骂-傻逼兜底",
		Pattern:   `傻逼`,
		MatchType: "contains",
		Action:    "recall",
	},
	{
		Name:      "色情-招嫖服务",
		Pattern:   `(约\s*炮|炮\s*友|一\s*夜\s*情|出\s*台\s*(费|价|\d)|包\s*夜\s*(全|上|小|美)|全\s*套\s*(服|做|包|上|\d)|大\s*保\s*健|特\s*殊\s*服\s*务|上\s*门\s*按\s*摩|美\s*女\s*上\s*门|小\s*姐\s*上\s*门|找\s*小\s*姐|援\s*交|包\s*养|楼\s*凤|招\s*嫖|嫖\s*娼|卖\s*淫|裸\s*聊|裸\s*贷|文\s*爱|磕\s*炮|福\s*利\s*姬)`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "色情-资源分享",
		Pattern:   `(黄\s*片|毛\s*片|无\s*码|有\s*码|国\s*产\s*A\s*V|成\s*人\s*直\s*播|黄\s*播|午\s*夜\s*福\s*利|深\s*夜\s*福\s*利|在\s*线\s*看\s*片|免\s*费\s*看\s*片|看\s*片\s*加|91\s*大\s*神|女\s*优|偷\s*拍|厕\s*拍|萝\s*莉\s*(片|视频|资源|写真|无码)|幼\s*女|幼\s*齿|迷\s*奸|强\s*奸|Only\s*Fans?)`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "敏感-电报TG",
		Pattern:   `(电\s*报|纸\s*飞\s*机|\btelegram\b|\bt\.me\b|飞\s*机\s*(群|号|账\s*号|帐\s*号|app|软件|下载|频道|机器人|注册)|\btg\s*(群|号|账\s*号|帐\s*号|频道|机器人|下载|注册))`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "敏感-外挂作弊",
		Pattern:   `(外\s*挂|作\s*弊|自\s*瞄|锁\s*头|无\s*后\s*坐|修\s*改\s*器|透\s*视\s*(自\s*瞄|挂|外\s*挂|辅\s*助|软\s*件|器|版)|私\s*服|游\s*戏\s*(辅\s*助|科\s*技|脚\s*本)|辅\s*助\s*(脚\s*本|外\s*挂)|破\s*解\s*(版|补丁|工具|软件|游戏)|脚\s*本\s*(挂\s*机|外\s*挂)|挂\s*机\s*(脚\s*本|软件|工具))`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "敏感-梯子VPN",
		Pattern:   `(?i)(v\s*p\s*n|翻\s*墙|科学\s*上\s*网|梯\s*子|机场\s*(节点|订阅|推荐|分享|链接|地址)|(付费|免费|稳定|高速|便宜)\s*机场|节点\s*(订阅|分享|推荐|购买)|\bv2\s*ray\b|shadowsocks|shadowrocket|wireguard|openvpn|\bclash\s*(订阅|节点|配置|教程|机场|代理|下载|安卓|电脑)|trojan\s*(节点|订阅|代理|机场)|\bssr\s*(节点|订阅|机场|链接|地址|代理|教程|购买))`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "灰产-赌博博彩",
		Pattern:   `(赌\s*博|博\s*彩|网\s*赌|赌\s*球|赌\s*场|百家乐|老\s*虎\s*机|六\s*合\s*彩|时\s*时\s*彩|北\s*京\s*赛\s*车|幸\s*运\s*飞\s*艇|真\s*人\s*(荷官|视讯|娱乐)|体\s*育\s*(投注|下注)|下\s*注|投\s*注|包\s*赢|包\s*杀|稳\s*赚|带\s*赚|导\s*师\s*带|充\s*值\s*(上分|下分)|上\s*分\s*下\s*分|洗\s*码|返\s*水|棋\s*牌\s*(平台|代理|充值|上分|下分|赌博)|菠\s*菜\s*(平台|网站|代理|群|app|软件|游戏)|捕\s*鱼\s*(上分|下分|平台|电玩|app))`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "灰产-诈骗跑分",
		Pattern:   `(洗\s*钱|水\s*房\s*(跑分|洗钱|代收)|(银\s*行\s*卡|手\s*机\s*卡|电\s*话\s*卡|收\s*款\s*码|支\s*付\s*宝|微\s*信)\s*(出\s*租|出\s*售|收\s*购|买\s*卖|租\s*用)|(收|出|卖|买|售|求购|出租)\s*(银\s*行\s*卡|手\s*机\s*卡|电\s*话\s*卡|收\s*款\s*码)|(银\s*行\s*卡|手\s*机\s*卡|电\s*话\s*卡|身\s*份\s*证)\s*四\s*件\s*套|代\s*收\s*(款|付)|代\s*付\s*(平台|通道|接口|系统)|刷\s*流\s*水|走\s*账|过\s*账|杀\s*猪\s*盘|杀\s*鱼\s*盘|冒\s*充\s*客\s*服|电\s*信\s*诈\s*骗|网\s*络\s*诈\s*骗|帮\s*信\s*罪|黑\s*钱|脏\s*款|洗\s*白\s*(资金|钱|黑钱)|u\s*s\s*d\s*t\s*跑\s*分|u\s*币\s*跑\s*分|代\s*实\s*名|实\s*名\s*(号|认证)\s*(出\s*租|出\s*售|收\s*购)|跑\s*分\s*(平台|兼职|代理|项目|日结|佣金|赚钱)|(兼职|日结|佣金|银行卡|支付宝|微信)\s*跑\s*分)`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "灰产-毒品违禁",
		Pattern:   `(毒\s*品|冰\s*毒|海\s*洛\s*因|可\s*卡\s*因|麻\s*古|k\s*粉|摇\s*头\s*丸|吸\s*毒|贩\s*毒|制\s*毒|冰\s*妹|上\s*头\s*电\s*子\s*烟|依\s*托\s*咪\s*酯|芬\s*太\s*尼|笑\s*气|迷\s*药|听\s*话\s*水|催\s*情\s*(药|水|剂)|春\s*药|鸦\s*片|ghb|γ\s*羟\s*基\s*丁\s*酸|大\s*麻\s*(烟|叶|油|巧克力|糖果|出售|购买|现货|批发|代购)|(出|卖|买|收|吸|抽)\s*大\s*麻)`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "灰产-枪爆管制",
		Pattern:   `(仿\s*真\s*枪|气\s*枪|猎\s*枪|雷\s*管|管\s*制\s*刀\s*具|弹\s*簧\s*刀|三\s*棱\s*刀|电\s*击\s*器|麻\s*醉\s*枪|十\s*字\s*弩|弹\s*药\s*(出售|购买|批发|现货|代购)|炸\s*药\s*(出售|购买|批发|制作)|(出|卖|买|收|制作)\s*(炸\s*药|弹\s*药|手\s*枪|步\s*枪|冲\s*锋\s*枪)|弓\s*弩\s*(出售|购买|批发))`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "灰产-假证假币",
		Pattern:   `(假\s*币|假\s*钞|高\s*仿\s*币|连\s*号\s*钞|假\s*证|假\s*身\s*份\s*证|假\s*护\s*照|假\s*签\s*证|假\s*驾\s*照|假\s*车\s*牌|套\s*牌|代\s*考|替\s*考|考\s*试\s*包\s*过|学\s*历\s*包\s*过|免\s*考\s*(拿\s*证|学历|证书))`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "灰产-个人信息",
		Pattern:   `(查\s*开\s*房|开\s*房\s*记\s*录|查\s*户\s*籍|户\s*籍\s*(信息|查询)|查\s*手\s*机\s*号|手\s*机\s*定\s*位|定\s*位\s*找\s*人|个\s*人\s*信\s*息\s*(买\s*卖|出\s*售|收\s*购|查\s*询)|数\s*据\s*买\s*卖|社\s*工\s*库|人\s*肉\s*搜\s*索|开\s*盒\s*(查询|信息|资料|服务)|查\s*通\s*话\s*记\s*录|查\s*聊\s*天\s*记\s*录|查\s*银\s*行\s*流\s*水|私\s*家\s*侦\s*探|婚\s*外\s*情\s*调\s*查)`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "灰产-贷款套现",
		Pattern:   `(套\s*现|信\s*用\s*卡\s*(代\s*还|养\s*卡|提\s*额|套\s*现)|花\s*呗\s*套\s*现|白\s*条\s*套\s*现|征\s*信\s*(修\s*复|洗\s*白)|黑\s*户\s*(贷\s*款|下\s*款)|无\s*视\s*征\s*信|包\s*装\s*贷\s*款|背\s*债|职\s*业\s*背\s*债|高\s*利\s*贷|砍\s*头\s*息|714\s*高\s*炮|校\s*园\s*贷|裸\s*贷)`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "灰产-传销资金盘",
		Pattern:   `(传\s*销|资\s*金\s*盘|互\s*助\s*盘|拆\s*分\s*盘|分\s*红\s*盘|返\s*利\s*盘|空\s*气\s*币|山\s*寨\s*币|原\s*始\s*股|拉\s*人\s*头|三\s*级\s*分\s*销|多\s*层\s*分\s*销|静\s*态\s*收\s*益|动\s*态\s*收\s*益|躺\s*赚|睡\s*后\s*收\s*入|区\s*块\s*链\s*理\s*财|(虚\s*拟\s*币|数\s*字\s*货\s*币|u\s*s\s*d\s*t|泰\s*达\s*币)\s*(投\s*资|理\s*财|项\s*目|交\s*易|兑\s*换|出\s*售|购\s*买|搬\s*砖|套\s*利|洗\s*钱))`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "灰产-账号交易",
		Pattern:   `((收|出|卖|买|售|求购)\s*(微\s*信\s*号|支\s*付\s*宝\s*号|实\s*名\s*号|白\s*号|老\s*号|游\s*戏\s*号|q\s*q\s*号)|号\s*商|养\s*号\s*(出\s*售|买\s*卖|工作室)|账\s*号\s*(交\s*易|买\s*卖|出\s*售|收\s*购)|实\s*名\s*(号|认证)\s*(出\s*售|收\s*购|买\s*卖))`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "灰产-色情引流",
		Pattern:   `(探\s*花|福\s*利\s*(视频|姬|站|app)|午\s*夜\s*直\s*播|成\s*人\s*(app|网站|视频|直播)|全\s*国\s*空\s*降|空\s*降\s*服\s*务|外\s*围\s*女|学\s*生\s*妹|兼\s*职\s*妹|模\s*特\s*上\s*门|同\s*城\s*(约|上门)|私\s*密\s*视\s*频|色\s*情\s*直\s*播)`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "灰产-黑客盗号",
		Pattern:   `(黑\s*客\s*(接\s*单|服务)|有\s*偿\s*(破\s*解|渗\s*透|入\s*侵)|代\s*破\s*解|盗\s*号|撞\s*库|木\s*马\s*(病毒|程序|远控|生成|免杀|下载|出售)|勒\s*索\s*(病毒|软件)|钓\s*鱼\s*(网站|链接)|盗\s*刷|洗\s*号|盗\s*取\s*(账号|密码|数据|信息))`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "灰产-违禁品交易",
		Pattern:   `((出\s*售|代\s*购|批\s*发|现\s*货)\s*(电\s*子\s*烟|烟\s*弹|免\s*税\s*烟|走\s*私\s*烟|外\s*烟|处\s*方\s*药|印\s*度\s*仿\s*制\s*药|抗\s*癌\s*药)|(出\s*售|购\s*买|收\s*购)\s*(象\s*牙|犀\s*牛\s*角|穿\s*山\s*甲|虎\s*骨|玳\s*瑁)|偷\s*渡|蛇\s*头|非\s*法\s*出\s*境|走\s*私\s*(车|油|烟|冻品))`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "灰产-假冒商品",
		Pattern:   `(假\s*烟|假\s*酒|高\s*仿\s*(烟|酒|名牌|奢侈品|包|表|鞋)|精\s*仿|原\s*单\s*(尾\s*货|渠道)|莆\s*田\s*(鞋|货))`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "灰产-渗透测试",
		Pattern:   `(?i)(渗\s*透\s*(测\s*试|网\s*站|服\s*务|攻\s*击|接\s*单|工\s*具|平\s*台|教\s*程|实\s*战|学\s*习|业\s*务|报\s*价)|web\s*渗\s*透|内\s*网\s*渗\s*透|域\s*渗\s*透|有\s*偿\s*渗\s*透|代\s*做\s*渗\s*透|接\s*单\s*渗\s*透|黑\s*客\s*渗\s*透|红\s*队\s*渗\s*透|漏\s*洞\s*(利\s*用|挖\s*掘|出\s*售|接\s*单)|we\s*b\s*shell|反\s*弹\s*shell|get\s*shell|s\s*q\s*l\s*注\s*入|pen\s*test|penetration\s*test)`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "灰产-DDoS/CC攻击",
		Pattern:   `(?i)(d\s*d\s*o\s*s\s*(攻\s*击|压\s*测|接\s*单|平\s*台|服\s*务|工\s*具|教\s*程|代\s*理|业\s*务)|(接\s*单|有\s*偿|收\s*费|代\s*打|代\s*做)\s*d\s*d\s*o\s*s|c\s*c\s*(攻\s*击|压\s*测|接\s*单|平\s*台|服\s*务|工\s*具|教\s*程|代\s*理)|分\s*布\s*式\s*拒\s*绝\s*服\s*务|流\s*量\s*攻\s*击|s\s*y\s*n\s*fl\s*ood|u\s*d\s*p\s*fl\s*ood|h\s*t\s*t\s*p\s*fl\s*ood|t\s*c\s*p\s*fl\s*ood|压\s*测\s*攻\s*击|攻\s*击\s*(网\s*站|平\s*台|服\s*务\s*器|站\s*点)|打\s*(死|瘫|崩)\s*(网\s*站|平\s*台|服\s*务\s*器)|(接\s*单|有\s*偿|收\s*费|代\s*打|代\s*做)\s*(攻\s*击|打\s*站))`,
		MatchType: "regex",
		Action:    "recall",
	},
	{
		Name:      "敏感-人名-姚晨晖/姚晨辉",
		Pattern:   `(姚[\s\p{P}\p{S}\p{Cf}]*晨[\s\p{P}\p{S}\p{Cf}]*[晖辉])`,
		MatchType: "regex",
		Action:    "recall_kick",
	},
	{
		// 学安途归国材料代办：常以合并转发形式刷屏，末尾带 "strom" 等无意义后缀逃避匹配。
		Name:      "灰产-代办办证-学安途",
		Pattern:   `学安途`,
		MatchType: "contains",
		Action:    "recall",
	},
}

// SeedDefaultRules 在版本变化时补齐缺失的内置规则，并记录已同步的版本。
func (s *Store) SeedDefaultRules() error {
	version, err := s.getSetting("default_rules_version")
	if err != nil {
		return err
	}
	if version == defaultRulesVersion {
		return nil
	}

	existing := make(map[string]struct{}, len(builtinRules))
	rows, err := s.db.Query(`SELECT name FROM rules`)
	if err != nil {
		return err
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return err
		}
		existing[name] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, r := range builtinRules {
		if _, ok := existing[r.Name]; ok {
			continue
		}
		mute := r.MuteSeconds
		if mute <= 0 {
			mute = 600
		}
		action := r.Action
		if action == "" {
			action = "recall"
		}
		if _, err := tx.Exec(`INSERT INTO rules(name, pattern, match_type, case_sensitive, action, notice, mute_seconds, enabled, created_at)
			VALUES(?,?,?,0,?,'',?,1,?)`, r.Name, r.Pattern, r.MatchType, action, mute, nowString()); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT INTO settings(key, value) VALUES('default_rules_version', ?)
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`, defaultRulesVersion); err != nil {
		return err
	}
	return tx.Commit()
}
