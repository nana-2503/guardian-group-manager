import {
  ChevronDown,
  ExternalLink,
  LogOut,
  RefreshCw,
  ShieldCheck,
  UserRound,
} from "lucide-react"
import { Button } from "@/components/ui/button"
import { Badge } from "@/components/ui/badge"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import { BotStatusBadge } from "@/components/status-badge"
import { ThemeMenu } from "@/components/theme-menu"
import { PAGES, type PageKey } from "@/lib/constants"
import { cn } from "@/lib/utils"
import type { Overview } from "@/lib/types"

export function Topbar({
  page,
  overview,
  refreshing,
  username,
  onRefresh,
  onLogout,
}: {
  page: PageKey
  overview: Overview | null
  refreshing: boolean
  username: string
  onRefresh: () => void
  onLogout: () => void
}) {
  const current = PAGES.find((item) => item.key === page)
  const consoleUrl = overview?.console_url || "https://q.qq.com/qqbot/"

  return (
    <header className="sticky top-0 z-30 flex h-14 shrink-0 items-center gap-2 border-b bg-card px-3 sm:px-5">
      <div className="flex min-w-0 items-center gap-2 md:hidden">
        <span className="grid size-7 shrink-0 place-items-center rounded-lg bg-gradient-to-br from-[#4c6fff] to-[#3350e0] text-white shadow-sm shadow-primary/20">
          <ShieldCheck className="size-4" />
        </span>
        <span className="truncate font-heading text-sm font-semibold tracking-tight">
          守护者群管
        </span>
      </div>
      <div className="hidden min-w-0 md:block">
        <p className="text-[10px] font-semibold tracking-[0.14em] text-muted-foreground uppercase">
          管理后台
        </p>
        <p className="truncate font-heading text-sm leading-tight font-medium">
          {current?.label}
        </p>
      </div>

      <div className="ml-auto flex items-center gap-1">
        <BotStatusBadge overview={overview} className="mr-1 hidden sm:inline-flex" />

        <Tooltip>
          <TooltipTrigger
            render={
              <Button
                variant="ghost"
                size="icon"
                onClick={onRefresh}
                aria-label="刷新状态"
              />
            }
          >
            <RefreshCw className={cn("size-4", refreshing && "animate-spin")} />
          </TooltipTrigger>
          <TooltipContent>刷新状态</TooltipContent>
        </Tooltip>

        <ThemeMenu />

        <Tooltip>
          <TooltipTrigger
            render={
              <Button
                variant="ghost"
                size="icon"
                className="hidden sm:inline-flex"
                aria-label="打开 QQ 开放平台"
                onClick={() => window.open(consoleUrl, "_blank", "noopener,noreferrer")}
              />
            }
          >
            <ExternalLink className="size-4" />
          </TooltipTrigger>
          <TooltipContent>打开 QQ 开放平台</TooltipContent>
        </Tooltip>

        <DropdownMenu>
          <DropdownMenuTrigger
            render={
              <Button
                variant="ghost"
                className="h-9 gap-2 pr-2 pl-1"
                aria-label="账号菜单"
              />
            }
          >
            <span className="grid size-7 place-items-center rounded-full bg-primary/10 text-primary">
              <UserRound className="size-4" />
            </span>
            <span className="hidden max-w-24 truncate text-xs font-medium sm:block">
              {username}
            </span>
            <ChevronDown className="hidden size-3.5 sm:block" />
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end" className="w-64">
            <DropdownMenuLabel className="space-y-0.5">
              <span className="block text-sm font-medium text-foreground">{username}</span>
              <span className="block text-xs font-normal text-muted-foreground">
                管理员账号
              </span>
            </DropdownMenuLabel>
            <DropdownMenuSeparator />
            <div className="space-y-1 px-1.5 py-1">
              <span className="block text-xs text-muted-foreground">当前机器人</span>
              <span className="block truncate text-sm font-medium">
                {overview?.nickname || "尚未绑定机器人"}
              </span>
              <span className="block text-xs text-muted-foreground">
                {overview?.app_id ? `AppID ${overview.app_id}` : "扫码绑定后自动同步"}
              </span>
              <Badge variant="secondary" className="mt-1">
                {overview?.connected
                  ? "网关已连接"
                  : overview?.configured
                    ? "网关连接中"
                    : "未配置凭据"}
              </Badge>
            </div>
            <DropdownMenuSeparator />
            <DropdownMenuItem
              onClick={() => window.open(consoleUrl, "_blank", "noopener,noreferrer")}
            >
              <ExternalLink className="size-4" />
              打开 QQ 开放平台
            </DropdownMenuItem>
            <DropdownMenuItem variant="destructive" onClick={onLogout}>
              <LogOut className="size-4" />
              退出登录
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      </div>
    </header>
  )
}
