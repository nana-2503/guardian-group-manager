import { useCallback, useEffect, useState } from "react"
import { RefreshCw, ScrollText, UserMinus } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card } from "@/components/ui/card"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import {
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty"
import { Skeleton } from "@/components/ui/skeleton"
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import { PageHeader } from "@/components/page-header"
import { Pagination } from "@/components/pagination"
import { SelectField } from "@/components/select-field"
import { ResultBadge } from "@/components/status-badge"
import { toast } from "@/lib/toast"
import { api, errorMessage } from "@/lib/api"
import { ACTION_LABELS, KIND_LABELS } from "@/lib/constants"
import { fmtTime, truncate } from "@/lib/format"
import type { LogEntry, LogPage } from "@/lib/types"

const LIMIT = 20
const KIND_ITEMS = {
  all: "全部类型",
  keyword: "关键词",
  link: "链接",
  image: "图片",
  video: "视频",
  card: "群名片",
  qzone: "空间",
  ai: "AI",
  nickname: "昵称",
  flood: "刷屏",
  system: "系统",
}

function isManualKick(item: LogEntry) {
  return item.kind === "system" && item.detail.includes("管理员手动移出成员")
}

export function LogsPage() {
  const [kind, setKind] = useState("all")
  const [items, setItems] = useState<LogEntry[]>([])
  const [total, setTotal] = useState(0)
  const [offset, setOffset] = useState(0)
  const [loading, setLoading] = useState(true)
  const [kickTarget, setKickTarget] = useState<LogEntry | null>(null)
  const [kicking, setKicking] = useState(false)

  const load = useCallback(
    async (nextOffset: number, notify = false) => {
      setLoading(true)
      try {
        const params = new URLSearchParams({ limit: String(LIMIT), offset: String(nextOffset) })
        if (kind !== "all") params.set("kind", kind)
        const data = await api<LogPage>(`/api/logs?${params.toString()}`)
        setItems(data.items ?? [])
        setTotal(data.total ?? 0)
        setOffset(nextOffset)
        if (notify) toast.success("日志已刷新")
      } catch (err) {
        toast.error(errorMessage(err))
      } finally {
        setLoading(false)
      }
    },
    [kind],
  )

  useEffect(() => {
    void load(0)
  }, [load])

  async function kickMember() {
    if (!kickTarget) return
    setKicking(true)
    try {
      await api(
        `/api/groups/${encodeURIComponent(kickTarget.group_id)}/members/${encodeURIComponent(kickTarget.user_id)}/kick`,
        { method: "POST" },
      )
      toast.success("已移出群聊并加入黑名单")
      setKickTarget(null)
      void load(offset)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setKicking(false)
    }
  }

  const page = Math.floor(offset / LIMIT) + 1
  const pages = Math.max(1, Math.ceil(total / LIMIT))

  const detailText = (item: LogEntry) => {
    if (!item.detail || isManualKick(item)) return ""
    return item.kind === "system" ? item.detail : `命中：${item.detail}`
  }

  return (
    <div className="space-y-5">
      <PageHeader
        title="处理日志"
        description="最近的违规处理与机器人进出群记录。"
        badges={
          <span className="inline-flex items-center gap-1.5 text-muted-foreground">
            <ScrollText className="size-3.5" />
            共 {total} 条记录
          </span>
        }
        actions={
          <>
            <SelectField
              items={KIND_ITEMS}
              value={kind}
              onValueChange={setKind}
              ariaLabel="日志类型"
              className="w-32"
            />
            <Button variant="outline" onClick={() => void load(offset, true)} disabled={loading}>
              <RefreshCw className={loading ? "animate-spin" : ""} />
              刷新
            </Button>
          </>
        }
      />

      {loading && items.length === 0 ? (
        <Card className="gap-3 p-4">
          {Array.from({ length: 8 }, (_, i) => (
            <Skeleton key={i} className="h-11 rounded-lg" />
          ))}
        </Card>
      ) : items.length === 0 ? (
        <Empty className="border bg-card py-14">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <ScrollText />
            </EmptyMedia>
            <EmptyTitle>暂无日志</EmptyTitle>
            <EmptyDescription>
              机器人开始工作后，命中关键词、链接拦截与进出群事件都会记录在这里。
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        <>
          <Card className="hidden gap-0 overflow-hidden py-0 lg:block">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="pl-4">时间</TableHead>
                  <TableHead>类型</TableHead>
                  <TableHead>群组 / 成员</TableHead>
                  <TableHead>命中 / 消息</TableHead>
                  <TableHead>结果</TableHead>
                  <TableHead className="pr-4 text-right">操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {items.map((item) => {
                  const manualKick = isManualKick(item)
                  return (
                    <TableRow key={item.id}>
                      <TableCell className="pl-4 text-xs whitespace-nowrap text-muted-foreground">
                        {fmtTime(item.ts)}
                      </TableCell>
                      <TableCell>
                        <Badge variant="secondary">
                          {KIND_LABELS[item.kind] || item.kind || "—"}
                        </Badge>
                      </TableCell>
                      <TableCell className="max-w-56">
                        <p className="truncate text-sm font-medium">
                          {item.group_name || "—"}
                        </p>
                        <p className="truncate text-xs text-muted-foreground">
                          {[item.nickname, item.user_id].filter(Boolean).join(" · ") || "—"}
                        </p>
                      </TableCell>
                      <TableCell className="max-w-96 whitespace-normal">
                        {detailText(item) ? (
                          <p className="line-clamp-2 text-xs text-muted-foreground">
                            {truncate(detailText(item), 80)}
                          </p>
                        ) : null}
                        {item.message ? (
                          <p className="mt-1 line-clamp-2 text-xs text-foreground/80">
                            {truncate(item.message, 80)}
                          </p>
                        ) : null}
                      </TableCell>
                      <TableCell>
                        <ResultBadge
                          kind={item.kind}
                          ok={item.ok}
                          error={[ACTION_LABELS[item.action], item.error]
                            .filter(Boolean)
                            .join(" · ")}
                        />
                      </TableCell>
                      <TableCell className="pr-4 text-right">
                        {item.user_id && !manualKick ? (
                          <Button
                            variant="ghost"
                            size="sm"
                            className="text-destructive hover:bg-destructive/10 hover:text-destructive"
                            onClick={() => setKickTarget(item)}
                          >
                            <UserMinus />
                            踢出并拉黑
                          </Button>
                        ) : null}
                      </TableCell>
                    </TableRow>
                  )
                })}
              </TableBody>
            </Table>
          </Card>

          <div className="space-y-3 lg:hidden">
            {items.map((item) => {
              const manualKick = isManualKick(item)
              return (
                <Card key={item.id} className="gap-2.5 p-4">
                  <div className="flex items-center justify-between gap-2">
                    <span className="text-xs text-muted-foreground">{fmtTime(item.ts)}</span>
                    <div className="flex items-center gap-1.5">
                      <Badge variant="secondary">
                        {KIND_LABELS[item.kind] || item.kind || "—"}
                      </Badge>
                      <ResultBadge
                        kind={item.kind}
                        ok={item.ok}
                        error={[ACTION_LABELS[item.action], item.error].filter(Boolean).join(" · ")}
                      />
                    </div>
                  </div>
                  <div>
                    <p className="truncate text-sm font-medium">{item.group_name || "—"}</p>
                    <p className="truncate text-xs text-muted-foreground">
                      {[item.nickname, item.user_id].filter(Boolean).join(" · ") || "—"}
                    </p>
                  </div>
                  {detailText(item) ? (
                    <p className="rounded-md bg-muted/50 px-2.5 py-1.5 text-xs leading-5 text-muted-foreground">
                      {truncate(detailText(item), 70)}
                    </p>
                  ) : null}
                  {item.message ? (
                    <p className="rounded-md bg-muted/35 px-2.5 py-1.5 text-xs leading-5 text-muted-foreground">
                      {truncate(item.message, 70)}
                    </p>
                  ) : null}
                  {item.user_id && !manualKick ? (
                    <div className="flex justify-end">
                      <Button
                        variant="ghost"
                        size="sm"
                        className="text-destructive hover:bg-destructive/10 hover:text-destructive"
                        onClick={() => setKickTarget(item)}
                      >
                        <UserMinus />
                        踢出并拉黑
                      </Button>
                    </div>
                  ) : null}
                </Card>
              )
            })}
          </div>

          <Pagination
            page={page}
            pages={pages}
            total={total}
            loading={loading}
            onPrev={() => void load(Math.max(0, offset - LIMIT))}
            onNext={() => void load(offset + LIMIT)}
          />
        </>
      )}

      <Dialog open={kickTarget !== null} onOpenChange={(open) => !open && setKickTarget(null)}>
        <DialogContent className="sm:max-w-md">
          <DialogHeader>
            <DialogTitle>移出群聊并拉黑</DialogTitle>
            <DialogDescription>
              确认将该成员移出「{kickTarget?.group_name || "当前群"}」？移出后会自动加入群黑名单，禁止其再次入群。此操作需要机器人具备官方白名单权限。
            </DialogDescription>
          </DialogHeader>
          <div className="rounded-lg bg-muted/50 p-3">
            <p className="text-sm font-medium">{kickTarget?.nickname || "未命名成员"}</p>
            <p className="mono mt-1 text-xs break-all text-muted-foreground">
              {kickTarget?.user_id || "—"}
            </p>
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setKickTarget(null)} disabled={kicking}>
              取消
            </Button>
            <Button variant="destructive" onClick={() => void kickMember()} disabled={kicking}>
              {kicking ? "处理中…" : "踢出并拉黑"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}
