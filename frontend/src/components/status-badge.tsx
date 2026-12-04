import { cn } from "@/lib/utils"
import { Badge } from "@/components/ui/badge"
import { MODE_LABELS } from "@/lib/constants"
import type { Overview } from "@/lib/types"

export function BotStatusBadge({
  overview,
  className,
}: {
  overview: Overview | null
  className?: string
}) {
  const state = !overview
    ? { label: "读取中", dot: "bg-muted-foreground", cls: "text-muted-foreground" }
    : overview.connected
      ? { label: "机器人在线", dot: "bg-emerald-500", cls: "text-emerald-700 dark:text-emerald-400" }
      : overview.configured
        ? { label: "正在连接", dot: "bg-amber-500", cls: "text-amber-700 dark:text-amber-400" }
        : { label: "未绑定机器人", dot: "bg-rose-500", cls: "text-rose-700 dark:text-rose-400" }

  return (
    <Badge
      variant="outline"
      className={cn("gap-1.5 border-transparent bg-muted/70 px-2.5", state.cls, className)}
    >
      <span className={cn("size-1.5 rounded-full", state.dot)} />
      {state.label}
    </Badge>
  )
}

export function ModeBadge({ mode }: { mode: string }) {
  if (mode === "all") {
    return (
      <Badge
        variant="outline"
        className="border-emerald-500/20 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400"
      >
        {MODE_LABELS.all}
      </Badge>
    )
  }
  if (mode === "mention") {
    return (
      <Badge
        variant="outline"
        className="border-amber-500/20 bg-amber-500/10 text-amber-700 dark:text-amber-400"
      >
        {MODE_LABELS.mention}
      </Badge>
    )
  }
  return <Badge variant="outline">等待消息</Badge>
}

export function ResultBadge({
  kind,
  ok,
  error,
}: {
  kind: string
  ok: boolean
  error: string
}) {
  if (kind === "system") {
    return <Badge variant="secondary">系统</Badge>
  }
  if (ok) {
    return (
      <Badge
        variant="outline"
        className="border-emerald-500/20 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400"
      >
        已处理
      </Badge>
    )
  }
  return (
    <Badge variant="destructive" title={error}>
      失败
    </Badge>
  )
}
