import { useEffect, useRef, useState, type ChangeEvent, type FormEvent } from "react"
import { ChevronLeft, ChevronRight, Copy, ImagePlus, Trash2 } from "lucide-react"
import { toast } from "@/lib/toast"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { SelectField } from "@/components/select-field"
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet"
import { Switch } from "@/components/ui/switch"
import { Textarea } from "@/components/ui/textarea"
import { api, copyText, errorMessage } from "@/lib/api"
import { MEMBER_ROLE_LABELS } from "@/lib/constants"
import type { GroupConfig, GroupInput, GroupMember, GroupMembersResult } from "@/lib/types"

export async function saveGroup(group: GroupConfig, patch: Partial<GroupInput>): Promise<GroupConfig> {
  const payload: GroupInput = {
    name: group.name,
    enabled: group.enabled,
    keyword_check: group.keyword_check,
    keyword_first: group.keyword_first,
    block_links: group.block_links,
    image_check: group.image_check,
    video_check: group.video_check,
    group_card_check: group.group_card_check,
    qzone_check: group.qzone_check,
    ai_check: group.ai_check,
    nickname_check: group.nickname_check,
    flood_check: group.flood_check,
    flood_window_seconds: group.flood_window_seconds,
    flood_max_messages: group.flood_max_messages,
    flood_mute_minutes: group.flood_mute_minutes,
    exempt_admins: group.exempt_admins,
    exempt_members: group.exempt_members,
    violation_limit: group.violation_limit,
    violation_action: group.violation_action,
    violation_mute_seconds: group.violation_mute_seconds,
    violation_window_hours: group.violation_window_hours,
    kick_limit: group.kick_limit ?? 0,
    command_admins: group.command_admins ?? [],
    command_allow_group_admins: group.command_allow_group_admins ?? true,
    ...patch,
  }
  return api<GroupConfig>(`/api/groups/${encodeURIComponent(group.group_id)}`, {
    method: "PUT",
    body: payload,
  })
}

export function welcomeImageURL(groupID: string, version: string) {
  const v = version ? `?v=${encodeURIComponent(version)}` : ""
  return `/api/groups/${encodeURIComponent(groupID)}/welcome/image${v}`
}

async function saveWelcome(groupID: string, enabled: boolean, text: string) {
  return api(`/api/groups/${encodeURIComponent(groupID)}/welcome`, {
    method: "PUT",
    body: { enabled, text },
  })
}

async function uploadWelcomeImage(groupID: string, file: File) {
  const form = new FormData()
  form.append("image", file)
  return api<{ mime: string; updated_at: string }>(
    `/api/groups/${encodeURIComponent(groupID)}/welcome/image`,
    { method: "POST", body: form },
  )
}

async function deleteWelcomeImage(groupID: string) {
  return api(`/api/groups/${encodeURIComponent(groupID)}/welcome/image`, {
    method: "DELETE",
  })
}

export function GroupRenameDialog({
  open,
  onOpenChange,
  group,
  onSaved,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  group: GroupConfig | null
  onSaved: (saved: GroupConfig) => void
}) {
  const [name, setName] = useState("")
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    if (open) setName(group?.name ?? "")
  }, [open, group])

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!group) return
    setSaving(true)
    try {
      const saved = await saveGroup(group, { name: name.trim() })
      toast.success("群备注已保存")
      onSaved(saved)
      onOpenChange(false)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>编辑群备注</DialogTitle>
          <DialogDescription>仅为管理后台显示使用，不会修改 QQ 群名称。</DialogDescription>
        </DialogHeader>
        <form className="space-y-4" onSubmit={submit}>
          <div className="space-y-2">
            <Label htmlFor="group-name">群备注</Label>
            <Input
              id="group-name"
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="例如：官方玩家一群"
              autoComplete="off"
            />
          </div>
          <div className="space-y-2">
            <Label htmlFor="group-id">群 openid</Label>
            <Input id="group-id" value={group?.group_id ?? ""} readOnly className="mono text-xs" />
          </div>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={saving}>
              {saving ? "保存中…" : "保存"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

const MEMBER_ID = /^[A-Za-z0-9_-]{8,64}$/

export function GroupPolicyDialog({
  open,
  onOpenChange,
  group,
  onSaved,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  group: GroupConfig | null
  onSaved: (saved: GroupConfig) => void
}) {
  const [limit, setLimit] = useState(0)
  const [action, setAction] = useState<"mute" | "kick">("mute")
  const [minutes, setMinutes] = useState(10)
  const [windowHours, setWindowHours] = useState(24)
  const [kickLimit, setKickLimit] = useState(0)
  const [floodWindow, setFloodWindow] = useState(60)
  const [floodMax, setFloodMax] = useState(5)
  const [floodMute, setFloodMute] = useState(10)
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    if (!open || !group) return
    setLimit(group.violation_limit || 0)
    setAction(group.violation_action === "kick" ? "kick" : "mute")
    setMinutes(Math.max(1, Math.round((group.violation_mute_seconds || 600) / 60)))
    setWindowHours(group.violation_window_hours ?? 24)
    setKickLimit(group.kick_limit ?? 0)
    setFloodWindow(group.flood_window_seconds || 60)
    setFloodMax(group.flood_max_messages || 5)
    setFloodMute(group.flood_mute_minutes || 10)
  }, [open, group])

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!group) return
    setSaving(true)
    try {
      const saved = await saveGroup(group, {
        violation_limit: Math.max(0, Math.floor(limit)),
        violation_action: action,
        violation_mute_seconds: Math.max(60, Math.floor(minutes) * 60),
        violation_window_hours: Math.max(0, Math.floor(windowHours)),
        kick_limit: Math.max(0, Math.floor(kickLimit)),
        flood_window_seconds: Math.max(1, Math.floor(floodWindow)),
        flood_max_messages: Math.max(2, Math.floor(floodMax)),
        flood_mute_minutes: Math.max(1, Math.floor(floodMute)),
      })
      toast.success("违规处置设置已保存")
      onSaved(saved)
      onOpenChange(false)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>违规处置 · {group?.name || "未备注的群"}</DialogTitle>
          <DialogDescription>
            每次违规会 @ 提醒发送者并撤回消息；达到次数上限后按下方设置禁言或移出群聊。
          </DialogDescription>
        </DialogHeader>
        <form className="space-y-4" onSubmit={submit}>
          <div className="grid grid-cols-2 gap-3">
            <div className="space-y-2">
              <Label htmlFor="violation-limit">违规次数上限</Label>
              <Input
                id="violation-limit"
                type="number"
                min={0}
                max={1000}
                value={limit}
                onChange={(e) => setLimit(Number(e.target.value) || 0)}
              />
              <p className="text-xs text-muted-foreground">0 表示不触发累计处置。</p>
            </div>
            <div className="space-y-2">
              <Label htmlFor="violation-window">统计窗口（小时）</Label>
              <Input
                id="violation-window"
                type="number"
                min={0}
                max={8760}
                value={windowHours}
                onChange={(e) => setWindowHours(Number(e.target.value) || 0)}
              />
              <p className="text-xs text-muted-foreground">0 表示累计全部历史。</p>
            </div>
          </div>

          <div className="space-y-2">
            <Label htmlFor="kick-limit">违规达到次数后移出群聊</Label>
            <Input
              id="kick-limit"
              type="number"
              min={0}
              max={1000}
              value={kickLimit}
              onChange={(e) => setKickLimit(Number(e.target.value) || 0)}
            />
            <p className="text-xs text-muted-foreground">
              0 表示不启用；达到该次数后无视上方处置方式，直接移出群聊（需官方白名单权限）。
            </p>
          </div>

          <div className="space-y-3 rounded-lg border p-3">
            <div className="space-y-0.5">
              <p className="text-sm font-medium">刷屏检测</p>
              <p className="text-xs text-muted-foreground">
                需在群组列表开启「刷屏检测」；时间窗口内消息数达到上限后自动禁言。
              </p>
            </div>
            <div className="grid grid-cols-3 gap-2">
              <div className="space-y-1.5">
                <Label htmlFor="flood-window" className="text-xs">
                  时间窗口（秒）
                </Label>
                <Input
                  id="flood-window"
                  type="number"
                  min={1}
                  max={86400}
                  value={floodWindow}
                  onChange={(e) => setFloodWindow(Number(e.target.value) || 60)}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="flood-max" className="text-xs">
                  消息条数上限
                </Label>
                <Input
                  id="flood-max"
                  type="number"
                  min={2}
                  max={1000}
                  value={floodMax}
                  onChange={(e) => setFloodMax(Number(e.target.value) || 5)}
                />
              </div>
              <div className="space-y-1.5">
                <Label htmlFor="flood-mute" className="text-xs">
                  禁言时长（分钟）
                </Label>
                <Input
                  id="flood-mute"
                  type="number"
                  min={1}
                  max={43200}
                  value={floodMute}
                  onChange={(e) => setFloodMute(Number(e.target.value) || 10)}
                />
              </div>
            </div>
          </div>

          <div className="space-y-2">
            <Label htmlFor="violation-action">处置方式</Label>
            <SelectField
              items={{ mute: "禁言", kick: "移出群聊（需官方白名单权限）" }}
              value={action}
              onValueChange={(v) => setAction(v as "mute" | "kick")}
              ariaLabel="处置方式"
            />
          </div>

          {action === "mute" ? (
            <div className="space-y-2">
              <Label htmlFor="violation-minutes">禁言时长（分钟）</Label>
              <Input
                id="violation-minutes"
                type="number"
                min={1}
                max={43200}
                value={minutes}
                onChange={(e) => setMinutes(Number(e.target.value) || 10)}
              />
            </div>
          ) : null}

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={saving}>
              {saving ? "保存中…" : "保存"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

export function GroupExemptDialog({
  open,
  onOpenChange,
  group,
  onSaved,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  group: GroupConfig | null
  onSaved: (saved: GroupConfig) => void
}) {
  const [text, setText] = useState("")
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    if (open) setText((group?.exempt_members ?? []).join("\n"))
  }, [open, group])

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!group) return
    const members = text
      .split(/[\s,，;；]+/)
      .map((v) => v.trim())
      .filter(Boolean)
    const invalid = members.find((v) => !MEMBER_ID.test(v))
    if (invalid) {
      toast.error(`成员 openid 格式不正确：${invalid}`)
      return
    }
    setSaving(true)
    try {
      const saved = await saveGroup(group, { exempt_members: members })
      toast.success("豁免成员已保存")
      onSaved(saved)
      onOpenChange(false)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>豁免成员 · {group?.name || "未备注的群"}</DialogTitle>
          <DialogDescription>
            名单内的成员不会被关键词、链接或图片规则处理。多个 openid 可用逗号、空格或换行分隔。
          </DialogDescription>
        </DialogHeader>
        <form className="space-y-3" onSubmit={submit}>
          <Textarea
            value={text}
            onChange={(e) => setText(e.target.value)}
            rows={7}
            placeholder={"每行一个成员 openid\n例如：F1A2B3C4D5E6F7A8B9C0"}
            className="mono text-xs"
          />
          <p className="text-xs text-muted-foreground">共 {group?.exempt_members.length ?? 0} 人已豁免</p>
          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={saving}>
              {saving ? "保存中…" : "保存"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

export function GroupCommandDialog({
  open,
  onOpenChange,
  group,
  onSaved,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  group: GroupConfig | null
  onSaved: (saved: GroupConfig) => void
}) {
  const [allowGroupAdmins, setAllowGroupAdmins] = useState(true)
  const [text, setText] = useState("")
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    if (!open || !group) return
    setAllowGroupAdmins(group.command_allow_group_admins !== false)
    setText((group.command_admins ?? []).join("\n"))
  }, [open, group])

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!group) return
    const admins = text
      .split(/[\s,，;；]+/)
      .map((v) => v.trim())
      .filter(Boolean)
    const invalid = admins.find((v) => !MEMBER_ID.test(v))
    if (invalid) {
      toast.error(`成员 openid 格式不正确：${invalid}`)
      return
    }
    setSaving(true)
    try {
      const saved = await saveGroup(group, {
        command_admins: admins,
        command_allow_group_admins: allowGroupAdmins,
      })
      toast.success("命令权限已保存")
      onSaved(saved)
      onOpenChange(false)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>命令权限 · {group?.name || "未备注的群"}</DialogTitle>
          <DialogDescription>
            控制谁可以使用 #status 等管理命令。群主/管理员可一键允许，也可额外指定成员。
          </DialogDescription>
        </DialogHeader>
        <form className="space-y-4" onSubmit={submit}>
          <div className="flex items-center justify-between gap-3 rounded-lg border p-3">
            <span className="space-y-0.5">
              <span className="block text-sm font-medium">允许群主 / 管理员使用</span>
              <span className="block text-xs text-muted-foreground">
                关闭后仅下方名单内的成员可使用命令。
              </span>
            </span>
            <Switch
              checked={allowGroupAdmins}
              onCheckedChange={setAllowGroupAdmins}
              aria-label="允许群主管理员使用命令"
            />
          </div>

          <div className="space-y-2">
            <Label htmlFor="command-admins">额外命令管理员 openid</Label>
            <Textarea
              id="command-admins"
              value={text}
              onChange={(e) => setText(e.target.value)}
              rows={6}
              placeholder={"每行一个成员 openid\n例如：F1A2B3C4D5E6F7A8B9C0"}
              className="mono text-xs"
            />
            <p className="text-xs text-muted-foreground">
              名单内成员即使不是群管理员也可以使用命令；可用逗号、空格或换行分隔。
            </p>
          </div>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={saving}>
              {saving ? "保存中…" : "保存"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

export function GroupWelcomeDialog({
  open,
  onOpenChange,
  group,
  onSaved,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  group: GroupConfig | null
  onSaved: () => void
}) {
  const [enabled, setEnabled] = useState(false)
  const [text, setText] = useState("")
  const [imageMime, setImageMime] = useState("")
  const [imageVersion, setImageVersion] = useState("")
  const [file, setFile] = useState<File | null>(null)
  const [preview, setPreview] = useState("")
  const [saving, setSaving] = useState(false)
  const fileInput = useRef<HTMLInputElement>(null)

  useEffect(() => {
    if (!open || !group) return
    setEnabled(group.welcome_enabled)
    setText(group.welcome_text ?? "")
    setImageMime(group.welcome_image_mime ?? "")
    setImageVersion(group.welcome_image_updated_at ?? "")
    setFile(null)
    setPreview(
      group.welcome_image_mime
        ? welcomeImageURL(group.group_id, group.welcome_image_updated_at ?? "")
        : "",
    )
  }, [open, group])

  useEffect(() => {
    if (!file) return
    const url = URL.createObjectURL(file)
    setPreview(url)
    return () => URL.revokeObjectURL(url)
  }, [file])

  function pickFile() {
    fileInput.current?.click()
  }

  function onFileChange(event: ChangeEvent<HTMLInputElement>) {
    const picked = event.target.files?.[0]
    event.target.value = ""
    if (!picked) return
    if (!["image/png", "image/jpeg"].includes(picked.type)) {
      toast.error("仅支持 PNG / JPG 图片")
      return
    }
    if (picked.size > 5 * 1024 * 1024) {
      toast.error("图片不能超过 5MB")
      return
    }
    setFile(picked)
  }

  function cancelFile() {
    setFile(null)
    setPreview(
      imageMime && group ? welcomeImageURL(group.group_id, imageVersion) : "",
    )
  }

  async function removeImage() {
    if (!group) return
    if (file) {
      cancelFile()
      return
    }
    try {
      await deleteWelcomeImage(group.group_id)
      setImageMime("")
      setImageVersion("")
      setPreview("")
      toast.success("欢迎图片已删除")
      onSaved()
    } catch (err) {
      toast.error(errorMessage(err))
    }
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!group) return
    setSaving(true)
    try {
      await saveWelcome(group.group_id, enabled, text)
      if (file) {
        const uploaded = await uploadWelcomeImage(group.group_id, file)
        setImageMime(uploaded.mime)
        setImageVersion(uploaded.updated_at)
      }
      toast.success("新人欢迎设置已保存")
      onSaved()
      onOpenChange(false)
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>新人入群欢迎 · {group?.name || "未备注的群"}</DialogTitle>
          <DialogDescription>
            新成员入群时自动 @ 对方，可发送自定义文字和图片。文字留空时只发 @ + 图片。需要机器人具备群成员事件权限。
          </DialogDescription>
        </DialogHeader>

        <form className="space-y-4" onSubmit={submit}>
          <div className="flex items-center justify-between gap-3 rounded-lg border p-3">
            <span className="space-y-0.5">
              <span className="block text-sm font-medium">启用新人入群欢迎</span>
              <span className="block text-xs text-muted-foreground">
                关闭后不发送任何欢迎消息。
              </span>
            </span>
            <Switch
              checked={enabled}
              onCheckedChange={setEnabled}
              aria-label="启用新人入群欢迎"
            />
          </div>

          <div className="space-y-2">
            <Label htmlFor="welcome-text">欢迎文字</Label>
            <Textarea
              id="welcome-text"
              value={text}
              onChange={(e) => setText(e.target.value)}
              rows={4}
              maxLength={500}
              placeholder="例如：欢迎加入本群，请先阅读群公告～"
            />
            <p className="text-xs text-muted-foreground">
              会自动在文字前 @ 新成员；留空时只 @ 对方，不发送文字。
            </p>
          </div>

          <div className="space-y-2">
            <Label>欢迎图片（可选）</Label>
            <input
              ref={fileInput}
              type="file"
              accept="image/png,image/jpeg"
              className="hidden"
              onChange={onFileChange}
            />
            {preview ? (
              <div className="space-y-2">
                <img
                  src={preview}
                  alt="欢迎图片预览"
                  className="max-h-48 w-full rounded-lg border object-contain"
                />
                <div className="flex flex-wrap gap-2">
                  <Button type="button" variant="outline" size="sm" onClick={pickFile}>
                    <ImagePlus />
                    重新选择
                  </Button>
                  <Button type="button" variant="outline" size="sm" onClick={() => void removeImage()}>
                    <Trash2 />
                    {file ? "取消选择" : "删除图片"}
                  </Button>
                </div>
              </div>
            ) : (
              <Button type="button" variant="outline" className="w-full" onClick={pickFile}>
                <ImagePlus />
                选择图片
              </Button>
            )}
            <p className="text-xs text-muted-foreground">
              支持 PNG / JPG，最大 5MB；有文字时先发文字再发图片，文字留空时只发 @ + 图片。
            </p>
          </div>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={saving}>
              {saving ? "保存中…" : "保存"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

const MEMBERS_PAGE_SIZE = 20

export function GroupMembersDialog({
  open,
  onOpenChange,
  group,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  group: GroupConfig | null
}) {
  const [members, setMembers] = useState<GroupMember[]>([])
  const [total, setTotal] = useState(0)
  const [source, setSource] = useState<"official" | "local">("official")
  const [officialError, setOfficialError] = useState("")
  const [loading, setLoading] = useState(false)
  const [query, setQuery] = useState("")
  const [page, setPage] = useState(1)

  useEffect(() => {
    if (!open || !group) return
    setLoading(true)
    setQuery("")
    setPage(1)
    api<GroupMembersResult>(`/api/groups/${encodeURIComponent(group.group_id)}/members`)
      .then((data) => {
        setMembers(Array.isArray(data.items) ? data.items : [])
        setTotal(data.total)
        setSource(data.source === "local" ? "local" : "official")
        setOfficialError(data.official_error ?? "")
        setPage(1)
      })
      .catch((err) => toast.error(errorMessage(err)))
      .finally(() => setLoading(false))
  }, [open, group])

  const keyword = query.trim().toLowerCase()
  const filtered = keyword
    ? members.filter(
        (m) =>
          m.username.toLowerCase().includes(keyword) ||
          m.member_openid.toLowerCase().includes(keyword),
      )
    : members
  const pageCount = Math.max(1, Math.ceil(filtered.length / MEMBERS_PAGE_SIZE))
  const currentPage = Math.min(page, pageCount)
  const pageItems = filtered.slice(
    (currentPage - 1) * MEMBERS_PAGE_SIZE,
    currentPage * MEMBERS_PAGE_SIZE,
  )

  async function copy(openid: string) {
    await copyText(openid)
    toast.success("成员 openid 已复制")
  }

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent side="right" className="flex !w-full flex-col gap-0 p-0 sm:max-w-xl">
        <SheetHeader className="border-b p-4 pr-12">
          <SheetTitle>成员列表 · {group?.name || "未备注的群"}</SheetTitle>
          <SheetDescription>
            {source === "official"
              ? `官方接口返回，共 ${total} 人。`
              : "官方接口无权限或调用失败，仅显示机器人见过发言的成员。" +
                (officialError ? `（${officialError}）` : "")}
          </SheetDescription>
        </SheetHeader>

        <div className="flex min-h-0 flex-1 flex-col gap-3 p-4">
          <Input
            value={query}
            onChange={(e) => {
              setQuery(e.target.value)
              setPage(1)
            }}
            placeholder="按昵称或 openid 搜索"
            autoComplete="off"
          />

          <div className="min-h-0 flex-1 space-y-2 overflow-y-auto rounded-lg border p-2">
            {loading ? (
              <p className="px-2 py-6 text-center text-sm text-muted-foreground">加载中…</p>
            ) : pageItems.length === 0 ? (
              <p className="px-2 py-6 text-center text-sm text-muted-foreground">
                {members.length === 0 ? "暂无成员记录" : "没有匹配的成员"}
              </p>
            ) : (
              pageItems.map((m) => (
                <div
                  key={m.member_openid}
                  className="flex items-center justify-between gap-3 rounded-md bg-muted/50 px-3 py-2"
                >
                  <div className="min-w-0">
                    <div className="flex items-center gap-2">
                      <span className="truncate text-sm font-medium">
                        {m.username || "未命名"}
                      </span>
                      {m.bot ? <Badge variant="secondary">机器人</Badge> : null}
                      {m.member_role ? (
                        <Badge variant="outline">
                          {MEMBER_ROLE_LABELS[m.member_role] || m.member_role}
                        </Badge>
                      ) : null}
                    </div>
                    <p className="mono truncate text-xs text-muted-foreground">
                      {m.member_openid}
                    </p>
                    {m.joined_at ? (
                      <p className="text-xs text-muted-foreground">入群：{m.joined_at}</p>
                    ) : null}
                  </div>
                  <Button
                    variant="ghost"
                    size="sm"
                    onClick={() => void copy(m.member_openid)}
                    aria-label={`复制 ${m.username || m.member_openid} 的 openid`}
                  >
                    <Copy />
                    复制ID
                  </Button>
                </div>
              ))
            )}
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2 border-t pt-3">
            <span className="text-xs text-muted-foreground">
              {filtered.length !== members.length
                ? `筛选 ${filtered.length} / ${members.length} 人`
                : `共 ${members.length} 人`}
              {pageCount > 1 ? ` · 第 ${currentPage} / ${pageCount} 页` : ""}
            </span>
            <div className="flex items-center gap-2">
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={currentPage <= 1 || loading}
                onClick={() => setPage((value) => Math.max(1, value - 1))}
              >
                <ChevronLeft />
                上一页
              </Button>
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={currentPage >= pageCount || loading}
                onClick={() => setPage((value) => Math.min(pageCount, value + 1))}
              >
                下一页
                <ChevronRight />
              </Button>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => onOpenChange(false)}
              >
                关闭
              </Button>
            </div>
          </div>
        </div>
      </SheetContent>
    </Sheet>
  )
}