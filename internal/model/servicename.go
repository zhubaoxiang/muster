package model

import "fmt"

// serviceNameCNTable 常见端口的中文服务描述。
// tcp 服务没有 HTTP Server 响应头，用可读的服务名填充 Server 列，避免大面积空白。
// 此表放在 model 包，供 engine（新扫描回填）与 store（历史数据回填）共用。
var serviceNameCNTable = map[int]string{
	21: "FTP 文件传输", 22: "SSH 远程登录", 23: "Telnet 远程登录",
	25: "SMTP 邮件传输", 53: "DNS 域名解析", 80: "HTTP 网页服务",
	110: "POP3 邮件接收", 111: "RPCBind 服务", 135: "MSRPC 服务",
	139: "NetBIOS 服务", 143: "IMAP 邮件接收", 443: "HTTPS 网页服务",
	445: "SMB 文件共享", 514: "Syslog 日志服务", 587: "SMTP 邮件提交",
	631: "IPP 打印服务", 873: "Rsync 同步服务", 1433: "MSSQL 数据库",
	1521: "Oracle 数据库", 1883: "MQTT 消息服务", 2049: "NFS 文件共享",
	2375: "Docker 远程 API", 2379: "etcd 服务", 3128: "HTTP 代理",
	3306: "MySQL 数据库", 3389: "RDP 远程桌面", 4444: "未知服务",
	5000: "应用服务", 5432: "PostgreSQL 数据库", 5555: "ADB 调试服务",
	5900: "VNC 远程桌面", 5985: "WinRM 管理服务", 6379: "Redis 缓存服务",
	6443: "Kubernetes API", 7001: "WebLogic 应用服务", 8080: "HTTP 备用端口",
	8443: "HTTPS 备用端口", 8500: "Consul 服务发现", 8983: "Solr 搜索服务",
	9000: "应用服务", 9090: "应用服务", 9100: "打印机服务",
	9200: "Elasticsearch 搜索服务", 9999: "应用服务", 10000: "应用服务",
	10250: "Kubelet 服务", 11211: "Memcached 缓存服务", 15672: "RabbitMQ 管理界面",
	18080: "应用服务", 27017: "MongoDB 数据库", 50070: "HDFS 分布式存储",
	61616: "ActiveMQ 消息服务", 8888: "HTTP 备用端口",
}

// ServiceNameCN 返回端口对应的中文服务描述；未收录的端口退回「端口 N」。
func ServiceNameCN(p int) string {
	if n, ok := serviceNameCNTable[p]; ok {
		return n
	}
	return fmt.Sprintf("端口 %d", p)
}
