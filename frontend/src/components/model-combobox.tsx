import { useEffect, useMemo, useRef, useState } from "react"
import { Check, ChevronDown } from "lucide-react"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { cn } from "@/lib/utils"

export function ModelCombobox({
  id,
  value,
  onValueChange,
  models,
  placeholder,
  ariaLabel,
  disabled,
  emptyHint = "暂无模型，请先点击「拉取模型」",
}: {
  id?: string
  value: string
  onValueChange: (value: string) => void
  models: string[]
  placeholder?: string
  ariaLabel?: string
  disabled?: boolean
  emptyHint?: string
}) {
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState("")
  const rootRef = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const onPointerDown = (event: PointerEvent) => {
      if (rootRef.current && !rootRef.current.contains(event.target as Node)) {
        setOpen(false)
      }
    }
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") setOpen(false)
    }
    document.addEventListener("pointerdown", onPointerDown)
    document.addEventListener("keydown", onKeyDown)
    return () => {
      document.removeEventListener("pointerdown", onPointerDown)
      document.removeEventListener("keydown", onKeyDown)
    }
  }, [open])

  const filtered = useMemo(() => {
    const keyword = query.trim().toLowerCase()
    if (!keyword) return models
    return models.filter((model) => model.toLowerCase().includes(keyword))
  }, [models, query])

  function select(model: string) {
    onValueChange(model)
    setQuery("")
    setOpen(false)
  }

  return (
    <div ref={rootRef} className="relative">
      <Input
        id={id}
        value={value}
        onChange={(event) => {
          onValueChange(event.target.value)
          setQuery(event.target.value)
          setOpen(true)
        }}
        onClick={() => {
          if (!open) {
            setQuery("")
            setOpen(true)
          }
        }}
        placeholder={placeholder}
        aria-label={ariaLabel}
        aria-haspopup="listbox"
        aria-expanded={open}
        autoComplete="off"
        className="mono pr-10 text-xs"
        disabled={disabled}
      />
      <Button
        type="button"
        variant="ghost"
        size="icon-sm"
        className="absolute inset-y-0.5 right-0.5 text-muted-foreground"
        aria-label="展开模型列表"
        disabled={disabled}
        onClick={() => {
          setQuery("")
          setOpen((value) => !value)
        }}
      >
        <ChevronDown className={cn("size-4 transition-transform", open && "rotate-180")} />
      </Button>

      {open ? (
        <div
          role="listbox"
          className="absolute inset-x-0 top-[calc(100%+0.25rem)] z-50 max-h-60 overflow-y-auto rounded-lg border bg-popover p-1 text-popover-foreground shadow-md"
          onPointerDown={(event) => event.stopPropagation()}
        >
          {models.length === 0 ? (
            <p className="px-2.5 py-3 text-xs text-muted-foreground">{emptyHint}</p>
          ) : filtered.length === 0 ? (
            <p className="px-2.5 py-3 text-xs text-muted-foreground">
              没有匹配的模型，可直接输入自定义名称
            </p>
          ) : (
            filtered.map((model) => (
              <button
                key={model}
                type="button"
                role="option"
                aria-selected={model === value}
                onPointerDown={(event) => {
                  // 移动端输入框失焦会先触发 click 丢失，按下即选中更可靠。
                  event.preventDefault()
                  select(model)
                }}
                onClick={() => select(model)}
                className="flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs outline-none hover:bg-accent hover:text-accent-foreground focus-visible:bg-accent focus-visible:text-accent-foreground"
              >
                <Check
                  className={cn(
                    "size-3.5 shrink-0",
                    model === value ? "opacity-100" : "opacity-0",
                  )}
                />
                <span className="mono truncate">{model}</span>
              </button>
            ))
          )}
        </div>
      ) : null}
    </div>
  )
}
