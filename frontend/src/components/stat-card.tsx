import type { LucideIcon } from "lucide-react"
import { Card } from "@/components/ui/card"
import { Skeleton } from "@/components/ui/skeleton"
import { cn } from "@/lib/utils"

export function StatCard({
  label,
  value,
  hint,
  icon: Icon,
  tone = "primary",
}: {
  label: string
  value: string | number
  hint: string
  icon: LucideIcon
  tone?: "primary" | "emerald" | "amber" | "rose"
}) {
  const toneClass = {
    primary: "bg-primary/10 text-primary",
    emerald: "bg-emerald-500/10 text-emerald-600 dark:text-emerald-400",
    amber: "bg-amber-500/10 text-amber-600 dark:text-amber-400",
    rose: "bg-rose-500/10 text-rose-600 dark:text-rose-400",
  }[tone]

  return (
    <Card className="gap-3 p-4 shadow-xs sm:p-5">
      <div className="flex items-start justify-between gap-3">
        <span className="text-sm text-muted-foreground">{label}</span>
        <span className={cn("grid size-8 shrink-0 place-items-center rounded-lg", toneClass)}>
          <Icon className="size-4" />
        </span>
      </div>
      <div className="text-2xl leading-none font-semibold tracking-tight sm:text-[1.7rem]">
        {value}
      </div>
      <p className="text-xs leading-5 text-muted-foreground">{hint}</p>
    </Card>
  )
}

export function StatCardSkeleton() {
  return (
    <Card className="gap-3 p-4 shadow-xs sm:p-5">
      <div className="flex items-center justify-between">
        <Skeleton className="h-4 w-20" />
        <Skeleton className="size-8 rounded-lg" />
      </div>
      <Skeleton className="h-7 w-16" />
      <Skeleton className="h-3 w-28" />
    </Card>
  )
}
