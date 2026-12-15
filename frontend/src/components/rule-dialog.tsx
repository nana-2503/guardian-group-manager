import { useEffect, useState, type FormEvent } from "react"
import { toast } from "@/lib/toast"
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
import { Switch } from "@/components/ui/switch"
import { api, errorMessage } from "@/lib/api"
import type { Rule, RuleInput } from "@/lib/types"

const MATCH_ITEMS = { contains: "包含关键词", exact: "完全匹配", regex: "正则表达式" }
const ACTION_ITEMS = {
  recall: "仅撤回",
  recall_warn: "撤回 + 警告",
  recall_mute: "撤回 + 警告 + 禁言",
  recall_kick: "撤回 + 移出并拉黑",
}

const EMPTY: RuleInput = {
  name: "",
  pattern: "",
  match_type: "contains",
  case_sensitive: false,
  action: "recall_warn",
  notice: "",
  mute_seconds: 600,
  enabled: true,
}

export function RuleDialog({
  open,
  onOpenChange,
  rule,
  onSaved,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  rule: Rule | null
  onSaved: () => void
}) {
  const [form, setForm] = useState<RuleInput>(EMPTY)
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    if (!open) return
    setForm(
      rule
        ? {
            name: rule.name,
            pattern: rule.pattern,
            match_type: rule.match_type,
            case_sensitive: rule.case_sensitive,
            action: rule.action,
            notice: rule.notice,
            mute_seconds: rule.mute_seconds,
            enabled: rule.enabled,
          }
        : EMPTY,
    )
  }, [open, rule])

  function patch(next: Partial<RuleInput>) {
    setForm((prev) => ({ ...prev, ...next }))
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!form.pattern.trim()) {
      toast.error("请填写关键词或正则表达式")
      return
    }
    setSaving(true)
    try {
      if (rule) {
        await api(`/api/rules/${rule.id}`, { method: "PUT", body: form })
      } else {
        await api("/api/rules", { method: "POST", body: form })
      }
      toast.success(rule ? "规则已更新" : "规则已创建")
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
          <DialogTitle>{rule ? "编辑关键词" : "新增关键词"}</DialogTitle>
          <DialogDescription>
            命中关键词后，机器人会按设定的动作处理消息（警告 / 禁言 / 移出群并拉黑）；警告文案不能包含链接。
          </DialogDescription>
        </DialogHeader>

        <form className="space-y-4" onSubmit={submit}>
          <div className="space-y-2">
            <Label htmlFor="rule-pattern">关键词 / 正则表达式</Label>
            <Input
              id="rule-pattern"
              value={form.pattern}
              onChange={(e) => patch({ pattern: e.target.value })}
              placeholder="例如：加微信 / 代开发票 / 1[3-9]\\d{9}"
              autoComplete="off"
            />
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label>匹配方式</Label>
              <SelectField
                items={MATCH_ITEMS}
                value={form.match_type}
                onValueChange={(v) => patch({ match_type: v })}
                ariaLabel="匹配方式"
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="rule-name">备注名称（可选）</Label>
              <Input
                id="rule-name"
                value={form.name}
                onChange={(e) => patch({ name: e.target.value })}
                placeholder="例如：禁止拉人广告"
                autoComplete="off"
              />
            </div>
          </div>

          <div className="grid gap-4 sm:grid-cols-2">
            <div className="space-y-2">
              <Label>处理动作</Label>
              <SelectField
                items={ACTION_ITEMS}
                value={form.action}
                onValueChange={(v) => patch({ action: v })}
                ariaLabel="处理动作"
              />
            </div>
            <div className="space-y-2">
              <Label htmlFor="rule-mute">禁言时长（秒）</Label>
              <Input
                id="rule-mute"
                type="number"
                min={10}
                max={2592000}
                value={form.mute_seconds}
                onChange={(e) => patch({ mute_seconds: Number(e.target.value) || 600 })}
              />
            </div>
          </div>

          <div className="space-y-2">
            <Label htmlFor="rule-notice">警告文案（可选）</Label>
            <Input
              id="rule-notice"
              value={form.notice}
              onChange={(e) => patch({ notice: e.target.value })}
              placeholder="例如：请勿发布违规内容"
              autoComplete="off"
            />
          </div>

          <div className="grid gap-3 sm:grid-cols-2">
            <label className="flex cursor-pointer items-center justify-between gap-3 rounded-lg border p-3">
              <span className="text-sm">区分大小写</span>
              <Switch
                checked={form.case_sensitive}
                onCheckedChange={(checked) => patch({ case_sensitive: checked })}
                aria-label="区分大小写"
              />
            </label>
            <label className="flex cursor-pointer items-center justify-between gap-3 rounded-lg border p-3">
              <span className="text-sm">启用规则</span>
              <Switch
                checked={form.enabled}
                onCheckedChange={(checked) => patch({ enabled: checked })}
                aria-label="启用规则"
              />
            </label>
          </div>

          <DialogFooter>
            <Button type="button" variant="outline" onClick={() => onOpenChange(false)}>
              取消
            </Button>
            <Button type="submit" disabled={saving}>
              {saving ? "保存中…" : rule ? "保存" : "创建规则"}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
