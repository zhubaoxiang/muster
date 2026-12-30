<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { api, isNativeNow, onProgress } from './services/api'
import type { AgentReport, Asset, AssetChange, AssetMeta, AssetQuery, AssetRiskScore, BuiltinPorts, DashboardStats, LearnedRule, PortInfo, PortSelection, Progress, RiskFinding, RiskSummary, ScheduleStatus, Settings, TaskMeta, Theme } from './types'
import InfoTip from './components/InfoTip.vue'
import logoLight from './assets/logo.png'

const defaultSettings: Settings = {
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
const settings = ref<Settings>({ ...defaultSettings })
const showSettings = ref(true)
const showSettingsModal = ref(false)
const theme = ref<Theme>('light')

// 应用主题到根节点 data-theme（CSS 变量据此切换）+ 原生标题栏
function applyTheme(t: Theme) {
  theme.value = t
  document.documentElement.setAttribute('data-theme', t)
  try { localStorage.setItem('muster-theme', t) } catch (e) {}
  api.SetTheme(t).catch(() => {})
}

// 首次加载设置后应用已保存主题
watch(() => settings.value, s => {
  if (s.theme === 'dark' || s.theme === 'light') applyTheme(s.theme)
}, { immediate: true })

const form = reactive({
  targets: '',
  ports: '',
  concurrency: 50,
  allowPublic: false,
  mode: 'fast' as 'fast' | 'deep',
  fullRange: false
})

// 设置弹框草稿：打开弹框时从已保存设置复制，点「保存设置」才落盘
const draft = reactive<Settings>({ ...defaultSettings })
const savingSettings = ref(false)
const settingsError = ref('')
const dataInfo = ref<DataInfo | null>(null)
const dataNote = ref('')
const dataBusy = ref('')
const cleanupDays = ref(30)
const cleanupOffline = ref(true)
const learnedRules = ref<LearnedRule[]>([])
const agentReport = ref<AgentReport | null>(null)
const agentBusy = ref('')
const agentError = ref('')
const aiTestBusy = ref(false)
const aiTestMsg = ref('')
const aiTestErr = ref('')

// 把设置里的扫描默认值填进表单（启动时与保存设置后调用）
function applySettingsDefaults(s: Settings) {
  form.mode = s.defaultMode === 'deep' ? 'deep' : 'fast'
  const cap = s.maxRate > 0 ? s.maxRate : 200
  form.concurrency = Math.min(Math.max(1, s.defaultConcurrency || 50), cap)
  // 端口留空：让扫描走「端口集勾选配置」派生；用户如需临时指定端口可在表单填写
  form.ports = ''
}

async function loadDataInfo() {
  try {
    dataInfo.value = await api.GetDataInfo()
  } catch (e) {
    dataInfo.value = null
  }
}

async function openSettingsModal() {
  try {
    settings.value = { ...defaultSettings, ...(await api.GetSettings()) }
  } catch (e) { /* 读取失败时用当前值 */ }
  // 老库可能没有端口集字段，补默认空结构再放进草稿
  if (!draft.fastPorts) draft.fastPorts = { disabled: [], extra: [] }
  if (!draft.deepPorts) draft.deepPorts = { disabled: [], extra: [] }
  Object.assign(draft, settings.value)
  draft.fastPorts = { disabled: [...(settings.value.fastPorts?.disabled ?? [])], extra: [...(settings.value.fastPorts?.extra ?? [])] }
  draft.deepPorts = { disabled: [...(settings.value.deepPorts?.disabled ?? [])], extra: [...(settings.value.deepPorts?.extra ?? [])] }
  draft.ai = { ...defaultSettings.ai, ...(settings.value.ai ?? {}) }
  settingsError.value = ''
  dataNote.value = ''
  aiTestMsg.value = ''
  aiTestErr.value = ''
  showSettingsModal.value = true
  portEditMode.value = 'fast'
  extraPortInput.value = ''
  extraNameInput.value = ''
  portSearch.value = ''
  loadDataInfo()
  loadBuiltinPorts()
  loadLearnedRules()
}

// 切换协议时同步服务地址的 /v1 后缀，避免用户手动改（Ollama 原生走 /api，不带 /v1）
function onAIProtocolChange() {
  const ep = String(draft.ai.endpoint || '').trim().replace(/\/+$/, '')
  if (!ep) {
    draft.ai.endpoint = draft.ai.protocol === 'ollama' ? 'http://127.0.0.1:11434' : 'http://127.0.0.1:11434/v1'
  } else if (draft.ai.protocol === 'ollama') {
    draft.ai.endpoint = ep.replace(/\/v1$/, '')
  } else {
    draft.ai.endpoint = /\/v1$/.test(ep) ? ep : ep + '/v1'
  }
  aiTestMsg.value = ''
  aiTestErr.value = ''
}

async function testAIConnection() {
  aiTestMsg.value = ''
  aiTestErr.value = ''
  aiTestBusy.value = true
  try {
    aiTestMsg.value = await api.TestAIConnection({ ...draft.ai, enableLLM: true })
  } catch (e: any) {
    aiTestErr.value = String(e?.message ?? e ?? '连接失败')
  } finally {
    aiTestBusy.value = false
  }
}

async function loadLearnedRules() {
  try {
    learnedRules.value = await api.GetLearnedRules()
  } catch (e) {
    learnedRules.value = []
  }
}

async function removeLearnedRule(id: number) {
  try {
    await api.DeleteLearnedRule(id)
    await loadLearnedRules()
  } catch (e: any) {
    settingsError.value = `删除规则失败: ${e?.message ?? e}`
  }
}

function agentKey(a: Asset): string {
  return `${a.host}:${a.port}:${a.scheme}`
}

function levelLabel(l: string): string {
  return l === 'high' ? '高危' : l === 'medium' ? '中危' : l === 'low' ? '低危' : '提示'
}

async function runAgentAnalyze(a: Asset) {
  const key = agentKey(a)
  agentBusy.value = key
  agentError.value = ''
  agentReport.value = null
  try {
    agentReport.value = await api.AnalyzeAsset(a.host, a.port, a.scheme)
  } catch (e: any) {
    agentError.value = e?.message ?? String(e)
  } finally {
    agentBusy.value = ''
  }
}

async function saveSettingsModal() {
  settingsError.value = ''
  const next: Settings = { ...draft }
  next.maxRate = Math.min(200, Math.max(1, Number(next.maxRate) || 200))
  next.defaultConcurrency = Math.min(next.maxRate, Math.max(1, Number(next.defaultConcurrency) || 50))
  next.defaultMode = next.defaultMode === 'deep' ? 'deep' : 'fast'
  next.theme = next.theme === 'dark' ? 'dark' : 'light'
  next.scheduleIntervalH = Math.min(720, Math.max(1, Number(next.scheduleIntervalH) || 24))
  next.scheduleMode = next.scheduleMode === 'deep' ? 'deep' : 'fast'
  next.ai = {
    enableLLM: true,
    protocol: ['openai', 'ollama', 'anthropic'].includes(next.ai?.protocol) ? next.ai.protocol : defaultSettings.ai.protocol,
    endpoint: String(next.ai?.endpoint || defaultSettings.ai.endpoint).trim(),
    model: String(next.ai?.model || defaultSettings.ai.model).trim(),
    apiKey: String(next.ai?.apiKey || '').trim(),
    contextWindow: Math.min(1048576, Math.max(1024, Number(next.ai?.contextWindow) || defaultSettings.ai.contextWindow)),
    maxTokens: Math.min(32768, Math.max(128, Number(next.ai?.maxTokens) || defaultSettings.ai.maxTokens)),
    temperature: Math.min(1, Math.max(0, Number.isFinite(Number(next.ai?.temperature)) ? Number(next.ai.temperature) : defaultSettings.ai.temperature)),
    timeoutS: Math.min(120, Math.max(3, Number(next.ai?.timeoutS) || 30))
  }
  if (next.ai.maxTokens >= next.ai.contextWindow) {
    next.ai.maxTokens = Math.max(128, Math.floor(next.ai.contextWindow / 2))
  }
  savingSettings.value = true
  try {
    await api.SaveSettings(next)
    settings.value = { ...next }
    applyTheme(next.theme)
    form.mode = next.defaultMode
    form.concurrency = next.defaultConcurrency
    showSettingsModal.value = false
    loadSchedule()
  } catch (e: any) {
    settingsError.value = `保存设置失败: ${e?.message ?? e}`
  } finally {
    savingSettings.value = false
  }
}

function fmtBytes(n: number): string {
  if (!n) return '0 B'
  if (n < 1024) return `${n} B`
  if (n < 1024 * 1024) return `${(n / 1024).toFixed(1)} KB`
  return `${(n / 1024 / 1024).toFixed(2)} MB`
}

async function openDataDir() {
  try {
    await api.OpenDataDir()
  } catch (e: any) {
    dataNote.value = `打开目录失败: ${e?.message ?? e}`
  }
}

async function backupDatabase() {
  dataNote.value = ''
  dataBusy.value = 'backup'
  try {
    const saved = await api.BackupDatabase()
    if (saved) dataNote.value = `已备份到：${saved}`
  } catch (e: any) {
    dataNote.value = `备份失败: ${e?.message ?? e}`
  } finally {
    dataBusy.value = ''
  }
}

async function cleanupData() {
  dataNote.value = ''
  dataBusy.value = 'cleanup'
  try {
    const r = await api.CleanupData({ olderThanDays: cleanupDays.value, removeOffline: cleanupOffline.value })
    dataNote.value = `已清理：任务 ${r.tasks} 条 · 变更 ${r.changes} 条 · 下线资产 ${r.offlineAssets} 条`
    await Promise.all([refreshAssets(), loadTasks(), loadChanges()])
  } catch (e: any) {
    dataNote.value = `清理失败: ${e?.message ?? e}`
  } finally {
    dataBusy.value = ''
  }
}

// 端口解析：支持单个端口、范围（8000-8100）、全端口关键字（all / 1-65535）
function parsePorts(text: string): { ports: number[]; fullRange: boolean } {
  const tokens = text.split(/[,\s]+/).map(t => t.trim()).filter(Boolean)
  let fullRange = false
  const ports = new Set<number>()
  for (const t of tokens) {
    if (/^(all|full|\*)$/i.test(t) || t === '1-65535') {
      fullRange = true
      continue
    }
    const m = t.match(/^(\d{1,5})-(\d{1,5})$/)
    if (m) {
      let a = Number(m[1]); let b = Number(m[2])
      if (a > b) { const tmp = a; a = b; b = tmp }
      for (let p = Math.max(1, a); p <= Math.min(65535, b); p++) ports.add(p)
      continue
    }
    const n = Number(t)
    if (n > 0 && n < 65536) ports.add(n)
  }
  return { ports: [...ports], fullRange }
}

// 流水线阶段的中文展示名
const stageNames: Record<string, string> = {
  starting: '启动中',
  resolve: '域名解析',
  'host-discovery': '主机发现',
  'port-scan': '端口扫描',
  'web-probe': 'Web 探测',
  'banner-grab': '服务识别',
  summary: '汇总',
  'store-error': '入库异常'
}

const scanning = ref(false)
const progress = ref<Progress>({ taskId: '', stage: '', done: 0, total: 0, found: 0, current: '' })
const assets = ref<Asset[]>([])
const tasks = ref<TaskMeta[]>([])
const changes = ref<AssetChange[]>([])
const activeTab = ref<'dashboard' | 'assets' | 'risks' | 'changes' | 'tasks'>('dashboard')
const dashboard = ref<DashboardStats | null>(null)
const riskFindings = ref<RiskFinding[]>([])
const riskSummary = ref<RiskSummary>({ high: 0, medium: 0, low: 0, total: 0 })
const riskScores = ref<AssetRiskScore[]>([])
const rescoreBusy = ref(false)
const rescoreNote = ref('')
const scheduleStatus = ref<ScheduleStatus | null>(null)
const riskLevelFilter = ref('all')
const selectedTaskId = ref('') // 空 = 全部任务
const searchText = ref('')
const protocolFilter = ref('all')
const statusFilter = ref('all')
const sortBy = ref('recent') // recent / host / port
const errorMsg = ref('')
const refreshing = ref(false)
const refreshNote = ref('')
const exporting = ref('')
const exportNote = ref('')
const exportMenuOpen = ref(false)
const exportWrap = ref<HTMLElement | null>(null)
const importing = ref(false)
const importNote = ref('')
const importSkipped = ref<string[]>([])
const fileInputRef = ref<HTMLInputElement | null>(null)

// 资产列表：筛选/排序/分页全部下推数据库（api.QueryAssets → store.QueryAssets），
// 前端只持有当前页数据；资产量大时不会全量传输/渲染。
const assetTotal = ref(0) // 符合当前筛选条件的总条数
const assetPage = ref(1)
const assetPageSize = ref(50)
const assetTotalPages = computed(() => Math.max(1, Math.ceil(assetTotal.value / assetPageSize.value)))
const assetPageStart = computed(() => assetTotal.value === 0 ? 0 : (assetPage.value - 1) * assetPageSize.value + 1)
const assetPageEnd = computed(() => Math.min(assetPage.value * assetPageSize.value, assetTotal.value))
// 页码按钮：超过 7 页时只显示首尾 + 当前页附近，中间用省略号
const assetPageItems = computed<(number | string)[]>(() => {
  const total = assetTotalPages.value
  const cur = assetPage.value
  if (total <= 7) return Array.from({ length: total }, (_, i) => i + 1)
  const nums = [...new Set([1, cur - 1, cur, cur + 1, total])]
    .filter(n => n >= 1 && n <= total)
    .sort((a, b) => a - b)
  const out: (number | string)[] = []
  let prev = 0
  for (const n of nums) {
    if (prev && n - prev > 1) out.push('…')
    out.push(n)
    prev = n
  }
  return out
})

// 把当前筛选/排序/分页状态组装成后端查询参数（列表与导出共用同一套条件）
function assetQuery(): AssetQuery {
  return {
    keyword: searchText.value.trim(),
    taskId: selectedTaskId.value,
    protocol: protocolFilter.value,
    status: statusFilter.value,
    sort: sortBy.value,
    page: assetPage.value,
    pageSize: assetPageSize.value
  }
}

// 筛选条件变化：回到第 1 页并重新查询
watch([searchText, protocolFilter, statusFilter, sortBy, selectedTaskId], () => {
  if (assetPage.value !== 1) assetPage.value = 1 // 由后面的 page watch 触发加载
  else refreshAssets()
})
// 页码变化（页码按钮 / 越界回退）重新查询
watch(assetPage, () => { refreshAssets() })
// 每页条数变化：回到第 1 页（若已在第 1 页则直接重查）
watch(assetPageSize, () => {
  if (assetPage.value !== 1) assetPage.value = 1
  else refreshAssets()
})

// 单行内按逗号 / 分号 / 空白切分为多个目标（也兼容把 CSV 内容直接粘进输入框）
function splitTargetFields(line: string): string[] {
  return line.split(/[\s,;，；　、]+/).map(t => t.trim()).filter(Boolean)
}

// 取文本里的全部目标：去 # 注释、去空行、拆分同行多列
function targetTokens(text: string): string[] {
  const out: string[] = []
  for (const raw of text.split(/\r?\n/)) {
    let line = raw
    const hash = line.indexOf('#')
    if (hash >= 0) line = line.slice(0, hash)
    for (const t of splitTargetFields(line)) out.push(t)
  }
  return out
}

// IPv4 点分十进制 → 32 位整数（非法返回 null）
function ipToInt(s: string): number | null {
  const parts = s.split('.')
  if (parts.length !== 4) return null
  let n = 0
  for (const p of parts) {
    if (!/^\d{1,3}$/.test(p)) return null
    const v = Number(p)
    if (v > 255) return null
    n = n * 256 + v
  }
  return n
}

// 单个目标的主机数（口径与 Go 侧 internal/targets.HostCount 保持一致）
function hostCountOf(t: string): number {
  if (t.includes('/')) {
    const [ip, mask] = t.split('/')
    if (ipToInt(ip) != null) {
      if (/^\d{1,2}$/.test(mask)) {
        const bits = Number(mask)
        if (bits >= 0 && bits <= 32) return Math.pow(2, 32 - bits)
      }
      const m = ipToInt(mask)
      if (m != null) {
        // 子网掩码写法：数连续的 1 个数（与 Go 侧 net.IPMask.Size 行为一致）
        let ones = 0
        for (let i = 31; i >= 0; i--) {
          if (Math.floor(m / Math.pow(2, i)) % 2 === 1) ones++
          else break
        }
        return Math.pow(2, 32 - ones)
      }
    }
    return 1
  }
  const norm = t.replace(/[~～–—]/g, '-')
  if (norm.includes('-')) {
    const parts = norm.split('-')
    if (parts.length === 2) {
      const a = ipToInt(parts[0])
      if (a != null) {
        let b = ipToInt(parts[1])
        if (b == null && /^\d{1,3}$/.test(parts[1]) && Number(parts[1]) <= 255) {
          b = a - (a % 256) + Number(parts[1])
        }
        if (b != null) return b >= a ? b - a + 1 : 0
      }
    }
  }
  return 1
}

// 目标展开后的主机数只用于超限拦截（超过 65536 台单次扫不完，提前提示拆分）
const targetOverflow = computed(() => {
  let hosts = 0
  for (const t of targetTokens(form.targets)) hosts += hostCountOf(t)
  return hosts > 65536
})

// 内置端口清单：从后端接口加载，作为展示与勾选的单一真相源
const builtinPorts = ref<BuiltinPorts>({ fast: [], deep: [] })

// 端口集勾选：当前编辑的模式、自定义端口输入与服务名、搜索关键字
const portEditMode = ref<'fast' | 'deep'>('fast')
const extraPortInput = ref('')
const extraNameInput = ref('')
const portSearch = ref('')

function currentPortSel(): PortSelection {
  return portEditMode.value === 'deep' ? draft.deepPorts : draft.fastPorts
}

// 当前模式的内置端口清单
const currentBuiltin = computed(() => (portEditMode.value === 'deep' ? builtinPorts.value.deep : builtinPorts.value.fast))
// 按端口号或服务名（中文/英文，不区分大小写）过滤内置端口
const filteredBuiltin = computed(() => {
  const q = portSearch.value.trim().toLowerCase()
  if (!q) return currentBuiltin.value
  return currentBuiltin.value.filter(p => String(p.port).includes(q) || p.name.toLowerCase().includes(q))
})

// 自定义端口的展示名：优先用户填写的服务名，其次内置映射，最后「自定义端口」
function extraNameOf(e: PortInfo): string {
  if (e.name && e.name.trim()) return e.name.trim()
  const all = [...builtinPorts.value.fast, ...builtinPorts.value.deep]
  return all.find(x => x.port === e.port)?.name || '自定义端口'
}

// 当前模式的自定义端口（按搜索词过滤）
const filteredExtra = computed(() => {
  const q = portSearch.value.trim().toLowerCase()
  const list = currentPortSel().extra
  if (!q) return list
  return list.filter(e => String(e.port).includes(q) || extraNameOf(e).toLowerCase().includes(q))
})

function portEnabled(p: number): boolean {
  return !currentPortSel().disabled.includes(p)
}

function togglePort(p: number) {
  const sel = currentPortSel()
  const i = sel.disabled.indexOf(p)
  if (i >= 0) sel.disabled.splice(i, 1)
  else sel.disabled.push(p)
  // 若该端口在 Extra 里，禁用时同步移除，避免语义冲突
  if (i < 0) {
    const j = sel.extra.findIndex(e => e.port === p)
    if (j >= 0) sel.extra.splice(j, 1)
  }
}

function addExtraPorts() {
  const sel = currentPortSel()
  const parts = extraPortInput.value.split(/[,，\s]+/).filter(Boolean)
  const name = extraNameInput.value.trim()
  for (const s of parts) {
    const n = Number(s)
    if (!Number.isInteger(n) || n < 1 || n > 65535) continue
    const existing = sel.extra.find(e => e.port === n)
    if (existing) {
      if (name) existing.name = name
    } else {
      sel.extra.push({ port: n, name })
    }
    const d = sel.disabled.indexOf(n)
    if (d >= 0) sel.disabled.splice(d, 1)
  }
  extraPortInput.value = ''
  extraNameInput.value = ''
}

function removeExtra(p: number) {
  const sel = currentPortSel()
  const i = sel.extra.findIndex(e => e.port === p)
  if (i >= 0) sel.extra.splice(i, 1)
}

function resetPortSel() {
  const sel = currentPortSel()
  sel.disabled = []
  sel.extra = []
}

async function loadBuiltinPorts() {
  try {
    builtinPorts.value = await api.GetBuiltinPorts()
  } catch (e) {
    builtinPorts.value = { fast: [], deep: [] }
  }
}

const changeLabel: Record<string, string> = { added: '新增', changed: '变更', removed: '下线' }

// 各标签页的说明文字（放在标签栏右侧的问号提示里）
const tabTip = computed(() => {
  if (activeTab.value === 'dashboard') {
    return '聚合展示资产总量、协议/端口/服务分布、业务分组与近 14 天变更趋势，数据来自本机历史探测。'
  }
  if (activeTab.value === 'risks') {
    return '基于端口与指纹的本地规则识别：数据库/缓存暴露、管理后台、默认口令候选等。仅为配置核查提示，不等于漏洞验证。'
  }
  if (activeTab.value === 'changes') {
    return '每次探测自动对比上一轮快照，只记录新增、内容变化与下线的资产；被取消的探测不产生记录。'
  }
  if (activeTab.value === 'tasks') {
    return '点击任意任务可回到资产列表并筛选该任务的结果。'
  }
  return ''
})

let unsub: (() => void) | null = null

// 绑定注入是异步的（34115 浏览器桥），轮询检测，就位后重载设置与资产
const isNative = ref(isNativeNow())

onMounted(async () => {
  document.addEventListener('click', onDocClick)
  window.addEventListener('keydown', onKeyDown)
  const poll = setInterval(() => {
    if (isNativeNow() === isNative.value) return
    isNative.value = isNativeNow()
    clearInterval(poll)
    api.GetSettings().then(s => {
      settings.value = { ...defaultSettings, ...s }
      form.targets = s.whitelist
      form.allowPublic = s.allowPublic
      applySettingsDefaults(settings.value)
    }).catch(() => {})
    refreshAssets()
    loadTasks()
    loadChanges()
    loadDashboard()
    loadRisks()
    loadSchedule()
  }, 500)
  setTimeout(() => clearInterval(poll), 20000)

  try {
    settings.value = { ...defaultSettings, ...(await api.GetSettings()) }
    form.targets = settings.value.whitelist
    form.allowPublic = settings.value.allowPublic
    applySettingsDefaults(settings.value)
  } catch (e) {
    errorMsg.value = `加载设置失败: ${e}`
  }
  loadBuiltinPorts()
  unsub = onProgress((p: Progress) => {
    progress.value = p
    if (p.stage === 'failed' || p.stage === 'crashed') {
      errorMsg.value = p.error || '任务异常终止'
      scanning.value = false
    }
    if (p.stage === 'finished' || p.stage === 'summary') {
      scanning.value = false
      selectedTaskId.value = '' // 扫描完成后回到「全部任务」，确保新资产可见
      refreshAssets()
      loadTasks()
      loadChanges()
      loadDashboard()
      loadRisks()
    }
  })
  refreshAssets()
  loadTasks()
  loadChanges()
  loadDashboard()
  loadRisks()
  loadSchedule()
})

onUnmounted(() => {
  unsub?.()
  document.removeEventListener('click', onDocClick)
  window.removeEventListener('keydown', onKeyDown)
})

async function saveSettings() {
  // 白名单按「一行一个目标」规范化保存（去注释、拆同行多列），与引擎解析口径一致
  settings.value.whitelist = targetTokens(form.targets).join('\n')
  settings.value.allowPublic = form.allowPublic
  await api.SaveSettings(settings.value)
  errorMsg.value = ''
}

// 把导入/粘贴的目标并入输入框：跳过已有重复项，保留原有内容
function mergeTargets(add: string[]): number {
  const seen = new Set(targetTokens(form.targets))
  const fresh: string[] = []
  for (const t of add) {
    if (!t || seen.has(t)) continue
    seen.add(t)
    fresh.push(t)
  }
  if (!fresh.length) return 0
  const base = form.targets.replace(/\s+$/, '')
  form.targets = base ? base + '\n' + fresh.join('\n') : fresh.join('\n')
  return fresh.length
}

// 导入目标范围：真机弹原生打开对话框（txt / csv 由 Go 侧解析校验），
// 浏览器演示模式退化为读取本地文件（简易解析）
async function importTargets() {
  errorMsg.value = ''
  importNote.value = ''
  importSkipped.value = []
  if (!isNative.value) {
    fileInputRef.value?.click()
    return
  }
  importing.value = true
  try {
    const res = await api.ImportTargets()
    if (!res || !res.file) return // 用户取消
    const list = Array.isArray(res.targets) ? res.targets : []
    const added = mergeTargets(list)
    const dup = list.length - added
    let note = `已从 ${res.file} 导入 ${list.length} 条目标`
    if (dup > 0) note += `（${dup} 条重复已忽略）`
    if (res.skipped?.length) {
      importSkipped.value = res.skipped
      note += `，${res.skipped.length} 处无法识别已跳过`
    }
    importNote.value = note
  } catch (e: any) {
    errorMsg.value = `导入失败: ${e?.message ?? e}`
  } finally {
    importing.value = false
  }
}

// 浏览器演示模式：<input type=file> 读到文本后做简易目标过滤再并入
async function onMockFile(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  try {
    const text = await file.text()
    const isTargetLike = (t: string) =>
      /^[0-9a-fA-F:.]+(\/\d{1,2}|\/[0-9.]+)?$/.test(t) ||
      /^[0-9.]+-[0-9.]+$/.test(t) ||
      /^[a-zA-Z0-9_-]+(\.[a-zA-Z0-9_-]+)+$/.test(t)
    const valid = targetTokens(text).filter(isTargetLike)
    const added = mergeTargets(valid)
    importNote.value = `已从 ${file.name} 读取 ${valid.length} 条目标` +
      (added < valid.length ? `（${valid.length - added} 条重复已忽略）` : '') +
      '（演示模式简易解析，真机由引擎校验）'
  } catch (err: any) {
    errorMsg.value = `读取文件失败: ${err?.message ?? err}`
  }
}

async function startScan() {
  errorMsg.value = ''
  const targets = targetTokens(form.targets)
  if (targets.length === 0) {
    errorMsg.value = '请填写至少一个目标（支持单 IP / 网段 / IP 范围 / 域名）'
    return
  }
  const parsed = parsePorts(form.ports)
  // 全端口可由勾选框或端口框关键字（all / 1-65535）任一触发
  const fullRange = form.fullRange || parsed.fullRange
  if (fullRange && form.mode !== 'deep') {
    errorMsg.value = '全端口扫描只在「深度」模式下支持（快速模式仅直探 Web 端口）'
    return
  }
  scanning.value = true
  progress.value = { taskId: '', stage: 'starting', done: 0, total: 0, found: 0, current: '' }
  try {
    await saveSettings()
    await api.StartScan({
      targets,
      ports: parsed.ports,
      concurrency: Math.min(form.concurrency, settings.value.maxRate || 200),
      allowPublic: form.allowPublic,
      mode: form.mode,
      fullRange
    })
  } catch (e: any) {
    errorMsg.value = String(e?.message ?? e)
    scanning.value = false
  }
}

async function stopScan() {
  try {
    await api.StopScan()
  } finally {
    scanning.value = false
  }
}

// 按当前筛选条件拉取当前页资产（服务端分页；风险等级已由后端随当前页返回）
async function refreshAssets() {
  refreshing.value = true
  try {
    const res = await api.QueryAssets(assetQuery())
    assets.value = res.items
    assetTotal.value = res.total
    if (res.page > assetTotalPages.value) {
      // 数据收缩导致当前页越界：回退到最后一页（由 assetPage watch 触发重新加载）
      assetPage.value = assetTotalPages.value
      return
    }
    refreshNote.value = `已加载 ${res.total} 条（${new Date().toLocaleTimeString()}）`
    errorMsg.value = ''
  } catch (e: any) {
    refreshNote.value = ''
    errorMsg.value = `加载资产失败: ${e?.message ?? e}`
  } finally {
    refreshing.value = false
  }
}

async function loadTasks() {
  try {
    tasks.value = await api.GetTasks()
  } catch (e) { /* 任务历史不可用时不影响主流程 */ }
}

async function loadChanges() {
  try {
    changes.value = await api.GetChanges(200)
  } catch (e) { /* 变更记录不可用时不影响主流程 */ }
}

async function loadDashboard() {
  try {
    dashboard.value = await api.GetDashboardStats()
  } catch (e) { /* 大盘数据不可用时不影响主流程 */ }
}

async function loadRisks() {
  try {
    riskFindings.value = await api.GetRiskFindings()
    riskSummary.value = await api.GetRiskSummary()
    riskScores.value = await api.GetAssetRiskScores(10)
  } catch (e) { /* 风险数据不可用时不影响主流程 */ }
}

async function rescoreAssets() {
  rescoreBusy.value = true
  rescoreNote.value = ''
  try {
    const n = await api.RescoreAssets()
    rescoreNote.value = `已重新评分 ${n} 条资产`
    await loadRisks()
    refreshAssets()
  } catch (e: any) {
    rescoreNote.value = `评分失败: ${e?.message ?? e}`
  } finally {
    rescoreBusy.value = false
  }
}

function scoreLevel(score: number): string {
  if (score >= 80) return 'critical'
  if (score >= 60) return 'high'
  if (score >= 35) return 'medium'
  if (score >= 15) return 'low'
  return 'none'
}

function scoreLevelCN(level: string): string {
  return { critical: '极高', high: '高危', medium: '中危', low: '低危', none: '安全' }[level] || '—'
}

function jumpToScoreAsset(s: AssetRiskScore) {
  searchText.value = `${s.host}:${s.port}`
  protocolFilter.value = 'all'
  statusFilter.value = 'all'
  selectedTaskId.value = ''
  switchTab('assets')
}

async function loadSchedule() {
  try {
    scheduleStatus.value = await api.GetScheduleStatus()
  } catch (e) { /* 定时状态不可用时不影响主流程 */ }
}

// 保存资产人工标注（失焦即存）
async function saveAssetMeta(a: Asset) {
  const meta: AssetMeta = { group: a.group || '', owner: a.owner || '', importance: a.importance || '', note: a.note || '' }
  try {
    await api.UpdateAssetMeta(a.host, a.port, a.scheme, meta)
  } catch (e: any) {
    errorMsg.value = `保存标注失败: ${e?.message ?? e}`
  }
}

function resetFilters() {
  searchText.value = ''
  protocolFilter.value = 'all'
  statusFilter.value = 'all'
  sortBy.value = 'recent'
  selectedTaskId.value = ''
}

function selectTask(id: string) {
  selectedTaskId.value = id
  activeTab.value = 'assets'
}

function switchTab(tab: 'dashboard' | 'assets' | 'risks' | 'changes' | 'tasks') {
  activeTab.value = tab
  if (tab === 'dashboard') loadDashboard()
  if (tab === 'risks') loadRisks()
  if (tab === 'changes') loadChanges()
  if (tab === 'tasks') loadTasks()
}


function fmtTime(s: string): string {
  return s ? s.slice(0, 19).replace('T', ' ') : '—'
}

// ---- 大盘图表辅助（纯 SVG/CSS，零依赖）----
// 协调色板：深浅主题下都清晰，按序取色
const CHART_COLORS = ['#3b82f6', '#06b6d4', '#8b5cf6', '#10b981', '#f59e0b', '#ec4899', '#6366f1', '#14b8a6', '#f97316', '#84cc16']
const RISK_COLORS: Record<string, string> = { '高危': '#ef4444', '中危': '#f59e0b', '低危': '#3b82f6' }

function barWidth(count: number, list: { count: number }[]): string {
  const max = Math.max(1, ...list.map(x => x.count))
  return Math.max(4, Math.round(count / max * 100)) + '%'
}

function sparkHeight(count: number, list: { count: number }[]): string {
  const max = Math.max(1, ...list.map(x => x.count))
  return Math.max(6, Math.round(count / max * 100)) + '%'
}

// 折线图：把每日变更数映射为 SVG 坐标 + 平滑曲线 + 面积路径
interface LinePoint { x: number; y: number; count: number; day: string }
interface LineChart { pts: LinePoint[]; line: string; area: string; w: number; h: number }
function buildLine(list: { day: string; count: number }[], w = 320, h = 112): LineChart | null {
  if (!list.length) return null
  const max = Math.max(1, ...list.map(x => x.count))
  const padL = 8, padR = 8, padT = 14, padB = 8
  const innerW = w - padL - padR, innerH = h - padT - padB
  const pts: LinePoint[] = list.map((d, i) => ({
    x: padL + (list.length === 1 ? innerW / 2 : i / (list.length - 1) * innerW),
    y: padT + innerH - (d.count / max) * innerH,
    count: d.count, day: d.day
  }))
  // 三次贝塞尔平滑：控制点取相邻点横向中点，纵向沿用端点（单调、不过冲）
  let line = `M ${pts[0].x.toFixed(1)} ${pts[0].y.toFixed(1)}`
  for (let i = 1; i < pts.length; i++) {
    const prev = pts[i - 1], cur = pts[i], mx = (prev.x + cur.x) / 2
    line += ` C ${mx.toFixed(1)} ${prev.y.toFixed(1)}, ${mx.toFixed(1)} ${cur.y.toFixed(1)}, ${cur.x.toFixed(1)} ${cur.y.toFixed(1)}`
  }
  const area = `${line} L ${pts[pts.length - 1].x.toFixed(1)} ${h} L ${pts[0].x.toFixed(1)} ${h} Z`
  return { pts, line, area, w, h }
}
const trendLine = computed(() => buildLine(dashboard.value?.changeTrend || []))

// 风险指数：高危/中危/低危按 100/50/15 加权平均，0-100
const riskIndex = computed(() => {
  const r = dashboard.value?.riskDist || []
  const total = r.reduce((s, x) => s + x.count, 0)
  if (!total) return 0
  const get = (n: string) => r.find(x => x.name === n)?.count || 0
  return Math.min(100, Math.round((get('高危') * 100 + get('中危') * 50 + get('低危') * 15) / total))
})
// 半圆弧长 π*r（r=38）≈119.4，用于仪表盘进度
const gaugeDash = computed(() => (riskIndex.value / 100 * 119.4).toFixed(1))
const gaugeColor = computed(() => riskIndex.value >= 60 ? '#ef4444' : riskIndex.value >= 30 ? '#f59e0b' : '#10b981')
const gaugeLabel = computed(() => riskIndex.value >= 60 ? '高风险' : riskIndex.value >= 30 ? '需关注' : riskIndex.value > 0 ? '较低' : '安全')

const filteredRisks = computed(() => {
  if (riskLevelFilter.value === 'all') return riskFindings.value
  return riskFindings.value.filter(f => f.level === riskLevelFilter.value)
})

function duration(t: TaskMeta): string {
  if (!t.startedAt || !t.finishedAt) return '进行中'
  const ms = new Date(t.finishedAt).getTime() - new Date(t.startedAt).getTime()
  if (!isFinite(ms) || ms < 0) return '—'
  const sec = Math.round(ms / 1000)
  return sec < 60 ? `${sec}s` : `${Math.floor(sec / 60)}m${sec % 60}s`
}

// 按当前筛选条件导出全部匹配资产（服务端查询、不受分页限制）；真机弹原生保存框，mock 走浏览器下载
async function exportAssets(format: 'html' | 'csv') {
  if (!assetTotal.value) return
  exporting.value = format
  exportNote.value = ''
  try {
    const saved = await api.ExportAssetsByQuery(format, assetQuery())
    exportNote.value = saved ? `已导出 ${assetTotal.value} 条：${saved}` : ''
  } catch (e: any) {
    errorMsg.value = `导出失败: ${e?.message ?? e}`
  } finally {
    exporting.value = ''
  }
}

function pickExport(format: 'html' | 'csv') {
  exportMenuOpen.value = false
  exportAssets(format)
}

// 点击下拉外部时关闭菜单
function onDocClick(e: MouseEvent) {
  if (exportWrap.value && !exportWrap.value.contains(e.target as Node)) {
    exportMenuOpen.value = false
  }
}

// Esc 关闭设置弹框与下拉菜单
function onKeyDown(e: KeyboardEvent) {
  if (e.key === 'Escape') {
    showSettingsModal.value = false
    exportMenuOpen.value = false
  }
}

function pct(): number {
  const p = progress.value
  if (!p.total) return 0
  return Math.min(100, Math.round((p.done / p.total) * 100))
}
</script>

<template>
  <div class="layout">
    <header class="topbar">
      <div class="brand">
        <img class="logo" :class="{ 'logo-tile': theme === 'dark' }" :src="logoLight" alt="Muster" />
        <h1>点兵 · AI 资产测绘</h1>
        <span class="mode-badge" :class="isNative ? 'native' : 'mock'">
          {{ isNative ? '引擎已连接' : '浏览器演示模式' }}
        </span>
      </div>
      <div class="topbar-actions">
        <button class="icon-btn" title="设置" aria-label="设置" @click="openSettingsModal">
          <svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor"
            stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <circle cx="12" cy="12" r="3" />
            <path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09a1.65 1.65 0 0 0-1-1.51 1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09a1.65 1.65 0 0 0 1.51-1 1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33h.01a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51h.01a1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82v.01a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z" />
          </svg>
        </button>
        <button class="icon-btn" :title="showSettings ? '收起目标范围' : '展开目标范围'"
          :aria-label="showSettings ? '收起目标范围' : '展开目标范围'" @click="showSettings = !showSettings">
          <svg viewBox="0 0 24 24" width="17" height="17" fill="none" stroke="currentColor"
            stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
            <polyline :points="showSettings ? '18 15 12 9 6 15' : '6 9 12 15 18 9'" />
          </svg>
        </button>
      </div>
    </header>

    <div v-if="showSettings" class="card">
      <div class="card-head">
        <h2>
          目标范围（护栏）
          <InfoTip align="left" text="每行一个目标，支持：
· 单 IP：192.168.1.10
· 网段：192.168.1.0/24 或 192.168.1.0/255.255.255.0
· IP 范围：192.168.1.10-192.168.1.20（可简写为 192.168.1.10-20）
· 域名：nas.home.lan
# 开头为注释。默认仅允许私网（10 / 172.16-31 / 192.168 / 127 / 169.254），公网探测需解锁并命中白名单，双重校验在引擎层强制执行。" />
        </h2>
        <div class="card-head-actions">
          <button class="btn ghost btn-sm" :disabled="importing" @click="importTargets"
            title="从文件导入：一行一个目标，支持单 IP、网段、IP 范围、域名">
            {{ importing ? '导入中…' : '导入' }}
          </button>
          <button class="btn ghost btn-sm" :disabled="!form.targets" @click="form.targets = ''"
            title="清空当前目标列表">清空</button>
        </div>
      </div>
      <input ref="fileInputRef" class="hidden-file" type="file" accept=".txt,.csv,text/plain,text/csv"
        @change="onMockFile" />
      <textarea v-model="form.targets" rows="4" spellcheck="false"
        placeholder="192.168.1.0/24&#10;10.0.0.5&#10;192.168.1.100-192.168.1.150&#10;nas.home.lan"></textarea>
      <div v-if="importNote" class="import-note">
        {{ importNote }}
        <ul v-if="importSkipped.length" class="skipped-list">
          <li v-for="(s, i) in importSkipped" :key="i">{{ s }}</li>
        </ul>
      </div>
      <div class="row">
        <label class="check">
          <input type="checkbox" v-model="form.allowPublic" />
          解锁公网探测
        </label>
        <InfoTip align="left" text="默认关闭：仅允许私网与白名单。勾选后仍需目标命中白名单，设置与请求双重校验在引擎层强制执行。" />
      </div>
    </div>

    <div class="card">
      <h2>探测任务</h2>
      <div class="row">
        <label class="check">
          <input type="radio" value="fast" v-model="form.mode" />
          快速（Web 端口直探）
        </label>
        <label class="check" :title="form.mode === 'deep' ? '先 TCP 探活主机，再做端口扫描，最后对开放端口做 Web 探测；非 HTTP 端口也入库（SSH/SMB/RDP 等）' : '仅在默认 Web 端口上直接探测 HTTP/HTTPS'">
          <input type="radio" value="deep" v-model="form.mode" />
          深度（主机发现 + 端口扫描）
        </label>
        <label>端口</label>
        <input v-model="form.ports"
          :placeholder="form.mode === 'deep' ? '留空用深度端口集' : '留空用快速端口集'" />
        <InfoTip :text="`端口写法：80,443,8080 / 范围 8000-8100 / all 表示全端口（仅深度模式）。\n留空时按设置里「扫描端口集」的勾选配置执行（可启用/禁用内置端口、添加自定义端口）；此处手动填写仅对本次扫描生效。`" />
        <label class="check">
          <input type="checkbox" v-model="form.fullRange" :disabled="form.mode !== 'deep'" />
          全端口
        </label>
        <InfoTip text="扫描全部 1-65535 端口，单台主机约 1-3 分钟，有防火墙时更久；仅深度模式支持。关闭的端口毫秒级返回，被防火墙丢弃的端口每次约 1-2 秒。" />
        <label>并发</label>
        <input class="num" type="number" v-model.number="form.concurrency" min="1" :max="settings.maxRate || 200" />
        <InfoTip align="right" text="并发上限由设置决定（最高 200），防止扫瘫内网" />
      </div>
      <div v-if="targetOverflow" class="hint scope">
        <span class="tag warn-tag">目标展开后超过单次上限 65536 台，请拆分目标</span>
      </div>
      <div class="row actions">
        <button class="btn primary" :disabled="scanning" @click="startScan">
          {{ scanning ? '探测中…' : '开始探测' }}
        </button>
        <button class="btn danger" :disabled="!scanning" @click="stopScan">停止</button>
        <button class="btn ghost" :disabled="refreshing" @click="refreshAssets">
          {{ refreshing ? '加载中…' : '刷新资产' }}
        </button>
        <span v-if="refreshNote" class="dim">{{ refreshNote }}</span>
      </div>
      <div v-if="progress.stage && progress.stage !== 'finished'" class="progress-block">
        <div class="bar"><div class="fill" :style="{ width: pct() + '%' }"></div></div>
        <div class="progress-text">
          {{ stageNames[progress.stage] || progress.stage }} · {{ progress.done }}/{{ progress.total }}
          · 已发现 {{ progress.found }} 条
          <span v-if="progress.current" class="dim">· {{ progress.current }}</span>
        </div>
      </div>
      <div v-if="errorMsg" class="error">{{ errorMsg }}</div>
    </div>

    <div class="card grow">
      <div class="tabs">
        <div class="tabs-left">
          <button :class="{ active: activeTab === 'dashboard' }" @click="switchTab('dashboard')">
            概览大盘
          </button>
          <button :class="{ active: activeTab === 'assets' }" @click="switchTab('assets')">
            资产列表 <span class="tab-count">{{ assets.length }}</span>
          </button>
          <button :class="{ active: activeTab === 'risks' }" @click="switchTab('risks')">
            风险视角 <span class="tab-count risk" v-if="riskSummary.total">{{ riskSummary.total }}</span>
          </button>
          <button :class="{ active: activeTab === 'changes' }" @click="switchTab('changes')">
            变更记录 <span class="tab-count">{{ changes.length }}</span>
          </button>
          <button :class="{ active: activeTab === 'tasks' }" @click="switchTab('tasks')">
            任务历史 <span class="tab-count">{{ tasks.length }}</span>
          </button>
        </div>
        <InfoTip v-if="tabTip" align="right" :text="tabTip" />
      </div>

      <!-- 概览大盘 -->
      <template v-if="activeTab === 'dashboard'">
        <div v-if="dashboard" class="dash">
          <div class="stat-cards">
            <div class="stat-card sc-blue">
              <div class="stat-icon">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="3" y="4" width="18" height="6" rx="1.5"/><rect x="3" y="14" width="18" height="6" rx="1.5"/><circle cx="7" cy="7" r="1" fill="currentColor" stroke="none"/><circle cx="7" cy="17" r="1" fill="currentColor" stroke="none"/></svg>
              </div>
              <div class="stat-body"><div class="stat-num">{{ dashboard.totalAssets }}</div><div class="stat-label">资产总数</div></div>
            </div>
            <div class="stat-card sc-teal">
              <div class="stat-icon">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><rect x="2" y="4" width="20" height="12" rx="2"/><path d="M8 20h8M12 16v4"/></svg>
              </div>
              <div class="stat-body"><div class="stat-num">{{ dashboard.totalHosts }}</div><div class="stat-label">存活主机</div></div>
            </div>
            <div class="stat-card sc-purple">
              <div class="stat-icon">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M4 7h16M4 12h16M4 17h16"/><circle cx="8" cy="7" r="2" fill="var(--card-bg)"/><circle cx="15" cy="12" r="2" fill="var(--card-bg)"/><circle cx="11" cy="17" r="2" fill="var(--card-bg)"/></svg>
              </div>
              <div class="stat-body"><div class="stat-num">{{ dashboard.totalPorts }}</div><div class="stat-label">开放端口种类</div></div>
            </div>
            <div class="stat-card" :class="dashboard.recentChanges > 0 ? 'sc-amber' : 'sc-slate'">
              <div class="stat-icon">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8"><path d="M12 3v3M12 18v3M4.2 7.2l2.1 2.1M17.7 17.7l2.1 2.1M3 12h3M18 12h3M4.2 16.8l2.1-2.1M17.7 6.3l2.1-2.1"/><circle cx="12" cy="12" r="3"/></svg>
              </div>
              <div class="stat-body"><div class="stat-num">{{ dashboard.recentChanges }}</div><div class="stat-label">近 7 天变更</div></div>
            </div>
          </div>
          <div class="dash-grid">
            <!-- 风险等级分布：半圆仪表盘 + 分级条 -->
            <div class="dash-panel">
              <div class="dash-panel-title">风险等级分布 <InfoTip align="right" text="基于端口与指纹的本地规则识别，仅作配置核查提示，非漏洞验证。" /></div>
              <div v-if="dashboard.riskDist.reduce((a,r)=>a+r.count,0) > 0" class="gauge-layout">
                <div class="gauge-box">
                  <svg viewBox="0 0 100 58" class="gauge-svg">
                    <path d="M 12 52 A 38 38 0 0 1 88 52" class="gauge-track" />
                    <path d="M 12 52 A 38 38 0 0 1 88 52" class="gauge-value" :stroke="gaugeColor" :stroke-dasharray="gaugeDash + ' 119.4'" />
                  </svg>
                  <div class="gauge-center"><b :style="{ color: gaugeColor }">{{ riskIndex }}</b><span>{{ gaugeLabel }}</span></div>
                </div>
                <div class="risk-levels">
                  <div v-for="s in dashboard.riskDist" :key="s.name" class="risk-level-row">
                    <span class="legend-dot" :style="{ background: RISK_COLORS[s.name] || '#94a3b8' }"></span>
                    <span class="legend-name">{{ s.name }}</span>
                    <div class="rl-track"><div class="rl-fill" :style="{ width: barWidth(s.count, dashboard.riskDist), background: RISK_COLORS[s.name] || '#94a3b8' }"></div></div>
                    <b class="legend-val">{{ s.count }}</b>
                  </div>
                </div>
              </div>
              <div v-else class="dash-empty"><span class="empty-glyph">◎</span>暂无风险数据</div>
            </div>
            <!-- 协议分布：柱状图 -->
            <div class="dash-panel">
              <div class="dash-panel-title">协议分布</div>
              <div v-if="dashboard.schemeDist.length" class="col-chart">
                <div v-for="(s, i) in dashboard.schemeDist" :key="s.name" class="col-chart-item" :title="`${s.name}: ${s.count}`">
                  <b class="col-chart-num">{{ s.count }}</b>
                  <div class="col-chart-bar" :style="{ height: sparkHeight(s.count, dashboard.schemeDist), background: CHART_COLORS[i % CHART_COLORS.length] }"></div>
                  <span class="col-chart-label">{{ s.name }}</span>
                </div>
              </div>
              <div v-else class="dash-empty"><span class="empty-glyph">◇</span>暂无资产</div>
            </div>
            <!-- 开放端口：榜单条 -->
            <div class="dash-panel">
              <div class="dash-panel-title">开放端口 <span class="title-sub">TOP 10</span></div>
              <div v-if="dashboard.topPorts.length" class="rank-list">
                <div v-for="(r, i) in dashboard.topPorts" :key="r.name" class="rank-row">
                  <span class="rank-no" :class="'rk-' + (i < 3 ? i + 1 : 'x')">{{ i + 1 }}</span>
                  <span class="legend-dot" :style="{ background: CHART_COLORS[(i + 2) % CHART_COLORS.length] }"></span>
                  <span class="rank-label mono">{{ r.name }}</span>
                  <div class="rank-track"><div class="rank-fill" :style="{ width: barWidth(r.count, dashboard.topPorts), background: CHART_COLORS[(i + 2) % CHART_COLORS.length] }"></div></div>
                  <span class="rank-val">{{ r.count }}</span>
                </div>
              </div>
              <div v-else class="dash-empty"><span class="empty-glyph">◇</span>暂无资产</div>
            </div>
            <!-- 服务 Top -->
            <div class="dash-panel">
              <div class="dash-panel-title">常见服务 <span class="title-sub">TOP 10</span></div>
              <div v-if="dashboard.topServers.length" class="rank-list">
                <div v-for="(r, i) in dashboard.topServers" :key="r.name" class="rank-row">
                  <span class="rank-no" :class="'rk-' + (i < 3 ? i + 1 : 'x')">{{ i + 1 }}</span>
                  <span class="legend-dot" :style="{ background: CHART_COLORS[(i + 2) % CHART_COLORS.length] }"></span>
                  <span class="rank-label">{{ r.name }}</span>
                  <div class="rank-track"><div class="rank-fill" :style="{ width: barWidth(r.count, dashboard.topServers), background: CHART_COLORS[(i + 2) % CHART_COLORS.length] }"></div></div>
                  <span class="rank-val">{{ r.count }}</span>
                </div>
              </div>
              <div v-else class="dash-empty"><span class="empty-glyph">◇</span>暂无服务数据</div>
            </div>
            <!-- 业务分组 -->
            <div class="dash-panel">
              <div class="dash-panel-title">业务分组 <InfoTip align="right" text="在资产列表里给资产标注分组后，这里会按分组聚合。" /></div>
              <div v-if="dashboard.topGroups.length" class="rank-list">
                <div v-for="(r, i) in dashboard.topGroups" :key="r.name" class="rank-row">
                  <span class="rank-no" :class="'rk-' + (i < 3 ? i + 1 : 'x')">{{ i + 1 }}</span>
                  <span class="rank-label">{{ r.name }}</span>
                  <div class="rank-track"><div class="rank-fill" :style="{ width: barWidth(r.count, dashboard.topGroups), background: CHART_COLORS[(i + 4) % CHART_COLORS.length] }"></div></div>
                  <span class="rank-val">{{ r.count }}</span>
                </div>
              </div>
              <div v-else class="dash-empty"><span class="empty-glyph">◇</span>暂无标注，去资产列表给资产分组吧</div>
            </div>
            <!-- 变更趋势：折线图 -->
            <div class="dash-panel">
              <div class="dash-panel-title">变更趋势 <span class="title-sub">近 14 天</span></div>
              <div v-if="trendLine" class="line-chart">
                <svg :viewBox="`0 0 ${trendLine.w} ${trendLine.h}`" preserveAspectRatio="none" class="line-svg">
                  <defs>
                    <linearGradient id="lineArea" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="0%" stop-color="#3b82f6" stop-opacity="0.30" />
                      <stop offset="100%" stop-color="#3b82f6" stop-opacity="0" />
                    </linearGradient>
                  </defs>
                  <line v-for="g in 4" :key="g" x1="0" :x2="trendLine.w" :y1="14 + (trendLine.h - 22) * (g - 1) / 3" :y2="14 + (trendLine.h - 22) * (g - 1) / 3" class="line-grid" />
                  <path :d="trendLine.area" fill="url(#lineArea)" />
                  <path :d="trendLine.line" class="line-path" />
                  <g v-for="(p, i) in trendLine.pts" :key="i">
                    <title>{{ p.day }}: {{ p.count }} 处变更</title>
                    <circle :cx="p.x" :cy="p.y" :r="p.count > 0 ? 2.6 : 1.8" class="line-dot" :class="{ hot: p.count > 0 }" />
                  </g>
                </svg>
                <div class="line-axis"><span>{{ dashboard.changeTrend[0]?.day?.slice(5) }}</span><span>{{ dashboard.changeTrend[Math.floor(dashboard.changeTrend.length/2)]?.day?.slice(5) }}</span><span>{{ dashboard.changeTrend[dashboard.changeTrend.length-1]?.day?.slice(5) }}</span></div>
              </div>
              <div v-else class="dash-empty"><span class="empty-glyph">◇</span>暂无趋势数据</div>
            </div>
          </div>
        </div>
        <div v-else class="dash-empty">正在加载大盘数据…</div>
      </template>

      <!-- 风险视角 -->
      <template v-else-if="activeTab === 'risks'">
        <div class="risk-toolbar">
          <div class="risk-summary">
            <span class="risk-chip high">高危 {{ riskSummary.high }}</span>
            <span class="risk-chip medium">中危 {{ riskSummary.medium }}</span>
            <span class="risk-chip low">低危 {{ riskSummary.low }}</span>
          </div>
          <select v-model="riskLevelFilter" title="按风险等级筛选">
            <option value="all">全部等级</option><option value="high">高危</option>
            <option value="medium">中危</option><option value="low">低危</option>
          </select>
        </div>
        <div class="score-board">
          <div class="score-board-head">
            <div>
              <span class="score-board-title">✦ AI 风险评分 Top 10</span>
              <span class="dim score-board-sub"> · 规则基线 + 模型综合研判，分数越高越应优先处置</span>
            </div>
            <button class="btn ghost btn-sm" :disabled="rescoreBusy" @click="rescoreAssets">
              {{ rescoreBusy ? '评分中…' : '重新评分' }}
            </button>
          </div>
          <div v-if="rescoreNote" class="setting-hint dim">{{ rescoreNote }}</div>
          <div v-if="riskScores.length" class="score-list">
            <div v-for="s in riskScores" :key="`${s.host}:${s.port}:${s.scheme}`" class="score-row"
              :title="`${s.advice || ''}\n依据：${s.evidence || ''}\n来源：${s.model}`" @click="jumpToScoreAsset(s)">
              <div class="score-num" :class="s.level">{{ s.score }}</div>
              <div class="score-main">
                <div class="score-line">
                  <span class="mono score-target">{{ s.host }}:{{ s.port }}</span>
                  <span class="score-level" :class="s.level">{{ scoreLevelCN(s.level) }}</span>
                  <span class="dim score-reason">{{ s.reason }}</span>
                </div>
                <div class="score-bar"><span :class="s.level" :style="{ width: s.score + '%' }"></span></div>
              </div>
            </div>
          </div>
          <div v-else class="dim score-empty">完成一次探测或点「重新评分」后生成 AI 风险评分</div>
        </div>
        <div class="table-wrap">
          <table>
            <thead><tr><th>等级</th><th>资产</th><th>风险</th><th>判定依据</th><th>说明与建议</th></tr></thead>
            <tbody>
              <tr v-for="(f, i) in filteredRisks" :key="i">
                <td><span class="risk-badge" :class="f.level">{{ f.level === 'high' ? '高危' : f.level === 'medium' ? '中危' : '低危' }}</span></td>
                <td class="mono">{{ f.host }}:{{ f.port }}</td>
                <td>{{ f.title }}</td>
                <td class="dim">{{ f.evidence }}</td>
                <td>{{ f.detail }}</td>
              </tr>
              <tr v-if="!filteredRisks.length"><td colspan="5" class="empty">暂无风险发现——完成一次探测后即可看到配置风险提示</td></tr>
            </tbody>
          </table>
        </div>
      </template>

      <!-- 资产列表 -->
      <template v-else-if="activeTab === 'assets'">
        <div class="filter-bar">
          <input v-model="searchText" class="search" placeholder="搜索主机 / 端口 / 标题 / 指纹 / 任务ID" />
          <select v-model="protocolFilter" title="按协议筛选">
            <option value="all">全部协议</option><option value="http">HTTP</option>
            <option value="https">HTTPS</option><option value="tcp">TCP</option>
          </select>
          <select v-model="statusFilter" title="按状态筛选">
            <option value="all">全部状态</option><option value="ok">正常</option>
            <option value="warn">异常 ≥400</option>
          </select>
          <select v-model="sortBy" title="排序方式">
            <option value="recent">最近发现</option><option value="host">按主机</option>
            <option value="port">按端口</option><option value="risk">按 AI 风险分</option>
          </select>
          <select v-model="selectedTaskId" title="按任务筛选">
            <option value="">全部任务</option>
            <option v-for="t in tasks" :key="t.taskId" :value="t.taskId">
              {{ fmtTime(t.startedAt).slice(5, 11) }} · {{ t.mode === 'deep' ? '深度' : '快速' }} · {{ t.assetsFound }}条
            </option>
          </select>
          <button class="btn ghost btn-sm" @click="resetFilters">重置</button>
          <div ref="exportWrap" class="export-wrap">
            <button class="btn ghost btn-sm" :title="`导出当前筛选的 ${assetTotal} 条资产`"
              :disabled="!assetTotal || !!exporting" @click="exportMenuOpen = !exportMenuOpen">
              {{ exporting ? '导出中…' : '导出' }} <span class="caret">▾</span>
            </button>
            <div v-if="exportMenuOpen" class="export-menu">
              <button :disabled="!!exporting" @click="pickExport('html')">
                HTML 报告<span class="menu-hint">可打印</span>
              </button>
              <button :disabled="!!exporting" @click="pickExport('csv')">
                CSV 表格<span class="menu-hint">Excel 可打开</span>
              </button>
            </div>
          </div>
        </div>
        <div class="table-summary">
          显示 {{ assetPageStart }}–{{ assetPageEnd }} / 共 {{ assetTotal }} 条
          <span v-if="exportNote" class="dim">· {{ exportNote }}</span>
        </div>
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>目标</th><th>协议</th><th>状态</th><th>标题</th>
                <th>服务</th><th>指纹</th><th>AI 评分</th>
                <th>分组 <InfoTip align="right" text="人工标注，点击单元格编辑；重扫不会覆盖。" /></th>
                <th>重要度</th><th>责任人</th><th>最近发现</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="a in assets" :key="a.id" :class="{ 'risk-high': a.riskLevel === 'high' }">
                <td class="mono">
                  {{ a.host }}:{{ a.port }}
                  <button class="agent-btn" :disabled="agentBusy === agentKey(a)"
                    :title="agentBusy === agentKey(a) ? 'AI 正在补探研判…' : 'AI 深度研判（自主补探）'"
                    @click="runAgentAnalyze(a)">{{ agentBusy === agentKey(a) ? '…' : '✦' }}</button>
                  <span v-if="a.riskLevel" class="risk-dot" :class="a.riskLevel" :title="`风险：${a.riskLevel}`"></span>
                </td>
                <td>{{ a.scheme }}</td>
                <td><span v-if="a.scheme === 'tcp'" class="dim">TCP开放</span><span v-else class="status" :class="a.status < 400 ? 'ok' : 'warn'">{{ a.status }}</span></td>
                <td class="title-cell">{{ a.title || '—' }}</td>
                <td>{{ a.server || '—' }}</td>
                <td>
                  <span v-for="f in a.fingerprint" :key="f" class="tag" :class="{ 'os-tag': String(f).startsWith('OS:') }">{{ f }}</span>
                  <span v-if="!a.fingerprint?.length" class="dim">—</span>
                </td>
                <td>
                  <span v-if="a.aiScore >= 0" class="score-badge" :class="scoreLevel(a.aiScore)"
                    :title="`AI 风险评分 ${a.aiScore}/100`">{{ a.aiScore }}</span>
                  <span v-else class="dim">—</span>
                </td>
                <td><input class="cell-input" v-model="a.group" placeholder="—" @change="saveAssetMeta(a)" @blur="saveAssetMeta(a)" /></td>
                <td>
                  <select class="cell-select" v-model="a.importance" @change="saveAssetMeta(a)">
                    <option value="">—</option><option value="critical">关键</option>
                    <option value="high">高</option><option value="medium">中</option><option value="low">低</option>
                  </select>
                </td>
                <td><input class="cell-input" v-model="a.owner" placeholder="—" @change="saveAssetMeta(a)" @blur="saveAssetMeta(a)" /></td>
                <td class="dim">{{ fmtTime(a.lastSeen) }}</td>
              </tr>
              <tr v-if="!assets.length">
                <td colspan="11" class="empty">
                  {{ assetTotal ? '没有符合当前筛选条件的资产' : '暂无资产：目标在默认端口（80/443/8080 等）上没有响应 HTTP 的服务，或网络不可达' }}
                </td>
              </tr>
            </tbody>
          </table>
        </div>
        <div v-if="assetTotal" class="pager">
          <span class="pager-info">第 {{ assetPage }} / {{ assetTotalPages }} 页</span>
          <div class="pager-btns">
            <button class="pager-btn" :disabled="assetPage <= 1" title="首页" @click="assetPage = 1">«</button>
            <button class="pager-btn" :disabled="assetPage <= 1" title="上一页" @click="assetPage--">‹</button>
            <template v-for="(it, idx) in assetPageItems" :key="idx">
              <span v-if="typeof it === 'string'" class="pager-ellipsis">{{ it }}</span>
              <button v-else class="pager-btn" :class="{ active: it === assetPage }" @click="assetPage = Number(it)">{{ it }}</button>
            </template>
            <button class="pager-btn" :disabled="assetPage >= assetTotalPages" title="下一页" @click="assetPage++">›</button>
            <button class="pager-btn" :disabled="assetPage >= assetTotalPages" title="末页" @click="assetPage = assetTotalPages">»</button>
          </div>
          <label class="pager-size">每页
            <select v-model.number="assetPageSize">
              <option :value="20">20</option>
              <option :value="50">50</option>
              <option :value="100">100</option>
              <option :value="200">200</option>
            </select>
            条
          </label>
        </div>
      </template>

      <!-- 变更记录 -->
      <template v-else-if="activeTab === 'changes'">
        <div class="table-wrap">
          <table>
            <thead><tr><th>时间</th><th>类型</th><th>资产</th><th>详情</th><th>任务</th></tr></thead>
            <tbody>
              <tr v-for="c in changes" :key="c.id">
                <td class="dim">{{ fmtTime(c.detectedAt) }}</td>
                <td><span class="change-badge" :class="c.changeType">{{ changeLabel[c.changeType] || c.changeType }}</span></td>
                <td class="mono">{{ c.host }}:{{ c.port }} <span class="dim">{{ c.scheme }}</span></td>
                <td>{{ c.detail }}</td>
                <td class="mono dim">{{ c.taskId }}</td>
              </tr>
              <tr v-if="!changes.length"><td colspan="5" class="empty">暂无变更记录——完成两次探测后即可看到资产变化</td></tr>
            </tbody>
          </table>
        </div>
      </template>

      <!-- 任务历史 -->
      <template v-else>
        <div class="table-wrap">
          <table>
            <thead><tr><th>开始时间</th><th>模式</th><th>端口数</th><th>存活主机</th><th>开放端口</th><th>资产数</th><th>耗时</th></tr></thead>
            <tbody>
              <tr v-for="t in tasks" :key="t.taskId" class="clickable" @click="selectTask(t.taskId)">
                <td class="mono">{{ fmtTime(t.startedAt) }}</td>
                <td>{{ t.mode === 'deep' ? '深度' : '快速' }}<span v-if="t.fullRange" class="tag">全端口</span></td>
                <td>{{ t.portCount }}</td>
                <td>{{ t.hostsAlive }}</td>
                <td>{{ t.portsOpen < 0 ? '—' : t.portsOpen }}</td>
                <td>{{ t.assetsFound }}</td>
                <td class="dim">{{ duration(t) }}</td>
              </tr>
              <tr v-if="!tasks.length"><td colspan="7" class="empty">暂无任务记录</td></tr>
            </tbody>
          </table>
        </div>
      </template>
    </div>

    <!-- 设置弹框 -->
    <div v-if="showSettingsModal" class="modal-mask" @click.self="showSettingsModal = false">
      <div class="modal" role="dialog" aria-modal="true" aria-label="设置">
        <div class="modal-head">
          <h2>设置</h2>
          <button class="icon-btn btn-close" title="关闭" aria-label="关闭" @click="showSettingsModal = false">
            <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor"
              stroke-width="2" stroke-linecap="round" aria-hidden="true">
              <line x1="6" y1="6" x2="18" y2="18" />
              <line x1="18" y1="6" x2="6" y2="18" />
            </svg>
          </button>
        </div>
        <div class="modal-body">
          <div class="setting-section-title">外观</div>
          <div class="setting-row">
            <div class="setting-title">主题</div>
            <div class="segmented" role="group" aria-label="外观主题">
              <button :class="{ active: draft.theme === 'light' }" @click="draft.theme = 'light'">浅色</button>
              <button :class="{ active: draft.theme === 'dark' }" @click="draft.theme = 'dark'">深色</button>
            </div>
          </div>

          <div class="setting-section-title">扫描默认值</div>
          <div class="setting-row">
            <div class="setting-title">默认模式</div>
            <div class="segmented" role="group" aria-label="默认扫描模式">
              <button :class="{ active: draft.defaultMode === 'fast' }" @click="draft.defaultMode = 'fast'">快速</button>
              <button :class="{ active: draft.defaultMode === 'deep' }" @click="draft.defaultMode = 'deep'">深度</button>
            </div>
          </div>
          <div class="setting-row">
            <div class="setting-title">默认并发</div>
            <input class="num" type="number" min="1" :max="draft.maxRate" v-model.number="draft.defaultConcurrency" />
          </div>
          <div class="setting-row">
            <div class="setting-title">并发上限</div>
            <input class="num" type="number" min="1" max="200" v-model.number="draft.maxRate" />
          </div>
          <div class="setting-section-title">扫描端口集
            <InfoTip align="left" text="勾选启用或禁用内置端口，并可添加自定义端口。快速、深度两种模式分别配置。扫描表单的端口输入留空时，按这里的配置执行；表单里手动填的端口仅对本次扫描生效。" />
          </div>
          <div class="portset-editor">
            <div class="portset-head">
              <div class="segmented" role="group" aria-label="端口集模式">
                <button :class="{ active: portEditMode === 'fast' }" @click="portEditMode = 'fast'">快速 · {{ builtinPorts.fast.length }}</button>
                <button :class="{ active: portEditMode === 'deep' }" @click="portEditMode = 'deep'">深度 · {{ builtinPorts.deep.length }}</button>
              </div>
              <button class="btn ghost btn-sm" title="恢复全部内置端口并清空自定义端口" @click="resetPortSel">重置</button>
            </div>
            <div class="portset-search">
              <input class="setting-input" type="search" v-model.trim="portSearch"
                placeholder="搜索端口号或服务名，如 3306 / 数据库" spellcheck="false" />
              <span v-if="portSearch" class="dim">匹配 {{ filteredBuiltin.length + filteredExtra.length }} 项</span>
              <button v-if="portSearch" class="btn ghost btn-sm" @click="portSearch = ''">清除</button>
            </div>
            <div class="port-grid">
              <button v-for="p in filteredBuiltin"
                :key="p.port" class="port-chip" :class="{ off: !portEnabled(p.port) }"
                :title="portEnabled(p.port) ? '点击禁用此端口' : '点击启用此端口'" @click="togglePort(p.port)">
                <span class="port-num">{{ p.port }}</span><span class="port-name">{{ p.name }}</span>
              </button>
              <span v-if="!currentBuiltin.length" class="dim">端口清单加载中…</span>
              <span v-else-if="!filteredBuiltin.length" class="dim">没有匹配的内置端口</span>
            </div>
            <div class="port-extra">
              <div class="port-extra-title">自定义端口（附加到当前模式；端口可用逗号分隔多个，服务名可选）</div>
              <div class="port-extra-add">
                <input class="setting-input port-extra-port" type="text" v-model.trim="extraPortInput"
                  placeholder="端口，如 8081" spellcheck="false" @keyup.enter="addExtraPorts" />
                <input class="setting-input port-extra-name" type="text" v-model.trim="extraNameInput"
                  placeholder="服务名（可选），如 业务网关" spellcheck="false" @keyup.enter="addExtraPorts" />
                <button class="btn ghost btn-sm" :disabled="!extraPortInput" @click="addExtraPorts">添加</button>
              </div>
              <div class="port-extra-list">
                <span v-for="e in filteredExtra" :key="e.port" class="port-chip extra" :title="extraNameOf(e)">
                  <span class="port-num">{{ e.port }}</span><span class="port-name">{{ extraNameOf(e) }}</span>
                  <span class="port-x" title="移除" @click="removeExtra(e.port)">×</span>
                </span>
                <span v-if="!currentPortSel().extra.length" class="dim">无</span>
                <span v-else-if="!filteredExtra.length" class="dim">没有匹配的自定义端口</span>
              </div>
            </div>
          </div>

          <div class="setting-section-title">系统</div>
          <div class="setting-row">
            <div class="setting-title">关闭窗口时最小化到托盘</div>
            <input type="checkbox" v-model="draft.closeToTray" />
          </div>
          <div class="setting-row">
            <div class="setting-title">扫描完成后发送系统通知</div>
            <input type="checkbox" v-model="draft.notifyOnFinish" />
          </div>
          <div class="setting-row">
            <div class="setting-title">开机自动启动</div>
            <input type="checkbox" v-model="draft.autoStart" />
          </div>
          <div class="setting-row">
            <div class="setting-title">资产变更时通知
              <InfoTip align="left" text="扫描结束后若发现资产新增/变更/下线，单独发一条系统通知，便于后台巡检时及时感知。" />
            </div>
            <input type="checkbox" v-model="draft.notifyOnChanges" />
          </div>

          <div class="setting-section-title">定时巡检
            <InfoTip align="left" text="按设定周期用白名单目标自动扫描（无需打开窗口）。修改设置后立即生效，无需重启。首次开启会尽快跑一次。" />
          </div>
          <div class="setting-row">
            <div class="setting-title">启用定时巡检</div>
            <input type="checkbox" v-model="draft.scheduleEnabled" />
          </div>
          <div class="setting-row">
            <div class="setting-title">巡检周期（小时）</div>
            <input class="num" type="number" min="1" max="720" v-model.number="draft.scheduleIntervalH" />
          </div>
          <div class="setting-row">
            <div class="setting-title">巡检模式</div>
            <div class="segmented" role="group" aria-label="定时巡检模式">
              <button :class="{ active: draft.scheduleMode === 'fast' }" @click="draft.scheduleMode = 'fast'">快速</button>
              <button :class="{ active: draft.scheduleMode === 'deep' }" @click="draft.scheduleMode = 'deep'">深度</button>
            </div>
          </div>
          <div v-if="scheduleStatus" class="setting-hint dim">
            {{ scheduleStatus.enabled
              ? `已启用 · 周期 ${scheduleStatus.intervalH} 小时${scheduleStatus.nextRun ? ' · 下次约 ' + fmtTime(scheduleStatus.nextRun) : ''}`
              : '未启用' }}
            <span v-if="scheduleStatus.lastError" class="warn-text"> · {{ scheduleStatus.lastError }}</span>
          </div>

          <div class="setting-section-title">AI 模型配置
            <InfoTip align="left" text="AI 是探测的核心能力，默认启用：规则先跑零成本，仅规则识别不出的灰色目标批量送模型打标并沉淀为规则；深度研判在护栏内自主决定补探步骤。默认连本机 Ollama，资产数据不出内网。" />
          </div>
          <div class="setting-row">
            <div class="setting-title">协议</div>
            <select class="setting-select" v-model="draft.ai.protocol" @change="onAIProtocolChange">
              <option value="openai">OpenAI 兼容</option>
              <option value="ollama">Ollama 原生</option>
              <option value="anthropic">Anthropic Messages</option>
            </select>
          </div>
          <div class="setting-row">
            <div class="setting-title">服务地址</div>
            <input class="setting-input" type="text" v-model.trim="draft.ai.endpoint"
              :placeholder="draft.ai.protocol === 'ollama' ? 'http://127.0.0.1:11434' : 'http://127.0.0.1:11434/v1'" spellcheck="false" />
          </div>
          <div class="setting-row">
            <div class="setting-title">模型</div>
            <input class="setting-input" type="text" v-model.trim="draft.ai.model"
              placeholder="qwen2.5:7b" spellcheck="false" />
          </div>
          <div class="setting-row">
            <div class="setting-title">API 密钥（可选）</div>
            <input class="setting-input" type="password" v-model.trim="draft.ai.apiKey"
              placeholder="本地 Ollama 留空" autocomplete="off" />
          </div>
          <div class="setting-row">
            <div class="setting-title">上下文窗口（token）</div>
            <input class="num" type="number" min="1024" max="1048576" step="1024" v-model.number="draft.ai.contextWindow" />
          </div>
          <div class="setting-row">
            <div class="setting-title">最大输出 token</div>
            <input class="num" type="number" min="128" max="32768" step="128" v-model.number="draft.ai.maxTokens" />
          </div>
          <div class="setting-row">
            <div class="setting-title">温度</div>
            <input class="num" type="number" min="0" max="1" step="0.1" v-model.number="draft.ai.temperature" />
          </div>
          <div class="setting-row">
            <div class="setting-title">单次超时（秒）</div>
            <input class="num" type="number" min="3" max="120" v-model.number="draft.ai.timeoutS" />
          </div>
          <div class="ai-test-row">
            <button class="btn ghost btn-sm" :disabled="aiTestBusy" @click="testAIConnection">
              {{ aiTestBusy ? '测试中…' : '测试连接' }}
            </button>
            <span v-if="aiTestMsg" class="ai-test-ok">{{ aiTestMsg }}</span>
            <span v-if="aiTestErr" class="warn-text ai-test-err">{{ aiTestErr }}</span>
          </div>
          <div class="setting-hint dim">
            上下文窗口用于裁剪输入特征预算，避免超出模型长度；最大输出 token 限制单次回复长度。
          </div>
          <div class="setting-hint dim" v-if="learnedRules.length">
            已沉淀 {{ learnedRules.length }} 条识别规则（最近 8 条，点 × 可删除误判）
          </div>
          <div v-if="learnedRules.length" class="learned-rules">
            <div v-for="r in learnedRules.slice(0, 8)" :key="r.id" class="learned-rule">
              <span class="tag">{{ r.label }}</span>
              <span class="mono dim learned-signal" :title="r.signal">{{ r.signal }}</span>
              <span class="dim">×{{ r.hits }}</span>
              <button class="port-x" title="删除误判规则" @click="removeLearnedRule(r.id)">×</button>
            </div>
          </div>

          <div class="setting-section-title">数据</div>
          <div class="data-path">
            <span class="mono data-path-text">{{ dataInfo?.path || '读取中…' }}</span>
            <span v-if="dataInfo" class="dim">{{ fmtBytes(dataInfo.sizeBytes) }}</span>
          </div>
          <div class="data-actions">
            <button class="btn ghost btn-sm" @click="openDataDir">打开目录</button>
            <button class="btn ghost btn-sm" :disabled="dataBusy === 'backup'" @click="backupDatabase">
              {{ dataBusy === 'backup' ? '备份中…' : '备份数据库' }}
            </button>
          </div>
          <div class="cleanup-row">
            <label class="cleanup-label">清理
              <select v-model.number="cleanupDays">
                <option :value="0">不清理</option>
                <option :value="7">7 天</option>
                <option :value="30">30 天</option>
                <option :value="90">90 天</option>
              </select> 前的任务与变更
            </label>
            <label class="check"><input type="checkbox" v-model="cleanupOffline" /> 清理已下线资产</label>
            <button class="btn ghost btn-sm" :disabled="dataBusy === 'cleanup'" @click="cleanupData">
              {{ dataBusy === 'cleanup' ? '清理中…' : '清理' }}
            </button>
          </div>
          <div v-if="dataNote" class="data-note">{{ dataNote }}</div>
        </div>
        <div v-if="settingsError" class="error modal-error">{{ settingsError }}</div>
        <div class="modal-foot">
          <button class="btn ghost" @click="showSettingsModal = false">取消</button>
          <button class="btn primary" :disabled="savingSettings" @click="saveSettingsModal">
            {{ savingSettings ? '保存中…' : '保存设置' }}
          </button>
        </div>
      </div>
    </div>

    <!-- AI 深度研判结果 -->
    <div v-if="agentReport || agentBusy || agentError" class="modal-mask"
      @click.self="agentReport = null; agentError = ''">
      <div class="modal" role="dialog" aria-modal="true" aria-label="AI 深度研判">
        <div class="modal-head">
          <h2>AI 深度研判</h2>
          <button class="icon-btn btn-close" title="关闭" aria-label="关闭"
            @click="agentReport = null; agentError = ''">
            <svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor"
              stroke-width="2" stroke-linecap="round" aria-hidden="true">
              <line x1="6" y1="6" x2="18" y2="18" />
              <line x1="18" y1="6" x2="6" y2="18" />
            </svg>
          </button>
        </div>
        <div class="modal-body">
          <div v-if="agentBusy" class="setting-hint dim">AI 正在护栏内自主补探，请稍候…</div>
          <div v-if="agentError" class="error">{{ agentError }}</div>
          <template v-if="agentReport">
            <div class="agent-head">
              <span class="mono">{{ agentReport.target }}</span>
              <span class="risk-badge" :class="agentReport.level">{{ levelLabel(agentReport.level) }}</span>
              <span class="dim">{{ agentReport.rounds }} 轮 · {{ agentReport.model || 'AI' }}</span>
            </div>
            <div class="agent-summary">{{ agentReport.summary }}</div>
            <div v-if="agentReport.recommendation" class="agent-rec">
              <b>处置建议：</b>{{ agentReport.recommendation }}
            </div>
            <div class="setting-section-title">研判依据</div>
            <ol class="agent-evidence">
              <li v-for="(e, i) in agentReport.evidence" :key="i">{{ e }}</li>
            </ol>
          </template>
        </div>
        <div class="modal-foot">
          <button class="btn ghost" @click="agentReport = null; agentError = ''">关闭</button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
/* ---- 主题变量：浅色为默认，[data-theme=dark] 覆盖 ---- */
:global(:root) {
  --bg: #f4f5f7;
  --card-bg: #ffffff;
  --text: #1f2328;
  --text-dim: #6b7280;
  --border: rgba(0,0,0,.12);
  --border-strong: rgba(0,0,0,.2);
  --input-bg: #ffffff;
  --btn-bg: #f1efe8;
  --brand: #185fa5;
  --brand-text: #ffffff;
  --track: #eceae4;
  --progress: #1d9e75;
  --badge-native-bg: #e1f5ee;
  --badge-native-text: #0f6e56;
  --badge-mock-bg: #faeeda;
  --badge-mock-text: #854f0b;
  --danger-bg: #fcebeb;
  --danger-border: #e24b4a;
  --danger-text: #a32d2d;
  --error-border: #f7c1c1;
  --tag-bg: #eeedfe;
  --tag-text: #3c3489;
  --ok: #0f6e56;
  --warn: #a32d2d;
  --tip-bg: #1f2328;
  --tip-fg: #f6f8fa;
}
:global(:root[data-theme='dark']) {
  --bg: #14181d;
  --card-bg: #1e242b;
  --text: #e6e9ed;
  --text-dim: #9aa3ad;
  --border: rgba(255,255,255,.12);
  --border-strong: rgba(255,255,255,.22);
  --input-bg: #12161b;
  --btn-bg: #2a313a;
  --brand: #4a9fe0;
  --brand-text: #0b1a26;
  --track: #2a313a;
  --progress: #2fbf8f;
  --badge-native-bg: #143a30;
  --badge-native-text: #6fe0b8;
  --badge-mock-bg: #3a2d14;
  --badge-mock-text: #f0c377;
  --danger-bg: #3a1f1f;
  --danger-border: #e24b4a;
  --danger-text: #f09a98;
  --error-border: #7a3535;
  --tag-bg: #2a2850;
  --tag-text: #c3bcff;
  --ok: #6fe0b8;
  --warn: #f09a98;
  --tip-bg: #0c1015;
  --tip-fg: #e6e9ed;
  --tip-border: rgba(255,255,255,.16);
}

.layout { display: flex; flex-direction: column; gap: 12px; padding: 16px; height: 100vh; box-sizing: border-box;
  background: var(--bg); color: var(--text); }
.topbar { display: flex; justify-content: space-between; align-items: center; }
.topbar-actions { display: flex; align-items: center; gap: 8px; }
.brand { display: flex; align-items: center; gap: 10px; }
.brand h1 { font-size: 18px; margin: 0; font-weight: 600; }
.logo { width: 26px; height: 26px; display: inline-block; object-fit: contain; border-radius: 6px; }
/* 统一使用浅色版 logo（深色图形）；深色主题下垫一层白底，避免深色图形看不清 */
.logo.logo-tile { background: #fff; padding: 2px; box-sizing: border-box; }
.mode-badge { font-size: 12px; padding: 2px 10px; border-radius: 999px; }
.mode-badge.native { background: var(--badge-native-bg); color: var(--badge-native-text); }
.mode-badge.mock { background: var(--badge-mock-bg); color: var(--badge-mock-text); }
.card { background: var(--card-bg); border: 1px solid var(--border); border-radius: 12px; padding: 14px 16px; }
.card.grow { flex: 1; overflow: hidden; display: flex; flex-direction: column; }
.card h2 { font-size: 14px; font-weight: 600; margin: 0 0 8px; }
.card-head { display: flex; align-items: center; justify-content: space-between; gap: 10px; }
.card-head h2 { margin: 0; }
.card-head-actions { display: flex; align-items: center; gap: 6px; }
.hidden-file { display: none; }
.import-note { font-size: 12px; color: var(--badge-native-text); background: var(--badge-native-bg);
  border-radius: 8px; padding: 6px 10px; margin-top: 8px; }
.skipped-list { margin: 4px 0 0; padding-left: 18px; color: var(--text-dim); max-height: 96px; overflow: auto; }
.tag.warn-tag { background: var(--danger-bg); color: var(--danger-text); }
.hint { font-size: 12px; color: var(--text-dim); margin: 4px 0 8px; }
textarea { width: 100%; box-sizing: border-box; font-family: var(--font-mono, monospace); font-size: 13px; padding: 8px 10px; border: 1px solid var(--border-strong); border-radius: 8px; resize: vertical;
  background: var(--input-bg); color: var(--text); }
input[type="text"], input[type="number"], input:not([type]) { flex: 1; font-size: 13px; padding: 6px 10px; border: 1px solid var(--border-strong); border-radius: 8px;
  background: var(--input-bg); color: var(--text); }
input.num { width: 80px; flex: none; }
.row { display: flex; align-items: center; gap: 10px; margin-top: 8px; }
.row label { font-size: 13px; }
.check { display: flex; align-items: center; gap: 6px; }
.actions { margin-top: 12px; }
.btn { font-size: 13px; padding: 7px 16px; border-radius: 8px; border: 1px solid var(--border); background: var(--btn-bg); color: var(--text); cursor: pointer; }
.btn.primary { background: var(--brand); border-color: var(--brand); color: var(--brand-text); }
.btn.primary:disabled { opacity: .5; cursor: not-allowed; }
.btn.danger { background: var(--danger-bg); border-color: var(--danger-border); color: var(--danger-text); }
.btn.danger:disabled { opacity: .5; cursor: not-allowed; }
.btn.ghost { background: transparent; }
.icon-btn { width: 32px; height: 32px; display: inline-flex; align-items: center; justify-content: center;
  border: 1px solid var(--border); border-radius: 8px; background: transparent; color: var(--text); cursor: pointer; padding: 0; }
.icon-btn:hover { background: var(--btn-bg); }
.icon-btn:focus-visible { outline: 2px solid var(--brand); outline-offset: 1px; }
.modal-mask { position: fixed; inset: 0; background: rgba(0, 0, 0, .45); display: flex;
  align-items: center; justify-content: center; z-index: 300; }
.modal { width: 480px; max-width: calc(100vw - 32px); max-height: 88vh; display: flex; flex-direction: column;
  background: var(--card-bg); color: var(--text); border: 1px solid var(--border); border-radius: 14px;
  padding: 16px 20px; box-shadow: 0 18px 48px rgba(0, 0, 0, .32); }
.modal-head { display: flex; align-items: center; justify-content: space-between; margin-bottom: 10px; flex: none; }
.modal-head h2 { margin: 0; font-size: 15px; font-weight: 600; }
.modal-body { overflow-y: auto; padding-right: 4px; margin-right: -4px; }
.btn-close { border-color: transparent; width: 28px; height: 28px; }
.setting-section-title { font-size: 12px; font-weight: 600; color: var(--text-dim); margin: 14px 0 2px; }
.setting-section-title:first-child { margin-top: 0; }
.setting-row { display: flex; align-items: center; justify-content: space-between; gap: 16px;
  padding: 8px 0; border-top: 1px solid var(--border); }
.setting-title { font-size: 13px; font-weight: 500; }
.setting-row input.num { width: 96px; flex: none; }
.setting-input { width: 200px !important; flex: none !important; }
.setting-select { width: 200px; flex: none; font-size: 13px; padding: 5px 8px; border: 1px solid var(--border-strong);
  border-radius: 6px; background: var(--input-bg); color: var(--text); }
.ai-test-row { display: flex; align-items: center; gap: 10px; padding: 8px 0 2px; flex-wrap: wrap; }
.ai-test-ok { font-size: 12px; color: var(--ok); }
.ai-test-err { font-size: 12px; word-break: break-all; }
.segmented { display: inline-flex; border: 1px solid var(--border-strong); border-radius: 8px; overflow: hidden; flex: none; }
.segmented button { font-size: 13px; padding: 6px 14px; border: 0; background: transparent; color: var(--text-dim); cursor: pointer; }
.segmented button + button { border-left: 1px solid var(--border); }
.segmented button:hover { color: var(--text); }
.segmented button.active { background: var(--brand); color: var(--brand-text); font-weight: 500; }
.portset-editor { border: 1px solid var(--border); border-radius: 8px; padding: 10px; margin-top: 4px; }
.portset-head { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-bottom: 10px; }
.portset-head .segmented button { padding: 5px 12px; font-size: 12px; }
.portset-search { display: flex; align-items: center; gap: 8px; margin-bottom: 8px; }
.portset-search .setting-input { width: auto !important; flex: 1 1 auto !important; max-width: 280px; }
.port-grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(148px, 1fr)); gap: 4px;
  max-height: 200px; overflow-y: auto; padding: 2px; }
.port-chip { display: flex; align-items: center; gap: 6px; text-align: left; font-size: 12px; min-width: 0;
  padding: 4px 7px; border: 1px solid var(--border); border-radius: 6px;
  background: var(--input-bg); color: var(--text); cursor: pointer; }
.port-chip:hover { border-color: var(--brand); }
.port-chip.off { opacity: .42; background: transparent; }
.port-chip.off .port-num { text-decoration: line-through; }
.port-num { font-family: var(--mono, ui-monospace, monospace); font-weight: 600; flex: none; }
.port-name { color: var(--text-dim); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.port-chip.extra { cursor: default; border-color: var(--brand); }
.port-x { margin-left: auto; color: var(--text-dim); cursor: pointer; font-size: 14px; line-height: 1; flex: none; }
.port-x:hover { color: var(--danger-text); }
.port-extra { margin-top: 12px; border-top: 1px solid var(--border); padding-top: 10px; }
.port-extra-title { font-size: 12px; font-weight: 500; color: var(--text-dim); margin-bottom: 6px; }
.port-extra-add { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.port-extra-add .port-extra-port { width: 110px !important; }
.port-extra-add .port-extra-name { width: 210px !important; }
.port-extra-list { display: flex; flex-wrap: wrap; gap: 4px; margin-top: 8px; }
.data-path { display: flex; align-items: center; justify-content: space-between; gap: 10px; padding: 6px 10px;
  background: var(--input-bg); border: 1px solid var(--border); border-radius: 8px; }
.data-path-text { font-size: 12px; word-break: break-all; }
.data-actions { display: flex; gap: 8px; margin-top: 8px; }
.cleanup-row { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; margin-top: 10px; font-size: 13px; }
.cleanup-label { display: inline-flex; align-items: center; gap: 4px; }
.cleanup-row select { font-size: 12px; padding: 3px 6px; border: 1px solid var(--border-strong); border-radius: 6px;
  background: var(--input-bg); color: var(--text); }
.cleanup-row .check { font-size: 13px; }
.data-note { margin-top: 8px; font-size: 12px; color: var(--text-dim); word-break: break-all; }
.modal-error { margin: 10px 0 0; flex: none; }
.modal-foot { display: flex; justify-content: flex-end; gap: 8px; margin-top: 14px; flex: none; }
.progress-block { margin-top: 12px; }
.bar { height: 8px; background: var(--track); border-radius: 999px; overflow: hidden; }
.fill { height: 100%; background: var(--progress); transition: width .3s; border-radius: 999px; }
.progress-text { font-size: 12px; color: var(--text-dim); margin-top: 6px; }
.error { margin-top: 10px; font-size: 13px; color: var(--danger-text); background: var(--danger-bg); border: 1px solid var(--error-border); border-radius: 8px; padding: 8px 12px; }
.table-header { display: flex; justify-content: space-between; align-items: center; margin-bottom: 8px; }
.table-header h2 { margin: 0; }
.table-actions { display: flex; align-items: center; gap: 8px; }
.btn.btn-sm { font-size: 12px; padding: 4px 10px; }
.btn.btn-sm:disabled { opacity: .5; cursor: not-allowed; }
.export-wrap { position: relative; }
.caret { font-size: 10px; margin-left: 2px; }
.export-menu { position: absolute; right: 0; top: calc(100% + 4px); min-width: 152px; padding: 4px; background: var(--card-bg); border: 1px solid var(--border-strong); border-radius: 8px; box-shadow: 0 8px 24px rgba(0,0,0,.18); z-index: 50; }
.export-menu button { display: flex; align-items: center; justify-content: space-between; gap: 12px; width: 100%; font-size: 12px; padding: 7px 10px; border: 0; border-radius: 5px; background: transparent; color: var(--text); cursor: pointer; white-space: nowrap; }
.export-menu button:hover:not(:disabled) { background: var(--btn-bg); }
.export-menu button:disabled { opacity: .5; cursor: not-allowed; }
.menu-hint { color: var(--text-dim); font-size: 11px; }
.tabs { display: flex; align-items: center; justify-content: space-between; gap: 10px; border-bottom: 1px solid var(--border); margin-bottom: 10px; }
.tabs-left { display: flex; gap: 4px; }
.card-head h2 { display: inline-flex; align-items: center; }
.card-head-actions .tip { margin-left: 0; }
.tabs button { font-size: 13px; padding: 6px 12px; border: 0; border-bottom: 2px solid transparent; background: transparent; color: var(--text-dim); cursor: pointer; }
.tabs button:hover { color: var(--text); }
.tabs button.active { color: var(--text); border-bottom-color: var(--brand); font-weight: 600; }
.tab-count { font-size: 11px; background: var(--btn-bg); border-radius: 999px; padding: 1px 6px; margin-left: 4px; }
.filter-bar { display: flex; flex-wrap: wrap; gap: 8px; align-items: center; margin-bottom: 8px; }
.filter-bar .search { flex: 1; min-width: 180px; }
.filter-bar select { font-size: 12px; padding: 5px 8px; border: 1px solid var(--border-strong); border-radius: 6px; background: var(--input-bg); color: var(--text); }
.table-summary { font-size: 12px; color: var(--text-dim); margin-bottom: 6px; }
.pager { display: flex; align-items: center; gap: 12px; flex-wrap: wrap; margin-top: 10px; font-size: 12px; color: var(--text-dim); }
.pager-info { white-space: nowrap; }
.pager-btns { display: flex; align-items: center; gap: 4px; }
.pager-btn { min-width: 28px; height: 28px; padding: 0 8px; border: 1px solid var(--border); border-radius: 6px; background: var(--card-bg); color: var(--text); font-size: 12px; cursor: pointer; line-height: 1; }
.pager-btn:hover:not(:disabled) { border-color: var(--brand); color: var(--brand); }
.pager-btn.active { background: var(--brand); border-color: var(--brand); color: #fff; }
.pager-btn:disabled { opacity: .4; cursor: not-allowed; }
.pager-ellipsis { padding: 0 2px; color: var(--text-dim); }
.pager-size { display: flex; align-items: center; gap: 5px; margin-left: auto; white-space: nowrap; }
.pager-size select { height: 28px; padding: 0 6px; border: 1px solid var(--border); border-radius: 6px; background: var(--card-bg); color: var(--text); font-size: 12px; }
.change-badge { display: inline-block; font-size: 12px; padding: 1px 8px; border-radius: 999px; }
.change-badge.added { background: var(--badge-native-bg); color: var(--badge-native-text); }
.change-badge.changed { background: var(--badge-mock-bg); color: var(--badge-mock-text); }
.change-badge.removed { background: var(--danger-bg); color: var(--danger-text); }
tr.clickable { cursor: pointer; }
tr.clickable:hover td { background: var(--btn-bg); }
.table-wrap { flex: 1; overflow: auto; }
table { width: 100%; border-collapse: collapse; font-size: 13px; }
th { text-align: left; font-weight: 500; color: var(--text-dim); padding: 6px 8px; border-bottom: 1px solid var(--border); position: sticky; top: 0; background: var(--card-bg); }
td { padding: 6px 8px; border-bottom: 1px solid var(--border); vertical-align: top; }
.mono { font-family: var(--font-mono, monospace); }
.title-cell { max-width: 220px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.tag { display: inline-block; background: var(--tag-bg); color: var(--tag-text); font-size: 12px; padding: 1px 8px; border-radius: 999px; margin: 1px 4px 1px 0; }
.status.ok { color: var(--ok); }
.status.warn { color: var(--warn); }
.dim { color: var(--text-dim); font-size: 12px; }
.empty { text-align: center; color: var(--text-dim); padding: 24px 0; }

/* ---- 概览大盘 ---- */
.dash { overflow: auto; }
.stat-cards { display: grid; grid-template-columns: repeat(4, 1fr); gap: 12px; margin-bottom: 14px; }
.stat-card { display: flex; align-items: center; gap: 13px; background: var(--card-bg); border: 1px solid var(--border); border-radius: 13px; padding: 15px 17px; position: relative; overflow: hidden; }
.stat-card::before { content: ''; position: absolute; left: 0; top: 0; bottom: 0; width: 3px; background: var(--sc); }
.stat-icon { width: 42px; height: 42px; flex: none; border-radius: 11px; display: flex; align-items: center; justify-content: center; color: var(--sc); background: var(--sc-bg); }
.stat-icon svg { width: 22px; height: 22px; }
.stat-body { min-width: 0; }
.stat-num { font-size: 27px; font-weight: 650; line-height: 1.05; letter-spacing: -.5px; }
.stat-label { font-size: 12px; color: var(--text-dim); margin-top: 3px; }
.sc-blue { --sc: #3b82f6; --sc-bg: #e8f1fe; }
.sc-teal { --sc: #0d9488; --sc-bg: #dcf5f1; }
.sc-purple { --sc: #7c5cd6; --sc-bg: #efeafe; }
.sc-amber { --sc: #d97706; --sc-bg: #fdf0d9; }
.sc-slate { --sc: #64748b; --sc-bg: #e9edf2; }
:global(:root[data-theme='dark']) .sc-blue { --sc-bg: #172e4d; }
:global(:root[data-theme='dark']) .sc-teal { --sc-bg: #123a35; }
:global(:root[data-theme='dark']) .sc-purple { --sc-bg: #2c2450; }
:global(:root[data-theme='dark']) .sc-amber { --sc-bg: #3d2d12; }
:global(:root[data-theme='dark']) .sc-slate { --sc-bg: #262e38; }

.dash-grid { display: grid; grid-template-columns: 1fr 1fr; gap: 12px; }
.dash-panel { background: var(--card-bg); border: 1px solid var(--border); border-radius: 13px; padding: 15px 17px; min-height: 178px; }
.dash-panel-title { font-size: 13px; font-weight: 600; margin-bottom: 14px; display: flex; align-items: center; gap: 6px; }
.title-sub { font-size: 10px; font-weight: 600; letter-spacing: .4px; color: var(--text-dim); background: var(--btn-bg); padding: 2px 7px; border-radius: 5px; }
.dash-empty { display: flex; flex-direction: column; align-items: center; justify-content: center; gap: 8px; min-height: 110px; color: var(--text-dim); font-size: 12px; }
.empty-glyph { font-size: 26px; line-height: 1; color: var(--border-strong); }

/* 通用图例元素 */
.legend-dot { width: 9px; height: 9px; border-radius: 3px; flex: none; }
.legend-name { color: var(--text-dim); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.legend-val { font-weight: 600; font-size: 13px; }

/* 风险仪表盘 */
.gauge-layout { display: flex; align-items: center; gap: 18px; min-height: 118px; }
.gauge-box { position: relative; width: 128px; height: 80px; flex: none; }
.gauge-svg { width: 100%; height: 100%; }
.gauge-track, .gauge-value { fill: none; stroke-width: 9; stroke-linecap: round; }
.gauge-track { stroke: var(--track); }
.gauge-value { transition: stroke-dasharray .6s ease, stroke .4s ease; }
.gauge-center { position: absolute; left: 0; right: 0; bottom: 0; display: flex; flex-direction: column; align-items: center; }
.gauge-center b { font-size: 30px; font-weight: 700; line-height: 1; letter-spacing: -1px; }
.gauge-center span { font-size: 11px; color: var(--text-dim); margin-top: 1px; }
.risk-levels { flex: 1; display: flex; flex-direction: column; gap: 10px; min-width: 0; }
.risk-level-row { display: flex; align-items: center; gap: 8px; font-size: 12px; }
.risk-level-row .legend-name { width: 30px; flex: none; }
.rl-track { flex: 1; height: 6px; background: var(--track); border-radius: 5px; overflow: hidden; }
.rl-fill { height: 100%; border-radius: 5px; opacity: .9; transition: width .5s ease; }

/* 协议柱状图 */
.col-chart { display: flex; align-items: flex-end; justify-content: space-around; gap: 10px; height: 118px; padding-top: 6px; }
.col-chart-item { flex: 1; max-width: 56px; height: 100%; display: flex; flex-direction: column; align-items: center; justify-content: flex-end; gap: 4px; }
.col-chart-num { font-size: 12px; font-weight: 600; line-height: 1; }
.col-chart-bar { width: 100%; max-width: 34px; min-height: 4px; border-radius: 5px 5px 0 0; opacity: .9; transition: height .5s ease; }
.col-chart-label { font-size: 11px; color: var(--text-dim); white-space: nowrap; max-width: 100%; overflow: hidden; text-overflow: ellipsis; }

/* 排名列表 */
.rank-list { display: flex; flex-direction: column; gap: 10px; }
.rank-row { display: flex; align-items: center; gap: 9px; font-size: 12px; }
.rank-no { width: 19px; height: 19px; flex: none; border-radius: 6px; display: flex; align-items: center; justify-content: center; font-size: 10px; font-weight: 700; background: var(--btn-bg); color: var(--text-dim); }
.rank-no.rk-1 { background: #fde9c8; color: #b4690e; }
.rank-no.rk-2 { background: #e7ebf0; color: #5b6775; }
.rank-no.rk-3 { background: #f6e2d5; color: #a45b2e; }
:global(:root[data-theme='dark']) .rank-no.rk-1 { background: #40331a; color: #f0b455; }
:global(:root[data-theme='dark']) .rank-no.rk-2 { background: #2f3742; color: #b6c0cc; }
:global(:root[data-theme='dark']) .rank-no.rk-3 { background: #402c20; color: #e0a071; }
.rank-label { width: 92px; flex: none; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.rank-track { flex: 1; height: 8px; background: var(--track); border-radius: 6px; overflow: hidden; }
.rank-fill { height: 100%; border-radius: 6px; opacity: .85; transition: width .5s ease; }
.rank-val { width: 22px; text-align: right; font-weight: 600; flex: none; }

/* 折线图 */
.line-chart { height: 118px; display: flex; flex-direction: column; }
.line-svg { width: 100%; height: 100px; overflow: visible; }
.line-grid { stroke: var(--border); stroke-width: 1; stroke-dasharray: 3 3; }
.line-path { fill: none; stroke: #3b82f6; stroke-width: 2.4; stroke-linecap: round; stroke-linejoin: round; vector-effect: non-scaling-stroke; }
.line-dot { fill: var(--card-bg); stroke: var(--text-dim); stroke-width: 1.5; vector-effect: non-scaling-stroke; }
.line-dot.hot { fill: #3b82f6; stroke: var(--card-bg); stroke-width: 2; }
.line-axis { display: flex; justify-content: space-between; font-size: 10px; color: var(--text-dim); margin-top: 4px; }

/* ---- 风险视角 ---- */
.risk-toolbar { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-bottom: 10px; }
.risk-summary { display: flex; gap: 8px; }
.risk-chip { font-size: 12px; padding: 3px 10px; border-radius: 999px; }
.risk-chip.high { background: var(--danger-bg); color: var(--danger-text); }
.risk-chip.medium { background: #faeeda; color: #854f0b; }
.risk-chip.low { background: var(--badge-native-bg); color: var(--badge-native-text); }
.risk-badge { font-size: 11px; padding: 2px 8px; border-radius: 999px; }
.risk-badge.high { background: var(--danger-bg); color: var(--danger-text); }
.risk-badge.medium { background: #faeeda; color: #854f0b; }
.risk-badge.low { background: var(--badge-native-bg); color: var(--badge-native-text); }
.tab-count.risk { background: var(--danger-bg); color: var(--danger-text); }
.risk-dot { display: inline-block; width: 7px; height: 7px; border-radius: 50%; margin-left: 5px; vertical-align: middle; }
.risk-dot.high { background: #e24b4a; } .risk-dot.medium { background: #d89a2b; } .risk-dot.low { background: #4a9fe0; }
tr.risk-high { background: var(--danger-bg); }
.os-tag { background: #e1f5ee; color: #0f6e56; }

/* ---- 资产标注单元格 ---- */
.cell-input, .cell-select { width: 100%; min-width: 56px; max-width: 110px; background: transparent; color: var(--text); border: 1px solid transparent; border-radius: 4px; padding: 3px 5px; font-size: 12px; }
.cell-input:hover, .cell-select:hover, .cell-input:focus, .cell-select:focus { border-color: var(--border-strong); outline: none; background: var(--input-bg); }
.cell-input::placeholder { color: var(--text-dim); }

/* ---- 设置提示 ---- */
.setting-hint { font-size: 12px; padding: 4px 0 8px; }
.warn-text { color: var(--warn); }

/* ---- AI 智能分析 ---- */
.agent-btn { border: none; background: transparent; color: var(--tag-text); cursor: pointer; padding: 0 3px; font-size: 13px; line-height: 1; border-radius: 4px; }
.agent-btn:hover:not(:disabled) { background: var(--badge-native-bg); }
.agent-btn:disabled { opacity: .5; cursor: default; }
.learned-rules { display: flex; flex-direction: column; gap: 5px; margin: 0 0 10px; }
.learned-rule { display: flex; align-items: center; gap: 8px; font-size: 12px; }
.learned-signal { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.agent-head { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; margin-bottom: 10px; font-size: 13px; }
.agent-summary { font-size: 14px; line-height: 1.6; padding: 10px 12px; background: var(--btn-bg); border-radius: 8px; margin-bottom: 10px; }
.agent-rec { font-size: 13px; line-height: 1.6; margin-bottom: 10px; }
.agent-evidence { margin: 0; padding-left: 20px; font-size: 12px; line-height: 1.7; color: var(--text-dim); }
.agent-evidence li { margin-bottom: 4px; word-break: break-word; }

/* ---- AI 风险评分 ---- */
.score-board { border: 1px solid var(--border); border-radius: 10px; background: var(--btn-bg); padding: 10px 12px; margin-bottom: 12px; }
.score-board-head { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-bottom: 6px; }
.score-board-title { font-size: 13px; font-weight: 600; color: var(--tag-text); }
.score-board-sub { font-size: 12px; }
.score-list { display: flex; flex-direction: column; gap: 6px; }
.score-row { display: flex; align-items: center; gap: 10px; padding: 5px 8px; border-radius: 7px;
  background: var(--card-bg); border: 1px solid var(--border); cursor: pointer; }
.score-row:hover { border-color: var(--brand); }
.score-num { width: 36px; text-align: center; font-weight: 700; font-size: 14px; border-radius: 6px; padding: 3px 0; flex: none; }
.score-main { flex: 1; min-width: 0; }
.score-line { display: flex; align-items: center; gap: 8px; font-size: 12px; margin-bottom: 4px; }
.score-target { font-weight: 600; flex: none; }
.score-level { font-size: 11px; padding: 1px 6px; border-radius: 4px; font-weight: 600; flex: none; }
.score-reason { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.score-bar { height: 4px; border-radius: 3px; background: var(--track); overflow: hidden; }
.score-bar span { display: block; height: 100%; border-radius: 3px; }
.score-empty { font-size: 12px; padding: 6px 0; }
.score-badge { display: inline-flex; min-width: 30px; justify-content: center; padding: 2px 6px;
  border-radius: 6px; font-size: 12px; font-weight: 700; }
.score-num.critical, .score-level.critical, .score-badge.critical { background: var(--danger-bg); color: var(--danger-text); border: 1px solid var(--danger-border); }
.score-num.high, .score-level.high, .score-badge.high { background: var(--danger-bg); color: var(--warn); }
.score-num.medium, .score-level.medium, .score-badge.medium { background: var(--badge-mock-bg); color: var(--badge-mock-text); }
.score-num.low, .score-level.low, .score-badge.low { background: var(--tag-bg); color: var(--brand); }
.score-num.none, .score-level.none, .score-badge.none { background: var(--badge-native-bg); color: var(--ok); }
.score-bar span.critical { background: var(--danger-border); }
.score-bar span.high { background: var(--warn); }
.score-bar span.medium { background: var(--badge-mock-text); }
.score-bar span.low { background: var(--brand); }
.score-bar span.none { background: var(--ok); }
</style>
