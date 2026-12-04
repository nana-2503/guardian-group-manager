import { Button } from "@/components/ui/button"
import { NAV_ICONS } from "@/components/nav-icons"
import { PAGES, type PageKey } from "@/lib/constants"
import { cn } from "@/lib/utils"

export function MobileBottomNav({
  page,
  onNavigate,
}: {
  page: PageKey
  onNavigate: (page: PageKey) => void
}) {
  return (
    <nav
      className="fixed inset-x-0 bottom-0 z-40 border-t bg-card pb-[max(0.35rem,env(safe-area-inset-bottom))] md:hidden"
      aria-label="移动端导航"
    >
      <div className="mx-auto flex max-w-lg items-stretch justify-around px-1">
        {PAGES.map((item) => {
          const Icon = NAV_ICONS[item.key]
          const active = page === item.key
          return (
            <Button
              key={item.key}
              variant="ghost"
              onClick={() => onNavigate(item.key)}
              className={cn(
                "h-12 flex-1 flex-col gap-0.5 rounded-lg px-0 text-[10px] leading-none font-medium text-muted-foreground hover:bg-transparent",
                active && "text-primary hover:text-primary",
              )}
            >
              <Icon className={cn("size-5", active && "stroke-[2.2]")} />
              <span>{item.label}</span>
            </Button>
          )
        })}
      </div>
    </nav>
  )
}
