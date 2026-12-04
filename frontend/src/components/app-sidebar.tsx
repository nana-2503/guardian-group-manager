import { ExternalLink, QrCode, ShieldCheck } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { NAV_ICONS } from "@/components/nav-icons"
import { PAGES, type PageKey } from "@/lib/constants"
import { cn } from "@/lib/utils"
import type { Overview } from "@/lib/types"

export function SidebarBrand({ onNavigate }: { onNavigate?: () => void }) {
  return (
    <button
      type="button"
      onClick={onNavigate}
      className="flex items-center gap-3 rounded-xl text-left outline-none focus-visible:ring-3 focus-visible:ring-ring/50"
      aria-label="返回概览"
    >
      <span className="grid size-9 place-items-center rounded-xl bg-gradient-to-br from-[#4c6fff] to-[#3350e0] text-white shadow-sm shadow-primary/20">
        <ShieldCheck className="size-5" />
      </span>
      <span className="leading-tight">
        <span className="block font-heading text-[15px] font-semibold tracking-tight">
          守护者群管
        </span>
        <span className="block text-[10px] font-medium tracking-[0.16em] text-muted-foreground">
          GUARDIAN
        </span>
      </span>
    </button>
  )
}

export function SidebarNav({
  page,
  onNavigate,
}: {
  page: PageKey
  onNavigate: (page: PageKey) => void
}) {
  return (
    <nav className="flex flex-col gap-1" aria-label="主导航">
      <p className="mb-1 px-2 text-[10px] font-semibold tracking-[0.14em] text-muted-foreground/80 uppercase">
        管理
      </p>
      {PAGES.map((item) => {
        const Icon = NAV_ICONS[item.key]
        const active = page === item.key
        return (
          <Button
            key={item.key}
            variant="ghost"
            onClick={() => onNavigate(item.key)}
            className={cn(
              "h-9 justify-start gap-2.5 rounded-lg px-2.5 text-muted-foreground",
              active && "bg-primary/10 text-primary hover:bg-primary/15 hover:text-primary",
            )}
          >
            <Icon className={cn("size-4", active && "stroke-[2.1]")} />
            {item.label}
            {active ? <span className="ml-auto size-1.5 rounded-full bg-primary" /> : null}
          </Button>
        )
      })}
    </nav>
  )
}

export function SidebarBotCard({
  overview,
  onOpenBind,
}: {
  overview: Overview | null
  onOpenBind: () => void
}) {
  const consoleUrl = overview?.console_url || "https://q.qq.com/qqbot/"
  const connected = overview?.connected
  const configured = overview?.configured

  return (
    <div className="rounded-xl border bg-muted/35 p-3">
      <div className="flex items-center justify-between gap-2">
        <span className="text-xs font-medium">机器人状态</span>
        <Badge
          variant="outline"
          className={cn(
            "gap-1 border-transparent bg-background/70 px-1.5 text-[10px]",
            connected
              ? "text-emerald-700 dark:text-emerald-400"
              : configured
                ? "text-amber-700 dark:text-amber-400"
                : "text-rose-700 dark:text-rose-400",
          )}
        >
          <span
            className={cn(
              "size-1.5 rounded-full",
              connected ? "bg-emerald-500" : configured ? "bg-amber-500" : "bg-rose-500",
            )}
          />
          {connected ? "在线" : configured ? "连接中" : "未绑定"}
        </Badge>
      </div>
      <p className="mt-2 truncate text-sm font-medium">
        {overview?.nickname || "尚未绑定机器人"}
      </p>
      <p className="mono truncate text-[11px] text-muted-foreground">
        {overview?.app_id ? `AppID ${overview.app_id}` : "扫码绑定后自动同步"}
      </p>
      <div className="mt-3 flex gap-1.5">
        {!configured && overview?.qr_bind ? (
          <Button size="sm" className="h-7 flex-1 text-xs" onClick={onOpenBind}>
            <QrCode />
            绑定
          </Button>
        ) : null}
        <Button
          size="sm"
          variant="outline"
          className="h-7 flex-1 text-xs"
          onClick={() => window.open(consoleUrl, "_blank", "noopener,noreferrer")}
        >
          <ExternalLink />
          开放平台
        </Button>
      </div>
    </div>
  )
}
