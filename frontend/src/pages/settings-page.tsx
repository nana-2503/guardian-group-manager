import { useEffect, useState } from "react"
import {
  BrainCircuit,
  Info,
  Link2,
  Lock,
  Plus,
  RefreshCw,
  Save,
  Sparkles,
  Trash2,
  UserRound,
} from "lucide-react"
import { toast } from "@/lib/toast"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { ModelCombobox } from "@/components/model-combobox"
import { SelectField } from "@/components/select-field"
import { Skeleton } from "@/components/ui/skeleton"
import { Switch } from "@/components/ui/switch"
import { Textarea } from "@/components/ui/textarea"
import { PageHeader } from "@/components/page-header"
import { api, errorMessage } from "@/lib/api"
import type { AIHeader, AITestResult, Settings } from "@/lib/types"

const DEEPSEEK_BASE = "https://api.deepseek.com"
const OPENCODE_GO_BASE = "https://opencode.ai/inference/go/openai/v1"

type Provider = "deepseek" | "opencode" | "custom"

const PROVIDERS: Record<Exclude<Provider, "custom">, {
  label: string
  baseURL: string
  model: string
  visionModel: string
  headers: AIHeader[]
}> = {
  deepseek: {
    label: "DeepSeek 官方",
    baseURL: DEEPSEEK_BASE,
    model: "deepseek-chat",
    visionModel: "deepseek-flash",
    headers: [],
  },
  opencode: {
    label: "OpenCode Go 订阅",
    baseURL: OPENCODE_GO_BASE,
    model: "deepseek-v4.1-flash",
    visionModel: "deepseek-v4.1-flash",
    headers: [
      { name: "x-opencode-session", value: "ses_groupguard" },
      { name: "User-Agent", value: "GroupGuard/1.0" },
    ],
  },
}

export function SettingsPage({ username }: { username: string }) {
  const [whitelist, setWhitelist] = useState("")
  const [notice, setNotice] = useState("")
  const [aiBaseURL, setAIBaseURL] = useState(DEEPSEEK_BASE)
  const [aiAPIKey, setAIAPIKey] = useState("")
  const [aiModel, setAIModel] = useState("deepseek-chat")
  const [aiTimeout, setAITimeout] = useState(10)
  const [aiMinLength, setAIMinLength] = useState(4)
  const [aiMinConfidence, setAIMinConfidence] = useState(0)
  const [aiDailyLimit, setAIDailyLimit] = useState(300)
  const [aiVisionEnabled, setAIVisionEnabled] = useState(true)
  const [aiVisionModel, setAIVisionModel] = useState("deepseek-flash")
  const [aiVisionDetail, setAIVisionDetail] = useState<"low" | "high" | "original" | "auto">("low")
  const [aiMaxImageMB, setAIMaxImageMB] = useState(5)
  const [aiConcurrency, setAIConcurrency] = useState(6)
  const [aiQueueTimeout, setAIQueueTimeout] = useState(20)
  const [aiImageModel, setAIImageModel] = useState("")
  const [aiImageBaseURL, setAIImageBaseURL] = useState("")
  const [aiImageAPIKey, setAIImageAPIKey] = useState("")
  const [aiImageSize, setAIImageSize] = useState("1024x1024")
  const [aiImageTimeout, setAIImageTimeout] = useState(60)
  const [aiChatDailyLimit, setAIChatDailyLimit] = useState(200)
  const [aiChatCooldown, setAIChatCooldown] = useState(5)
  const [aiChatMaxReply, setAIChatMaxReply] = useState(500)
  const [aiChatMaxInput, setAIChatMaxInput] = useState(500)
  const [aiHeaders, setAIHeaders] = useState<AIHeader[]>([])
  const [provider, setProvider] = useState<Provider>("deepseek")
  const [models, setModels] = useState<string[]>([])
  const [fetchingModels, setFetchingModels] = useState(false)
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState(false)
  const [testResult, setTestResult] = useState<AITestResult | null>(null)

  useEffect(() => {
    let cancelled = false
    async function load() {
      try {
        const data = await api<Settings>("/api/settings")
        if (cancelled) return
        setWhitelist((data.link_whitelist ?? []).join("\n"))
        setNotice(data.link_notice ?? "")
        setAIBaseURL(data.ai_base_url || DEEPSEEK_BASE)
        setAIAPIKey(data.ai_api_key ?? "")
        setAIModel(data.ai_model || "deepseek-chat")
        setAITimeout(data.ai_timeout_seconds || 10)
        setAIMinLength(data.ai_min_length || 4)
        setAIMinConfidence(data.ai_min_confidence ?? 0)
        setAIDailyLimit(data.ai_daily_limit || 300)
        setAIVisionEnabled(data.ai_vision_enabled !== false)
        setAIVisionModel(data.ai_vision_model || "deepseek-flash")
        setAIVisionDetail(data.ai_vision_detail || "low")
        setAIMaxImageMB(data.ai_max_image_mb || 5)
        setAIConcurrency(data.ai_concurrency || 6)
        setAIQueueTimeout(data.ai_queue_timeout_seconds || 20)
        setAIImageModel(data.ai_image_model ?? "")
        setAIImageBaseURL(data.ai_image_base_url ?? "")
        setAIImageAPIKey(data.ai_image_api_key ?? "")
        setAIImageSize(data.ai_image_size || "1024x1024")
        setAIImageTimeout(data.ai_image_timeout_seconds || 60)
        setAIChatDailyLimit(data.ai_chat_daily_limit || 200)
        setAIChatCooldown(data.ai_chat_cooldown_seconds || 5)
        setAIChatMaxReply(data.ai_chat_max_reply_chars || 500)
        setAIChatMaxInput(data.ai_chat_max_input_chars || 500)
        setAIHeaders(Array.isArray(data.ai_headers) ? data.ai_headers : [])
        const base = (data.ai_base_url || "").replace(/\/+$/, "")
        if (base === OPENCODE_GO_BASE) setProvider("opencode")
        else if (base === DEEPSEEK_BASE) setProvider("deepseek")
        else setProvider("custom")
      } catch (err) {
        toast.error(errorMessage(err))
      } finally {
        if (!cancelled) setLoading(false)
      }
    }
    void load()
    return () => {
      cancelled = true
    }
  }, [])

  async function save() {
    const domains = whitelist
      .split(/\r?\n/)
      .map((value) => value.trim())
      .filter(Boolean)
    setSaving(true)
    try {
      await api("/api/settings", {
        method: "PUT",
        body: {
          link_whitelist: domains,
          link_notice: notice.trim(),
          ai_base_url: aiBaseURL.trim() || DEEPSEEK_BASE,
          ai_api_key: aiAPIKey.trim(),
          ai_model: aiModel.trim() || "deepseek-chat",
          ai_timeout_seconds: aiTimeout,
          ai_min_length: aiMinLength,
          ai_min_confidence: aiMinConfidence,
          ai_daily_limit: aiDailyLimit,
          ai_action: "recall",
          ai_notice: "",
          ai_mute_seconds: 600,
          ai_vision_enabled: aiVisionEnabled,
          ai_vision_model: aiVisionModel.trim() || "deepseek-flash",
          ai_vision_detail: aiVisionDetail,
          ai_max_image_mb: aiMaxImageMB,
          ai_concurrency: aiConcurrency,
          ai_queue_timeout_seconds: aiQueueTimeout,
          ai_image_model: aiImageModel.trim(),
          ai_image_base_url: aiImageBaseURL.trim(),
          ai_image_api_key: aiImageAPIKey.trim(),
          ai_image_size: aiImageSize.trim() || "1024x1024",
          ai_image_timeout_seconds: aiImageTimeout,
          ai_chat_daily_limit: aiChatDailyLimit,
          ai_chat_cooldown_seconds: aiChatCooldown,
          ai_chat_max_reply_chars: aiChatMaxReply,
          ai_chat_max_input_chars: aiChatMaxInput,
          ai_headers: aiHeaders
            .map((h) => ({ name: h.name.trim(), value: h.value.trim() }))
            .filter((h) => h.name || h.value),
        },
      })
      setNotice(notice.trim())
      toast.success("设置已保存")
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  async function testAI() {
    setTesting(true)
    setTestResult(null)
    try {
      const result = await api<AITestResult>("/api/settings/ai/test", {
        method: "POST",
        body: {
          base_url: aiBaseURL.trim() || DEEPSEEK_BASE,
          api_key: aiAPIKey.trim(),
          model: aiModel.trim() || "deepseek-chat",
          timeout_seconds: aiTimeout,
          headers: aiHeaders.filter((h) => h.name.trim()),
        },
      })
      setTestResult(result)
      toast.success(result.is_ad ? "接口可用，示例消息判定为广告" : "接口可用，示例消息判定为正常")
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setTesting(false)
    }
  }

  function applyProvider(next: Provider) {
    setProvider(next)
    if (next === "custom") return
    const preset = PROVIDERS[next]
    setAIBaseURL(preset.baseURL)
    setAIModel(preset.model)
    setAIVisionModel(preset.visionModel)
    setAIHeaders(preset.headers.map((h) => ({ ...h })))
    setModels([])
  }

  function updateHeader(index: number, patch: Partial<AIHeader>) {
    setAIHeaders((prev) => prev.map((h, i) => (i === index ? { ...h, ...patch } : h)))
  }

  function addHeader() {
    setAIHeaders((prev) => [...prev, { name: "", value: "" }])
  }

  function removeHeader(index: number) {
    setAIHeaders((prev) => prev.filter((_, i) => i !== index))
  }

  async function fetchModels() {
    setFetchingModels(true)
    try {
      const result = await api<{ models: string[] }>("/api/settings/ai/models", {
        method: "POST",
        body: {
          base_url: aiBaseURL.trim() || DEEPSEEK_BASE,
          api_key: aiAPIKey.trim(),
          headers: aiHeaders.filter((h) => h.name.trim()),
        },
      })
      setModels(Array.isArray(result.models) ? result.models : [])
      toast.success(`已获取 ${result.models?.length ?? 0} 个模型`)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setFetchingModels(false)
    }
  }

  return (
    <div className="space-y-5">
      <PageHeader
        title="设置"
        description="链接白名单、AI 广告识别与全局提示，保存后立即生效。"
        actions={
          <Button onClick={() => void save()} disabled={saving || loading}>
            <Save />
            {saving ? "保存中…" : "保存设置"}
          </Button>
        }
      />

      <div className="grid gap-4 lg:grid-cols-3">
        <Card className="gap-4 lg:col-span-2">
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <Link2 className="size-4 text-primary" />
              链接拦截
            </CardTitle>
            <CardDescription>白名单内的链接不会触发撤回与提示。</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            {loading ? (
              <div className="space-y-3">
                <Skeleton className="h-4 w-28" />
                <Skeleton className="h-40 w-full rounded-lg" />
                <Skeleton className="h-4 w-32" />
                <Skeleton className="h-8 w-full rounded-lg" />
              </div>
            ) : (
              <>
                <div className="space-y-2">
                  <Label htmlFor="link-whitelist">链接域名白名单</Label>
                  <Textarea
                    id="link-whitelist"
                    rows={7}
                    value={whitelist}
                    onChange={(e) => setWhitelist(e.target.value)}
                    placeholder={"每行一个域名，例如：\nqq.com\ndocs.python.org"}
                    className="mono text-xs"
                  />
                  <p className="text-xs text-muted-foreground">
                    白名单内（含子域名）的链接不会被拦截；留空表示所有链接都拦截。
                  </p>
                </div>
                <div className="space-y-2">
                  <Label htmlFor="link-notice">链接违规提示（可选）</Label>
                  <Input
                    id="link-notice"
                    maxLength={200}
                    value={notice}
                    onChange={(e) => setNotice(e.target.value)}
                    placeholder="例如：本群禁止发送外部链接，请遵守群规。"
                  />
                  <p className="text-xs text-muted-foreground">
                    链接被撤回后机器人在群里发送的提示文案；留空则不提示。官方接口禁止机器人发送链接文本，文案请勿包含 URL。
                  </p>
                </div>
              </>
            )}
          </CardContent>
        </Card>

        <Card className="brand-gradient gap-4 border-0 ring-primary/15">
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <Lock className="size-4 text-primary" />
              登录与安全
            </CardTitle>
            <CardDescription>后台已启用管理员账号登录。</CardDescription>
          </CardHeader>
          <CardContent className="space-y-3 text-sm leading-6 text-muted-foreground">
            <div className="flex items-center justify-between gap-3 rounded-lg bg-background/70 p-3 backdrop-blur-sm">
              <span className="flex items-center gap-2 text-xs">
                <UserRound className="size-3.5 text-primary" />
                当前账号
              </span>
              <Badge variant="secondary">{username}</Badge>
            </div>
            <p>
              账号、密码与登录有效期在 config.yaml 的 <code className="text-foreground">admin</code>{" "}
              中配置，修改后重启服务生效。密码支持明文或 bcrypt 哈希（$2a$/$2b$/$2y$ 开头），可用{" "}
              <code className="break-all text-foreground">groupguard.exe -hash-password 新密码</code>{" "}
              生成哈希。
            </p>
            <div className="rounded-lg bg-background/70 p-3 text-xs leading-5 backdrop-blur-sm">
              <p className="flex items-start gap-2">
                <Info className="mt-0.5 size-3.5 shrink-0 text-primary" />
                公网部署时建议在反向代理层再加一层访问认证，并只对可信网络开放端口；AppID /
                AppSecret 保存在 config.yaml 中，修改后重启服务生效。
              </p>
            </div>
          </CardContent>
        </Card>
      </div>

      <Card className="gap-4">
        <CardHeader>
          <CardTitle className="flex items-center gap-2">
            <BrainCircuit className="size-4 text-primary" />
            AI 检测接口
          </CardTitle>
          <CardDescription>
            这里只配置接口与模型；是否启用 AI 检测在「群组」页逐群开关。开启后该群已开启的检测项（关键词过滤、禁止链接、图片/视频检测）改为由模型判定，未开启的检测项不检测；图片与视频首帧会同时检查广告、色情、粪便/排泄物等恶心内容以及赌博、跑分、毒品、假证等灰产内容。最低撤回置信度用于过滤低置信度判定，0 表示不限制。本地规则仅在 AI 调用失败时兜底。兼容 DeepSeek、OpenCode Go 等 OpenAI 格式接口。
          </CardDescription>
        </CardHeader>
        <CardContent className="space-y-4">
          <div className="grid gap-4 md:grid-cols-2">
            <div className="space-y-2 md:col-span-2">
              <Label htmlFor="ai-provider">服务商预设</Label>
              <SelectField
                items={{
                  deepseek: "DeepSeek 官方",
                  opencode: "OpenCode Go 订阅",
                  custom: "自定义",
                }}
                value={provider}
                onValueChange={(v) => applyProvider(v as Provider)}
                ariaLabel="服务商预设"
              />
              <p className="text-xs text-muted-foreground">
                OpenCode Go 会自动填好专用地址与 `x-opencode-session` 请求头；Key 使用
                `oc_sk_` 开头的 Console API Key。
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="ai-base-url">接口地址</Label>
              <Input
                id="ai-base-url"
                value={aiBaseURL}
                onChange={(e) => setAIBaseURL(e.target.value)}
                placeholder={DEEPSEEK_BASE}
                className="mono text-xs"
                autoComplete="off"
              />
              <p className="text-xs text-muted-foreground">
                可填域名、以 /v1 结尾的地址，或完整 chat/completions 地址。
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="ai-model">模型</Label>
              <ModelCombobox
                id="ai-model"
                value={aiModel}
                onValueChange={setAIModel}
                models={models}
                placeholder="deepseek-chat"
                ariaLabel="模型"
              />
              <p className="text-xs text-muted-foreground">
                可从「拉取模型」的结果中选择，也可以直接输入自定义模型名。
              </p>
            </div>
            <div className="space-y-2 md:col-span-2">
              <Label htmlFor="ai-api-key">API Key</Label>
              <Input
                id="ai-api-key"
                type="password"
                value={aiAPIKey}
                onChange={(e) => setAIAPIKey(e.target.value)}
                placeholder="sk-..."
                className="mono text-xs"
                autoComplete="new-password"
              />
              <p className="text-xs text-muted-foreground">
                Key 保存在本地数据库，仅用于调用上面配置的接口；留空则 AI 审核不生效。
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="ai-timeout">单条超时（秒）</Label>
              <Input
                id="ai-timeout"
                type="number"
                min={1}
                max={60}
                value={aiTimeout}
                onChange={(e) => setAITimeout(Number(e.target.value) || 10)}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="ai-daily-limit">每日调用上限</Label>
              <Input
                id="ai-daily-limit"
                type="number"
                min={1}
                max={100000}
                value={aiDailyLimit}
                onChange={(e) => setAIDailyLimit(Number(e.target.value) || 300)}
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="ai-concurrency">AI 并发数</Label>
              <Input
                id="ai-concurrency"
                type="number"
                min={1}
                max={32}
                value={aiConcurrency}
                onChange={(e) => setAIConcurrency(Number(e.target.value) || 6)}
              />
              <p className="text-xs text-muted-foreground">
                同时处理的请求数；突发消息会排队，等待超时才回退本地规则。
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="ai-queue-timeout">排队等待上限（秒）</Label>
              <Input
                id="ai-queue-timeout"
                type="number"
                min={1}
                max={120}
                value={aiQueueTimeout}
                onChange={(e) => setAIQueueTimeout(Number(e.target.value) || 20)}
              />
              <p className="text-xs text-muted-foreground">
                并发已满时最多等待多久；超时后该条消息改用本地规则。
              </p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="ai-min-length">最短检测字数</Label>
              <Input
                id="ai-min-length"
                type="number"
                min={1}
                max={2000}
                value={aiMinLength}
                onChange={(e) => setAIMinLength(Number(e.target.value) || 4)}
              />
              <p className="text-xs text-muted-foreground">少于该字数的消息不送审，节省调用。</p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="ai-min-confidence">最低撤回置信度</Label>
              <Input
                id="ai-min-confidence"
                type="number"
                min={0}
                max={1}
                step={0.05}
                value={aiMinConfidence}
                onChange={(e) =>
                  setAIMinConfidence(
                    Math.min(1, Math.max(0, Number(e.target.value) || 0)),
                  )
                }
              />
              <p className="text-xs text-muted-foreground">
                0 表示不限制；例如 0.90 表示只有 AI 置信度 ≥ 0.90 才撤回。
              </p>
            </div>
            <div className="flex items-end gap-2 md:col-span-2">
              <Button
                type="button"
                variant="outline"
                className="flex-1"
                onClick={() => void fetchModels()}
                disabled={fetchingModels || loading}
              >
                <RefreshCw className={fetchingModels ? "animate-spin" : ""} />
                {fetchingModels ? "拉取中…" : "拉取模型"}
              </Button>
              <Button
                type="button"
                variant="outline"
                className="flex-1"
                onClick={() => void testAI()}
                disabled={testing || loading}
              >
                <Sparkles />
                {testing ? "测试中…" : "测试接口"}
              </Button>
            </div>
          </div>

          <div className="space-y-3 rounded-lg border p-3">
            <div className="flex items-center justify-between gap-3">
              <span className="space-y-0.5">
                <span className="block text-sm font-medium">图片/视频首帧也走视觉模型</span>
                <span className="block text-xs text-muted-foreground">
                  直接用视觉模型看图片和视频首帧，判断广告、色情、粪便/排泄物等恶心内容，以及赌博、跑分、毒品、假证等灰产内容，不做文字提取；失败时自动回退本地 OCR。
                </span>
              </span>
              <Switch
                checked={aiVisionEnabled}
                onCheckedChange={setAIVisionEnabled}
                aria-label="图片/视频首帧也走视觉模型"
              />
            </div>
            <div className="grid gap-4 md:grid-cols-3">
              <div className="space-y-2">
                <Label htmlFor="ai-vision-model">视觉模型</Label>
                <ModelCombobox
                  id="ai-vision-model"
                  value={aiVisionModel}
                  onValueChange={setAIVisionModel}
                  models={models}
                  placeholder="deepseek-flash"
                  ariaLabel="视觉模型"
                />
                <p className="text-xs text-muted-foreground">
                  可从拉取结果中选择，也可以直接输入。
                </p>
              </div>
              <div className="space-y-2">
                <Label htmlFor="ai-vision-detail">图片细节级别</Label>
                <SelectField
                  items={{
                    low: "low（更快更省）",
                    high: "high",
                    original: "original",
                    auto: "auto",
                  }}
                  value={aiVisionDetail}
                  onValueChange={(v) =>
                    setAIVisionDetail(v as "low" | "high" | "original" | "auto")
                  }
                  ariaLabel="图片细节级别"
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="ai-max-image-mb">图片大小上限（MB）</Label>
                <Input
                  id="ai-max-image-mb"
                  type="number"
                  min={1}
                  max={32}
                  value={aiMaxImageMB}
                  onChange={(e) => setAIMaxImageMB(Number(e.target.value) || 5)}
                />
              </div>
            </div>
          </div>

          <div className="space-y-3 rounded-lg border p-3">
            <div className="space-y-0.5">
              <p className="text-sm font-medium">群聊助手与图片生成</p>
              <p className="text-xs text-muted-foreground">
                在「群组」页选择「仅 @ 机器人」或「所有消息」后生效。模型只回复文字和生成图片，不执行代码、不查询服务器信息。
              </p>
            </div>
            <div className="grid gap-4 md:grid-cols-2">
              <div className="space-y-2 md:col-span-2">
                <Label htmlFor="ai-image-model">图片生成模型（可选）</Label>
                <ModelCombobox
                  id="ai-image-model"
                  value={aiImageModel}
                  onValueChange={setAIImageModel}
                  models={models}
                  placeholder="例如 gpt-image-1 / flux.1"
                  ariaLabel="图片生成模型"
                  emptyHint="可直接输入图片模型名；留空关闭图片生成"
                />
                <p className="text-xs text-muted-foreground">
                  留空关闭图片生成；填好后调用 OpenAI 兼容的 /images/generations 接口。
                </p>
              </div>
              <div className="space-y-2">
                <Label htmlFor="ai-image-base-url">图片接口地址（可选）</Label>
                <Input
                  id="ai-image-base-url"
                  value={aiImageBaseURL}
                  onChange={(e) => setAIImageBaseURL(e.target.value)}
                  placeholder="留空复用；也可填完整 /images/generations 地址"
                  className="mono text-xs"
                  autoComplete="off"
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="ai-image-api-key">图片 API Key（可选）</Label>
                <Input
                  id="ai-image-api-key"
                  type="password"
                  value={aiImageAPIKey}
                  onChange={(e) => setAIImageAPIKey(e.target.value)}
                  placeholder="留空复用上方 API Key"
                  className="mono text-xs"
                  autoComplete="new-password"
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="ai-image-size">图片尺寸</Label>
                <Input
                  id="ai-image-size"
                  value={aiImageSize}
                  onChange={(e) => setAIImageSize(e.target.value)}
                  placeholder="1024x1024"
                  className="mono text-xs"
                  autoComplete="off"
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="ai-image-timeout">图片超时（秒）</Label>
                <Input
                  id="ai-image-timeout"
                  type="number"
                  min={10}
                  max={300}
                  value={aiImageTimeout}
                  onChange={(e) => setAIImageTimeout(Number(e.target.value) || 60)}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="ai-chat-daily-limit">群聊每日上限</Label>
                <Input
                  id="ai-chat-daily-limit"
                  type="number"
                  min={1}
                  max={100000}
                  value={aiChatDailyLimit}
                  onChange={(e) => setAIChatDailyLimit(Number(e.target.value) || 200)}
                />
                <p className="text-xs text-muted-foreground">文字回复和图片生成共用。</p>
              </div>
              <div className="space-y-2">
                <Label htmlFor="ai-chat-cooldown">每人冷却（秒）</Label>
                <Input
                  id="ai-chat-cooldown"
                  type="number"
                  min={1}
                  max={3600}
                  value={aiChatCooldown}
                  onChange={(e) => setAIChatCooldown(Number(e.target.value) || 5)}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="ai-chat-max-reply">最大回复字数</Label>
                <Input
                  id="ai-chat-max-reply"
                  type="number"
                  min={50}
                  max={2000}
                  value={aiChatMaxReply}
                  onChange={(e) => setAIChatMaxReply(Number(e.target.value) || 500)}
                />
              </div>
              <div className="space-y-2">
                <Label htmlFor="ai-chat-max-input">最大输入字数</Label>
                <Input
                  id="ai-chat-max-input"
                  type="number"
                  min={50}
                  max={4000}
                  value={aiChatMaxInput}
                  onChange={(e) => setAIChatMaxInput(Number(e.target.value) || 500)}
                />
              </div>
            </div>
          </div>

          <div className="space-y-3 rounded-lg border p-3">
            <div className="flex items-center justify-between gap-3">
              <div className="space-y-0.5">
                <p className="text-sm font-medium">自定义请求头</p>
                <p className="text-xs text-muted-foreground">
                  OpenCode Go 要求 `x-opencode-session` 与会声明自身的 User-Agent，否则校验会失败。
                </p>
              </div>
              <Button type="button" variant="outline" size="sm" onClick={addHeader}>
                <Plus />
                添加
              </Button>
            </div>
            {aiHeaders.length === 0 ? (
              <p className="text-xs text-muted-foreground">暂无自定义请求头。</p>
            ) : (
              <div className="space-y-2">
                {aiHeaders.map((header, index) => (
                  <div key={index} className="flex flex-col gap-2 sm:flex-row">
                    <Input
                      value={header.name}
                      onChange={(e) => updateHeader(index, { name: e.target.value })}
                      placeholder="请求头名称，如 x-opencode-session"
                      className="mono text-xs sm:w-1/3"
                      autoComplete="off"
                    />
                    <Input
                      value={header.value}
                      onChange={(e) => updateHeader(index, { value: e.target.value })}
                      placeholder="值，如 ses_groupguard"
                      className="mono text-xs"
                      autoComplete="off"
                    />
                    <Button
                      type="button"
                      variant="ghost"
                      size="icon"
                      className="self-end sm:self-auto"
                      onClick={() => removeHeader(index)}
                      aria-label="删除请求头"
                    >
                      <Trash2 />
                    </Button>
                  </div>
                ))}
              </div>
            )}
          </div>

          {testResult ? (
            <div className="rounded-lg bg-muted/60 p-3 text-xs leading-5">
              <p>
                判定：
                <span className={testResult.is_ad ? "text-destructive" : "text-foreground"}>
                  {testResult.is_ad ? "广告" : "正常"}
                </span>
                {testResult.category ? ` · 分类 ${testResult.category}` : ""}
                {` · 置信度 ${testResult.confidence.toFixed(2)}`}
              </p>
              {testResult.reason ? (
                <p className="text-muted-foreground">原因：{testResult.reason}</p>
              ) : null}
            </div>
          ) : null}
        </CardContent>
      </Card>
    </div>
  )
}
