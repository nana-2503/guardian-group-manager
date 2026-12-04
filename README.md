# 守护者群管

基于 QQ 官方机器人开放平台的 QQ 群管理机器人：监控群消息中的关键词与链接，自动撤回违规消息，可选发送警告、禁言成员，并附带网页管理后台。后端 Go，数据存储 SQLite。机器人可通过后台「扫码绑定」直接创建/绑定，凭据自动写入配置并立即生效。

> 仓库只包含源码，不包含 `data/`、`config.yaml`、数据库与前端构建产物；首次运行会自动生成配置和数据库，前端资源由 `npm run build` 或 Docker 构建生成。

> 本项目只使用 QQ 官方机器人接口，不需要 NapCat / OneBot，也不存在扫码登录协议号的风险。扫码绑定使用腾讯官方 `@tencent-connect/qqbot-connector` SDK（仅在服务器可选安装 Node.js 时需要），之后生成邀请二维码把机器人拉进群。

## 功能

- **关键词过滤**：包含 / 完全匹配 / 正则三种匹配方式，可区分大小写。内置广告、AI 中转、辱骂、色情，以及 Telegram/电报/纸飞机、VPN/梯子/翻墙/机场节点、游戏外挂/作弊等敏感词规则；同时覆盖赌博博彩、跑分洗钱、毒品枪爆、假证假币、个人信息买卖、贷款套现、传销资金盘、账号交易、色情引流、黑客盗号、走私违禁品等灰产内容（可按需停用或修改）。
- **处理动作**：规则可配置仅撤回、撤回 + 警告、撤回 + 警告 + 禁言（默认 600 秒，最长 30 天）。
- **违规处置**：命中违规直接撤回，不再发送提醒；可按群设置违规次数上限、统计窗口，达到上限后自动禁言（时长可设），或设置「违规达到 N 次直接移出群聊」（0 = 关闭，需官方白名单权限）。
- **群昵称检测**：按群开关；检测发言人的群昵称（为空时回退 QQ 昵称）是否含广告或违规链接，命中后按该群处置方式禁言/移出；同一昵称 12 小时内只检测一次。
- **刷屏检测**：按群开关；可设置「X 秒内发送 N 条消息」判定刷屏，触发后自动禁言（时长可设）。
- **链接拦截**：按群开关；支持域名白名单（含子域名），可设置撤回后的提示文案。
- **图片识别**：按群开关，Docker 镜像内置 Tesseract（`chi_sim+eng`）；图片 OCR 出的文字同样走关键词/链接规则，默认撤回 + 警告。二维码内容无法识别，以文字水印类广告为主。
- **AI 检测（逐群开关）**：在群组页为每个群单独开启。开启后，该群**已开启的检测项**全部改为交给大模型：关键词过滤 → 文本送审，禁止链接 → 含链接时的消息与卡片跳转送审，图片识别 → 图片送视觉模型；**未开启的检测项完全不检测**。可设置「最低撤回置信度」（0 表示不限制，例如 0.90 表示只有 AI 置信度 ≥ 0.90 才撤回）；低于阈值的判定视为未命中。AI 调用失败时才用对应项的本地规则兜底（关键词/链接/OCR）。文本用对话模型，图片用视觉模型（默认 `deepseek-flash`，只判广告、不提取文字）。支持 DeepSeek 官方与 OpenCode Go 订阅（`https://opencode.ai/inference/go/openai/v1`，自动带上 `x-opencode-session` 与客户端 UA），也可自定义任意 OpenAI 兼容接口与请求头；模型可从接口拉取后从列表选择，也可直接输入自定义模型名。
- **并发与排队**：AI 请求并发与排队等待时间均可调（并发默认 6，最大 32；等待默认 20 秒，最大 120 秒）。突发消息会排队等待，而不是直接跳过，超时才回退本地规则。
- **AI 违规日志**：只记录 AI 判定为广告并撤回的消息（正常放行不记录），保存请求体（图片 base64 已省略）、模型返回、判定原因、耗时与**消息原文**，在后台「AI 日志」页查看详情。
- **消息覆盖**：文本、聊天记录/引用等嵌套内容；链接检测额外覆盖 ARK 卡片跳转地址，但不会把 QQ 图片/文件的 CDN 地址误判为外链。
- **逐群配置**：启用管理、关键词过滤、禁止链接、图片识别、AI 检测、违规次数上限与处置方式、管理员免检、成员白名单。
- **处理日志**：关键词/链接/图片/AI/系统记录，含群、成员、命中内容、结果与失败原因。
- **扫码绑定**：后台点击「扫码绑定机器人」，手机 QQ 扫码后选择已有机器人或新建机器人，AppID/AppSecret 自动保存到 `config.yaml`，无需重启、无需手动填写。
- **邀请二维码**：后台直接生成机器人资料链接与二维码，群主扫码添加。
- **管理员登录**：内置账号密码登录，会话 Cookie 保护全部 `/api` 接口；账号在 `config.yaml` 中配置，密码留空时首次启动自动生成。

## 官方能力边界（务必先读）

| 项目 | 限制 |
| --- | --- |
| 撤回普通成员消息 | 机器人必须是群管理员；消息发送不超过 **2 分钟** |
| 撤回群主/管理员消息 | 官方接口不允许 |
| 禁言 | 机器人必须是群管理员；只能禁言普通成员，单次最长 30 天 |
| 全量群消息 | 群主需在手机 QQ 群设置中把「机器人可获取的群聊消息范围」设为「获取群内全部消息」，否则机器人只能收到 @ 它的消息 |
| 警告文本 | 官方接口禁止机器人发送含 URL 的文本，警告文案不能带链接 |
| 被动回复 | 依赖原消息 ID，窗口 60 分钟、次数有限；代码会先发提示再撤回 |
| 群 ID / 成员 ID | 均为 openid 字符串，不是 QQ 号；没有“列出我加入的群”接口，群由事件自动登记 |

## 接入步骤

**方式一：后台扫码绑定（推荐）**

1. 服务器安装 Node.js 18+（仅扫码绑定需要；已安装可跳过），进入项目目录执行 `npm install --prefix qrbind`。
2. 启动服务，打开管理后台，点击「扫码绑定机器人」。
3. 用手机 QQ 扫码，在页面中选择已有机器人，或点击「+」新建机器人；确认后后台会收到 AppID/AppSecret，自动保存到 `config.yaml` 并立即连接。
4. 在开放平台为机器人开通群消息能力（群聊消息事件）。
5. 点击「邀请机器人进群」，群主用手机 QQ 扫码或打开链接，把机器人添加到群聊。
6. **把机器人设为群管理员**，否则无法撤回他人消息和禁言。
7. 群主在手机 QQ 群设置 → 群机器人 → 机器人可获取的群聊消息范围，选择「获取群内全部消息」。
8. 机器人进群后会自动出现在「群组」页；按需开启「禁止链接」，在「关键词」页添加规则。

**方式二：手动填写凭据（无 Node.js 环境）**

在 [QQ 开放平台](https://q.qq.com/qqbot/) 创建/绑定机器人，取得 AppID 与 AppSecret，填入 `config.yaml` 的 `qq_bot.app_id` / `qq_bot.app_secret` 后重启；其余步骤同上。

> 群名不会由官方消息事件提供，后台显示的是群 openid；可以在群组页点击「编辑」填写备注名。

## 构建与运行

要求 Go 1.26+。扫码绑定为可选功能，额外需要 Node.js 18+。

管理后台使用 React + Vite + Tailwind + shadcn（Base UI），构建产物输出到 `internal/web/static` 并嵌入 exe：

```bash
# 构建管理后台
cd frontend
npm install
npm run build
cd ..

# 编译并运行
go build -o groupguard.exe .
# 可选：启用后台扫码绑定
npm install --prefix qrbind
./groupguard.exe
```

本地开发前端时执行 `npm run dev`（开发服务器会把 `/api` 代理到 `127.0.0.1:8090`）。

> 前端组件规范：所有 UI 组件必须使用 shadcn 的 `base-nova` 风格（底层 Base UI，`@base-ui/react`），通过 shadcn MCP / CLI 生成，禁止使用 HeroUI、Radix UI 或原生表单控件。详见项目根目录 `AGENTS.md`。

首次运行会自动创建 `config.yaml` 与 `data/groupguard.db`。默认监听 `0.0.0.0:8090`。部署时请把 `groupguard.exe`、`qrbind/`（含 `node_modules`）与 `config.yaml` 放在同一目录；不使用扫码绑定时可以只部署 exe。

```bash
go test ./...
go vet ./...
```

## 配置

```yaml
listen: "0.0.0.0:8090"         # 管理后台监听地址
database: "data/groupguard.db" # SQLite 数据库路径

admin:                         # 管理后台登录账号
  username: "admin"
  password: ""                 # 明文或 bcrypt 哈希；留空首次启动自动生成
  session_hours: 12            # 登录有效期（小时）

qq_bot:
  app_id: ""                   # 机器人 AppID（扫码绑定后自动写入）
  app_secret: ""               # 机器人 AppSecret（扫码绑定后自动写入）
  console_url: "https://q.qq.com/qqbot/"

qr_bind:                       # 扫码绑定辅助进程（可选）
  node_path: ""                # Node.js 路径，留空自动查找；也可设 GROUPGUARD_NODE
  script_path: "qrbind/index.mjs"

image_moderation:              # 图片广告识别（可选，需安装 tesseract + 中文语言包）
  enabled: true                 # 总开关（逐群另有 image_check 开关）
  action: "recall_warn"         # recall | recall_warn | recall_mute
  notice: "图片广告已撤回，请勿发布"
  tesseract_path: "tesseract"
  languages: "chi_sim+eng"
  timeout_seconds: 20
  max_mb: 5
  mute_seconds: 600
```

修改 `admin` 后需重启服务生效。想避免在配置文件中保存明文密码时，可生成 bcrypt 哈希后填入 `password`：

```bash
./groupguard.exe -hash-password 你的密码
# 输出 $2a$10$... 整段填入 admin.password
```

使用后台扫码绑定时，凭据会自动写入 `config.yaml`（保留原有注释）并对当前进程热生效，无需重启。手动修改 `AppID` / `AppSecret` 仍需重启服务。`config.yaml` 含敏感信息，建议限制文件权限。数据库使用 WAL 模式，备份时请同时复制 `.db`、`.db-wal`、`.db-shm`，或先停服再复制 `.db`。

## 管理命令

管理员在群里发送 `#status` 可查看：

- 机器人运行时长、当前群名、数据时间
- 本群检测总数、撤回成功数、今日检测、按关键词/链接/图片/AI 分类统计
- 服务器 CPU 型号与核心数、使用率、负载、内存、进程内存、磁盘占用、系统运行时长

回复使用 Markdown（官方群聊 Markdown 已对全部机器人开放），发送失败会自动回退纯文本。

权限按群单独设置：群组页「命令」按钮可配置「允许群主/管理员使用」以及额外命令管理员 openid 名单。命令优先于违规检测处理，不会触发关键词/链接/AI 规则。

## 管理后台

- **概览**：连接状态、机器人信息、群数、规则数、今日撤回数、扫码绑定与接入引导。
- **关键词**：分页查看规则，支持增删改；警告文案会校验长度与是否包含链接。首次启动会写入内置敏感词（广告、AI 中转、辱骂、色情、电报/纸飞机、VPN/梯子、外挂、赌博博彩、跑分洗钱、毒品枪爆、假证假币、个人信息、贷款套现、传销资金盘、账号交易、色情引流、黑客盗号、走私违禁品），已存在同名规则不会被覆盖。
- **群组**：逐群开关（关键词过滤、禁止链接、图片识别、AI 检测、群昵称检测、刷屏检测）；「处置」可设置违规次数上限、统计窗口、禁言时长、直接移出群聊次数，以及刷屏检测的时间窗口（秒）、消息条数上限与禁言时长；「命令」可设置允许使用 `#status` 的群主/管理员开关与额外成员名单；点击「成员」查看群成员列表（含 openid，可复制，支持搜索），官方接口无权限时自动显示本地发言记录；豁免成员填写成员 openid，支持逗号/换行分隔，最多 200 个。
- **日志**：按类型筛选（关键词/链接/图片/昵称/AI/系统），分页查看处理结果；每行提供「踢人」按钮，可直接将成员移出群聊（需官方白名单权限）。
- **AI 日志**：只列出 AI 判定违规并撤回的消息，含原文、请求体、返回内容与判定原因。
- **设置**：链接白名单与链接违规提示；AI 接口配置（服务商预设 DeepSeek / OpenCode Go / 自定义、地址、API Key、文本/视觉模型（拉取列表后选择，也支持手动输入）、图片细节级别、自定义请求头、超时、每日上限与测试按钮）。AI 开关在群组页逐群设置。

管理后台已内置账号登录：未登录时只能看到登录页，所有 `/api` 接口都会返回 401；登录状态保存在 HttpOnly Cookie 中，有效期由 `admin.session_hours` 控制，连续输错 5 次会锁定来源 IP 10 分钟。公网部署时建议仍保留一层反向代理认证，例如：

```nginx
location / {
    auth_basic "GuardianGroupManager";
    auth_basic_user_file /etc/nginx/guardian-group-manager.htpasswd;
    proxy_pass http://127.0.0.1:8090;
    proxy_set_header Host $host;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
}
```

配合把 `config.yaml` 中的 `listen` 改为 `127.0.0.1:8090`，避免绕过代理直接访问。

## 数据迁移

早期 NapCat 版本以 QQ 号（INTEGER）作为群主键。升级到官方机器人版本后，openid 与旧 QQ 号无法对应，服务启动时会把旧表重命名为 `groups_legacy_<时间戳>` / `logs_legacy_<时间戳>` 保留备份，然后重建新表；不会删除旧数据。确认无需后可以自行删除备份表。

## 目录结构

```
main.go                     启动与依赖装配
config.yaml                 运行时配置（首次启动自动生成）
internal/config/            配置加载与默认模板
internal/qq/                官方 OpenAPI 客户端、网关、事件类型
internal/bot/               消息处理与违规处置
internal/rules/             关键词引擎、链接检测
internal/store/             SQLite 存储与旧表迁移
internal/qrconnect/         扫码绑定子进程管理
internal/web/               HTTP API 与内嵌管理后台
qrbind/                     Node.js 扫码辅助脚本与依赖
```

## HTTP API

| 方法 | 路径 | 说明 |
| --- | --- | --- |
| GET | `/api/overview` | 概览统计与机器人状态 |
| POST | `/api/bot/qr-bind/start` | 开始扫码绑定，返回二维码 |
| GET | `/api/bot/qr-bind/status` | 扫码绑定状态（等待 / 成功 / 失败） |
| POST | `/api/bot/qr-bind/cancel` | 取消扫码绑定 |
| GET | `/api/bot/invite` | 邀请链接（未配置时 409） |
| GET | `/api/bot/qr` | 邀请二维码 PNG（未配置时 409） |
| GET / POST | `/api/rules` | 规则分页列表（`limit` / `offset`，返回 `items/total/enabled`）/ 新建 |
| PUT / DELETE | `/api/rules/{id}` | 修改 / 删除规则 |
| GET | `/api/groups` | 群列表 |
| PUT | `/api/groups/{id}` | 更新群配置（id 为群 openid） |
| GET | `/api/groups/{id}/members` | 群成员列表（含 openid；官方接口无权限时降级返回本地发言记录） |
| POST | `/api/groups/{id}/members/{member}/kick` | 手动将成员移出群聊（需官方白名单权限） |
| GET | `/api/logs` | 日志（`limit`、`offset`、`kind`、`group_id`） |
| GET | `/api/ai-logs` | AI 请求日志（`limit`、`offset`、`kind`、`group_id`） |
| GET / PUT | `/api/settings` | 全局设置 |
| POST | `/api/settings/ai/test` | 用当前参数测试 AI 接口连通性 |
| POST | `/api/settings/ai/models` | 拉取接口提供的模型列表 |

## 常见问题

- **扫码绑定提示找不到 Node.js**：安装 Node.js 18+ 后重启，或在 `config.yaml` 的 `qr_bind.node_path` 填写 `node` 可执行文件的绝对路径（Windows 常见为 `C:\Program Files\nodejs\node.exe`），也可设置环境变量 `GROUPGUARD_NODE`。
- **扫码绑定提示未安装扫码组件**：在项目目录执行 `npm install --prefix qrbind`，确认 `qrbind/node_modules/@tencent-connect/qqbot-connector` 存在后重试。
- **扫码后没有反应**：二维码默认会自动刷新；请确认手机 QQ 已登录，并在扫码页选择或创建机器人后点击确认。服务器无法访问腾讯接口时，弹窗会显示具体错误。
- **群组页为空**：没有“拉取群列表”接口，只有机器人收到事件后才会登记。重新邀请机器人进群，或在群里 @ 机器人发一条消息即可。
- **消息范围显示「仅@消息」**：群主尚未开放全量消息，只能检查 @ 机器人的内容。
- **撤回失败，提示超过 2 分钟**：官方硬限制，无法绕过；可改用关键词提前拦截或开启禁言。
- **撤回失败，提示无权限**：确认机器人是群管理员，且被处理者是普通成员。
- **移出群聊失败，提示 40103011**：平台已关闭该机器人的「群操作权限」。请到 QQ 开放平台检查群管理/成员管理相关权限是否开启、机器人是否被限制，并确认机器人是群管理员；权限调整后可能需要重新邀请机器人或等待生效。
- **警告发送失败**：检查文案是否包含 URL；也可能超过被动回复窗口或回复次数。
- **邀请链接获取失败**：确认 AppID/AppSecret 正确、机器人已上线/发布，并且开放平台允许使用分享接口。
- **收到重复处理**：网关可能重复投递同一 `msg_id`，服务已做 10 分钟去重；若仍出现，请检查是否重复部署了多个实例。