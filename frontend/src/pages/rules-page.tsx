import { useCallback, useEffect, useState } from "react"
import { Link2Off, ListChecks, Pencil, Plus, RefreshCw, Trash2 } from "lucide-react"
import { toast } from "@/lib/toast"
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
  EmptyContent,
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
import { RuleDialog } from "@/components/rule-dialog"
import { api, errorMessage } from "@/lib/api"
import { ACTION_LABELS, MATCH_LABELS } from "@/lib/constants"
import { fmtMute, truncate } from "@/lib/format"
import type { Rule, RulePage } from "@/lib/types"

const LIMIT = 10

export function RulesPage() {
  const [rules, setRules] = useState<Rule[]>([])
  const [total, setTotal] = useState(0)
  const [enabledCount, setEnabledCount] = useState(0)
  const [offset, setOffset] = useState(0)
  const [loading, setLoading] = useState(true)
  const [editorOpen, setEditorOpen] = useState(false)
  const [editing, setEditing] = useState<Rule | null>(null)
  const [pendingDelete, setPendingDelete] = useState<Rule | null>(null)
  const [deleting, setDeleting] = useState(false)

  const load = useCallback(async (nextOffset: number, notify = false) => {
    setLoading(true)
    try {
      const params = new URLSearchParams({ limit: String(LIMIT), offset: String(nextOffset) })
      const data = await api<RulePage>(`/api/rules?${params.toString()}`)
      setRules(data.items ?? [])
      setTotal(data.total ?? 0)
      setEnabledCount(data.enabled ?? 0)
      setOffset(nextOffset)
      if (notify) toast.success("关键词规则已刷新")
      return data
    } catch (err) {
      toast.error(errorMessage(err))
      return null
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load(0)
  }, [load])

  function openCreate() {
    setEditing(null)
    setEditorOpen(true)
  }

  function openEdit(rule: Rule) {
    setEditing(rule)
    setEditorOpen(true)
  }

  async function confirmDelete() {
    if (!pendingDelete) return
    setDeleting(true)
    try {
      await api(`/api/rules/${pendingDelete.id}`, { method: "DELETE" })
      toast.success("规则已删除")
      setPendingDelete(null)
      const data = await load(offset)
      if (data && data.items.length === 0 && data.total > 0) {
        await load(Math.floor((data.total - 1) / LIMIT) * LIMIT)
      }
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setDeleting(false)
    }
  }

  async function handleSaved() {
    if (editing) {
      await load(offset)
      return
    }
    const data = await load(offset)
    if (!data || data.total === 0) return
    const lastOffset = Math.floor((data.total - 1) / LIMIT) * LIMIT
    if (lastOffset !== offset) await load(lastOffset)
  }

  const page = Math.floor(offset / LIMIT) + 1
  const pages = Math.max(1, Math.ceil(total / LIMIT))

  return (
    <div className="space-y-5">
      <PageHeader
        title="关键词"
        description="按「包含 / 完全匹配 / 正则」命中后自动撤回、警告、禁言或移出并拉黑。"
        badges={
          <span className="inline-flex items-center gap-1.5 text-muted-foreground">
            <ListChecks className="size-3.5" />
            共 {total} 条 · 启用 {enabledCount} 条
          </span>
        }
        actions={
          <>
            <Button variant="outline" onClick={() => void load(offset, true)} disabled={loading}>
              <RefreshCw className={loading ? "animate-spin" : ""} />
              刷新
            </Button>
            <Button onClick={openCreate}>
              <Plus />
              新增关键词
            </Button>
          </>
        }
      />

      {loading && rules.length === 0 ? (
        <Card className="gap-3 p-4">
          {Array.from({ length: 5 }, (_, i) => (
            <Skeleton key={i} className="h-11 rounded-lg" />
          ))}
        </Card>
      ) : total === 0 ? (
        <Empty className="border bg-card py-14">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <ListChecks />
            </EmptyMedia>
            <EmptyTitle>还没有关键词规则</EmptyTitle>
            <EmptyDescription>
              添加「加微信」「代开发票」等关键词，或使用正则匹配手机号、链接等模式。
            </EmptyDescription>
          </EmptyHeader>
          <EmptyContent>
            <Button variant="outline" size="sm" onClick={openCreate}>
              <Plus />
              创建第一条规则
            </Button>
          </EmptyContent>
        </Empty>
      ) : (
        <>
          <Card className="hidden gap-0 overflow-hidden py-0 md:block">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="pl-4">规则</TableHead>
                  <TableHead>匹配方式</TableHead>
                  <TableHead>处理动作</TableHead>
                  <TableHead>状态</TableHead>
                  <TableHead className="pr-4 text-right">操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rules.map((rule) => (
                  <TableRow key={rule.id}>
                    <TableCell className="max-w-[28rem] py-3 pl-4 whitespace-normal">
                      <p className="truncate font-medium">{rule.name || rule.pattern}</p>
                      {rule.name ? (
                        <p className="mono mt-0.5 truncate text-xs text-muted-foreground">
                          {rule.pattern}
                        </p>
                      ) : null}
                      {rule.notice ? (
                        <p className="mt-1 truncate text-xs text-muted-foreground">
                          提示：{truncate(rule.notice, 40)}
                        </p>
                      ) : null}
                    </TableCell>
                    <TableCell>
                      <Badge variant="secondary">
                        {MATCH_LABELS[rule.match_type] || rule.match_type}
                      </Badge>
                    </TableCell>
                    <TableCell>
                      <div className="flex flex-wrap gap-1.5">
                        <Badge variant="outline">
                          {ACTION_LABELS[rule.action] || rule.action}
                        </Badge>
                        {rule.action === "recall_mute" ? (
                          <Badge variant="outline">禁言 {fmtMute(rule.mute_seconds)}</Badge>
                        ) : null}
                        {rule.case_sensitive ? (
                          <Badge variant="outline">区分大小写</Badge>
                        ) : null}
                      </div>
                    </TableCell>
                    <TableCell>
                      <Badge variant={rule.enabled ? "default" : "outline"}>
                        {rule.enabled ? "启用" : "停用"}
                      </Badge>
                    </TableCell>
                    <TableCell className="pr-4 text-right">
                      <div className="flex justify-end gap-1">
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          onClick={() => openEdit(rule)}
                          aria-label="编辑规则"
                        >
                          <Pencil />
                        </Button>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          className="text-destructive hover:bg-destructive/10 hover:text-destructive"
                          onClick={() => setPendingDelete(rule)}
                          aria-label="删除规则"
                        >
                          <Trash2 />
                        </Button>
                      </div>
                    </TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </Card>

          <div className="space-y-3 md:hidden">
            {rules.map((rule) => (
              <Card key={rule.id} className="gap-3 p-4">
                <div className="flex items-start justify-between gap-3">
                  <div className="min-w-0">
                    <p className="truncate font-medium">{rule.name || rule.pattern}</p>
                    {rule.name ? (
                      <p className="mono truncate text-xs text-muted-foreground">
                        {rule.pattern}
                      </p>
                    ) : null}
                  </div>
                  <Badge variant={rule.enabled ? "default" : "outline"} className="shrink-0">
                    {rule.enabled ? "启用" : "停用"}
                  </Badge>
                </div>
                <div className="flex flex-wrap gap-1.5">
                  <Badge variant="secondary">
                    {MATCH_LABELS[rule.match_type] || rule.match_type}
                  </Badge>
                  <Badge variant="outline">
                    {ACTION_LABELS[rule.action] || rule.action}
                  </Badge>
                  {rule.action === "recall_mute" ? (
                    <Badge variant="outline">禁言 {fmtMute(rule.mute_seconds)}</Badge>
                  ) : null}
                  {rule.case_sensitive ? <Badge variant="outline">区分大小写</Badge> : null}
                </div>
                <div className="flex items-center justify-between gap-2 border-t pt-3">
                  <span className="truncate text-xs text-muted-foreground" title={rule.notice}>
                    {rule.notice ? truncate(rule.notice, 18) : "无警告文案"}
                  </span>
                  <div className="flex gap-1">
                    <Button variant="ghost" size="sm" onClick={() => openEdit(rule)}>
                      <Pencil />
                      编辑
                    </Button>
                    <Button
                      variant="ghost"
                      size="sm"
                      className="text-destructive hover:bg-destructive/10 hover:text-destructive"
                      onClick={() => setPendingDelete(rule)}
                    >
                      <Trash2 />
                      删除
                    </Button>
                  </div>
                </div>
              </Card>
            ))}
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

      <RuleDialog
        open={editorOpen}
        onOpenChange={setEditorOpen}
        rule={editing}
        onSaved={() => void handleSaved()}
      />

      <Dialog open={pendingDelete !== null} onOpenChange={(open) => !open && setPendingDelete(null)}>
        <DialogContent className="sm:max-w-sm">
          <DialogHeader>
            <DialogTitle>删除关键词规则</DialogTitle>
            <DialogDescription>
              将删除「{pendingDelete?.name || pendingDelete?.pattern}」，该操作不可撤销。
            </DialogDescription>
          </DialogHeader>
          <div className="flex items-center gap-2 rounded-lg bg-muted/60 px-3 py-2 text-xs text-muted-foreground">
            <Link2Off className="size-4 shrink-0" />
            历史处理日志不会被删除。
          </div>
          <DialogFooter>
            <Button variant="outline" onClick={() => setPendingDelete(null)}>
              取消
            </Button>
            <Button variant="destructive" onClick={() => void confirmDelete()} disabled={deleting}>
              {deleting ? "删除中…" : "确认删除"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}
