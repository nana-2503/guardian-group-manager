import type { ReactNode } from "react"

export function PageHeader({
  badges,
  title,
  description,
  actions,
}: {
  badges?: ReactNode
  title: string
  description: string
  actions?: ReactNode
}) {
  return (
    <div className="flex flex-col gap-4 sm:flex-row sm:items-end sm:justify-between">
      <div className="min-w-0 space-y-2">
        {badges ? (
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-xs">{badges}</div>
        ) : null}
        <h1 className="font-heading text-2xl font-semibold tracking-tight sm:text-[1.7rem]">
          {title}
        </h1>
        <p className="max-w-2xl text-sm leading-6 text-muted-foreground">{description}</p>
      </div>
      {actions ? <div className="flex flex-wrap items-center gap-2">{actions}</div> : null}
    </div>
  )
}
