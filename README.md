<div align="center">

<img src="frontend/src/assets/logo.png" alt="点兵 Muster" width="96" height="96" />

# 点兵 · AI 资产测绘

**沙场点兵，盘点自己有多少兵。** 一款本地优先、开箱即用的内网资产测绘桌面工具——把散落在网络里的主机、端口与服务，变成一张清晰可控的资产清单。

[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Vue 3](https://img.shields.io/badge/Vue-3-4FC08D?logo=vue.js&logoColor=white)](https://vuejs.org/)
[![Wails](https://img.shields.io/badge/Wails-v2-FF6B35)](https://wails.io/)
[![Platform](https://img.shields.io/badge/Platform-Windows%2010%2F11-0078D6?logo=windows&logoColor=white)](https://www.microsoft.com/)
[![SQLite](https://img.shields.io/badge/Storage-SQLite-003B57?logo=sqlite&logoColor=white)](https://sqlite.org/)

> ⚠️ 仅用于**自有资产**或已获**书面授权**的目标。使用前请阅读[免责声明](#免责声明)。

</div>

---

## 为什么要点兵

做资产盘点，命令行工具门槛高、结果散落；商业平台又重又贵、数据还得上云。点兵想做的是中间那个刚刚好的位置：

- **装上就能用** —— 单个 exe，无需 Python / Npcap / 数据库服务，双击即开。
- **数据只在本地** —— SQLite 单文件存储，资产、快照、任务历史全留在这台机器上。
- **不会扫瘫内网** —— 白名单 + 私网锁定 + 并发上限，三重护栏在引擎层强制生效。
- **看得懂的结果** —— 中文服务名、真实服务指纹、变更记录、一键导出报告。

## 界面预览

<details open>
<summary><b>资产总览</b> —— 目标范围、探测任务与实时资产列表</summary>

![资产总览](docs/screenshots/dashboard.png)

</details>

<details>
<summary><b>设置面板</b> —— 端口集可视化配置、主题、系统行为与数据管理</summary>

![设置面板](docs/screenshots/settings.png)

</details>

## 核心能力

| 能力 | 说明 |
|------|------|
| 🎯 **灵活目标输入** | 单 IP、CIDR 网段、点分掩码、IP 范围、域名，支持 TXT / CSV 批量导入 |
| ⚡ **双模式探测** | 快速模式直探 Web 端口；深度模式先主机发现、再端口扫描、最后服务识别，支持全端口 1–65535 |
| 🔎 **真实服务指纹** | 对开放端口抓取 TCP banner，识别 OpenSSH、Redis、MySQL 等真实服务与版本，而非只显示端口号 |
| 🛡️ **安全护栏** | 默认仅私网；公网探测需「设置解锁 + 请求勾选」双重确认，域名与重定向均逐跳校验 |
| 🔀 **变更监控** | 每轮探测自动对比快照，新增 / 变更 / 下线一目了然，被取消的任务不产生记录 |
| 🔍 **检索与筛选** | 按主机、端口、标题、指纹、任务 ID 搜索，叠加协议 / 状态 / 排序多维过滤 |
| 📤 **一键导出** | 筛选结果导出为 HTML 报告（可打印）或 CSV 表格（Excel 直接打开，中文不乱码） |
| ⚙️ **端口集可视化** | 勾选启用 / 禁用内置端口、添加自定义端口与服务名，按端口或名称快速搜索 |
| 🤖 **AI 兜底打标** | 规则零命中的灰色目标批量送 LLM 识别，结论自动沉淀为规则，同类特征下次零成本命中 |
| 🕵️ **自主补探智能体** | 对单条资产多轮「规划 → 调工具 → 观察」自主补探，输出结构化研判报告（结论/等级/处置建议/逐轮证据） |
| 🧩 **多协议模型配置** | 支持 OpenAI 兼容 / Ollama 原生 / Anthropic Messages，可配上下文窗口、最大输出 token、温度与超时，一键测试连接 |
| 🏷️ **业务标注** | 为资产业务分组、责任人、重要度与备注，重扫不覆盖 |
| 📊 **概览大盘** | 资产趋势、风险分布、服务与开放端口榜单，一屏掌握全局 |
| ⚠️ **风险视角** | 内置规则识别数据库 / Redis / Docker API 暴露、管理后台、登录入口等风险，支持按等级筛选 |
| ⏰ **定时巡检** | 按周期自动扫描，发现新增 / 变更 / 下线时推送系统通知 |

## AI 智能体是怎么工作的

点兵不是把模型当一次性标签器，而是「规则先行 + 模型兜底 + 自主补探」三段闭环：

| 阶段 | 做什么 | 成本 |
|------|--------|------|
| **规则指纹** | 内置 20+ Web 指纹与 TCP banner 规则，毫秒级命中 | 零成本 |
| **LLM 兜底** | 仅规则识别不出的灰色目标（每批 32 条）交给模型打标，置信度 ≥ 0.6 的标签回填资产并沉淀进 `ai_rules` 规则库 | 仅灰色目标 |
| **自主补探** | 对单条资产多轮「规划 → 调工具 → 观察 → 结论」，自主决定下一步探什么，输出结构化研判报告 | 按需触发 |

**自主补探的护栏**：模型只能调用四个受控工具——`probe_port`、`http_probe`、`query_asset`、`related_assets`。每一次网络动作与 HTTP 重定向都要通过目标白名单校验，路径禁止 `..`，最多 3 轮，模型无法自由决定扫谁。

**模型配置**：设置页「AI 模型配置」默认启用，默认连接本机 Ollama（`http://127.0.0.1:11434/v1` + `qwen2.5:7b`），资产数据不出内网；也可切换 OpenAI 兼容云 API 或 Anthropic Messages 协议。支持上下文窗口、最大输出 token、温度、单次超时等参数，点「测试连接」即可校验。模型不可用时自动降级回规则，不阻塞扫描任务。

## 快速开始

### 安装运行

1. 从 [Releases](https://github.com/zhubaoxiang/muster/releases) 下载 `muster.exe`（Windows 10/11，系统自带 WebView2 Runtime）。
2. 双击运行，无需安装依赖或额外配置。
3. 在「目标范围」填入要盘点的资产，例如 `192.168.1.0/24`，点击**开始探测**。
4. 资产出现在下方列表后，可用**导出 ▾**下载 HTML 报告或 CSV。

> 首次使用建议先用快速模式扫一个小程序段熟悉流程；公网目标需先在设置里解锁白名单；资产列表目标列点 `✦` 可对单条资产发起 AI 深度研判。

### 配置 AI 模型

AI 能力默认启用，开箱默认连本机 Ollama。装好后在**设置 → AI 模型配置**点「测试连接」确认即可：

```bash
ollama pull qwen2.5:7b
ollama serve
```

也可以改用 OpenAI 兼容云 API 或 Anthropic Messages：切换协议后填服务地址、模型名与 API 密钥，按模型能力设置上下文窗口与最大输出 token。没装模型时扫描照常进行——灰色目标识别会自动降级回规则，不影响主流程。

### 从源码构建

```bash
# 环境：Go 1.26+ / Node 18+ / Wails CLI
go install github.com/wailsapp/wails/v2/cmd/wails@latest

cd muster
go mod tidy
wails dev        # 开发模式：前端热更新 + 引擎直连
wails build      # 出包：build/bin/muster.exe（前端已内嵌，单文件分发）
```

前端也可脱离 Go 独立开发 UI（浏览器演示模式，右上角有标识）：

```bash
cd frontend && npm install && npm run dev   # http://localhost:5173
```

## 数据存储

- 位置：`%AppData%\muster\muster.db`（SQLite 单文件，WAL 模式）。
- 内容：资产、每轮快照、变更记录、任务审计、AI 规则沉淀、设置项，**全部本地**。
- 管理：设置面板内可一键打开数据目录、备份数据库、按时间清理任务与变更。
- 升级：库名历经变更，启动时 older 库会自动迁移到本地新库，资产与设置不丢。

## 技术栈

| 层 | 技术 |
|----|------|
| 桌面壳 | Wails v2（Go + WebView），单实例限制、系统托盘、开机自启 |
| 前端 | Vue 3 + TypeScript + Vite |
| 引擎 | Go 并发流水线：主机发现 → 端口扫描 → Web 探测 → banner 服务识别 → 批量入库 |
| 存储 | modernc/sqlite（纯 Go，无 CGO），WAL + 批量 upsert |
| AI | 规则指纹（内置 + 沉淀规则）+ OpenAI 兼容 / Ollama / Anthropic 多协议客户端 + 多轮补探 Agent（guard 受控工具） |

## 路线图

- [x] M1：Web 探测 + 规则指纹 + SQLite + UI 全链路打通
- [x] M2：主机发现 + TCP Connect 端口扫描（免 Npcap，支持全端口）+ 任务审计
- [x] M3：搜索筛选、TXT/CSV 导入、HTML/CSV 导出、变更监控、端口集可视化、单实例限制
- [x] M4：TCP banner 真实服务指纹，中文服务名，历史数据回填纠正
- [x] M5：风险视角、概览大盘、业务标注、定时巡检 + 变更告警、服务端分页查询
- [x] M6：LLM 兜底打标（Ollama / 云 API）+ 规则沉淀 + 多协议模型配置 + 自主补探智能体
- [ ] M7：异常端口数检测（疑似安全设备代答）+ 攻击面报告导出
- [ ] M8：nuclei 深度探测 + Agent 决策回注

## 目录结构

<details>
<summary>展开查看</summary>

```
muster/
├── main.go / app.go / data.go / import.go   # Wails 入口与绑定层（扫描/资产/导入/数据管理）
├── features.go / schedule.go                # AI 研判/学习规则、大盘与风险、定时巡检
├── ports.go / autostart.go / tray.go        # 端口集、开机自启、系统托盘
├── internal/
│   ├── guard/      # 目标护栏：白名单 + 私网锁定 + 逐 IP 校验
│   ├── engine/     # 探测流水线：发现 → 端口 → Web → banner → 入库
│   ├── ai/         # 规则指纹库 + 多协议 LLM 客户端（兜底打标/规则沉淀）
│   ├── agent/      # 自主补探智能体：受控工具 + 多轮规划/观察循环
│   ├── store/      # SQLite 存储、快照对比、服务端分页查询、规则库与数据清理
│   ├── targets/    # 目标解析（CIDR / 掩码 / IP 范围 / 域名）
│   └── model/      # 共享类型与中文服务名映射
├── frontend/       # Vue 3 + Vite + TS（含 Wails 绑定与浏览器 mock）
├── build/          # 应用图标与 Windows 打包资源
├── tools/dbdump/   # 诊断工具：任务审计 / 资产分布 / 设置
└── docs/screenshots/  # README 产品截图
```

</details>

## 免责声明

> 本节为使用本软件的法律前提。下载、安装、运行本软件，即视为已完整阅读并同意以下全部条款。

1. **授权范围**：本软件仅限用于探测**自有资产**，或已取得目标所有者**书面授权**的资产。未获授权，不得使用。
2. **使用者责任**：使用者须自行确认探测行为符合所在地法律法规。在中国大陆，未经授权扫描、探测、侵入他人网络或计算机信息系统，可能违反《中华人民共和国网络安全法》《中华人民共和国刑法》第二百八十五条、第二百八十六条等规定，情节严重的须承担刑事责任。
3. **风险自担**：本软件会主动发起网络连接与探测请求，可能造成目标服务响应变慢、连接数升高、触发日志与告警；极端情况下（目标设备自身存在缺陷、链路带宽受限、防护设备误判等）**可能导致网络拥塞、服务中断甚至瘫痪**。使用者应在使用前自行评估影响，控制并发与频率，避开业务高峰。
4. **责任免除**：**因下载、使用或无法使用本软件而直接或间接导致的任何后果——包括但不限于违法行为的法律责任与行政处罚、网络中断或瘫痪、数据丢失或损坏、业务停滞、第三方索赔、商誉损失——均由使用者自行承担。作者及贡献者不承担任何法律、经济或连带责任，亦不提供任何形式的担保或技术支持承诺。**
5. **软件现状**：本软件按「现状」（AS IS）提供，不附带任何明示或暗示的担保，包括但不限于适销性、特定用途适用性与无侵权担保。
6. **条款变更**：作者保留随时修改本声明的权利，恕不另行通知，以仓库最新版本为准。

---

<div align="center">

**MIT License** © 2026 baoxiang ·自研代码无第三方传染问题（Wails MIT / modernc/sqlite BSD）。

</div>
