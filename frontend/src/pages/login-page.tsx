import { useState, type FormEvent } from "react"
import { Eye, EyeOff, LockKeyhole, ShieldCheck } from "lucide-react"
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Card, CardContent } from "@/components/ui/card"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { Spinner } from "@/components/ui/spinner"
import { ThemeMenu } from "@/components/theme-menu"
import { api, ApiError, errorMessage } from "@/lib/api"
import type { AdminSession } from "@/lib/types"

export function LoginPage({ onSuccess }: { onSuccess: (username: string) => void }) {
  const [username, setUsername] = useState("")
  const [password, setPassword] = useState("")
  const [showPassword, setShowPassword] = useState(false)
  const [submitting, setSubmitting] = useState(false)
  const [error, setError] = useState("")

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (submitting) return
    if (!username.trim() || !password) {
      setError("请输入管理员账号和密码")
      return
    }
    setError("")
    setSubmitting(true)
    try {
      const data = await api<AdminSession>("/api/auth/login", {
        method: "POST",
        body: { username: username.trim(), password },
      })
      onSuccess(data.username)
    } catch (err) {
      setError(
        err instanceof ApiError && err.status === 429
          ? "尝试次数过多，请 10 分钟后再试"
          : errorMessage(err),
      )
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="relative flex min-h-svh items-center justify-center overflow-hidden bg-background px-4 py-10">
      <div className="absolute top-4 right-4 z-10">
        <ThemeMenu />
      </div>
      <div aria-hidden className="pointer-events-none absolute inset-0">
        <div className="absolute -top-40 left-1/2 size-[28rem] -translate-x-1/2 rounded-full bg-primary/15 blur-3xl" />
        <div className="absolute -right-24 bottom-0 size-96 rounded-full bg-primary/10 blur-3xl" />
        <div className="absolute -left-24 top-1/3 size-72 rounded-full bg-primary/5 blur-3xl" />
      </div>

      <div className="relative w-full max-w-sm space-y-5 sm:max-w-md">
        <div className="flex flex-col items-center gap-3 text-center">
          <span className="grid size-12 place-items-center rounded-2xl bg-gradient-to-br from-[#4c6fff] to-[#3350e0] text-white shadow-lg shadow-primary/20">
            <ShieldCheck className="size-6" />
          </span>
          <div className="leading-tight">
            <p className="font-heading text-lg font-semibold tracking-tight">守护者群管</p>
            <p className="text-[10px] font-medium tracking-[0.2em] text-muted-foreground">
              GUARDIAN
            </p>
          </div>
          <div className="space-y-1">
            <h1 className="font-heading text-xl font-semibold tracking-tight">登录管理后台</h1>
            <p className="text-sm text-muted-foreground">
              使用配置文件中设置的管理员账号登录
            </p>
          </div>
        </div>

        <Card className="shadow-lg shadow-foreground/5">
          <CardContent>
            <form onSubmit={handleSubmit} className="space-y-4">
              <div className="space-y-2">
                <Label htmlFor="login-username">管理员账号</Label>
                <Input
                  id="login-username"
                  autoFocus
                  autoComplete="username"
                  placeholder="admin"
                  value={username}
                  onChange={(event) => setUsername(event.target.value)}
                  className="h-10"
                  disabled={submitting}
                />
              </div>

              <div className="space-y-2">
                <Label htmlFor="login-password">密码</Label>
                <div className="relative">
                  <Input
                    id="login-password"
                    type={showPassword ? "text" : "password"}
                    autoComplete="current-password"
                    placeholder="请输入密码"
                    value={password}
                    onChange={(event) => setPassword(event.target.value)}
                    className="h-10 pr-10"
                    disabled={submitting}
                  />
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    className="absolute inset-y-1 right-1 text-muted-foreground"
                    onClick={() => setShowPassword((value) => !value)}
                    aria-label={showPassword ? "隐藏密码" : "显示密码"}
                    tabIndex={-1}
                  >
                    {showPassword ? <EyeOff className="size-4" /> : <Eye className="size-4" />}
                  </Button>
                </div>
              </div>

              {error ? (
                <Alert variant="destructive">
                  <AlertTitle>登录失败</AlertTitle>
                  <AlertDescription>{error}</AlertDescription>
                </Alert>
              ) : null}

              <Button type="submit" className="h-10 w-full" disabled={submitting}>
                {submitting ? <Spinner /> : <LockKeyhole />}
                {submitting ? "登录中…" : "登录"}
              </Button>
            </form>
          </CardContent>
        </Card>

        <p className="text-center text-xs leading-5 text-muted-foreground">
          账号与密码保存在服务器 config.yaml 的 admin 配置项中
          <br />
          忘记密码时可修改配置后重启服务
        </p>
      </div>
    </div>
  )
}
