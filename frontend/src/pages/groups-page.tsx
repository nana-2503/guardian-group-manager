import { useCallback, useEffect, useState } from "react"
import { Activity, Info, Pencil, RefreshCw, ShieldAlert, Terminal, UserCog, Users, PartyPopper } from "lucide-react"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { Card } from "@/components/ui/card"
import {
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui/empty"
import { Skeleton } from "@/components/ui/skeleton"
import { Switch } from "@/components/ui/switch"
import { PageHeader } from "@/components/page-header"
import { ModeBadge } from "@/components/status-badge"
import {
  GroupCommandDialog,
  GroupExemptDialog,
  GroupMembersDialog,
  GroupPolicyDialog,
  GroupRenameDialog,
  GroupWelcomeDialog,
  saveGroup,
} from "@/components/group-dialogs"
import { toast } from "@/lib/toast"
import { api, errorMessage } from "@/lib/api"
import type { GroupConfig, GroupInput } from "@/lib/types"

type ToggleKey =
  | "enabled"
  | "keyword_check"
  | "keyword_first"
  | "block_links"
  | "image_check"
  | "video_check"
  | "group_card_check"
  | "qzone_check"
  | "ai_check"
  | "nickname_check"
  | "flood_check"
  | "exempt_admins"

const TOGGLES: Array<{ key: ToggleKey; label: string; hint?: string }> = [
  { key: "enabled", label: "启用管理" },
  { key: "keyword_check", label: "关键词过滤" },
  { key: "keyword_first", label: "关键词先于 AI" },
  { key: "ai_check", label: "AI 检测" },
  { key: "block_links", label: "禁止链接" },
  { key: "image_check", label: "图片/视频检测" },
  { key: "video_check", label: "禁止视频" },
  { key: "group_card_check", label: "禁止群名片" },
  { key: "qzone_check", label: "禁止空间分享" },
  { key: "nickname_check", label: "群昵称检测" },
  { key: "flood_check", label: "刷屏检测" },
  { key: "exempt_admins", label: "管理员免检" },
]

export function GroupsPage() {
  const [groups, setGroups] = useState<GroupConfig[]>([])
  const [loading, setLoading] = useState(true)
  const [renaming, setRenaming] = useState<GroupConfig | null>(null)
  const [exempting, setExempting] = useState<GroupConfig | null>(null)
  const [viewingMembers, setViewingMembers] = useState<GroupConfig | null>(null)
  const [policyGroup, setPolicyGroup] = useState<GroupConfig | null>(null)
  const [commandGroup, setCommandGroup] = useState<GroupConfig | null>(null)
  const [welcomeGroup, setWelcomeGroup] = useState<GroupConfig | null>(null)

  const load = useCallback(async (notify = false) => {
    setLoading(true)
    try {
      const data = await api<GroupConfig[]>("/api/groups")
      setGroups(Array.isArray(data) ? data : [])
      if (notify) toast.success("群组列表已刷新")
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void load()
  }, [load])

  useEffect(() => {
    let cancelled = false
    const timer = window.setInterval(async () => {
      if (document.hidden) return
      try {
        const data = await api<GroupConfig[]>("/api/groups")
        if (cancelled || !Array.isArray(data)) return
        const counts = new Map(data.map((item) => [item.group_id, item.checked_count]))
        setGroups((prev) =>
          prev.map((item) =>
            counts.has(item.group_id)
              ? { ...item, checked_count: counts.get(item.group_id) ?? item.checked_count }
              : item,
          ),
        )
      } catch {
        /* 轮询失败时保留当前计数，下次再试 */
      }
    }, 5000)
    return () => {
      cancelled = true
      window.clearInterval(timer)
    }
  }, [])

  function replaceGroup(saved: GroupConfig) {
    setGroups((prev) => prev.map((item) => (item.group_id === saved.group_id ? saved : item)))
  }

  async function toggle(group: GroupConfig, key: ToggleKey, value: boolean) {
    const previous = groups
    setGroups((prev) =>
      prev.map((item) => (item.group_id === group.group_id ? { ...item, [key]: value } : item)),
    )
    try {
      const saved = await saveGroup(group, { [key]: value } as Partial<GroupInput>)
      replaceGroup(saved)
      toast.success("已保存")
    } catch (err) {
      setGroups(previous)
      toast.error(errorMessage(err))
    }
  }

  return (
    <div className="space-y-5">
      <PageHeader
        title="群组"
        description="逐群开关关键词过滤、链接拦截、图片/视频检测、群名片、空间分享与 AI 检测，并配置处置和豁免名单。"
        badges={
          <span className="inline-flex items-center gap-1.5 text-muted-foreground">
            <Users className="size-3.5" />
            已托管 {groups.length} 个群
          </span>
        }
        actions={
          <Button variant="outline" onClick={() => void load(true)} disabled={loading}>
            <RefreshCw className={loading ? "animate-spin" : ""} />
            刷新
          </Button>
        }
      />

      <Alert>
        <Info />
        <AlertDescription>
          机器人进群后自动登记。显示「仅 @ 消息」说明群主尚未开放全量消息，此时只能检查 @
          机器人的内容。机器人需为群管理员才能撤回他人消息和禁言。
        </AlertDescription>
      </Alert>

      {loading && groups.length === 0 ? (
        <div className="space-y-3">
          {Array.from({ length: 3 }, (_, i) => (
            <Card key={i} className="gap-3 p-4">
              <Skeleton className="h-5 w-48" />
              <Skeleton className="h-4 w-64" />
              <Skeleton className="h-28 w-full rounded-lg" />
            </Card>
          ))}
        </div>
      ) : groups.length === 0 ? (
        <Empty className="border bg-card py-14">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <Users />
            </EmptyMedia>
            <EmptyTitle>还没有群组</EmptyTitle>
            <EmptyDescription>
              请先完成机器人接入，然后在概览页点击「邀请机器人进群」。机器人被添加到群聊后会自动出现在这里。
            </EmptyDescription>
          </EmptyHeader>
          <EmptyContent>
            <Button variant="outline" size="sm" onClick={() => void load(true)}>
              <RefreshCw />
              刷新列表
            </Button>
          </EmptyContent>
        </Empty>
      ) : (
        <div className="space-y-4">
          {groups.map((group) => (
            <Card key={group.group_id} className="gap-4 p-4 sm:p-5">
              <div className="flex items-start justify-between gap-3">
                <div className="min-w-0">
                  <div className="flex flex-wrap items-center gap-2">
                    <p className="truncate font-heading text-base font-medium">
                      {group.name || "未备注的群"}
                    </p>
                    <ModeBadge mode={group.message_mode} />
                  </div>
                  <div className="mt-1 flex flex-wrap items-center gap-2">
                    <p className="mono truncate text-xs text-muted-foreground">
                      {group.group_id}
                    </p>
                    <Badge
                      variant="secondary"
                      className="gap-1 px-1.5 py-0 text-[11px] font-normal"
                    >
                      <Activity className="size-3" />
                      检测消息 {(group.checked_count ?? 0).toLocaleString("zh-CN")} 条
                    </Badge>
                  </div>
                </div>
                <Button variant="ghost" size="sm" onClick={() => setRenaming(group)}>
                  <Pencil />
                  备注
                </Button>
              </div>

              <div className="grid grid-cols-1 gap-x-6 gap-y-1 rounded-xl bg-muted/45 p-3 sm:grid-cols-2 lg:grid-cols-3">
                {TOGGLES.map(({ key, label }) => (
                  <label
                    key={key}
                    className="flex cursor-pointer items-center justify-between gap-3 rounded-lg px-1 py-1.5"
                  >
                    <span className="text-sm">{label}</span>
                    <Switch
                      checked={group[key]}
                      onCheckedChange={(checked) => void toggle(group, key, checked)}
                      aria-label={`${group.name || group.group_id} ${label}`}
                    />
                  </label>
                ))}
              </div>

              <div className="flex flex-wrap gap-2">
                <Button variant="outline" size="sm" onClick={() => setViewingMembers(group)}>
                  <Users />
                  成员
                </Button>
                <Button variant="outline" size="sm" onClick={() => setPolicyGroup(group)}>
                  <ShieldAlert />
                  处置
                </Button>
                <Button variant="outline" size="sm" onClick={() => setCommandGroup(group)}>
                  <Terminal />
                  命令
                </Button>
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => setWelcomeGroup(group)}
                  aria-label={`${group.name || group.group_id} 新人欢迎`}
                >
                  <PartyPopper />
                  欢迎
                </Button>
                <Button variant="outline" size="sm" onClick={() => setExempting(group)}>
                  <UserCog />
                  豁免成员
                  {(group.exempt_members ?? []).length ? (
                    <Badge variant="secondary">{group.exempt_members.length} 人</Badge>
                  ) : null}
                </Button>
              </div>
            </Card>
          ))}
        </div>
      )}

      <GroupRenameDialog
        open={renaming !== null}
        onOpenChange={(open) => !open && setRenaming(null)}
        group={renaming}
        onSaved={replaceGroup}
      />
      <GroupExemptDialog
        open={exempting !== null}
        onOpenChange={(open) => !open && setExempting(null)}
        group={exempting}
        onSaved={replaceGroup}
      />
      <GroupMembersDialog
        open={viewingMembers !== null}
        onOpenChange={(open) => !open && setViewingMembers(null)}
        group={viewingMembers}
      />
      <GroupPolicyDialog
        open={policyGroup !== null}
        onOpenChange={(open) => !open && setPolicyGroup(null)}
        group={policyGroup}
        onSaved={replaceGroup}
      />
      <GroupCommandDialog
        open={commandGroup !== null}
        onOpenChange={(open) => !open && setCommandGroup(null)}
        group={commandGroup}
        onSaved={replaceGroup}
      />
      <GroupWelcomeDialog
        open={welcomeGroup !== null}
        onOpenChange={(open) => !open && setWelcomeGroup(null)}
        group={welcomeGroup}
        onSaved={() => void load()}
      />
    </div>
  )
}
