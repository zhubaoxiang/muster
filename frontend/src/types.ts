// 与 Go 侧 internal/model 对应的类型定义
export interface ScanRequest {
  targets: string[]
  ports: number[]
  concurrency: number
  allowPublic: boolean
  mode: 'fast' | 'deep'
  fullRange: boolean
}

export interface Asset {
  id: number
  host: string
  port: number
  scheme: string
  status: number
  title: string
  server: string
  fingerprint: string[]
  taskId: string
  firstSeen: string
  lastSeen: string
  // 人工业务标注
  group: string
  owner: string
  importance: '' | 'critical' | 'high' | 'medium' | 'low'
  note: string
  // 风险（实时计算）
  riskLevel?: '' | 'high' | 'medium' | 'low'
  riskTags?: string[]
  aiScore: number // 0-100，-1 表示尚未评分
}

export interface AssetRiskScore {
  host: string
  port: number
  scheme: string
  score: number
  level: 'critical' | 'high' | 'medium' | 'low' | 'none'
  reason: string
  advice: string
  evidence: string
  ruleLevel: string
  model: string
  scoredAt: string
}

export interface AssetMeta {
  group: string
  owner: string
  importance: '' | 'critical' | 'high' | 'medium' | 'low'
  note: string
}

// 资产列表查询参数（服务端分页 + 筛选 + 排序）
export interface AssetQuery {
  keyword: string
  taskId: string
  protocol: string // all / http / https / tcp
  status: string   // all / ok / warn
  sort: string     // recent / host / port
  page: number
  pageSize: number
}

// 资产分页结果
export interface AssetPage {
  items: Asset[]
  total: number
  page: number
  pageSize: number
}

export interface Progress {
  taskId: string
  stage: string
  done: number
  total: number
  found: number
  current: string
  error?: string
}

// 资产变更记录：本轮扫描对比上一轮快照产生的 diff
export interface AssetChange {
  id: number
  taskId: string
  changeType: 'added' | 'changed' | 'removed'
  host: string
  port: number
  scheme: string
  detail: string
  detectedAt: string
}

// 任务审计记录
export interface TaskMeta {
  taskId: string
  mode: string
  fullRange: boolean
  portCount: number
  hostsAlive: number
  portsOpen: number
  assetsFound: number
  startedAt: string
  finishedAt: string
}

export type Theme = 'light' | 'dark'

// 目标范围文件（txt / csv）导入结果
export interface ImportResult {
  file: string
  targets: string[]
  total: number
  skipped: string[]
}

// 端口集自定义：在内置集基础上禁用/添加（自定义端口可带服务名）
export interface PortSelection {
  disabled: number[]
  extra: PortInfo[]
}

// 端口及其中文服务名（内置端口清单展示用）
export interface PortInfo {
  port: number
  name: string
}

// 内置端口集（快速/深度）
export interface BuiltinPorts {
  fast: PortInfo[]
  deep: PortInfo[]
}

export interface Settings {
  whitelist: string
  allowPublic: boolean
  maxRate: number
  theme: Theme
  defaultMode: 'fast' | 'deep'
  defaultConcurrency: number
  defaultPorts: string
  fastPorts: PortSelection
  deepPorts: PortSelection
  closeToTray: boolean
  notifyOnFinish: boolean
  autoStart: boolean
  // 定时巡检 + 变更告警
  notifyOnChanges: boolean
  scheduleEnabled: boolean
  scheduleIntervalH: number
  scheduleMode: 'fast' | 'deep'
  // AI 智能分析（本地 Ollama / OpenAI 兼容 API）
  ai: AISettings
}

export interface AISettings {
  enableLLM: boolean
  protocol: 'openai' | 'ollama' | 'anthropic'
  endpoint: string
  model: string
  apiKey: string
  contextWindow: number
  maxTokens: number
  temperature: number
  timeoutS: number
}

export interface LearnedRule {
  id: number
  signal: string
  label: string
  confidence: number
  hits: number
  source: string
  createdAt: string
}

export interface AgentReport {
  target: string
  summary: string
  level: 'high' | 'medium' | 'low' | 'info'
  recommendation: string
  evidence: string[]
  rounds: number
  model: string
  generatedAt: string
}

export interface NameCount { name: string; count: number }
export interface DayCount { day: string; count: number }

export interface DashboardStats {
  totalAssets: number
  totalHosts: number
  totalPorts: number
  schemeDist: NameCount[]
  topPorts: NameCount[]
  topServers: NameCount[]
  topGroups: NameCount[]
  riskDist: NameCount[]
  importanceDist: NameCount[]
  changeTrend: DayCount[]
  taskTrend: DayCount[]
  recentChanges: number
}

export interface RiskFinding {
  id: number
  host: string
  port: number
  scheme: string
  level: 'high' | 'medium' | 'low'
  title: string
  detail: string
  evidence: string
  tags: string[]
}

export interface RiskSummary {
  high: number
  medium: number
  low: number
  total: number
}

export interface ScheduleStatus {
  enabled: boolean
  intervalH: number
  mode: string
  nextRun: string
  lastError: string
}

// 数据库位置与大小（设置页展示）
export interface DataInfo {
  path: string
  sizeBytes: number
}

// 历史数据清理选项与结果
export interface CleanupOptions {
  olderThanDays: number
  removeOffline: boolean
}

export interface CleanupResult {
  tasks: number
  changes: number
  offlineAssets: number
}
