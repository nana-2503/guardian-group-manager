import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { cn } from "@/lib/utils"

export function SelectField({
  value,
  onValueChange,
  items,
  placeholder,
  ariaLabel,
  className,
  contentClassName,
}: {
  value: string
  onValueChange: (value: string) => void
  items: Record<string, string>
  placeholder?: string
  ariaLabel?: string
  className?: string
  contentClassName?: string
}) {
  return (
    <Select
      value={value}
      onValueChange={(next) => {
        if (next != null) onValueChange(String(next))
      }}
    >
      <SelectTrigger
        className={cn("w-full", className)}
        aria-label={ariaLabel}
      >
        <SelectValue placeholder={placeholder}>
          {(value) =>
            value == null || value === ""
              ? (placeholder ?? null)
              : (items[String(value)] ?? String(value))
          }
        </SelectValue>
      </SelectTrigger>
      <SelectContent className={contentClassName}>
        {Object.entries(items).map(([key, label]) => (
          <SelectItem key={key} value={key}>
            {label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}
