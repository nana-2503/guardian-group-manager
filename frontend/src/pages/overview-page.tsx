import {
  Activity,
  ArrowUpRight,
  Bot,
  Clock3,
  ExternalLink,
  ListChecks,
  QrCode,
  RefreshCw,
  ShieldAlert,
  TriangleAlert,
  UserPlus,
  Users,
} from "lucide-react"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card"
import { Separator } from "@/components/ui/separator"
import { Skeleton } from "@/components/ui/skeleton"
import { PageHeader } from "@/components/page-header"
import { BotStatusBadge } from "@/components/status-badge"
import { StatCard, StatCardSkeleton } from "@/components/stat-card"
import { fmtUptime } from "@/lib/format"
import type { PageKey } from "@/lib/constants"
import type { Overview } from "@/lib/types"

const STEPS = [
  "点击「扫码绑定机器人」，用手机 QQ 扫码创建或选择机器人，凭据会自动保存到 config.yaml 并立即生效。",
  "在开放平台为机器人开通群消息能力；群主还需在群设置中把消息范围设为「获取群内全部消息」。",
  "点击「邀请机器人进群」生成二维码或链接，让群主添加机器人，并把机器人设为群管理员。",
  "机器人进群后会自动登记到「群组」页，按需开启禁止链接，并在「关键词」页添加过滤规则。",
]

export function OverviewPage({
  overview,
  loading,
  onRefresh,
  onOpenBind,
  onOpenInvite,
  onNavigate,
}: {
  overview: Overview | null
  loading: boolean
  onRefresh: () => void
  onOpenBind: () => void
  onOpenInvite: () => void
  onNavigate: (page: PageKey) => void
}) {
  const issue =
    !overview
      ? ""
      : !overview.configured
        ? overview.qr_bind
          ? "尚未绑定机器人：点击「扫码绑定机器人」，用手机 QQ 扫码创建或选择机器人，凭据会自动保存并立即生效。"
          : "尚未配置机器人：请在 config.yaml 中填写 qq_bot.app_id 与 qq_bot.app_secret，然后重启服务。"
        : !overview.connected && overview.last_error
          ? `最近连接错误：${overview.last_error}`
          : ""

  return (
    <div className="space-y-5">
      <PageHeader
        badges={
          <>
            <BotStatusBadge overview={overview} />
            <span className="inline-flex items-center gap-1.5 text-muted-foreground">
              <Clock3 className="size-3.5" />
              已运行 {overview ? fmtUptime(overview.uptime_seconds) : "…"}
            </span>
          </>
        }
        title="概览"
        description="QQ 官方机器人 · 群消息实时监控 · 违规内容自动撤回"
        actions={
          <>
            <Button variant="outline" onClick={onRefresh} disabled={loading}>
              <RefreshCw className={loading ? "animate-spin" : ""} />
              刷新
            </Button>
            <Button variant="outline" onClick={onOpenInvite}>
              <UserPlus />
              邀请机器人进群
            </Button>
            {overview?.qr_bind ? (
              <Button onClick={onOpenBind}>
                <QrCode />
                {overview.configured ? "重新绑定机器人" : "扫码绑定机器人"}
              </Button>
            ) : null}
          </>
        }
      />

      {issue ? (
        <Alert variant="destructive">
          <TriangleAlert />
          <AlertTitle>需要处理</AlertTitle>
          <AlertDescription>{issue}</AlertDescription>
        </Alert>
      ) : null}

      <div className="grid grid-cols-2 gap-3 md:grid-cols-3 lg:grid-cols-5">
        {overview ? (
          <>
            <StatCard
              label="机器人状态"
              value={overview.connected ? "在线" : overview.configured ? "连接中" : "未绑定"}
              hint={
                overview.connected
                  ? overview.bot_id || "已连接 QQ 网关"
                  : overview.configured
                    ? "正在连接 QQ 网关"
                    : "请扫码绑定机器人"
              }
              icon={Activity}
              tone={overview.connected ? "emerald" : overview.configured ? "amber" : "rose"}
            />
            <StatCard
              label="当前机器人"
              value={overview.nickname || "—"}
              hint={overview.app_id ? `AppID ${overview.app_id}` : "尚未绑定机器人"}
              icon={Bot}
            />
            <StatCard
              label="监控群组"
              value={overview.group_count}
              hint="被拉进群后自动登记"
              icon={Users}
            />
            <StatCard
              label="关键词规则"
              value={overview.rule_count}
              hint="启用与停用合计"
              icon={ListChecks}
            />
            <StatCard
              label="今日撤回"
              value={overview.today_recalls}
              hint="成功撤回的违规消息"
              icon={ShieldAlert}
              tone="rose"
            />
          </>
        ) : (
          Array.from({ length: 5 }, (_, i) => <StatCardSkeleton key={i} />)
        )}
      </div>

      <div className="grid gap-4 lg:grid-cols-3">
        <Card className="gap-4 lg:col-span-2">
          <CardHeader>
            <CardTitle>接入官方 QQ 机器人</CardTitle>
            <CardDescription>四步完成部署，扫码绑定与邀请均可在此完成。</CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <ol className="space-y-3">
              {STEPS.map((step, index) => (
                <li key={step} className="flex gap-3 text-sm leading-6 text-muted-foreground">
                  <span className="mt-0.5 grid size-5 shrink-0 place-items-center rounded-full bg-primary/10 text-[11px] font-semibold text-primary">
                    {index + 1}
                  </span>
                  <span>{step}</span>
                </li>
              ))}
            </ol>
            <Separator />
            <p className="rounded-lg bg-muted/60 px-3 py-2 text-xs leading-5 text-muted-foreground">
              <span className="font-medium text-foreground">官方限制：</span>
              消息发送超过 2 分钟无法撤回；仅群管理员机器人可撤回普通成员消息并禁言；机器人发送的文本不能包含链接。
            </p>
            <div className="flex flex-wrap gap-2">
              <Button variant="outline" size="sm" onClick={onOpenInvite}>
                <UserPlus />
                邀请机器人进群
              </Button>
              {overview?.qr_bind ? (
                <Button size="sm" onClick={onOpenBind}>
                  <QrCode />
                  {overview.configured ? "重新扫码绑定" : "扫码绑定机器人"}
                </Button>
              ) : null}
              <Button
                variant="ghost"
                size="sm"
                onClick={() =>
                  window.open(
                    overview?.console_url || "https://q.qq.com/qqbot/",
                    "_blank",
                    "noopener,noreferrer",
                  )
                }
              >
                <ExternalLink />
                打开 QQ 开放平台
              </Button>
            </div>
          </CardContent>
        </Card>

        <Card className="relative overflow-hidden border-0 ring-primary/15">
          <div
            aria-hidden
            className="pointer-events-none absolute inset-0 bg-[radial-gradient(120%_140%_at_100%_0%,color-mix(in_oklch,var(--app-primary)_20%,transparent)_0%,transparent_55%),linear-gradient(135deg,color-mix(in_oklch,var(--app-primary)_10%,white)_0%,white_100%)] dark:bg-[radial-gradient(120%_140%_at_100%_0%,color-mix(in_oklch,var(--app-primary)_24%,transparent)_0%,transparent_55%),linear-gradient(135deg,color-mix(in_oklch,var(--app-primary)_18%,black)_0%,var(--app-card)_100%)]"
          />
          <CardHeader className="relative">
            <span className="text-xs font-medium tracking-[0.16em] text-primary/80">
              GUARDIAN
            </span>
            <CardTitle className="text-xl">{overview?.nickname || "尚未绑定机器人"}</CardTitle>
            <CardDescription>
              {overview?.connected
                ? "机器人在线，正在实时守护群聊秩序。"
                : overview?.configured
                  ? "凭据已配置，正在连接 QQ 网关…"
                  : "扫码绑定后，机器人信息与运行数据会自动同步。"}
            </CardDescription>
          </CardHeader>
          <CardContent className="relative space-y-3">
            <div className="space-y-2 rounded-xl bg-background/70 p-3 text-sm backdrop-blur-sm">
              <div className="flex items-center justify-between gap-3">
                <span className="text-muted-foreground">AppID</span>
                <span className="mono max-w-40 truncate text-xs">
                  {overview?.app_id || "—"}
                </span>
              </div>
              <div className="flex items-center justify-between gap-3">
                <span className="text-muted-foreground">群组 / 规则</span>
                <span>
                  {overview?.group_count ?? 0} 群 · {overview?.rule_count ?? 0} 条
                </span>
              </div>
              <div className="flex items-center justify-between gap-3">
                <span className="text-muted-foreground">今日撤回</span>
                <Badge variant="secondary">{overview?.today_recalls ?? 0} 条</Badge>
              </div>
            </div>
            <Button
              variant="ghost"
              size="sm"
              className="w-full justify-between bg-background/60 hover:bg-background/80"
              onClick={() => onNavigate("logs")}
            >
              查看处理日志
              <ArrowUpRight />
            </Button>
          </CardContent>
        </Card>
      </div>

      {!overview && loading ? (
        <div className="grid gap-4 lg:grid-cols-3">
          <Skeleton className="h-64 rounded-xl lg:col-span-2" />
          <Skeleton className="h-64 rounded-xl" />
        </div>
      ) : null}
    </div>
  )
}
