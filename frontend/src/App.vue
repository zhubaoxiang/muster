<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { api, isNativeNow, onProgress } from './services/api'
import type { Asset, AssetChange, BuiltinPorts, PortInfo, PortSelection, Progress, Settings, TaskMeta, Theme } from './types'
import InfoTip from './components/InfoTip.vue'
import logoLight from './assets/logo.png'

const defaultSettings: Settings = {
  whitelist: '', allowPublic: false, maxRate: 200, theme: 'light',
  defaultMode: 'fast', defaultConcurrency: 50, defaultPorts: '',
  fastPorts: { disabled: [], extra: [] }, deepPorts: { disabled: [], extra: [] },
  closeToTray: true, notifyOnFinish: true, autoStart: false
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
  settingsError.value = ''
  dataNote.value = ''
  showSettingsModal.value = true
  portEditMode.value = 'fast'
  extraPortInput.value = ''
  extraNameInput.value = ''
  portSearch.value = ''
  loadDataInfo()
  loadBuiltinPorts()
}

async function saveSettingsModal() {
  settingsError.value = ''
  const next: Settings = { ...draft }
  next.maxRate = Math.min(200, Math.max(1, Number(next.maxRate) || 200))
  next.defaultConcurrency = Math.min(next.maxRate, Math.max(1, Number(next.defaultConcurrency) || 50))
  next.defaultMode = next.defaultMode === 'deep' ? 'deep' : 'fast'
  next.theme = next.theme === 'dark' ? 'dark' : 'light'
  savingSettings.value = true
  try {
    await api.SaveSettings(next)
    settings.value = { ...next }
    applyTheme(next.theme)
    form.mode = next.defaultMode
    form.concurrency = next.defaultConcurrency
    showSettingsModal.value = false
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
const activeTab = ref<'assets' | 'changes' | 'tasks'>('assets')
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

// 资产筛选：任务 → 关键词 → 协议/状态 → 排序。导出也用这个结果。
const shownAssets = computed(() => {
  let list = assets.value
  if (selectedTaskId.value) {
    list = list.filter(a => a.taskId === selectedTaskId.value)
  }
  const kw = searchText.value.trim().toLowerCase()
  if (kw) {
    // 字段可能为 null（历史数据 / 异常接口），统一过一遍 String 再匹配，避免 .toLowerCase 抛错白屏
    list = list.filter(a => {
      const hay = [a.host, a.port, a.scheme, a.title, a.server, a.taskId, ...(a.fingerprint || [])]
        .map(v => String(v ?? '').toLowerCase())
      return hay.some(v => v.includes(kw))
    })
  }
  if (protocolFilter.value !== 'all') {
    list = list.filter(a => a.scheme === protocolFilter.value)
  }
  if (statusFilter.value !== 'all') {
    list = list.filter(a => statusFilter.value === 'ok'
      ? a.scheme === 'tcp' || a.status < 400
      : a.scheme !== 'tcp' && a.status >= 400)
  }
  const out = [...list]
  if (sortBy.value === 'host') {
    out.sort((a, b) => a.host.localeCompare(b.host, undefined, { numeric: true }) || a.port - b.port)
  } else if (sortBy.value === 'port') {
    out.sort((a, b) => a.port - b.port || a.host.localeCompare(b.host))
  } else {
    out.sort((a, b) => (b.lastSeen || '').localeCompare(a.lastSeen || ''))
  }
  return out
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
      refreshAssets()
      loadTasks()
      loadChanges()
    }
  })
  refreshAssets()
  loadTasks()
  loadChanges()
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

async function refreshAssets() {
  refreshing.value = true
  try {
    const list = await api.GetAssets(500)
    assets.value = list
    refreshNote.value = `已加载 ${list.length} 条（${new Date().toLocaleTimeString()}）`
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
    if (!selectedTaskId.value && tasks.value.length) {
      selectedTaskId.value = tasks.value[0].taskId // 默认聚焦最近一次任务
    }
  } catch (e) { /* 任务历史不可用时不影响主流程 */ }
}

async function loadChanges() {
  try {
    changes.value = await api.GetChanges(200)
  } catch (e) { /* 变更记录不可用时不影响主流程 */ }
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

function switchTab(tab: 'assets' | 'changes' | 'tasks') {
  activeTab.value = tab
  if (tab === 'changes') loadChanges()
  if (tab === 'tasks') loadTasks()
}

function fmtTime(s: string): string {
  return s ? s.slice(0, 19).replace('T', ' ') : '—'
}

function duration(t: TaskMeta): string {
  if (!t.startedAt || !t.finishedAt) return '进行中'
  const ms = new Date(t.finishedAt).getTime() - new Date(t.startedAt).getTime()
  if (!isFinite(ms) || ms < 0) return '—'
  const sec = Math.round(ms / 1000)
  return sec < 60 ? `${sec}s` : `${Math.floor(sec / 60)}m${sec % 60}s`
}

// 导出当前筛选后的资产；真机弹原生保存框，mock 走浏览器下载
async function exportAssets(format: 'html' | 'csv') {
  if (!shownAssets.value.length) return
  exporting.value = format
  exportNote.value = ''
  try {
    const saved = await api.ExportAssets(format, shownAssets.value)
    exportNote.value = saved ? `已导出 ${shownAssets.value.length} 条：${saved}` : ''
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
          <button :class="{ active: activeTab === 'assets' }" @click="switchTab('assets')">
            资产列表 <span class="tab-count">{{ assets.length }}</span>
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

      <!-- 资产列表 -->
      <template v-if="activeTab === 'assets'">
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
            <option value="port">按端口</option>
          </select>
          <select v-model="selectedTaskId" title="按任务筛选">
            <option value="">全部任务</option>
            <option v-for="t in tasks" :key="t.taskId" :value="t.taskId">
              {{ fmtTime(t.startedAt).slice(5, 11) }} · {{ t.mode === 'deep' ? '深度' : '快速' }} · {{ t.assetsFound }}条
            </option>
          </select>
          <button class="btn ghost btn-sm" @click="resetFilters">重置</button>
          <div ref="exportWrap" class="export-wrap">
            <button class="btn ghost btn-sm" :title="`导出当前筛选的 ${shownAssets.length} 条资产`"
              :disabled="!shownAssets.length || !!exporting" @click="exportMenuOpen = !exportMenuOpen">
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
          显示 {{ shownAssets.length }} / 共 {{ assets.length }} 条
          <span v-if="exportNote" class="dim">· {{ exportNote }}</span>
        </div>
        <div class="table-wrap">
          <table>
            <thead>
              <tr>
                <th>目标</th><th>协议</th><th>状态</th><th>标题</th>
                <th>服务</th><th>指纹</th><th>最近发现</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="a in shownAssets" :key="a.id">
                <td class="mono">{{ a.host }}:{{ a.port }}</td>
                <td>{{ a.scheme }}</td>
                <td><span v-if="a.scheme === 'tcp'" class="dim">TCP开放</span><span v-else class="status" :class="a.status < 400 ? 'ok' : 'warn'">{{ a.status }}</span></td>
                <td class="title-cell">{{ a.title || '—' }}</td>
                <td>{{ a.server || '—' }}</td>
                <td>
                  <span v-for="f in a.fingerprint" :key="f" class="tag">{{ f }}</span>
                  <span v-if="!a.fingerprint?.length" class="dim">—</span>
                </td>
                <td class="dim">{{ fmtTime(a.lastSeen) }}</td>
              </tr>
              <tr v-if="!shownAssets.length">
                <td colspan="7" class="empty">
                  {{ assets.length ? '没有符合当前筛选条件的资产' : '暂无资产：目标在默认端口（80/443/8080 等）上没有响应 HTTP 的服务，或网络不可达' }}
                </td>
              </tr>
            </tbody>
          </table>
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
</style>
