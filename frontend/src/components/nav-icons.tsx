import {
  Bot,
  LayoutDashboard,
  ScrollText,
  Settings,
  Tags,
  Users,
  type LucideIcon,
} from "lucide-react"
import type { PageKey } from "@/lib/constants"

export const NAV_ICONS: Record<PageKey, LucideIcon> = {
  overview: LayoutDashboard,
  rules: Tags,
  groups: Users,
  logs: ScrollText,
  ai: Bot,
  settings: Settings,
}