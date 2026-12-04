import { Button } from "@/components/ui/button"
import { ChevronLeft, ChevronRight } from "lucide-react"

export function Pagination({
  page,
  pages,
  total,
  unit = "条",
  loading,
  onPrev,
  onNext,
}: {
  page: number
  pages: number
  total: number
  unit?: string
  loading?: boolean
  onPrev: () => void
  onNext: () => void
}) {
  return (
    <div className="flex flex-col items-center justify-between gap-3 sm:flex-row">
      <span className="text-xs text-muted-foreground">
        第 {page} / {pages} 页 · 共 {total} {unit}
      </span>
      <div className="flex items-center gap-2">
        <Button variant="outline" size="sm" disabled={page <= 1 || loading} onClick={onPrev}>
          <ChevronLeft />
          上一页
        </Button>
        <Button variant="outline" size="sm" disabled={page >= pages || loading} onClick={onNext}>
          下一页
          <ChevronRight />
        </Button>
      </div>
    </div>
  )
}
