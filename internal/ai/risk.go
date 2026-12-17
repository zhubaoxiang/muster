package ai

import (
	"fmt"
	"sort"
	"strings"

	"muster/internal/model"
)

// 风险规则：基于端口、服务名、指纹、标题对资产做本地规则判定。
// 纯规则、零依赖、毫秒级；不主动探测，只解释已采集的数据，避免误报扩大化。

type riskRule struct {
	level   string // high / medium / low
	title   string
	detail  string
	match   func(a model.Asset) bool
}

// sensitivePorts 数据库 / 缓存 / 消息队列等敏感服务端口 → 暴露即高危。
var sensitivePorts = map[int]struct {
	name   string
	advice string
}{
	3306: {"MySQL 数据库", "确认是否必须对外，限制来源 IP 并启用强密码"},
	5432: {"PostgreSQL 数据库", "确认是否必须对外，限制来源 IP 并启用强密码"},
	1433: {"MSSQL 数据库", "确认是否必须对外，限制来源 IP 并启用强密码"},
	1521: {"Oracle 数据库", "确认是否必须对外，限制来源 IP 并启用强密码"},
	27017: {"MongoDB 数据库", "MongoDB 默认无认证，务必限制来源并开启鉴权"},
	6379: {"Redis 缓存", "Redis 默认无认证，务必限制来源并开启鉴权"},
	11211: {"Memcached 缓存", "默认无认证且可被放大攻击，限制来源并关闭 UDP"},
	9200: {"Elasticsearch", "默认无认证，限制来源并开启安全特性"},
	9042: {"Cassandra 数据库", "限制来源 IP 并开启鉴权"},
	5984: {"CouchDB 数据库", "默认存在管理员弱口令风险，检查鉴权配置"},
	2181: {"ZooKeeper", "默认无认证，限制来源 IP"},
	2379: {"etcd", "默认无认证，限制来源并开启 TLS/鉴权"},
	2375: {"Docker Remote API", "未授权可接管主机，立即关闭或限制来源"},
	10250: {"Kubelet API", "未授权可读取容器信息，检查鉴权配置"},
}

// adminPorts 管理后台类端口 → 中危（暴露面，需关注）。
var adminPorts = map[int]string{
	8080: "HTTP 备用/管理端口", 8443: "HTTPS 备用/管理端口",
	7001: "WebLogic 管理台", 7002: "WebLogic 管理台",
	8161: "ActiveMQ 管理台", 15672: "RabbitMQ 管理台",
	8500: "Consul 管理界面", 8649: "Ganglia 监控",
	8787: "Spark UI", 8983: "Solr 管理台",
	9000: "管理端口", 9090: "管理端口", 10000: "管理端口",
	50070: "HDFS 管理界面", 18080: "管理端口",
}

// EvaluateAsset 对单条资产返回全部命中的风险发现（可多条）。
func EvaluateAsset(a model.Asset) []model.RiskFinding {
	var out []model.RiskFinding
	add := func(level, title, detail, evidence string, tags ...string) {
		out = append(out, model.RiskFinding{
			Host: a.Host, Port: a.Port, Scheme: a.Scheme,
			Level: level, Title: title, Detail: detail,
			Evidence: evidence, Tags: tags,
		})
	}

	fpText := strings.ToLower(strings.Join(a.Fingerprint, " "))
	server := strings.ToLower(a.Server)
	title := strings.ToLower(a.Title)
	blob := fpText + " " + server + " " + title

	// 规则1：敏感服务端口暴露
	if s, ok := sensitivePorts[a.Port]; ok {
		add("high", s.name+"暴露", "该服务端口对外可达。"+s.advice,
			fmt.Sprintf("端口 %d", a.Port), s.name, "敏感服务")
	}

	// 规则2：指纹/服务名命中敏感组件（即便端口被改）
	for name, advice := range map[string]string{
		"redis":    "未授权访问风险，检查鉴权与来源限制",
		"mysql":    "检查是否允许空口令与远程 root 登录",
		"mongodb":  "默认无认证，检查鉴权配置",
		"elasticsearch": "默认无认证，检查安全特性",
		"docker":   "Docker API 未授权可接管主机，立即加固",
		"kibana":   "Kibana 常无鉴权，限制来源",
		"jenkins":  "检查是否开启匿名访问与弱口令",
		"grafana":  "检查默认口令 admin/admin",
		"nacos":    "Nacos 历史上存在未授权漏洞，检查鉴权",
		"harbor":   "检查默认口令与未授权漏洞",
	} {
		if strings.Contains(blob, name) {
			add("high", strings.ToUpper(name[:1])+name[1:]+" 暴露",
				"指纹识别到 "+name+"。"+advice, a.Server+" "+strings.Join(a.Fingerprint, ","), name)
			break // 同端口只报一次组件命中，避免刷屏
		}
	}

	// 规则3：管理后台暴露（中危）
	if s, ok := adminPorts[a.Port]; ok {
		add("medium", "管理后台暴露", s+"对外可达，建议限制来源或置于内网。",
			fmt.Sprintf("端口 %d", a.Port), "管理后台")
	}

	// 规则4：登录表单（低危提示，仅在有管理面意义时）
	if strings.Contains(fpText, "login-form") &&
		(a.Port == 8080 || a.Port == 8443 || a.Port == 80 || a.Port == 443) {
		add("low", "存在登录入口", "发现 Web 登录表单，确认是否为管理后台并加固口令策略。",
			strings.Join(a.Fingerprint, ","), "登录入口")
	}

	return out
}

// EvaluateAssets 批量评估，按风险等级排序（high > medium > low），同等级按主机:端口。
func EvaluateAssets(assets []model.Asset) []model.RiskFinding {
	var out []model.RiskFinding
	// 主机人工标注为「忽略」语义时不参与：importance=low 仍评估，仅空值不特殊处理。
	for _, a := range assets {
		out = append(out, EvaluateAsset(a)...)
	}
	order := map[string]int{"high": 0, "medium": 1, "low": 2}
	sort.SliceStable(out, func(i, j int) bool {
		oi, oj := order[out[i].Level], order[out[j].Level]
		if oi != oj {
			return oi < oj
		}
		if out[i].Host != out[j].Host {
			return out[i].Host < out[j].Host
		}
		return out[i].Port < out[j].Port
	})
	return out
}

// AttachRisk 把风险等级与标签回填到资产上（用于列表高亮），不修改数据库。
func AttachRisk(assets []model.Asset) []model.Asset {
	out := make([]model.Asset, len(assets))
	copy(out, assets)
	for i := range out {
		findings := EvaluateAsset(out[i])
		level := ""
		tags := make([]string, 0)
		for _, f := range findings {
			if level == "" || orderLevel(f.Level) < orderLevel(level) {
				level = f.Level
			}
			for _, t := range f.Tags {
				tags = append(tags, t)
			}
		}
		out[i].RiskLevel = level
		out[i].RiskTags = tags
	}
	return out
}

func orderLevel(l string) int {
	switch l {
	case "high":
		return 0
	case "medium":
		return 1
	case "low":
		return 2
	default:
		return 3
	}
}

// SummarizeRisk 统计风险等级分布。
func SummarizeRisk(findings []model.RiskFinding) model.RiskSummary {
	var s model.RiskSummary
	for _, f := range findings {
		switch f.Level {
		case "high":
			s.High++
		case "medium":
			s.Medium++
		case "low":
			s.Low++
		}
	}
	s.Total = s.High + s.Medium + s.Low
	return s
}
