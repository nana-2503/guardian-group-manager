import { useCallback, useEffect, useState } from "react"
import { Bot, RefreshCw } from "lucide-react"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card } from "@/components/ui/card"
import {
  Dialog,
  DialogContent,
  DialogDescription,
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
import { toast } from "@/lib/toast"
import { api, errorMessage } from "@/lib/api"
import { fmtTime } from "@/lib/format"
import type { AILogEntry, AILogPage } from "@/lib/types"

const LIMIT = 30

const ACTION_LABELS: Record<string, string> = {
  recall: "已撤回",
  pass: "放行",
  fallback: "本地兜底",
}

const KIND_LABELS: Record<string, string> = {
  text: "文本",
  image: "图片",
  video: "视频",
}

function prettyJSON(raw: string): string {
  if (!raw) return "—"
  try {
    return JSON.stringify(JSON.parse(raw), null, 2)
  } catch {
    return raw
  }
}

export function AILogsPage() {
  const [kind, setKind] = useState("all")
  const [items, setItems] = useState<AILogEntry[]>([])
  const [total, setTotal] = useState(0)
  const [offset, setOffset] = useState(0)
  const [loading, setLoading] = useState(true)
  const [detail, setDetail] = useState<AILogEntry | null>(null)

  const load = useCallback(
    async (nextOffset: number, notify = false) => {
      setLoading(true)
      try {
        const params = new URLSearchParams({ limit: String(LIMIT), offset: String(nextOffset) })
        if (kind !== "all") params.set("kind", kind)
        const data = await api<AILogPage>(`/api/ai-logs?${params.toString()}`)
        setItems(data.items ?? [])
        setTotal(data.total ?? 0)
        setOffset(nextOffset)
        if (notify) toast.success("AI 日志已刷新")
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

  const page = Math.floor(offset / LIMIT) + 1
  const pages = Math.max(1, Math.ceil(total / LIMIT))

  return (
    <div className="space-y-5">
      <PageHeader
        title="AI 违规日志"
        description="仅记录 AI 判定为违规并撤回的消息，含请求、返回与原文。"
        badges={
          <span className="inline-flex items-center gap-1.5 text-muted-foreground">
            <Bot className="size-3.5" />
            共 {total} 次违规
          </span>
        }
        actions={
          <>
            <SelectField
              items={{ all: "全部", text: "文本", image: "图片", video: "视频" }}
              value={kind}
              onValueChange={setKind}
              ariaLabel="请求类型"
              className="w-28"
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
              <Bot />
            </EmptyMedia>
            <EmptyTitle>还没有 AI 违规记录</EmptyTitle>
            <EmptyDescription>
              在「群组」页为群开启「AI 检测」及对应检测项后，AI 判定为违规并撤回的消息会记录在这里，包含请求体、模型返回、判定原因和消息原文。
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
                  <TableHead>分类</TableHead>
                  <TableHead>耗时</TableHead>
                  <TableHead className="pr-4">原因</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {items.map((item) => (
                  <TableRow
                    key={item.id}
                    className="cursor-pointer"
                    onClick={() => setDetail(item)}
                  >
                    <TableCell className="pl-4 text-xs whitespace-nowrap text-muted-foreground">
                      {fmtTime(item.ts)}
                    </TableCell>
                    <TableCell>
                      <Badge variant="secondary">{KIND_LABELS[item.kind] || item.kind}</Badge>
                    </TableCell>
                    <TableCell className="max-w-56">
                      <p className="truncate text-sm font-medium">{item.group_name || "—"}</p>
                      <p className="truncate text-xs text-muted-foreground">
                        {[item.nickname, item.user_id].filter(Boolean).join(" · ") || "—"}
                      </p>
                    </TableCell>
                    <TableCell>
                      <Badge variant={item.is_ad ? "destructive" : "outline"}>
                        {item.category || (item.is_ad ? "违规" : "正常")}
                      </Badge>
                    </TableCell>
                    <TableCell className="text-xs whitespace-nowrap text-muted-foreground">
                      {item.duration_ms} ms
                    </TableCell>
                    <TableCell className="max-w-80 pr-4">
                      <p className="line-clamp-2 text-xs text-muted-foreground">
                        {item.reason || "—"}
                      </p>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </Card>

          <div className="space-y-3 lg:hidden">
            {items.map((item) => (
              <Card
                key={item.id}
                className="gap-2.5 p-4"
                onClick={() => setDetail(item)}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="text-xs text-muted-foreground">{fmtTime(item.ts)}</span>
                  <div className="flex gap-1.5">
                    <Badge variant="secondary">
                      {KIND_LABELS[item.kind] || item.kind}
                    </Badge>
                    <Badge variant={item.is_ad ? "destructive" : "outline"}>
                      {item.category || (item.is_ad ? "违规" : "正常")}
                    </Badge>
                  </div>
                </div>
                <div>
                  <p className="truncate text-sm font-medium">{item.group_name || "—"}</p>
                  <p className="text-xs text-muted-foreground">
                    {[item.nickname, item.user_id].filter(Boolean).join(" · ") || "—"}
                  </p>
                </div>
                <p className="text-xs text-muted-foreground">
                  {ACTION_LABELS[item.action] || item.action} · {item.duration_ms} ms
                </p>
                {item.reason ? (
                  <p className="rounded-md bg-muted/60 px-2.5 py-1.5 text-xs leading-5 text-muted-foreground">
                    {item.reason}
                  </p>
                ) : null}
              </Card>
            ))}
          </div>

          <Pagination
            page={page}
            pages={pages}
            total={total}
            unit="次"
            loading={loading}
            onPrev={() => void load(Math.max(0, offset - LIMIT))}
            onNext={() => void load(offset + LIMIT)}
          />
        </>
      )}

      <Dialog open={detail !== null} onOpenChange={(open) => !open && setDetail(null)}>
        <DialogContent className="max-h-[85vh] overflow-y-auto sm:max-w-3xl">
          <DialogHeader>
            <DialogTitle>
              AI 请求详情 ·{" "}
              {detail?.kind === "image" ? "图片" : detail?.kind === "video" ? "视频首帧" : "文本"}
            </DialogTitle>
            <DialogDescription className="break-all">
              {detail
                ? `${fmtTime(detail.ts)} · ${detail.model || "—"} · HTTP ${detail.status || "—"} · ${detail.duration_ms} ms`
                : ""}
            </DialogDescription>
          </DialogHeader>
          {detail ? (
            <div className="min-w-0 space-y-3">
              <div className="grid min-w-0 gap-2 rounded-lg bg-muted/50 p-3 text-xs break-all sm:grid-cols-2">
                <p>群：{detail.group_name || "—"}</p>
                <p>成员：{[detail.nickname, detail.user_id].filter(Boolean).join(" · ") || "—"}</p>
                <p>判定：{detail.category || (detail.is_ad ? "违规" : "正常")}</p>
                <p>置信度：{detail.confidence.toFixed(2)}</p>
                <p>处理：{ACTION_LABELS[detail.action] || detail.action || "—"}</p>
                <p>原因：{detail.reason || "—"}</p>
                {detail.error ? (
                  <p className="text-destructive sm:col-span-2">错误：{detail.error}</p>
                ) : null}
                {detail.message ? (
                  <p className="sm:col-span-2">送审内容：{detail.message}</p>
                ) : null}
              </div>
              <div className="min-w-0 space-y-1">
                <p className="text-xs font-medium">消息原文</p>
                <pre className="max-h-48 overflow-y-auto rounded-lg bg-muted/60 p-3 text-[11px] leading-5 break-all whitespace-pre-wrap">
                  {detail.content || "—"}
                </pre>
              </div>
              <div className="min-w-0 space-y-1">
                <p className="text-xs font-medium">请求体</p>
                <pre className="max-h-64 overflow-y-auto rounded-lg bg-muted/60 p-3 text-[11px] leading-4 break-all whitespace-pre-wrap">
                  {prettyJSON(detail.request)}
                </pre>
              </div>
              <div className="min-w-0 space-y-1">
                <p className="text-xs font-medium">模型返回</p>
                <pre className="max-h-48 overflow-y-auto rounded-lg bg-muted/60 p-3 text-[11px] leading-4 break-all whitespace-pre-wrap">
                  {prettyJSON(detail.response)}
                </pre>
              </div>
            </div>
          ) : null}
        </DialogContent>
      </Dialog>
    </div>
  )
}
