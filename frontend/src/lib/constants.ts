export const MATCH_LABELS: Record<string, string> = {
  contains: "包含",
  exact: "完全匹配",
  regex: "正则",
}

export const ACTION_LABELS: Record<string, string> = {
  recall: "撤回",
  recall_warn: "撤回 + 警告",
  recall_mute: "撤回 + 警告 + 禁言",
  recall_kick: "撤回 + 移出并拉黑",
}

export const KIND_LABELS: Record<string, string> = {
  keyword: "关键词",
  link: "链接",
  image: "图片",
  video: "视频",
  card: "群名片",
  qzone: "空间",
  ai: "AI",
  nickname: "昵称",
  flood: "刷屏",
  system: "系统",
}

export const MEMBER_ROLE_LABELS: Record<string, string> = {
  owner: "群主",
  admin: "管理员",
  member: "普通成员",
}

export const MODE_LABELS: Record<string, string> = {
  all: "全量消息",
  mention: "仅 @ 消息",
}

export type PageKey = "overview" | "rules" | "groups" | "logs" | "ai" | "settings"

export const PAGES: Array<{ key: PageKey; label: string }> = [
  { key: "overview", label: "概览" },
  { key: "rules", label: "关键词" },
  { key: "groups", label: "群组" },
  { key: "logs", label: "日志" },
  { key: "ai", label: "AI 日志" },
  { key: "settings", label: "设置" },
]