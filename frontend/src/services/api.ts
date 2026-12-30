import type { AISettings, AgentReport, Asset, AssetChange, AssetMeta, AssetPage, AssetQuery, AssetRiskScore, BuiltinPorts, CleanupOptions, CleanupResult, DashboardStats, DataInfo, ImportResult, LearnedRule, Progress, RiskFinding, RiskSummary, ScanRequest, ScheduleStatus, Settings, TaskMeta, Theme } from '../types'

// Go 侧 Wails 绑定接口（wails build/dev 时由 wailsjs 自动生成）
type GoApp = {
  StartScan(req: ScanRequest): Promise<string>
  StopScan(): Promise<void>
  GetAssets(limit: number): Promise<Asset[]>
  QueryAssets(q: AssetQuery): Promise<AssetPage>
  GetChanges(limit: number): Promise<AssetChange[]>
  GetTasks(): Promise<TaskMeta[]>
  ExportAssetsByQuery(format: string, q: AssetQuery): Promise<string>
  ImportTargets(): Promise<ImportResult>
  GetBuiltinPorts(): Promise<BuiltinPorts>
  GetSettings(): Promise<Settings>
  SaveSettings(s: Settings): Promise<void>
  SetTheme(theme: Theme): Promise<void>
  GetDataInfo(): Promise<DataInfo>
  OpenDataDir(): Promise<void>
  BackupDatabase(): Promise<string>
  CleanupData(opts: CleanupOptions): Promise<CleanupResult>
  UpdateAssetMeta(host: string, port: number, scheme: string, meta: AssetMeta): Promise<void>
  GetDashboardStats(): Promise<DashboardStats>
  GetRiskFindings(): Promise<RiskFinding[]>
  GetRiskSummary(): Promise<RiskSummary>
  GetScheduleStatus(): Promise<ScheduleStatus>
  AnalyzeAsset(host: string, port: number, scheme: string): Promise<AgentReport>
  GetLearnedRules(): Promise<LearnedRule[]>
  DeleteLearnedRule(id: number): Promise<void>
  TestAIConnection(cfg: AISettings): Promise<string>
  GetAssetRiskScores(limit: number): Promise<AssetRiskScore[]>
  RescoreAssets(): Promise<number>
}

declare global {
  interface Window {
    go?: { app?: GoApp }
    runtime?: { EventsOn(name: string, cb: (data: any) => void): void }
  }
}

const w = window as unknown as Window

// 每次调用时动态检测绑定。
// 桌面 WebView 里 window.go 在脚本执行前就已注入（同步）；
// 浏览器走 localhost:34115 桥时是 websocket 异步注入，页面加载瞬间
// 可能还不存在，所以不能在模块加载时一次性判定，否则会永久误判为 mock。
// Go 侧绑定注册在 package main 的 *App 上，Wails 命名空间为 go.main.App；
// 兼容兜底 go.app。桌面 WebView 同步注入，34115 浏览器桥异步注入。
function nativeApp(): GoApp | null {
  return (w.go as any)?.main?.App ?? (w.go as any)?.app ?? null
}

export function isNativeNow(): boolean {
  return !!nativeApp()
}

// ---------- 导出内容生成（仅浏览器 mock 模式使用，真机由 Go 侧生成并弹原生保存框） ----------
const exportColumns = ['ID', '主机', '端口', '协议', '状态码', '标题', '服务', '指纹', '首次发现', '最近发现', '任务ID']

function fmtStamp(s: string): string {
  return s ? s.slice(0, 19).replace('T', ' ') : ''
}

function csvCell(v: string | number): string {
  const s = String(v ?? '')
  return /[",\n\r]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s
}

function buildCSV(assets: Asset[]): string {
  const lines = [exportColumns.map(csvCell).join(',')]
  for (const a of assets) {
    lines.push([
      a.id, a.host, a.port, a.scheme, a.status, a.title, a.server,
      (a.fingerprint || []).join(' | '),
      fmtStamp(a.firstSeen), fmtStamp(a.lastSeen), a.taskId
    ].map(csvCell).join(','))
  }
  return '\uFEFF' + lines.join('\r\n') // BOM：Excel 打开中文不乱码
}

function htmlEsc(s: string): string {
  return s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
}

function buildHTML(assets: Asset[]): string {
  const head = exportColumns.map(c => `<th>${htmlEsc(c)}</th>`).join('')
  const rows = assets.map(a => '<tr>' + [
    `<td class="mono">${a.id}</td>`,
    `<td class="mono">${htmlEsc(a.host)}</td>`,
    `<td class="mono">${a.port}</td>`,
    `<td>${htmlEsc(a.scheme)}</td>`,
    `<td>${a.scheme === 'tcp' ? '<span class="ok">TCP开放</span>' : `<span class="${a.status < 400 ? 'ok' : 'warn'}">${a.status}</span>`}</td>`,
    `<td>${htmlEsc(a.title)}</td>`,
    `<td>${htmlEsc(a.server)}</td>`,
    `<td>${(a.fingerprint || []).map(f => `<span class="tag">${htmlEsc(f)}</span>`).join('') || '<span class="dim">—</span>'}</td>`,
    `<td class="dim">${fmtStamp(a.firstSeen)}</td>`,
    `<td class="dim">${fmtStamp(a.lastSeen)}</td>`,
    `<td class="mono dim">${htmlEsc(a.taskId)}</td>`
  ].join('') + '</tr>').join('\n')
  const empty = assets.length ? '' : `<tr><td colspan="${exportColumns.length}" class="empty">暂无资产</td></tr>`
  return `<!DOCTYPE html>
<html lang="zh-CN">
<head><meta charset="utf-8"><title>点兵 · 资产清单</title>
<style>
body{margin:0;padding:28px;font-family:-apple-system,"Segoe UI","Microsoft YaHei",sans-serif;color:#1f2328;background:#f4f5f7}
.wrap{max-width:1200px;margin:0 auto;background:#fff;border:1px solid #e3e6ea;border-radius:12px;padding:24px 28px}
h1{font-size:20px;margin:0 0 4px}.meta{font-size:13px;color:#6b7280;margin-bottom:18px}.meta b{color:#185fa5}
table{width:100%;border-collapse:collapse;font-size:13px}th,td{padding:8px 10px;border-bottom:1px solid #eceef1;text-align:left;vertical-align:top}
th{background:#fafbfc;font-weight:600;color:#4b5563}.mono{font-family:Consolas,monospace}
.tag{display:inline-block;background:#eeedfe;color:#3c3489;font-size:12px;padding:1px 8px;border-radius:999px;margin:1px 4px 1px 0}
.dim{color:#9aa3ad}.ok{color:#0f6e56}.warn{color:#a32d2d}.empty{text-align:center;color:#9aa3ad;padding:32px 0}
</style></head>
<body><div class="wrap">
<h1>点兵 · AI 资产测绘 — 资产清单</h1>
<div class="meta">共 <b>${assets.length}</b> 条资产 · 导出时间 ${fmtStamp(new Date().toISOString())}</div>
<table><thead><tr>${head}</tr></thead><tbody>${rows}${empty}</tbody></table>
</div></body></html>`
}

// ---------- 浏览器开发模式的 mock 实现 ----------
// 直接 npm run dev 时没有 Wails 运行时，用 mock 走通 UI 全流程
const mockApp: GoApp = {
  async StartScan(req: ScanRequest): Promise<string> {
    const taskId = `t${Date.now()}`
    setTimeout(async () => {
      // mock 也尊重用户输入的目标：取第一个目标的网段生成模拟资产
      const first = (req.targets[0] || '192.168.1.0').trim()
      const baseIP = /^\d+\.\d+\.\d+\.\d+$/.test(first)
        ? first.replace(/\.\d+$/, '')
        : first.replace(/^https?:\/\//, '').split('/')[0]
      const now = new Date().toISOString()
      const mk = (suffix: number, port: number, scheme: string, status: number, title: string, server: string, fp: string[]): Asset => ({
        id: suffix, host: `${baseIP}.${suffix}`, port, scheme, status, title, server, fingerprint: fp,
        taskId, firstSeen: now, lastSeen: now,
        group: '', owner: '', importance: '', note: '', riskLevel: '', riskTags: [], aiScore: -1
      })
      const fake: Asset[] = [
        mk(1, 80, 'http', 200, '路由器管理登录', 'nginx', ['Nginx', 'Login-Form']),
        mk(10, 8080, 'http', 200, 'Jenkins', 'Jetty', ['Jetty', 'Jenkins']),
        mk(20, 443, 'https', 200, '内部 OA 系统', 'Apache', ['Apache', 'Vue', 'Login-Form']),
        mk(30, 9090, 'http', 302, '登录页', 'Tomcat', ['Tomcat', 'Login-Form']),
        mk(40, 8443, 'https', 200, 'MinIO Console', '', ['MinIO'])
      ]
      mockEmitter.emit({ taskId, stage: 'web-probe', done: 0, total: 40, found: 0, current: req.targets.join(', ') })
      for (let i = 1; i <= 40; i++) {
        await new Promise(r => setTimeout(r, 80))
        mockEmitter.emit({ taskId, stage: 'web-probe', done: i, total: 40, found: Math.min(fake.length, Math.ceil(i / 8)), current: `${baseIP}.${Math.min(254, 100 + i)}` })
      }
      mockEmitter.emit({ taskId, stage: 'finished', done: 40, total: 40, found: fake.length, current: '' })
      mockAssets = fake
    }, 300)
    return taskId
  },
  async StopScan(): Promise<void> {},
  async GetAssets(limit: number): Promise<Asset[]> {
    return mockAssets.slice(0, limit)
  },
  async QueryAssets(q: AssetQuery): Promise<AssetPage> {
    const list = filterMockAssets(q)
    const pageSize = Math.min(200, Math.max(1, q.pageSize || 50))
    const page = Math.max(1, q.page || 1)
    const start = (page - 1) * pageSize
    const items = list.slice(start, start + pageSize).map(a => ({ ...a }))
    // 演示模式同样给当前页资产附上风险等级，保持与真机一致
    const rank: Record<string, number> = { high: 3, medium: 2, low: 1 }
    const levelByKey = new Map<string, string>()
    for (const f of mockRiskFindings()) {
      const key = `${f.host}:${f.port}`
      if (!levelByKey.has(key) || rank[f.level] > rank[levelByKey.get(key) || '']) levelByKey.set(key, f.level)
    }
    for (const a of items) a.riskLevel = (levelByKey.get(`${a.host}:${a.port}`) || '') as Asset['riskLevel']
    return { items, total: list.length, page, pageSize }
  },
  async GetChanges(limit: number): Promise<AssetChange[]> {
    return mockChanges.slice(0, limit)
  },
  async GetTasks(): Promise<TaskMeta[]> {
    return mockTasks
  },
  async ExportAssetsByQuery(format: string, q: AssetQuery): Promise<string> {
    const assets = filterMockAssets(q)
    const isCSV = format.toLowerCase() === 'csv'
    const content = isCSV ? buildCSV(assets) : buildHTML(assets)
    const ext = isCSV ? 'csv' : 'html'
    const filename = `muster-assets-${Date.now()}.${ext}`
    const blob = new Blob([content], { type: isCSV ? 'text/csv;charset=utf-8' : 'text/html;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const a = document.createElement('a')
    a.href = url
    a.download = filename
    document.body.appendChild(a)
    a.click()
    a.remove()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
    return filename
  },
  async ImportTargets(): Promise<ImportResult> {
    // 浏览器演示模式用隐藏的 <input type=file> 读取，见 App.vue onMockFile
    return { file: '', targets: [], total: 0, skipped: [] }
  },
  async GetSettings(): Promise<Settings> {
    return {
      whitelist: '', allowPublic: false, maxRate: 200, theme: 'light',
      defaultMode: 'fast', defaultConcurrency: 50, defaultPorts: '',
      fastPorts: { disabled: [], extra: [] }, deepPorts: { disabled: [], extra: [] },
      closeToTray: true, notifyOnFinish: true, autoStart: false,
      notifyOnChanges: true, scheduleEnabled: false, scheduleIntervalH: 24, scheduleMode: 'fast',
      ai: {
        enableLLM: true, protocol: 'openai', endpoint: 'http://127.0.0.1:11434/v1', model: 'qwen2.5:7b',
        apiKey: '', contextWindow: 32768, maxTokens: 2048, temperature: 0.1, timeoutS: 30
      }
    }
  },
  async GetBuiltinPorts(): Promise<BuiltinPorts> {
    return {
      fast: [
        { port: 80, name: 'HTTP 网页服务' }, { port: 443, name: 'HTTPS 网页服务' },
        { port: 8080, name: 'HTTP 备用端口' }, { port: 8443, name: 'HTTPS 备用端口' },
        { port: 8000, name: 'HTTP 备用端口' }, { port: 8888, name: 'HTTP 备用端口' },
        { port: 9090, name: '应用服务' }, { port: 7001, name: 'WebLogic 应用服务' },
        { port: 9080, name: 'WebSphere 服务' }
      ],
      deep: [
        { port: 22, name: 'SSH 远程登录' }, { port: 80, name: 'HTTP 网页服务' },
        { port: 443, name: 'HTTPS 网页服务' }, { port: 3306, name: 'MySQL 数据库' },
        { port: 6379, name: 'Redis 缓存服务' }, { port: 8080, name: 'HTTP 备用端口' },
        { port: 9092, name: 'Kafka 消息服务' }, { port: 27017, name: 'MongoDB 数据库' }
      ]
    }
  },
  async SaveSettings(s: Settings): Promise<void> {},
  async SetTheme(theme: Theme): Promise<void> {},
  async GetDataInfo(): Promise<DataInfo> {
    return { path: '(浏览器演示模式无本地数据库)', sizeBytes: 0 }
  },
  async OpenDataDir(): Promise<void> {},
  async BackupDatabase(): Promise<string> { return '' },
  async CleanupData(opts: CleanupOptions): Promise<CleanupResult> {
    return { tasks: 0, changes: 0, offlineAssets: 0 }
  },
  async UpdateAssetMeta(host: string, port: number, scheme: string, meta: AssetMeta): Promise<void> {
    const a = mockAssets.find(x => x.host === host && x.port === port && x.scheme === scheme)
    if (a) Object.assign(a, meta)
  },
  async GetDashboardStats(): Promise<DashboardStats> {
    const list = mockAssets
    const hosts = new Set(list.map(a => a.host))
    const ports = new Set(list.map(a => a.port))
    const countBy = (vals: string[]) => {
      const m = new Map<string, number>()
      vals.forEach(v => m.set(v, (m.get(v) || 0) + 1))
      return [...m.entries()].map(([name, count]) => ({ name, count })).sort((a, b) => b.count - a.count)
    }
    const risks = mockRiskFindings()
    return {
      totalAssets: list.length, totalHosts: hosts.size, totalPorts: ports.size,
      schemeDist: countBy(list.map(a => a.scheme || 'other')),
      topPorts: countBy(list.map(a => String(a.port))).slice(0, 10),
      topServers: countBy(list.filter(a => a.server).map(a => a.server)).slice(0, 10),
      topGroups: countBy(list.map(a => a.group || '未分组')).slice(0, 10),
      riskDist: [
        { name: '高危', count: risks.filter(r => r.level === 'high').length },
        { name: '中危', count: risks.filter(r => r.level === 'medium').length },
        { name: '低危', count: risks.filter(r => r.level === 'low').length },
      ],
      importanceDist: countBy(list.map(a => a.importance || '未标注')),
      changeTrend: mockTrend(14), taskTrend: mockTrend(14),
      recentChanges: mockChanges.length,
    }
  },
  async GetRiskFindings(): Promise<RiskFinding[]> { return mockRiskFindings() },
  async GetRiskSummary(): Promise<RiskSummary> {
    const r = mockRiskFindings()
    return { high: r.filter(x => x.level === 'high').length, medium: r.filter(x => x.level === 'medium').length, low: r.filter(x => x.level === 'low').length, total: r.length }
  },
  async GetScheduleStatus(): Promise<ScheduleStatus> {
    return { enabled: false, intervalH: 24, mode: 'fast', nextRun: '', lastError: '' }
  },
  async AnalyzeAsset(host: string, port: number, scheme: string): Promise<AgentReport> {
    const a = mockAssets.find(x => x.host === host && x.port === port && x.scheme === scheme)
    return {
      target: `${host}:${port}`,
      summary: a ? `（演示模式）识别为 ${a.server || a.title || '未知服务'}，建议核实暴露范围` : '（演示模式）未找到该资产',
      level: a?.port === 8080 || a?.port === 9090 ? 'medium' : 'info',
      recommendation: '演示模式不发起真实补探；启用本地 Ollama 后可在桌面端执行多轮自主研判。',
      evidence: a ? [`标题：${a.title || '—'}`, `指纹：${(a.fingerprint || []).join(', ') || '—'}`] : [],
      rounds: 1, model: 'demo', generatedAt: new Date().toISOString()
    }
  },
  async GetLearnedRules(): Promise<LearnedRule[]> {
    return []
  },
  async DeleteLearnedRule(_id: number): Promise<void> {},
  async TestAIConnection(cfg: AISettings): Promise<string> {
    if (!cfg?.endpoint || !cfg?.model) throw new Error('请先填写服务地址与模型名')
    return `连接成功 · ${cfg.protocol || 'openai'} · ${cfg.model}（演示模式）`
  },
  async GetAssetRiskScores(limit: number): Promise<AssetRiskScore[]> {
    const high = new Set([3306, 5432, 6379, 27017, 2375, 9200, 11211])
    const mid = new Set([8080, 8443, 9000, 9090, 8161, 15672])
    return mockAssets.slice(0, limit).map(a => {
      const score = high.has(a.port) ? 86 : mid.has(a.port) ? 52 : 18
      const level: AssetRiskScore['level'] = score >= 80 ? 'critical' : score >= 60 ? 'high' : score >= 35 ? 'medium' : score >= 15 ? 'low' : 'none'
      return {
        host: a.host, port: a.port, scheme: a.scheme, score,
        level,
        reason: `（演示模式）规则基线评分 · ${a.server || a.title || '普通服务'}`,
        advice: '结合业务确认暴露范围，必要时限制来源 IP',
        evidence: `${a.host}:${a.port} · ${a.server || a.title || ''}`,
        ruleLevel: high.has(a.port) ? 'high' : mid.has(a.port) ? 'medium' : '',
        model: 'rule', scoredAt: new Date().toISOString()
      }
    }).sort((x, y) => y.score - x.score)
  },
  async RescoreAssets(): Promise<number> { return mockAssets.length }
}

// mock 演示数据：浏览器模式下也能看到变更记录与任务历史视图
const mockChanges: AssetChange[] = (() => {
  const t = new Date().toISOString()
  return [
    { id: 1, taskId: 't-demo', changeType: 'added', host: '192.168.1.10', port: 8080, scheme: 'http', detail: '新发现资产', detectedAt: t },
    { id: 2, taskId: 't-demo', changeType: 'changed', host: '192.168.1.1', port: 80, scheme: 'http', detail: '标题「旧后台」→「OA 系统」；指纹 [Nginx] → [Nginx, Vue]', detectedAt: t },
    { id: 3, taskId: 't-demo', changeType: 'removed', host: '192.168.1.20', port: 443, scheme: 'https', detail: '资产在扫描范围内消失', detectedAt: t }
  ]
})()
const mockTasks: TaskMeta[] = [{
  taskId: 't-demo', mode: 'deep', fullRange: false, portCount: 100, hostsAlive: 12,
  portsOpen: 34, assetsFound: 9,
  startedAt: new Date(Date.now() - 300000).toISOString(), finishedAt: new Date().toISOString()
}]

// 演示模式的筛选/排序（与后端 store.QueryAssets 口径一致），供分页与导出共用
function filterMockAssets(q: AssetQuery): Asset[] {
  let list = mockAssets.slice()
  if (q.taskId) list = list.filter(a => a.taskId === q.taskId)
  const kw = (q.keyword || '').trim().toLowerCase()
  if (kw) {
    list = list.filter(a => [a.host, a.port, a.scheme, a.title, a.server, a.taskId, ...(a.fingerprint || [])]
      .map(v => String(v ?? '').toLowerCase()).some(v => v.includes(kw)))
  }
  if (q.protocol && q.protocol !== 'all') list = list.filter(a => a.scheme === q.protocol)
  if (q.status === 'ok') list = list.filter(a => a.scheme === 'tcp' || a.status < 400)
  else if (q.status === 'warn') list = list.filter(a => a.scheme !== 'tcp' && a.status >= 400)
  if (q.sort === 'host') list.sort((a, b) => a.host.localeCompare(b.host, undefined, { numeric: true }) || a.port - b.port)
  else if (q.sort === 'port') list.sort((a, b) => a.port - b.port || a.host.localeCompare(b.host))
  else list.sort((a, b) => (b.lastSeen || '').localeCompare(a.lastSeen || ''))
  return list
}

// 演示风险数据：基于 mockAssets 里几台主机做简单规则演示（与真机 ai 规则口径一致）
function mockRiskFindings(): RiskFinding[] {
  const out: RiskFinding[] = []
  for (const a of mockAssets) {
    if (a.port === 3306) out.push({ id: a.id, host: a.host, port: a.port, scheme: a.scheme, level: 'high', title: 'MySQL 数据库暴露', detail: '确认是否必须对外，限制来源 IP 并启用强密码', evidence: `端口 ${a.port}`, tags: ['MySQL', '敏感服务'] })
    else if (a.port === 6379) out.push({ id: a.id, host: a.host, port: a.port, scheme: a.scheme, level: 'high', title: 'Redis 缓存暴露', detail: 'Redis 默认无认证，务必限制来源并开启鉴权', evidence: `端口 ${a.port}`, tags: ['Redis'] })
    else if (a.port === 8080 || a.port === 9090) out.push({ id: a.id, host: a.host, port: a.port, scheme: a.scheme, level: 'medium', title: '管理后台暴露', detail: '建议限制来源或置于内网', evidence: `端口 ${a.port}`, tags: ['管理后台'] })
  }
  return out
}

// 演示趋势数据：近 days 天，随机但稳定的小数值
function mockTrend(days: number): { day: string; count: number }[] {
  const out: { day: string; count: number }[] = []
  const today = new Date()
  for (let i = days - 1; i >= 0; i--) {
    const d = new Date(today.getTime() - i * 86400000)
    out.push({ day: d.toISOString().slice(0, 10), count: (i * 7 + 3) % 9 })
  }
  return out
}

let mockAssets: Asset[] = []
const mockEmitter = {
  subs: new Set<(p: Progress) => void>(),
  emit(p: Progress) { this.subs.forEach(f => f(p)) },
  subscribe(f: (p: Progress) => void) {
    this.subs.add(f)
    return () => this.subs.delete(f)
  }
}

// 每个方法调用时优先走真绑定，绑定未就位才降级 mock
// 数组返回值统一兜底为 []：Go 的 nil slice 会被序列化成 null，
// 一旦漏到组件里 .length/.filter 就会抛错导致整页白屏。
const asList = <T,>(p: Promise<T[]> | T[]): Promise<T[]> =>
  Promise.resolve(p).then(v => Array.isArray(v) ? v : [])

export const api: GoApp = {
  StartScan(req) {
    const a = nativeApp()
    return a ? a.StartScan(req) : mockApp.StartScan(req)
  },
  StopScan() {
    const a = nativeApp()
    return a ? a.StopScan() : mockApp.StopScan()
  },
  GetAssets(limit) {
    const a = nativeApp()
    return asList(a ? a.GetAssets(limit) : mockApp.GetAssets(limit))
  },
  QueryAssets(q) {
    const a = nativeApp()
    // Go 端空结果可能返回 nil slice，这里统一兜底成空数组
    return Promise.resolve(a ? a.QueryAssets(q) : mockApp.QueryAssets(q)).then((r): AssetPage => ({
      items: Array.isArray(r?.items) ? r.items : [],
      total: r?.total ?? 0,
      page: r?.page ?? q.page ?? 1,
      pageSize: r?.pageSize ?? q.pageSize ?? 50
    }))
  },
  GetChanges(limit) {
    const a = nativeApp()
    return asList(a ? a.GetChanges(limit) : mockApp.GetChanges(limit))
  },
  GetTasks() {
    const a = nativeApp()
    return asList(a ? a.GetTasks() : mockApp.GetTasks())
  },
  ExportAssetsByQuery(format, q) {
    const a = nativeApp()
    return a ? a.ExportAssetsByQuery(format, q) : mockApp.ExportAssetsByQuery(format, q)
  },
  ImportTargets() {
    const a = nativeApp()
    return a ? a.ImportTargets() : mockApp.ImportTargets()
  },
  GetBuiltinPorts() {
    const a = nativeApp()
    return a ? a.GetBuiltinPorts() : mockApp.GetBuiltinPorts()
  },
  GetSettings() {
    const a = nativeApp()
    return a ? a.GetSettings() : mockApp.GetSettings()
  },
  SaveSettings(s) {
    const a = nativeApp()
    return a ? a.SaveSettings(s) : mockApp.SaveSettings(s)
  },
  SetTheme(theme) {
    const a = nativeApp()
    return a ? a.SetTheme(theme) : mockApp.SetTheme(theme)
  },
  GetDataInfo() {
    const a = nativeApp()
    return a ? a.GetDataInfo() : mockApp.GetDataInfo()
  },
  OpenDataDir() {
    const a = nativeApp()
    return a ? a.OpenDataDir() : mockApp.OpenDataDir()
  },
  BackupDatabase() {
    const a = nativeApp()
    return a ? a.BackupDatabase() : mockApp.BackupDatabase()
  },
  CleanupData(opts) {
    const a = nativeApp()
    return a ? a.CleanupData(opts) : mockApp.CleanupData(opts)
  },
  UpdateAssetMeta(host, port, scheme, meta) {
    const a = nativeApp()
    return a ? a.UpdateAssetMeta(host, port, scheme, meta) : mockApp.UpdateAssetMeta(host, port, scheme, meta)
  },
  GetDashboardStats() {
    const a = nativeApp()
    return a ? a.GetDashboardStats() : mockApp.GetDashboardStats()
  },
  GetRiskFindings() {
    const a = nativeApp()
    return asList(a ? a.GetRiskFindings() : mockApp.GetRiskFindings())
  },
  GetRiskSummary() {
    const a = nativeApp()
    return a ? a.GetRiskSummary() : mockApp.GetRiskSummary()
  },
  GetScheduleStatus() {
    const a = nativeApp()
    return a ? a.GetScheduleStatus() : mockApp.GetScheduleStatus()
  },
  AnalyzeAsset(host, port, scheme) {
    const a = nativeApp()
    return a ? a.AnalyzeAsset(host, port, scheme) : mockApp.AnalyzeAsset(host, port, scheme)
  },
  GetLearnedRules() {
    const a = nativeApp()
    return asList(a ? a.GetLearnedRules() : mockApp.GetLearnedRules())
  },
  DeleteLearnedRule(id) {
    const a = nativeApp()
    return a ? a.DeleteLearnedRule(id) : mockApp.DeleteLearnedRule(id)
  },
  TestAIConnection(cfg) {
    const a = nativeApp()
    return a ? a.TestAIConnection(cfg) : mockApp.TestAIConnection(cfg)
  },
  GetAssetRiskScores(limit) {
    const a = nativeApp()
    return asList(a ? a.GetAssetRiskScores(limit) : mockApp.GetAssetRiskScores(limit))
  },
  RescoreAssets() {
    const a = nativeApp()
    return a ? a.RescoreAssets() : mockApp.RescoreAssets()
  }
}

export function onProgress(cb: (p: Progress) => void): () => void {
  // mock 发射器始终订阅（真引擎模式它不会发射，无副作用）
  const unsubMock = mockEmitter.subscribe(cb)
  // runtime 注入是异步的（34115 浏览器桥），轮询等它就位后再挂真事件
  let tries = 0
  const timer = setInterval(() => {
    if (w.runtime?.EventsOn) {
      w.runtime.EventsOn('scan:progress', cb)
      clearInterval(timer)
      return
    }
    if (++tries > 40) clearInterval(timer) // 20s 仍无 runtime = 纯 mock 场景
  }, 500)
  return () => {
    clearInterval(timer)
    unsubMock?.()
  }
}
