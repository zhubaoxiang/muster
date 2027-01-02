package model

import "time"

// ScanRequest 前端下发的扫描任务
type ScanRequest struct {
	Targets     []string `json:"targets"`     // IP / CIDR / 域名
	Ports       []int    `json:"ports"`       // 端口列表，空则按模式用默认集
	Concurrency int      `json:"concurrency"` // 并发数，上限 200
	AllowPublic bool     `json:"allowPublic"` // 是否允许公网目标（默认 false，仅私网）
	Mode        string   `json:"mode"`        // "fast"=Web 端口直探（默认）；"deep"=主机发现+端口扫描+Web 探测
	FullRange   bool     `json:"fullRange"`   // deep 模式下扫描全部 1-65535 端口
}

// Asset 单条资产记录。
// Group/Owner/Importance/Note 是人工标注字段：由用户在资产表编辑，扫描 upsert 时
// 不覆盖（见 store.UpsertAssets），保证每次重扫后业务语义不丢。
type Asset struct {
	ID          int64     `json:"id"`
	Host        string    `json:"host"`
	Port        int       `json:"port"`
	Scheme      string    `json:"scheme"`
	Status      int       `json:"status"`
	Title       string    `json:"title"`
	Server      string    `json:"server"`
	Fingerprint []string  `json:"fingerprint"`
	TaskID      string    `json:"taskId"`
	FirstSeen   time.Time `json:"firstSeen"`
	LastSeen    time.Time `json:"lastSeen"`

	// 人工业务标注
	Group      string `json:"group"`      // 业务分组，如「生产集群」「办公网」
	Owner      string `json:"owner"`      // 责任人
	Importance string `json:"importance"` // 重要度：critical / high / medium / low / ""（未标注）
	Note       string `json:"note"`       // 备注

	// RiskLevel/RiskTags 由风险规则实时计算，不入库（列表/大盘查询时填充）
	RiskLevel string   `json:"riskLevel,omitempty"` // high / medium / low / ""
	RiskTags  []string `json:"riskTags,omitempty"`
	AIScore   int      `json:"aiScore"` // AI 风险评分 0-100，-1 表示尚未评分
}

// AssetRiskScore AI 对单条资产的综合风险评分与研判结论（入库持久化）。
type AssetRiskScore struct {
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Scheme    string `json:"scheme"`
	Score     int    `json:"score"`     // 0-100
	Level     string `json:"level"`     // critical / high / medium / low / none
	Reason    string `json:"reason"`    // 一句话评分理由
	Advice    string `json:"advice"`    // 处置建议
	Evidence  string `json:"evidence"`  // 判定依据（服务/指纹/风险标签）
	RuleLevel string `json:"ruleLevel"` // 规则基线等级，便于对比 AI 是否调整
	Model     string `json:"model"`     // 评分来源模型名；规则降级时为 "rule"
	ScoredAt  string `json:"scoredAt"`
}

// AssetMeta 人工标注的可更新字段（与 Asset 的标注子集对应）
type AssetMeta struct {
	Group      string `json:"group"`
	Owner      string `json:"owner"`
	Importance string `json:"importance"`
	Note       string `json:"note"`
}

// AssetQuery 资产列表查询参数：筛选、排序、分页全部下推到数据库执行，
// 避免资产量大时一次把全表返回前端。
type AssetQuery struct {
	Keyword  string `json:"keyword"`  // 模糊匹配主机/端口/协议/标题/服务/指纹/任务ID
	TaskID   string `json:"taskId"`   // 按任务筛选，空 = 全部
	Protocol string `json:"protocol"` // all / http / https / tcp
	Status   string `json:"status"`   // all / ok / warn
	Sort     string `json:"sort"`     // recent / host / port
	Page     int    `json:"page"`     // 页码，从 1 开始
	PageSize int    `json:"pageSize"` // 每页条数，默认 50，上限 200
}

// AssetPage 资产列表分页结果。
type AssetPage struct {
	Items    []Asset `json:"items"`
	Total    int     `json:"total"`    // 符合筛选条件的总条数（不受分页影响）
	Page     int     `json:"page"`
	PageSize int     `json:"pageSize"`
}

// AssetChange 资产变更记录：本轮扫描对比上一轮快照产生的 diff。
// ChangeType: added（新发现）/ changed（指纹、标题、状态等变化）/ removed（扫描范围内消失）。
type AssetChange struct {
	ID         int64     `json:"id"`
	TaskID     string    `json:"taskId"`
	ChangeType string    `json:"changeType"`
	Host       string    `json:"host"`
	Port       int       `json:"port"`
	Scheme     string    `json:"scheme"`
	Detail     string    `json:"detail"`
	DetectedAt time.Time `json:"detectedAt"`
}

// Progress 实时进度事件
type Progress struct {
	TaskID  string `json:"taskId"`
	Stage   string `json:"stage"`
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Found   int    `json:"found"`
	Current string `json:"current"`
	Error   string `json:"error,omitempty"`
}

// TaskMeta 任务审计记录：每次任务的实际扫描范围与结果统计，用于事后核查
type TaskMeta struct {
	TaskID      string    `json:"taskId"`
	Mode        string    `json:"mode"`        // fast / deep
	FullRange   bool      `json:"fullRange"`   // 是否全端口
	PortCount   int       `json:"portCount"`   // 实际扫描的端口数
	HostsAlive  int       `json:"hostsAlive"`  // 存活主机数（fast 模式 = 解析后目标数）
	PortsOpen   int       `json:"portsOpen"`   // 发现的开放端口数（fast 模式 = -1 不适用）
	AssetsFound int       `json:"assetsFound"` // 入库资产数
	StartedAt   time.Time `json:"startedAt"`
	FinishedAt  time.Time `json:"finishedAt"`
}

// ImportResult 目标范围文件导入结果
type ImportResult struct {
	File    string   `json:"file"`    // 文件名（不含路径，仅用于回显）
	Targets []string `json:"targets"` // 解析并去重后的目标（归一化书写形式）
	Total   int      `json:"total"`   // 有效目标条数
	Skipped []string `json:"skipped"` // 无法识别的行（最多列出前 20 条）
}

// Settings 持久化配置（白名单、扫描默认值、系统行为等）
type Settings struct {
	Whitelist   string `json:"whitelist"`   // 换行分隔的目标列表（托盘扫描也用它）
	AllowPublic bool   `json:"allowPublic"` // 公网解锁开关
	MaxRate     int    `json:"maxRate"`     // 全局并发硬顶
	Theme       string `json:"theme"`       // 界面主题：light / dark，空值按 light 处理（兼容老库）

	// 扫描默认值：启动时与托盘扫描使用
	DefaultMode        string `json:"defaultMode"`        // fast / deep
	DefaultConcurrency int    `json:"defaultConcurrency"` // 表单默认并发，不超过 MaxRate
	DefaultPorts       string `json:"defaultPorts"`       // 快速模式默认端口，空则用内置默认集

	// 端口集自定义：在内置端口集基础上禁用/添加，留空表示完全用内置
	FastPorts PortSelection `json:"fastPorts"` // 快速模式端口集
	DeepPorts PortSelection `json:"deepPorts"` // 深度模式端口集

	// 系统行为
	CloseToTray       bool `json:"closeToTray"`       // 关闭窗口时最小化到托盘（false = 直接退出）
	NotifyOnFinish    bool `json:"notifyOnFinish"`    // 扫描结束发送系统通知
	AutoStart         bool `json:"autoStart"`         // 开机自动启动
	NotifyOnChanges   bool `json:"notifyOnChanges"`   // 发现资产变更时单独发送系统通知
	ScheduleEnabled   bool   `json:"scheduleEnabled"`   // 定时巡检开关
	ScheduleIntervalH int    `json:"scheduleIntervalH"` // 巡检周期（小时），范围 1-720
	ScheduleMode      string `json:"scheduleMode"`      // 巡检模式：fast / deep

	// AI 模型配置（核心能力，默认启用；本地 Ollama / OpenAI 兼容 / Anthropic）
	AI AISettings `json:"ai"`
}

// AISettings LLM 分析配置。默认指向本机 Ollama，资产数据不出本机。
type AISettings struct {
	EnableLLM     bool    `json:"enableLLM"`     // 固定启用（保留字段兼容历史配置）
	Protocol      string  `json:"protocol"`      // 协议：openai / ollama / anthropic
	Endpoint      string  `json:"endpoint"`      // 服务地址，如 http://127.0.0.1:11434/v1
	Model         string  `json:"model"`         // 模型名，如 qwen2.5:7b
	APIKey        string  `json:"apiKey"`        // 云 API 密钥；本地 Ollama 留空
	ContextWindow int     `json:"contextWindow"` // 上下文窗口（token），用于输入预算裁剪
	MaxTokens     int     `json:"maxTokens"`     // 最大输出 token
	Temperature   float64 `json:"temperature"`   // 采样温度 0-1，默认 0.1
	TimeoutS      int     `json:"timeoutS"`      // 单次请求超时（秒），范围 3-120
}

// LearnedRule LLM 识别结论沉淀成的规则，下次同类特征直接走规则零成本命中。
type LearnedRule struct {
	ID         int64   `json:"id"`
	Signal     string  `json:"signal"`     // 归一化特征（server / title / body 片段）
	Label      string  `json:"label"`      // 识别出的标签
	Confidence float64 `json:"confidence"` // 置信度
	Hits       int     `json:"hits"`       // 命中/复用次数
	Source     string  `json:"source"`     // llm / manual
	CreatedAt  string  `json:"createdAt"`
}

// AgentReport 自主补探 Agent 的结构化研判结论。
type AgentReport struct {
	Target         string   `json:"target"`
	Summary        string   `json:"summary"`        // 一句话结论
	Level          string   `json:"level"`          // high / medium / low / info
	Recommendation string   `json:"recommendation"` // 处置建议
	Evidence       []string `json:"evidence"`       // 研判依据（含工具观测结果）
	Rounds         int      `json:"rounds"`         // 实际执行的决策轮次
	Model          string   `json:"model"`
	GeneratedAt    string   `json:"generatedAt"`
}

// DashboardStats 可视化大盘的聚合数据，一次查询返回。
type DashboardStats struct {
	TotalAssets   int            `json:"totalAssets"`   // 资产总数
	TotalHosts    int            `json:"totalHosts"`    // 去重主机数
	TotalPorts    int            `json:"totalPorts"`    // 去重端口数
	SchemeDist    []NameCount    `json:"schemeDist"`    // 协议分布
	TopPorts      []NameCount    `json:"topPorts"`      // 端口 Top N
	TopServers    []NameCount    `json:"topServers"`    // 服务 Top N
	TopGroups     []NameCount    `json:"topGroups"`     // 业务分组分布
	RiskDist      []NameCount    `json:"riskDist"`      // 风险等级分布
	ImportanceDist []NameCount   `json:"importanceDist"` // 重要度分布
	ChangeTrend   []DayCount     `json:"changeTrend"`   // 近 N 天变更趋势
	TaskTrend     []DayCount     `json:"taskTrend"`     // 近 N 天扫描任务趋势
	RecentChanges int            `json:"recentChanges"` // 近 7 天变更数
}

// NameCount 名称-计数对，用于各类分布/排行。
type NameCount struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// DayCount 日期-计数对，用于趋势图。
type DayCount struct {
	Day   string `json:"day"`   // YYYY-MM-DD
	Count int    `json:"count"`
}

// RiskFinding 单条风险发现（基于资产规则的高危识别）。
type RiskFinding struct {
	ID       int64    `json:"id"`
	Host     string   `json:"host"`
	Port     int      `json:"port"`
	Scheme   string   `json:"scheme"`
	Level    string   `json:"level"`    // high / medium / low
	Title    string   `json:"title"`    // 风险标题，如「数据库服务暴露」
	Detail   string   `json:"detail"`   // 说明与建议
	Evidence string   `json:"evidence"` // 判定依据（服务/指纹/标题）
	Tags     []string `json:"tags"`
}

// RiskSummary 风险概览统计。
type RiskSummary struct {
	High   int `json:"high"`
	Medium int `json:"medium"`
	Low    int `json:"low"`
	Total  int `json:"total"`
}

// ScheduleStatus 定时巡检运行状态。
type ScheduleStatus struct {
	Enabled   bool   `json:"enabled"`
	IntervalH int    `json:"intervalH"` // 当前周期（小时）
	Mode      string `json:"mode"`      // fast / deep
	NextRun   string `json:"nextRun"`   // 下一次预计执行时间（RFC3339），空表示未排队
	LastError string `json:"lastError"` // 最近一次调度错误
}

// PortSelection 端口集的用户自定义。
// Disabled 是从内置集里禁用的端口，Extra 是额外添加的端口（可含内置集里没有的，并可自带服务名）。
// 最终端口 = （内置集 ∪ Extra）− Disabled。空值表示完全使用内置集。
type PortSelection struct {
	Disabled []int      `json:"disabled"`
	Extra    []PortInfo `json:"extra"`
}

// PortInfo 端口及其中文服务名，用于设置页可视化展示。
type PortInfo struct {
	Port int    `json:"port"`
	Name string `json:"name"`
}

// BuiltinPorts 内置端口集（快速/深度），供设置页展示为清单。
type BuiltinPorts struct {
	Fast []PortInfo `json:"fast"`
	Deep []PortInfo `json:"deep"`
}

// DataInfo 数据库位置与大小（设置页展示与备份用）
type DataInfo struct {
	Path      string `json:"path"`
	SizeBytes int64  `json:"sizeBytes"`
}

// CleanupOptions 历史数据清理选项
type CleanupOptions struct {
	OlderThanDays int  `json:"olderThanDays"` // >0 时清理更早的任务与变更记录
	RemoveOffline bool `json:"removeOffline"` // 清理已判定下线（最后变更为 removed）的资产
}

// CleanupResult 清理结果统计
type CleanupResult struct {
	Tasks         int `json:"tasks"`
	Changes       int `json:"changes"`
	OfflineAssets int `json:"offlineAssets"`
}

// DefaultPorts 首期 Web 探测默认端口集
var DefaultPorts = []int{80, 443, 8080, 8443, 8000, 8888, 9090, 7001, 9080}
