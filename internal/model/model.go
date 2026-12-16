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

// Asset 单条资产记录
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
	CloseToTray    bool `json:"closeToTray"`    // 关闭窗口时最小化到托盘（false = 直接退出）
	NotifyOnFinish bool `json:"notifyOnFinish"` // 扫描结束发送系统通知
	AutoStart      bool `json:"autoStart"`      // 开机自动启动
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
