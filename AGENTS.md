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

## 后端约定（摘要）

- Go 1.26，SQLite（modernc.org/sqlite），数据目录 `data/`。
- 违规处置：命中后静默撤回，不发送 @ 或提示；达到群内累计上限后再禁言/踢人。
- 日志页手动踢人：调用官方批量移除接口并带上 `add_to_member_blacklist=true`，成员被移出后同时加入群黑名单，禁止再次入群。
- 检测协作：本地规则与 AI 检测按群开关工作，AI 失败时才回退本地规则；「禁止链接」是硬规则，开启后先于 AI 执行，不受 AI 判定影响。`灰产-渗透测试`、`灰产-DDoS/CC攻击` 两个高风险关键词也先于 AI 执行（即使 AI 认为只是技术讨论）。
- 群昵称检测：按群开关；群昵称为空时用 QQ 昵称；命中后按群处置方式禁言/移出，同一昵称 12 小时内只处理一次。
- 群名片检测：按群开关（`group_card_check`，默认开启）；识别 `ark_data`（`ark_type=contact_card`、`tag=群名片`、`prompt/推荐群`、`card_type=group`、`p.qlogo.cn/gh/`）以及 `msg_elements` 嵌套卡片和只有结构化摘要的卡片；命中后静默撤回，不计入关键词/AI 检测。
- 空间分享检测：按群开关（`qzone_check`，默认开启）；识别空间说说、空间相册、空间动态、访客等卡片（`tag=QQ空间`、`空间说说/相册/动态`、`mqqapi://qzoneschema`、`mqzone://`、`qzonestyle.gtimg.cn/qzone` 图标等）；当前群的「群相册」不拦截；命中后静默撤回。`group_card_check` 与 `qzone_check` 都在 AI 检测之前执行。
- 刷屏检测：按群开关；窗口（秒）内消息数达到上限后自动禁言，触发后清空该成员计数；被豁免的成员不检测。
- AI 日志只记录违规（`is_ad=true`），并保存消息原文。
- AI 最低置信度：设置项 `ai_min_confidence`（0~1，0 表示不限制）；模型返回 `is_ad=true` 但 `confidence` 低于阈值时按未命中处理，不撤回、不记录 AI 违规日志。该阈值同时作用于文本、图片、视频首帧和群昵称检测。
- AI 视觉审核除广告外，还必须识别色情以及粪便/排泄物（屎、粑粑）、呕吐物等恶心图片，命中按群 AI 处置方式撤回/禁言。
- 视频检测：逐群「禁止视频」开关直接撤回所有视频（`video/*` 或常见视频扩展名）；未禁止时，开启「图片/视频检测」+「AI 检测」的群会由 ffmpeg 截取视频首帧，交给 AI 视觉审核（失败回退本地 OCR）。视频附件不再被当作图片处理，日志 `kind=video`。
- 内置敏感词：`internal/store/default_rules.go` 维护内置规则（广告、AI 中转、辱骂、色情、电报/纸飞机、VPN/梯子/翻墙、外挂/作弊，以及赌博博彩、跑分洗钱、毒品枪爆、假证假币、个人信息、贷款套现、传销资金盘、账号交易、色情引流、黑客盗号、走私违禁品、渗透测试、DDoS/CC 攻击等灰产）。`SeedDefaultRules` 在启动时按 `default_rules_version` 补齐缺失项，不覆盖同名规则；调整规则内容时需同时升级该版本号。
- 构建/运行：`docker compose build && docker compose up -d`；测试 `go test ./...`。
