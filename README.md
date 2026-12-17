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
| 🤖 **AI 分析档位** | 规则指纹 → Ollama 本地模型 → 云 API，三级递进（后两档规划中） |

## 快速开始

### 安装运行

1. 从 [Releases](https://github.com/zhubaoxiang/muster/releases) 下载 `muster.exe`（Windows 10/11，系统自带 WebView2 Runtime）。
2. 双击运行，无需安装依赖或额外配置。
3. 在「目标范围」填入要盘点的资产，例如 `192.168.1.0/24`，点击**开始探测**。
4. 资产出现在下方列表后，可用**导出 ▾**下载 HTML 报告或 CSV。

> 首次使用建议先用快速模式扫一个小程序段熟悉流程；公网目标需先在设置里解锁白名单。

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
- 内容：资产、每轮快照、变更记录、任务审计、设置项，**全部本地**。
- 管理：设置面板内可一键打开数据目录、备份数据库、按时间清理任务与变更。
- 升级：库名历经变更，启动时 older 库会自动迁移到本地新库，资产与设置不丢。

## 技术栈

| 层 | 技术 |
|----|------|
| 桌面壳 | Wails v2（Go + WebView），单实例限制、系统托盘、开机自启 |
| 前端 | Vue 3 + TypeScript + Vite |
| 引擎 | Go 并发流水线：主机发现 → 端口扫描 → Web 探测 → banner 服务识别 → 批量入库 |
| 存储 | modernc/sqlite（纯 Go，无 CGO），WAL + 批量 upsert |
| AI | 规则指纹库 + Ollama / 云 API 接口（规划中） |

## 路线图

- [x] M1：Web 探测 + 规则指纹 + SQLite + UI 全链路打通
- [x] M2：主机发现 + TCP Connect 端口扫描（免 Npcap，支持全端口）+ 任务审计
- [x] M3：搜索筛选、TXT/CSV 导入、HTML/CSV 导出、变更监控、端口集可视化、单实例限制
- [x] M4：TCP banner 真实服务指纹，中文服务名，历史数据回填纠正
- [ ] M5：Ollama 批量打标 + 云 API，异常端口数检测（疑似安全设备代答）
- [ ] M6：nuclei 深度探测 + Agent 决策回注 + 攻击面报告

## 目录结构

<details>
<summary>展开查看</summary>

```
muster/
├── main.go / app.go / data.go / import.go   # Wails 入口与绑定层（扫描/资产/导入/数据管理）
├── ports.go / autostart.go / tray.go        # 端口集、开机自启、系统托盘
├── internal/
│   ├── guard/      # 目标护栏：白名单 + 私网锁定 + 逐 IP 校验
│   ├── engine/     # 探测流水线：发现 → 端口 → Web → banner → 入库
│   ├── ai/         # 规则指纹库 + LLM 档接口
│   ├── store/      # SQLite 存储、快照对比、数据备份与清理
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
