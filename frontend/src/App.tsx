import { useCallback, useEffect, useRef, useState } from "react"
import { Loader2, ShieldCheck } from "lucide-react"
import { Toaster } from "@/components/ui/sonner"
import { TooltipProvider } from "@/components/ui/tooltip"
import { toast } from "@/lib/toast"
import { Topbar } from "@/components/topbar"
import { MobileBottomNav } from "@/components/mobile-bottom-nav"
import { SidebarBotCard, SidebarBrand, SidebarNav } from "@/components/app-sidebar"
import { InviteDialog, QrBindDialog } from "@/components/bind-dialogs"
import { LoginPage } from "@/pages/login-page"
import { OverviewPage } from "@/pages/overview-page"
import { RulesPage } from "@/pages/rules-page"
import { GroupsPage } from "@/pages/groups-page"
import { LogsPage } from "@/pages/logs-page"
import { AILogsPage } from "@/pages/ai-logs-page"
import { SettingsPage } from "@/pages/settings-page"
import { api, errorMessage, setUnauthorizedHandler } from "@/lib/api"
import { PAGES, type PageKey } from "@/lib/constants"
import type { AdminSession, Overview } from "@/lib/types"

function readPage(): PageKey {
  const name = window.location.hash.replace(/^#\/?/, "")
  return PAGES.some((item) => item.key === name) ? (name as PageKey) : "overview"
}

function App() {
  const [user, setUser] = useState<string | null>(null)
  const [authChecking, setAuthChecking] = useState(true)
  const [page, setPage] = useState<PageKey>(readPage)
  const [overview, setOverview] = useState<Overview | null>(null)
  const [refreshing, setRefreshing] = useState(false)
  const [bindOpen, setBindOpen] = useState(false)
  const [inviteOpen, setInviteOpen] = useState(false)
  const userRef = useRef<string | null>(null)

  useEffect(() => {
    userRef.current = user
    if (!user) setOverview(null)
  }, [user])

  const handleUnauthorized = useCallback(() => {
    if (userRef.current) toast.error("登录已过期，请重新登录")
    userRef.current = null
    setUser(null)
  }, [])

  useEffect(() => {
    setUnauthorizedHandler(handleUnauthorized)
    return () => setUnauthorizedHandler(null)
  }, [handleUnauthorized])

  useEffect(() => {
    let cancelled = false
    api<AdminSession>("/api/auth/me")
      .then((data) => {
        if (!cancelled) setUser(data.username)
      })
      .catch(() => {
        if (!cancelled) setUser(null)
      })
      .finally(() => {
        if (!cancelled) setAuthChecking(false)
      })
    return () => {
      cancelled = true
    }
  }, [])

  const loadOverview = useCallback(async (manual = false) => {
    if (manual) setRefreshing(true)
    try {
      const data = await api<Overview>("/api/overview")
      setOverview(data)
      if (manual) toast.success("状态已刷新")
    } catch (err) {
      if (manual) toast.error(errorMessage(err))
    } finally {
      if (manual) setRefreshing(false)
    }
  }, [])

  useEffect(() => {
    if (!user) return
    void loadOverview()
    const timer = window.setInterval(() => {
      if (!document.hidden) void loadOverview()
    }, 5000)
    return () => window.clearInterval(timer)
  }, [loadOverview, user])

  useEffect(() => {
    const onHashChange = () => {
      setPage(readPage())
      window.scrollTo({ top: 0 })
    }
    window.addEventListener("hashchange", onHashChange)
    return () => window.removeEventListener("hashchange", onHashChange)
  }, [])

  const navigate = useCallback((next: PageKey) => {
    if (window.location.hash !== `#${next}`) {
      window.location.hash = next
    } else {
      setPage(next)
    }
    window.scrollTo({ top: 0, behavior: "smooth" })
  }, [])

  const handleLogin = useCallback((username: string) => {
    userRef.current = username
    setUser(username)
    toast.success("登录成功")
  }, [])

  const handleLogout = useCallback(async () => {
    try {
      await api("/api/auth/logout", { method: "POST" })
    } catch {
      /* 会话已失效时直接回到登录页 */
    }
    userRef.current = null
    setUser(null)
    setOverview(null)
    toast.success("已退出登录")
  }, [])

  return (
    <TooltipProvider>
      {authChecking ? (
        <div className="flex min-h-svh flex-col items-center justify-center gap-3 bg-background text-muted-foreground">
          <span className="grid size-11 place-items-center rounded-2xl bg-gradient-to-br from-[#4c6fff] to-[#3350e0] text-white shadow-lg shadow-primary/20">
            <ShieldCheck className="size-5" />
          </span>
          <p className="flex items-center gap-2 text-sm">
            <Loader2 className="size-4 animate-spin" />
            正在验证登录状态…
          </p>
        </div>
      ) : !user ? (
        <LoginPage onSuccess={handleLogin} />
      ) : (
        <>
          <div className="flex min-h-svh bg-background">
            <aside className="fixed inset-y-0 left-0 z-30 hidden w-64 flex-col border-r bg-card md:flex">
              <div className="p-4">
                <SidebarBrand onNavigate={() => navigate("overview")} />
              </div>
              <div className="flex-1 overflow-y-auto px-3 py-2">
                <SidebarNav page={page} onNavigate={navigate} />
              </div>
              <div className="p-3">
                <SidebarBotCard
                  overview={overview}
                  onOpenBind={() => setBindOpen(true)}
                />
              </div>
            </aside>

            <div className="flex min-w-0 flex-1 flex-col md:pl-64">
              <Topbar
                page={page}
                overview={overview}
                refreshing={refreshing}
                username={user}
                onRefresh={() => void loadOverview(true)}
                onLogout={() => void handleLogout()}
              />

              <main className="mx-auto w-full max-w-7xl flex-1 px-3 pt-5 pb-[calc(4.75rem+env(safe-area-inset-bottom))] sm:px-5 sm:pt-6 md:pb-6 lg:px-8">
                {page === "overview" ? (
                  <OverviewPage
                    overview={overview}
                    loading={refreshing}
                    onRefresh={() => void loadOverview(true)}
                    onOpenBind={() => setBindOpen(true)}
                    onOpenInvite={() => setInviteOpen(true)}
                    onNavigate={navigate}
                  />
                ) : null}
                {page === "rules" ? <RulesPage /> : null}
                {page === "groups" ? <GroupsPage /> : null}
                {page === "logs" ? <LogsPage /> : null}
                {page === "ai" ? <AILogsPage /> : null}
                {page === "settings" ? <SettingsPage username={user} /> : null}
              </main>
            </div>
          </div>

          <MobileBottomNav page={page} onNavigate={navigate} />

          <QrBindDialog
            open={bindOpen}
            onOpenChange={setBindOpen}
            onSuccess={() => void loadOverview()}
          />
          <InviteDialog open={inviteOpen} onOpenChange={setInviteOpen} />
        </>
      )}

      <Toaster position="top-right" richColors closeButton />
    </TooltipProvider>
  )
}

export default App
