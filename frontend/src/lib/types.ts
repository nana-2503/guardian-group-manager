export interface AdminSession {
  username: string
  session_hours: number
}

export interface Overview {
  configured: boolean
  connected: boolean
  app_id: string
  bot_id: string
  nickname: string
  last_error: string
  console_url: string
  qr_bind: boolean
  rule_count: number
  group_count: number
  today_recalls: number
  uptime_seconds: number
}

export interface Rule {
  id: number
  name: string
  pattern: string
  match_type: "contains" | "exact" | "regex"
  case_sensitive: boolean
  action: "recall" | "recall_warn" | "recall_mute"
  notice: string
  mute_seconds: number
  enabled: boolean
}

export interface RulePage {
  items: Rule[]
  total: number
  enabled: number
}

export interface RuleInput {
  name: string
  pattern: string
  match_type: string
  case_sensitive: boolean
  action: string
  notice: string
  mute_seconds: number
  enabled: boolean
}

export interface GroupConfig {
  group_id: string
  name: string
  enabled: boolean
  keyword_check: boolean
  block_links: boolean
  image_check: boolean
  video_check: boolean
  ai_check: boolean
  reply_mode: "off" | "mention" | "all"
  nickname_check: boolean
  flood_check: boolean
  flood_window_seconds: number
  flood_max_messages: number
  flood_mute_minutes: number
  exempt_admins: boolean
  exempt_members: string[]
  message_mode: "all" | "mention" | ""
  updated_at: string
  violation_limit: number
  violation_action: "mute" | "kick"
  violation_mute_seconds: number
  violation_window_hours: number
  kick_limit: number
  command_admins: string[]
  command_allow_group_admins: boolean
}

export interface GroupInput {
  name: string
  enabled: boolean
  keyword_check: boolean
  block_links: boolean
  image_check: boolean
  video_check: boolean
  ai_check: boolean
  reply_mode: "off" | "mention" | "all"
  nickname_check: boolean
  flood_check: boolean
  flood_window_seconds: number
  flood_max_messages: number
  flood_mute_minutes: number
  exempt_admins: boolean
  exempt_members: string[]
  violation_limit: number
  violation_action: "mute" | "kick"
  violation_mute_seconds: number
  violation_window_hours: number
  kick_limit: number
  command_admins: string[]
  command_allow_group_admins: boolean
}

export interface GroupMember {
  member_openid: string
  username: string
  member_role: string
  bot: boolean
  joined_at: string
  union_openid?: string
}

export interface GroupMembersResult {
  items: GroupMember[]
  total: number
  source: "official" | "local"
  official_error?: string
}

export interface LogEntry {
  id: number
  ts: number
  group_id: string
  group_name: string
  user_id: string
  nickname: string
  kind: "keyword" | "link" | "image" | "video" | "ai" | "nickname" | "flood" | "system"
  detail: string
  message: string
  action: string
  ok: boolean
  error: string
}

export interface LogPage {
  items: LogEntry[]
  total: number
}

export interface AIHeader {
  name: string
  value: string
}

export interface Settings {
  link_whitelist: string[]
  link_notice: string
  ai_base_url: string
  ai_api_key: string
  ai_model: string
  ai_timeout_seconds: number
  ai_min_length: number
  ai_min_confidence: number
  ai_daily_limit: number
  ai_action: "recall" | "recall_warn" | "recall_mute"
  ai_notice: string
  ai_mute_seconds: number
  ai_vision_enabled: boolean
  ai_vision_model: string
  ai_vision_detail: "low" | "high" | "original" | "auto"
  ai_max_image_mb: number
  ai_concurrency: number
  ai_queue_timeout_seconds: number
  ai_image_model: string
  ai_image_base_url: string
  ai_image_api_key: string
  ai_image_size: string
  ai_image_timeout_seconds: number
  ai_chat_daily_limit: number
  ai_chat_cooldown_seconds: number
  ai_chat_max_reply_chars: number
  ai_chat_max_input_chars: number
  ai_headers: AIHeader[]
}

export interface AITestResult {
  is_ad: boolean
  category: string
  confidence: number
  reason: string
}

export interface AILogEntry {
  id: number
  ts: number
  group_id: string
  group_name: string
  user_id: string
  nickname: string
  msg_id: string
  kind: "text" | "image" | "video"
  model: string
  endpoint: string
  status: number
  duration_ms: number
  request: string
  response: string
  is_ad: boolean
  category: string
  confidence: number
  reason: string
  action: "recall" | "pass" | "fallback"
  ok: boolean
  error: string
  message: string
  content: string
}

export interface AILogPage {
  items: AILogEntry[]
  total: number
}

export interface QrBindStatus {
  state: "idle" | "waiting" | "success" | "error"
  app_id?: string
  error?: string
  qr?: string
}

export interface InviteInfo {
  url: string
  qr: string
}