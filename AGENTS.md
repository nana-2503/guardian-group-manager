# 守护者群管 项目规范（长期记忆）

> 本文件记录项目的长期约定，后续所有会话都必须遵守。

## 前端组件库：shadcn + Base UI

**硬性规则：前端所有 UI 组件必须使用 shadcn（`components.json` 的 `base-nova` 风格），底层基于 Base UI（`@base-ui/react`），禁止使用 HeroUI、Radix UI 或原生表单控件。**

- 生成/更新组件必须通过 shadcn MCP 或 `npx shadcn@latest add ...`，不要手写组件源码。
- 组件统一放在 `frontend/src/components/ui/`；业务组件放在 `frontend/src/components/`。
- `frontend/src/index.css` 保留 `@import "tailwindcss";`、`@import "tw-animate-css";`、`@import "shadcn/tailwind.css";`，不要再引入 HeroUI 样式。
- 图标库使用 `lucide-react`。
- Toast 使用 `sonner`（`@/components/ui/sonner`）。
- Base UI 常用语法：
  - 组合渲染使用 `render={<Button ... />}`，不再使用 `asChild`。
  - Select / Switch / Checkbox 使用 `value` / `checked` 与 `onValueChange` / `onCheckedChange`。
  - Tooltip / Popover / DropdownMenu 的触发器通过 `render` 传入按钮。
  - 应用根部需要 `TooltipProvider`。

### 重新生成组件

```bash
cd frontend
npx shadcn@latest add button card dialog select switch ... -y -o
```

- 需要新组件时先用 shadcn MCP 搜索并查看示例，确认 Base UI API 后再落地。
- 主题变量仍使用 `--app-*` 前缀，并在 `index.css` 的 `@theme inline` 中映射为 Tailwind 颜色；`sonner` 等直接读取 `var(--*)` 的地方使用别名。
- 暗色模式使用 `next-themes`，`ThemeProvider` 位于 `main.tsx`，切换入口为 `ThemeMenu`（顶栏和登录页）。暗色变量写在自定义 `:root` 之后的 `.dark` 块中，避免被浅色变量覆盖；`index.html` 里有预加载脚本防止闪白。

## 后端约定（摘要）

- Go 1.26，SQLite（modernc.org/sqlite），数据目录 `data/`。
- 违规处置：命中后静默撤回，不发送 @ 或提示；达到群内累计上限后再禁言/踢人。关键词动作支持 `recall` / `recall_warn` / `recall_mute` / `recall_kick`；`recall_kick` 会先撤回消息再移出成员并加入黑名单，并跳过累计处置，避免重复操作。
- 移出成员：手动踢人、关键词 `recall_kick`、累计违规踢人、群昵称踢人都会调用官方批量移除接口并带上 `add_to_member_blacklist=true`，成员被移出后同时加入群黑名单，禁止再次入群。
- 检测协作：本地规则与 AI 检测按群开关工作，AI 失败时才回退本地规则；「禁止链接」是硬规则，开启后先于 AI 执行，不受 AI 判定影响。群组页「关键词先于 AI」开关（`keyword_first`，默认关闭）开启后所有关键词规则都先于 AI 执行，命中直接处置；关闭时所有关键词都按 AI 优先、失败回退的逻辑执行，不再有单条规则强制优先。消息里的 @ 占位（`<@openid>`）会展开成 mentions 中的展示名（群名片优先）后送检，@ 显示名里的广告同样会被关键词/链接/AI 检出。
- 群昵称检测：按群开关；群昵称为空时用 QQ 昵称；命中后按群处置方式禁言/移出，并撤回触发消息（避免广告昵称继续展示在群里），同一昵称 12 小时内只处理一次。
- 群名片检测：按群开关（`group_card_check`，默认开启）；识别 `ark_data`（`ark_type=contact_card`、`tag=群名片`、`prompt/推荐群`、`card_type=group`、`p.qlogo.cn/gh/`）以及 `msg_elements` 嵌套卡片和只有结构化摘要的卡片；命中后静默撤回，不计入关键词/AI 检测。
- 空间分享检测：按群开关（`qzone_check`，默认开启）；识别空间说说、空间相册、空间动态、访客等卡片（`tag=QQ空间`、`空间说说/相册/动态`、`mqqapi://qzoneschema`、`mqzone://`、`qzonestyle.gtimg.cn/qzone` 图标等）；当前群的「群相册」不拦截；命中后静默撤回。`group_card_check` 与 `qzone_check` 都在 AI 检测之前执行。
- 刷屏检测：按群开关；窗口（秒）内消息数达到上限后自动禁言，触发后清空该成员计数；被豁免的成员不检测。
- AI 日志只记录违规（`is_ad=true`），并保存消息原文。
- AI 最低置信度：设置项 `ai_min_confidence`（0~1，0 表示不限制）；模型返回 `is_ad=true` 但 `confidence` 低于阈值时按未命中处理，不撤回、不记录 AI 违规日志。该阈值同时作用于文本、图片、视频首帧和群昵称检测。
- AI 视觉审核除广告外，还必须识别色情以及粪便/排泄物（屎、粑粑）、呕吐物等恶心图片，命中按群 AI 处置方式撤回/禁言。
- 视频检测：逐群「禁止视频」开关直接撤回所有视频（`video/*` 或常见视频扩展名）；未禁止时，开启「图片/视频检测」+「AI 检测」的群会由 ffmpeg 截取视频首帧，交给 AI 视觉审核（失败回退本地 OCR）。视频附件不再被当作图片处理，日志 `kind=video`。
- 内置敏感词：`internal/store/default_rules.go` 维护内置规则（广告、AI 中转、辱骂、色情、电报/纸飞机、VPN/梯子/翻墙、外挂/作弊，以及赌博博彩、跑分洗钱、毒品枪爆、假证假币、个人信息、贷款套现、传销资金盘、账号交易、色情引流、黑客盗号、走私违禁品、渗透测试、DDoS/CC 攻击等灰产）。`SeedDefaultRules` 在启动时按 `default_rules_version` 补齐缺失项，不覆盖同名规则；调整规则内容时需同时升级该版本号。
- 群管理命令：`#status` 由 `internal/statusimage` 生成 PNG 状态卡片（CPU/内存/磁盘/检测统计），通过 QQ 富媒体上传接口以图片消息返回；生成或上传失败时回退 Markdown/纯文本。Docker 运行镜像安装 `fonts-unifont` 提供中文像素字体，缺少中文字体时使用内置 Go Mono 并把非 ASCII 字符替换为 `?`。
- 新人欢迎：`GROUP_MEMBER_ADD`（intent `1<<24`）触发；`group_welcome` 表存按群开关/文字/图片标记，`welcome_images` 表存图片 BLOB；自动发送 `@` Markdown（文字留空时只发 @，不补默认语）和可选图片，均为主动消息（受 QQ 主动消息频次限制）。群成员事件权限不足时网关会自动退回仅群消息订阅并记录告警，避免机器人整体掉线。图片仅接受 PNG/JPG，最大 5MB。
- 构建/运行：`docker compose build && docker compose up -d`；测试 `go test ./...`。

## 协作约定

- 不要自动把代码推送到 GitHub（包括 `git push`、GitHub API 推送、创建提交等）；只有用户明确要求推送时才执行。
