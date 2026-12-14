<script setup lang="ts">
import { computed, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { api, isNativeNow, onProgress } from './services/api'
import type { Asset, AssetChange, Progress, Settings, TaskMeta, Theme } from './types'
import logoLight from './assets/logo.png'
import logoDark from './assets/logo-dark.png'

const settings = ref<Settings>({ whitelist: '', allowPublic: false, maxRate: 200, theme: 'light' })
const showSettings = ref(true)
const theme = ref<Theme>('light')
// 顶栏 logo 随主题切换：浅色主题用深色图形，深色主题用亮色图形
const logoUrl = computed(() => theme.value === 'dark' ? logoDark : logoLight)

// 应用主题到根节点 data-theme（CSS 变量据此切换）+ 原生标题栏
function applyTheme(t: Theme) {
  theme.value = t
  document.documentElement.setAttribute('data-theme', t)
  try { localStorage.setItem('muster-theme', t) } catch (e) {}
  api.SetTheme(t).catch(() => {})
}

// 切换主题并持久化（不覆盖其他设置项）
async function toggleTheme() {
  const next: Theme = theme.value === 'dark' ? 'light' : 'dark'
  applyTheme(next)
  settings.value.theme = next
  try {
    await api.SaveSettings(settings.value)
  } catch (e) {
    errorMsg.value = `保存主题失败: ${e}`
  }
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

// 扫描范围预览：让「实际会扫多少」在点开始前就可见
const scopePreview = computed(() => {
  const lines = form.targets.split('\n').map(t => t.trim()).filter(t => t && !t.startsWith('#'))
  let hosts = 0
  for (const l of lines) {
    const m = l.match(/\/(\d{1,2})$/)
    if (m) {
      const bits = Number(m[1])
      hosts += bits >= 16 ? Math.pow(2, 32 - bits) : 1
    } else {
      hosts += 1
    }
  }
  const parsed = parsePorts(form.ports)
  const fullRange = form.fullRange || parsed.fullRange
  let ports: number
  if (form.mode !== 'deep') {
    ports = parsed.ports.length || 9
  } else if (fullRange) {
    ports = 65535
  } else {
    ports = parsed.ports.length || 100
  }
  return { hosts, ports, combos: hosts * ports, fullRange }
})

const changeLabel: Record<string, string> = { added: '新增', changed: '变更', removed: '下线' }

let unsub: (() => void) | null = null

// 绑定注入是异步的（34115 浏览器桥），轮询检测，就位后重载设置与资产
const isNative = ref(isNativeNow())

onMounted(async () => {
  document.addEventListener('click', onDocClick)
  const poll = setInterval(() => {
    if (isNativeNow() === isNative.value) return
    isNative.value = isNativeNow()
    clearInterval(poll)
    api.GetSettings().then(s => {
      settings.value = s
      form.targets = s.whitelist
      form.allowPublic = s.allowPublic
    }).catch(() => {})
    refreshAssets()
    loadTasks()
    loadChanges()
  }, 500)
  setTimeout(() => clearInterval(poll), 20000)

  try {
    settings.value = await api.GetSettings()
    form.targets = settings.value.whitelist
    form.allowPublic = settings.value.allowPublic
  } catch (e) {
    errorMsg.value = `加载设置失败: ${e}`
  }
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
})

async function saveSettings() {
  settings.value.whitelist = form.targets
  settings.value.allowPublic = form.allowPublic
  settings.value.maxRate = 200
  await api.SaveSettings(settings.value)
  errorMsg.value = ''
}

async function startScan() {
  errorMsg.value = ''
  const targets = form.targets.split('\n').map(t => t.trim()).filter(t => t && !t.startsWith('#'))
  if (targets.length === 0) {
    errorMsg.value = '请填写至少一个目标（IP / CIDR / 域名）'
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
      concurrency: Math.min(form.concurrency, 200),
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
        <img class="logo" :src="logoUrl" alt="Muster" />
        <h1>点兵 · AI 资产测绘</h1>
        <span class="mode-badge" :class="isNative ? 'native' : 'mock'">
          {{ isNative ? '引擎已连接' : '浏览器演示模式' }}
        </span>
      </div>
      <div class="topbar-actions">
        <button class="btn ghost theme-toggle" @click="toggleTheme"
          :title="theme === 'dark' ? '切换到浅色主题' : '切换到深色主题'">
          <span v-if="theme === 'dark'" class="theme-icon">☀</span>
          <span v-else class="theme-icon">☾</span>
          {{ theme === 'dark' ? '浅色' : '深色' }}
        </button>
        <button class="btn ghost" @click="showSettings = !showSettings">
          {{ showSettings ? '收起设置' : '目标与白名单' }}
        </button>
      </div>
    </header>

    <div v-if="showSettings" class="card">
      <h2>目标范围（护栏）</h2>
      <p class="hint">
        每行一个目标，支持 IP、CIDR、域名。默认仅允许私网（10/172.16-31/192.168/127/169.254），
        公网探测需勾选解锁且命中白名单，双重校验在引擎层强制执行。
      </p>
      <textarea v-model="form.targets" rows="4" spellcheck="false"
        placeholder="192.168.1.0/24&#10;10.0.0.5&#10;nas.home.lan"></textarea>
      <div class="row">
        <label class="check">
          <input type="checkbox" v-model="form.allowPublic" />
          解锁公网探测（需白名单命中，默认关闭）
        </label>
        <span class="hint">并发硬顶 200，防止扫瘫内网</span>
      </div>
    </div>

    <div class="card">
      <h2>探测任务</h2>
      <div class="row">
        <label class="check">
          <input type="radio" value="fast" v-model="form.mode" />
          快速（Web 端口直探）
        </label>
        <label class="check" title="先 TCP 探活主机，再做端口扫描，最后对开放端口做 Web 探测；非 HTTP 端口也入库（SSH/SMB/RDP 等）">
          <input type="radio" value="deep" v-model="form.mode" />
          深度（主机发现 + 端口扫描）
        </label>
        <label>端口</label>
        <input v-model="form.ports"
          :placeholder="form.mode === 'deep' ? '留空用内置常用集；支持 8000-8100 范围、all=全端口' : '留空用默认：80,443,8080,8443,8000,8888,9090,7001,9080'" />
        <label class="check" :title="form.mode === 'deep' ? '扫描全部 1-65535 端口，单台主机约 1-3 分钟，有防火墙时更久' : '仅深度模式支持'">
          <input type="checkbox" v-model="form.fullRange" :disabled="form.mode !== 'deep'" />
          全端口 1-65535
        </label>
        <label>并发</label>
        <input class="num" type="number" v-model.number="form.concurrency" min="1" max="200" />
      </div>
      <div class="hint scope">
        本次扫描范围：约 {{ scopePreview.hosts }} 台主机 × {{ scopePreview.ports }} 个端口
        ≈ {{ scopePreview.combos.toLocaleString() }} 次连接
        <span v-if="form.mode === 'deep'">（关闭端口毫秒级返回，被防火墙丢弃的端口每次约 1–2 秒）</span>
        <span v-if="scopePreview.fullRange" class="tag">全端口</span>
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
                <th>Server</th><th>指纹</th><th>最近发现</th>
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
        <div class="hint">每次探测自动对比上一轮快照，只记录新增、内容变化与下线的资产；被取消的探测不产生记录。</div>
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
        <div class="hint">点击任意任务可回到资产列表并筛选该任务的结果。</div>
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
}

.layout { display: flex; flex-direction: column; gap: 12px; padding: 16px; height: 100vh; box-sizing: border-box;
  background: var(--bg); color: var(--text); }
.topbar { display: flex; justify-content: space-between; align-items: center; }
.topbar-actions { display: flex; align-items: center; gap: 8px; }
.brand { display: flex; align-items: center; gap: 10px; }
.brand h1 { font-size: 18px; margin: 0; font-weight: 600; }
.logo { width: 26px; height: 26px; display: inline-block; object-fit: contain; }
.mode-badge { font-size: 12px; padding: 2px 10px; border-radius: 999px; }
.mode-badge.native { background: var(--badge-native-bg); color: var(--badge-native-text); }
.mode-badge.mock { background: var(--badge-mock-bg); color: var(--badge-mock-text); }
.card { background: var(--card-bg); border: 1px solid var(--border); border-radius: 12px; padding: 14px 16px; }
.card.grow { flex: 1; overflow: hidden; display: flex; flex-direction: column; }
.card h2 { font-size: 14px; font-weight: 600; margin: 0 0 8px; }
.hint { font-size: 12px; color: var(--text-dim); margin: 4px 0 8px; }
textarea { width: 100%; box-sizing: border-box; font-family: var(--font-mono, monospace); font-size: 13px; padding: 8px 10px; border: 1px solid var(--border-strong); border-radius: 8px; resize: vertical;
  background: var(--input-bg); color: var(--text); }
input[type="text"], input:not([type]) { flex: 1; font-size: 13px; padding: 6px 10px; border: 1px solid var(--border-strong); border-radius: 8px;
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
.theme-toggle { display: inline-flex; align-items: center; gap: 6px; }
.theme-icon { font-size: 15px; line-height: 1; }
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
.tabs { display: flex; gap: 4px; border-bottom: 1px solid var(--border); margin-bottom: 10px; }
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
