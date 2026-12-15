import { useCallback, useEffect, useRef, useState } from "react"
import { CheckCircle2, Copy, Loader2, QrCode, RefreshCw } from "lucide-react"
import { toast } from "@/lib/toast"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog"
import { Skeleton } from "@/components/ui/skeleton"
import { api, copyText, errorMessage } from "@/lib/api"
import type { InviteInfo, QrBindStatus } from "@/lib/types"

export function QrBindDialog({
  open,
  onOpenChange,
  onSuccess,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onSuccess: () => void
}) {
  const [status, setStatus] = useState<QrBindStatus | null>(null)
  const [busy, setBusy] = useState(false)
  const timerRef = useRef<number | null>(null)
  const finishedRef = useRef(false)
  const openRef = useRef(open)
  openRef.current = open
  const successRef = useRef(onSuccess)
  successRef.current = onSuccess
  const closeRef = useRef(onOpenChange)
  closeRef.current = onOpenChange

  const stopPolling = useCallback(() => {
    if (timerRef.current !== null) {
      window.clearInterval(timerRef.current)
      timerRef.current = null
    }
  }, [])

  const poll = useCallback(async () => {
    try {
      const st = await api<QrBindStatus>("/api/bot/qr-bind/status")
      if (!openRef.current) return
      setStatus(st)
      if (st.state === "success") {
        finishedRef.current = true
        stopPolling()
        toast.success("绑定成功，机器人正在连接")
        successRef.current()
        window.setTimeout(() => closeRef.current(false), 1200)
      } else if (st.state === "error") {
        stopPolling()
      }
    } catch (err) {
      stopPolling()
      toast.error(errorMessage(err))
    }
  }, [stopPolling])

  const start = useCallback(async () => {
    setBusy(true)
    setStatus(null)
    finishedRef.current = false
    stopPolling()
    try {
      const st = await api<QrBindStatus>("/api/bot/qr-bind/start", { method: "POST" })
      if (!openRef.current) return
      setStatus(st)
      if (st.state === "success") {
        finishedRef.current = true
        successRef.current()
      } else if (st.state !== "error") {
        timerRef.current = window.setInterval(poll, 1500)
      }
    } catch (err) {
      toast.error(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }, [poll, stopPolling])

  useEffect(() => {
    if (open) {
      void start()
    } else {
      stopPolling()
    }
    return stopPolling
  }, [open, start, stopPolling])

  function handleOpenChange(next: boolean) {
    if (!next) {
      stopPolling()
      if (!finishedRef.current) {
        api("/api/bot/qr-bind/cancel", { method: "POST" }).catch(() => {})
      }
    }
    closeRef.current(next)
  }

  const success = status?.state === "success"
  const error = status?.state === "error"

  return (
    <Dialog open={open} onOpenChange={handleOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>扫码绑定机器人</DialogTitle>
          <DialogDescription>
            用手机 QQ 扫码，选择已有机器人或点击「+」新建机器人。绑定成功后凭据会保存到 config.yaml 并立即生效。
          </DialogDescription>
        </DialogHeader>

        <div className="flex flex-col items-center gap-4 py-2">
          <div className="grid size-[200px] place-items-center overflow-hidden rounded-2xl border bg-background p-3">
            {success ? (
              <div className="flex flex-col items-center gap-2 text-emerald-600 dark:text-emerald-400">
                <CheckCircle2 className="size-10" />
                <span className="text-sm font-medium">绑定成功</span>
              </div>
            ) : status?.qr ? (
              <img src={status.qr} alt="机器人绑定二维码" className="size-full object-contain" />
            ) : error ? (
              <div className="flex flex-col items-center gap-2 px-2 text-center text-destructive">
                <QrCode className="size-8" />
                <span className="text-xs leading-5">{status.error || "二维码不可用"}</span>
              </div>
            ) : (
              <div className="flex flex-col items-center gap-2 text-muted-foreground">
                <Loader2 className="size-6 animate-spin" />
                <span className="text-xs">正在生成二维码…</span>
              </div>
            )}
          </div>

          <p className="text-center text-xs leading-5 text-muted-foreground">
            {success
              ? status.app_id
                ? `AppID ${status.app_id}，正在连接 QQ 网关…`
                : "机器人正在连接 QQ 网关…"
              : error
                ? status?.error || "扫码绑定失败，请重试"
                : status?.qr
                  ? "等待扫码…二维码过期后请点击「刷新二维码」"
                  : "首次使用需要安装 Node.js 18+ 并执行 npm install"}
          </p>
        </div>

        <DialogFooter>
          <Button type="button" variant="outline" onClick={() => void start()} disabled={busy || success}>
            <RefreshCw className={busy ? "animate-spin" : ""} />
            刷新二维码
          </Button>
          <Button type="button" onClick={() => handleOpenChange(false)}>
            完成
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function blobToDataURL(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader()
    reader.onload = () => resolve(String(reader.result))
    reader.onerror = () => reject(reader.error || new Error("读取二维码失败"))
    reader.readAsDataURL(blob)
  })
}

export function InviteDialog({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const [info, setInfo] = useState<InviteInfo | null>(null)
  const [error, setError] = useState("")
  const [loading, setLoading] = useState(false)
  const openRef = useRef(open)
  openRef.current = open

  useEffect(() => {
    if (!open) return
    let cancelled = false
    setLoading(true)
    setError("")
    setInfo(null)

    async function load() {
      try {
        const [linkRes, qrRes] = await Promise.all([api<{ url: string }>("/api/bot/invite"), fetch("/api/bot/qr")])
        if (!qrRes.ok) {
          let message = `生成二维码失败（HTTP ${qrRes.status}）`
          try {
            const data = await qrRes.json()
            if (data?.error) message = String(data.error)
          } catch {
            /* 非 JSON */
          }
          throw new Error(message)
        }
        const qr = await blobToDataURL(await qrRes.blob())
        if (!cancelled && openRef.current) setInfo({ url: linkRes.url, qr })
      } catch (err) {
        if (!cancelled && openRef.current) setError(errorMessage(err))
      } finally {
        if (!cancelled) setLoading(false)
      }
    }

    void load()
    return () => {
      cancelled = true
    }
  }, [open])

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md">
        <DialogHeader>
          <DialogTitle>邀请机器人进群</DialogTitle>
          <DialogDescription>
            群主用手机 QQ 扫码，或在聊天中打开下方链接后选择「添加到群聊」，进群后请把机器人设为群管理员。
          </DialogDescription>
        </DialogHeader>

        {loading ? (
          <div className="flex flex-col items-center gap-3 py-2">
            <Skeleton className="size-[200px] rounded-2xl" />
            <Skeleton className="h-4 w-48" />
          </div>
        ) : error ? (
          <Alert variant="destructive">
            <AlertTitle>无法生成邀请</AlertTitle>
            <AlertDescription>{error}</AlertDescription>
          </Alert>
        ) : info ? (
          <div className="flex flex-col items-center gap-4 py-2">
            <div className="grid size-[200px] place-items-center rounded-2xl border bg-background p-3">
              <img src={info.qr} alt="机器人邀请二维码" className="size-full object-contain" />
            </div>
            <div className="w-full rounded-lg bg-muted/70 px-3 py-2">
              <p className="mono truncate text-xs text-muted-foreground" title={info.url}>
                {info.url}
              </p>
            </div>
          </div>
        ) : null}

        <DialogFooter>
          <Button
            type="button"
            variant="outline"
            disabled={!info}
            onClick={async () => {
              if (!info) return
              await copyText(info.url)
              toast.success("邀请链接已复制")
            }}
          >
            <Copy />
            复制链接
          </Button>
          <Button type="button" onClick={() => onOpenChange(false)}>
            完成
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}