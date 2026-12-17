package engine

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"muster/internal/guard"
)

// bannerReadTimeout 读取服务 banner 的超时。服务主动发的问候语通常在百毫秒内到达，
// 800ms 足够且不会显著拖慢扫描；需要主动探测的端口再发一次探针。
const bannerReadTimeout = 800 * time.Millisecond

// bannerProbe 部分服务不主动发言，需客户端先发一行命令才回版本横幅。
// 只列少数低风险、纯读的探测命令，避免触发写操作。
var bannerProbe = map[int][]byte{
	6379:  []byte("INFO\r\n"),    // Redis
	11211: []byte("version\r\n"), // Memcached
	11212: []byte("version\r\n"), // Memcached 备用
}

// GrabBanners 对开放端口并发抓取服务 banner，返回 host:port → 解析出的指纹标签列表。
// 抓不到有效 banner 的端口不写入 map，由调用方用端口名兜底。
// sem 由调用方提供以复用扫描并发控制；guard 用于逐主机过白名单。
func GrabBanners(ctx context.Context, open []OpenPort, semSize int, g *guard.Guard,
	progress func(done, total int, current string)) map[string][]string {

	result := map[string][]string{}
	if len(open) == 0 {
		return result
	}
	if semSize < 1 {
		semSize = 100
	}
	sem := make(chan struct{}, semSize)
	var wg sync.WaitGroup
	var mu sync.Mutex
	done := 0
	total := len(open)

	for _, op := range open {
		select {
		case <-ctx.Done():
			wg.Wait()
			return result
		default:
		}
		if g != nil && !g.CheckHost(op.Host) {
			continue
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(op OpenPort) {
			defer func() {
				<-sem
				wg.Done()
				mu.Lock()
				done++
				d, t := done, total
				mu.Unlock()
				if progress != nil && (d%20 == 0 || d == t) {
					progress(d, t, fmt.Sprintf("%s:%d", op.Host, op.Port))
				}
			}()
			raw := grabOne(ctx, op.Host, op.Port)
			tags := parseBanner(op.Port, raw)
			if len(tags) > 0 {
				mu.Lock()
				result[op.Host+":"+strconv.Itoa(op.Port)] = tags
				mu.Unlock()
			}
		}(op)
	}
	wg.Wait()
	return result
}

// grabOne 建立 TCP 连接读取服务首包。先被动读，读不到且该端口有探针则发探针再读。
func grabOne(ctx context.Context, host string, port int) string {
	d := net.Dialer{Timeout: dialTimeout}
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return ""
	}
	defer conn.Close()

	// 读服务主动发送的 banner（SSH/MySQL/Redis/SMTP/FTP 等都会主动发）
	_ = conn.SetReadDeadline(time.Now().Add(bannerReadTimeout))
	line, _ := bufio.NewReader(conn).ReadString('\n')
	line = strings.TrimSpace(line)
	if line != "" {
		return line
	}

	// 被动读为空，尝试该端口的低风险探测命令
	if probe, ok := bannerProbe[port]; ok {
		_ = conn.SetWriteDeadline(time.Now().Add(bannerReadTimeout))
		if _, err := conn.Write(probe); err != nil {
			return ""
		}
		_ = conn.SetReadDeadline(time.Now().Add(bannerReadTimeout))
		// 探针响应可能多行（如 Redis INFO），版本在后续行，读前若干行拼接
		r := bufio.NewReader(conn)
		var sb strings.Builder
		for i := 0; i < 12; i++ {
			l, err := r.ReadString('\n')
			if l != "" {
				sb.WriteString(l)
			}
			if err != nil {
				break
			}
		}
		return strings.TrimSpace(sb.String())
	}
	return ""
}

// ---- banner 解析：从首包提取真实服务与版本 ----

var (
	reSSHVer      = regexp.MustCompile(`(?i)SSH-(\d+\.\d+)-([^\s\r\n]+)`)
	reOpenSSH     = regexp.MustCompile(`(?i)OpenSSH[_-]?([\d.]+[a-z]?\d*)`)
	reMySQLVer    = regexp.MustCompile(`(\d+\.\d+\.\d+)`)
	reRedisVer    = regexp.MustCompile(`(?i)redis_version:([\d.]+)`)
	reSMTPSrv     = regexp.MustCompile(`(?i)\b(Postfix|Sendmail|Exim|Exchange|MailEnable)\b`)
	reFTPSrv      = regexp.MustCompile(`(?i)\b(vsftpd|proftpd|pure-ftpd|FileZilla|Microsoft FTP)\b`)
	reNginxVer    = regexp.MustCompile(`(?i)nginx/([\d.]+)`)
	reApacheVer   = regexp.MustCompile(`(?i)Apache/([\d.]+)`)
	reMemcachedVer = regexp.MustCompile(`(?i)version\s+([\d.]+)`)
	rePostgresVer = regexp.MustCompile(`(?i)PostgreSQL\s+([\d.]+)`)
	reTomcatVer   = regexp.MustCompile(`(?i)Tomcat/([\d.]+)`)
	reJettyVer    = regexp.MustCompile(`(?i)Jetty\(([\d.]+)`)
	reOpenSSLVer  = regexp.MustCompile(`(?i)OpenSSL/([\d.]+[a-z]?)`)
)

// parseBanner 把原始 banner 解析成可读的真实指纹标签（如 "OpenSSH 8.9p1"）。
// 无法识别具体版本时，若 banner 是可读文本则原样作为一条指纹返回（清洗后）；
// 空 banner 返回 nil，交由调用方用端口名兜底。
func parseBanner(port int, raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	// 过滤明显的二进制/乱码：可打印字符占比过低则视为非文本 banner
	if printableRatio(raw) < 0.7 {
		return nil
	}

	var tags []string
	add := func(s string) {
		s = strings.TrimSpace(s)
		if s != "" && s != "unknown" && s != "Unknown" {
			tags = append(tags, s)
		}
	}

	// OS 线索先加入（SSH banner 等会泄露系统信息），后续各分支提前 return 时也带上
	if os := detectOS(raw); os != "" {
		add("OS:" + os)
	}

	switch port {
	case 22:
		// SSH-2.0-OpenSSH_8.9p1 Ubuntu-4 → OpenSSH 8.9p1
		if m := reOpenSSH.FindStringSubmatch(raw); len(m) > 1 {
			add("OpenSSH " + m[1])
			return tags
		}
		if m := reSSHVer.FindStringSubmatch(raw); len(m) > 2 {
			add(m[2] + " " + m[1])
			return tags
		}
	case 3306:
		// MySQL 握手首包含版本号，如 "8.0.32-0ubuntu"
		if m := reMySQLVer.FindStringSubmatch(raw); len(m) > 1 {
			add("MySQL " + m[1])
			return tags
		}
	case 6379:
		// INFO 响应里的 redis_version
		if m := reRedisVer.FindStringSubmatch(raw); len(m) > 1 {
			add("Redis " + m[1])
			return tags
		}
	case 25, 465, 587:
		if m := reSMTPSrv.FindStringSubmatch(raw); len(m) > 1 {
			add(m[1])
			return tags
		}
	case 21:
		if m := reFTPSrv.FindStringSubmatch(raw); len(m) > 1 {
			add(m[1])
			return tags
		}
	case 11211, 11212:
		if m := reMemcachedVer.FindStringSubmatch(raw); len(m) > 1 {
			add("Memcached " + m[1])
			return tags
		}
	case 5432:
		if m := rePostgresVer.FindStringSubmatch(raw); len(m) > 1 {
			add("PostgreSQL " + m[1])
			return tags
		}
	}

	// 通用：banner 里若含常见服务/服务器版本也提取
	if m := reNginxVer.FindStringSubmatch(raw); len(m) > 1 {
		add("nginx " + m[1])
		return tags
	}
	if m := reApacheVer.FindStringSubmatch(raw); len(m) > 1 {
		add("Apache " + m[1])
		return tags
	}
	if m := reTomcatVer.FindStringSubmatch(raw); len(m) > 1 {
		add("Tomcat " + m[1])
		return tags
	}
	if m := reJettyVer.FindStringSubmatch(raw); len(m) > 1 {
		add("Jetty " + m[1])
		return tags
	}
	if m := reOpenSSLVer.FindStringSubmatch(raw); len(m) > 1 {
		add("OpenSSL " + m[1])
		return tags
	}

	// 兜底：可读文本 banner 原样作为指纹（截断防止过长）
	clean := sanitizeBanner(raw)
	if clean != "" && len(clean) >= 2 {
		add(clean)
	}
	return tags
}

// printableRatio 返回可打印字符占比，用于剔除二进制握手包（如 MySQL 的乱码头）
func printableRatio(s string) float64 {
	if s == "" {
		return 0
	}
	n := 0
	for _, r := range s {
		if r >= 0x20 && r < 0x7f {
			n++
		}
	}
	return float64(n) / float64(len([]rune(s)))
}

// sanitizeBanner 清洗 banner：去控制字符、压缩空白、截断到 48 字符
func sanitizeBanner(s string) string {
	var b strings.Builder
	space := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' || r == '\v' || r == '\f' {
			if !space {
				b.WriteByte(' ')
				space = true
			}
			continue
		}
		if r >= 0x20 && r < 0x7f {
			b.WriteRune(r)
			space = false
		}
	}
	out := strings.TrimSpace(b.String())
	if len(out) > 48 {
		out = out[:48]
	}
	return out
}
