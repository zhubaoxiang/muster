package model

import "sort"

// serviceNameCNTable 端口 → 中文服务名的映射。
// tcp 服务没有 HTTP Server 响应头，用可识别的服务名填充 Server 列。
// 此表放在 model 包，供 engine（新扫描回填）与 store（历史数据回填）共用，保持单一真相源。
var serviceNameCNTable = map[int]string{
	21: "FTP 文件传输", 22: "SSH 远程登录", 23: "Telnet 远程登录",
	25: "SMTP 邮件传输", 53: "DNS 域名解析", 80: "HTTP 网页服务",
	81: "HTTP 备用端口", 88: "Kerberos 认证", 110: "POP3 邮件接收",
	111: "RPCBind 服务", 135: "MSRPC 服务", 139: "NetBIOS 服务",
	143: "IMAP 邮件接收", 443: "HTTPS 网页服务", 445: "SMB 文件共享",
	514: "Syslog 日志服务", 515: "LPD 打印服务", 587: "SMTP 邮件提交",
	631: "IPP 打印服务", 636: "LDAPS 安全目录", 873: "Rsync 同步服务",
	993: "IMAPS 安全邮件", 995: "POP3S 安全邮件", 1080: "SOCKS 代理",
	1099: "Java RMI", 1194: "OpenVPN", 1433: "MSSQL 数据库",
	1521: "Oracle 数据库", 1883: "MQTT 消息服务", 2049: "NFS 文件共享",
	2181: "ZooKeeper 协调服务", 2375: "Docker 远程 API", 2379: "etcd 服务",
	3128: "HTTP 代理", 3268: "LDAP 全局编录", 3306: "MySQL 数据库",
	3389: "RDP 远程桌面", 3690: "SVN 版本控制", 4444: "未知服务",
	5000: "应用服务", 50000: "DB2 数据库", 5432: "PostgreSQL 数据库",
	5555: "ADB 调试服务", 5666: "NRPE 监控代理", 5900: "VNC 远程桌面",
	5984: "CouchDB 数据库", 5985: "WinRM 管理服务", 6379: "Redis 缓存服务",
	6443: "Kubernetes API", 6666: "应用服务", 7001: "WebLogic 应用服务",
	7002: "WebLogic HTTPS", 7077: "Spark Master", 8000: "HTTP 备用端口",
	8001: "HTTP 备用端口", 8008: "HTTP 备用端口", 8009: "AJP 连接服务",
	8010: "HTTP 备用端口", 8020: "HTTP 备用端口", 8042: "K8s 仪表盘",
	8060: "HTTP 备用端口", 8069: "Odoo ERP", 8080: "HTTP 备用端口",
	8081: "HTTP 备用端口", 8083: "HTTP 备用端口", 8088: "HTTP 备用端口",
	8089: "HTTP 备用端口", 8090: "HTTP 备用端口", 8161: "ActiveMQ 管理界面",
	8180: "Tomcat 备用端口", 8443: "HTTPS 备用端口", 8500: "Consul 服务发现",
	8649: "Ganglia 监控", 8686: "GlassFish 管理", 8787: "Spark UI",
	8888: "HTTP 备用端口", 8983: "Solr 搜索服务", 9000: "应用服务",
	9001: "应用服务", 9002: "应用服务", 9042: "Cassandra 数据库",
	9090: "应用服务", 9092: "Kafka 消息服务", 9100: "打印机服务",
	9200: "Elasticsearch 搜索服务", 9300: "ES 节点通信", 9418: "Git 版本控制",
	9443: "HTTPS 备用端口", 9595: "应用服务", 9999: "应用服务",
	10000: "应用服务", 10250: "Kubelet 服务", 11211: "Memcached 缓存服务",
	15672: "RabbitMQ 管理界面", 18080: "HTTP 备用端口", 18081: "HTTP 备用端口",
	27017: "MongoDB 数据库", 27018: "MongoDB 副本集", 28017: "MongoDB 管理界面",
	50070: "HDFS 分布式存储", 61616: "ActiveMQ 消息服务",
}

// ServiceNameCN 返回端口对应的中文服务名。
// 未收录端口返回空串而非「端口 N」——端口数字不是服务名，放在服务列会误导，
// 交由前端显示「—」，表示服务未知。
func ServiceNameCN(p int) string {
	return serviceNameCNTable[p]
}

// ResolvePorts 按用户端口集配置，从内置 base 派生最终扫描端口集：
// 内置端口中出现在 Disabled 里的被移除，Extra 里的端口补充进来，结果排序去重。
// 返回非 nil 切片（空配置时按调用方需求由调用方决定回退）。
func ResolvePorts(base []int, sel PortSelection) []int {
	disabled := map[int]bool{}
	for _, p := range sel.Disabled {
		disabled[p] = true
	}
	seen := map[int]bool{}
	out := make([]int, 0, len(base)+len(sel.Extra))
	for _, p := range base {
		if disabled[p] || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	for _, e := range sel.Extra {
		p := e.Port
		if disabled[p] || seen[p] || p < 1 || p > 65535 {
			continue
		}
		seen[p] = true
		out = append(out, p)
	}
	sort.Ints(out)
	return out
}

// CustomPortName 返回端口集里为该端口配置的自定义服务名；未配置则返回空串。
// 扫描到该端口时用它覆盖内置端口映射，让用户自定义的服务名体现在资产「服务」列。
func (s PortSelection) CustomPortName(p int) string {
	for _, e := range s.Extra {
		if e.Port == p {
			return e.Name
		}
	}
	return ""
}
