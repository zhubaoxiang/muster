// Package targets 解析「目标范围」书写形式，供护栏校验与 txt/csv 导入共用。
//
// 支持四种形式（每行一个）：
//   - 单个 IP：192.168.1.10（IPv4 / IPv6）
//   - CIDR 网段：192.168.1.0/24，也支持子网掩码写法 192.168.1.0/255.255.255.0
//   - IP 范围：192.168.1.10-192.168.1.20，或省略前缀的简写 192.168.1.10-20
//   - 域名：nas.home.lan（解析后逐 IP 过护栏）
//
// 展开（Expand）只针对 IPv4 网段与范围，总量受 MaxHosts 限制，防止误填大网段。
package targets

import (
	"encoding/binary"
	"fmt"
	"net"
	"strings"
)

// Kind 目标类型
type Kind int

const (
	KindIP Kind = iota
	KindCIDR
	KindRange
	KindDomain
)

// String 返回类型名（仅用于日志/测试）
func (k Kind) String() string {
	switch k {
	case KindIP:
		return "ip"
	case KindCIDR:
		return "cidr"
	case KindRange:
		return "range"
	case KindDomain:
		return "domain"
	}
	return "unknown"
}

// Target 一个解析后的目标。Text 为归一化书写形式（回显/去重/审计用）。
type Target struct {
	Kind   Kind
	Text   string
	IP     net.IP     // KindIP
	Net    *net.IPNet // KindCIDR
	From   net.IP     // KindRange 起点（含）
	To     net.IP     // KindRange 终点（含）
	Domain string     // KindDomain（小写）
}

// MaxHosts 单次任务允许展开的最大主机数
const MaxHosts = 65536

// Parse 解析单个目标条目。
func Parse(raw string) (Target, error) {
	t := strings.TrimSpace(raw)
	t = strings.Trim(t, `"'`) // 容忍 CSV 引号
	t = strings.TrimSpace(t)
	if t == "" {
		return Target{}, fmt.Errorf("空目标")
	}

	if strings.Contains(t, "/") {
		ipnet, err := parseCIDR(t)
		if err != nil {
			return Target{}, fmt.Errorf("网段格式错误（示例：192.168.1.0/24 或 192.168.1.0/255.255.255.0）")
		}
		// 归一化：192.168.1.5/24 → 192.168.1.0/24
		return Target{Kind: KindCIDR, Text: ipnet.String(), Net: ipnet}, nil
	}

	if ip := net.ParseIP(t); ip != nil {
		return Target{Kind: KindIP, Text: ip.String(), IP: ip}, nil
	}

	if tgt, ok, err := parseRange(t); ok || err != nil {
		return tgt, err
	}

	if validDomain(t) {
		d := strings.ToLower(t)
		return Target{Kind: KindDomain, Text: d, Domain: d}, nil
	}
	return Target{}, fmt.Errorf("不是合法的 IP / 网段 / IP 范围 / 域名")
}

// parseCIDR 解析 CIDR 或「IP/子网掩码」写法（192.168.1.0/255.255.255.0）。
// Go 标准库的 net.ParseCIDR 只认 /24 这种前缀长度写法，点分掩码需要自己换算。
func parseCIDR(t string) (*net.IPNet, error) {
	if _, n, err := net.ParseCIDR(t); err == nil {
		return n, nil
	}
	idx := strings.LastIndex(t, "/")
	if idx <= 0 {
		return nil, fmt.Errorf("invalid CIDR")
	}
	ip := net.ParseIP(strings.TrimSpace(t[:idx]))
	maskIP := net.ParseIP(strings.TrimSpace(t[idx+1:]))
	if ip == nil || maskIP == nil {
		return nil, fmt.Errorf("invalid CIDR")
	}
	ip4, mask4 := ip.To4(), maskIP.To4()
	if ip4 == nil || mask4 == nil {
		return nil, fmt.Errorf("子网掩码写法仅支持 IPv4")
	}
	mask := net.IPMask(mask4)
	if _, size := mask.Size(); size == 0 {
		return nil, fmt.Errorf("invalid mask") // 非连续掩码（如 255.0.255.0）
	}
	return &net.IPNet{IP: ip4.Mask(mask), Mask: mask}, nil
}

// parseRange 解析 IP 范围。ok=false 表示整体不是范围写法（交给域名/报错分支）。
func parseRange(t string) (Target, bool, error) {
	norm := strings.NewReplacer("~", "-", "～", "-", "–", "-", "—", "-").Replace(t)
	if !strings.Contains(norm, "-") {
		return Target{}, false, nil
	}
	parts := strings.Split(norm, "-")
	if len(parts) != 2 {
		return Target{}, false, nil
	}
	left := strings.TrimSpace(parts[0])
	right := strings.TrimSpace(parts[1])
	from := net.ParseIP(left)
	to := net.ParseIP(right)

	// 左端必须是 IPv4 才认为是「范围」写法；域名里的 '-' 走域名分支
	from4 := from.To4()
	if from4 == nil {
		return Target{}, false, nil
	}
	if to == nil {
		// 简写：192.168.1.10-20，右端只有最后一段
		if !isDigits(right) || len(right) > 3 {
			return Target{}, true, fmt.Errorf("IP 范围格式错误（示例：192.168.1.10-192.168.1.20 或 192.168.1.10-20）")
		}
		n := 0
		for _, r := range right {
			n = n*10 + int(r-'0')
		}
		if n > 255 {
			return Target{}, true, fmt.Errorf("IP 范围右端 %q 超出 0-255", right)
		}
		to = net.IPv4(from4[0], from4[1], from4[2], byte(n)).To4()
	}
	to4 := to.To4()
	if to4 == nil {
		return Target{}, true, fmt.Errorf("IP 范围两端都必须是 IPv4 地址")
	}
	s := binary.BigEndian.Uint32(from4)
	e := binary.BigEndian.Uint32(to4)
	if s > e {
		return Target{}, true, fmt.Errorf("IP 范围起点 %s 大于终点 %s", from4.String(), to4.String())
	}
	return Target{
		Kind: KindRange,
		Text: from4.String() + "-" + to4.String(),
		From: net.IP(from4),
		To:   net.IP(to4),
	}, true, nil
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// HostCount 该目标展开后的主机数（IPv4 网段/范围为精确值，IPv6 网段按上限截断）。
func (t Target) HostCount() int64 {
	switch t.Kind {
	case KindIP, KindDomain:
		return 1
	case KindRange:
		s := binary.BigEndian.Uint32(t.From.To4())
		e := binary.BigEndian.Uint32(t.To.To4())
		return int64(e) - int64(s) + 1
	case KindCIDR:
		ones, bits := t.Net.Mask.Size()
		if bits == 32 {
			return int64(1) << uint(32-ones)
		}
		if bits == 128 {
			hostBits := uint(128 - ones)
			if hostBits > 40 {
				return int64(MaxHosts) + 1 // 过大，只用于「超限」判断
			}
			return int64(1) << hostBits
		}
	}
	return 1
}

// Expand 把目标展开为待探测主机列表（IP 字符串或域名）。
// 超过 limit 个主机或展开总量过大时返回错误。
func (t Target) Expand(limit int) ([]string, error) {
	switch t.Kind {
	case KindIP:
		return []string{t.IP.String()}, nil
	case KindDomain:
		return []string{t.Domain}, nil
	}
	n := t.HostCount()
	if n > int64(limit) {
		return nil, fmt.Errorf("目标 %s 需要展开 %d 个主机，超过单次上限 %d，请拆分为更小的网段", t.Text, n, limit)
	}
	out := make([]string, 0, int(n))
	switch t.Kind {
	case KindRange:
		cur := binary.BigEndian.Uint32(t.From.To4())
		end := binary.BigEndian.Uint32(t.To.To4())
		for v := cur; ; v++ {
			ip := make(net.IP, 4)
			binary.BigEndian.PutUint32(ip, v)
			out = append(out, ip.String())
			if v == end {
				break
			}
		}
	case KindCIDR:
		if t.Net.IP.To4() != nil {
			start := binary.BigEndian.Uint32(t.Net.IP.To4())
			hostBits := uint(32 - ones(t.Net))
			end := start + uint32((uint64(1)<<hostBits)-1)
			for v := start; ; v++ {
				ip := make(net.IP, 4)
				binary.BigEndian.PutUint32(ip, v)
				out = append(out, ip.String())
				if v == end {
					break
				}
			}
		} else {
			ip := append(net.IP{}, t.Net.IP...)
			for i := int64(0); i < n; i++ {
				out = append(out, ip.String())
				nextIP(ip)
			}
		}
	}
	return out, nil
}

func ones(n *net.IPNet) int {
	o, _ := n.Mask.Size()
	return o
}

// nextIP 原地自增 IP（最后一段进位）
func nextIP(ip net.IP) {
	for i := len(ip) - 1; i >= 0; i-- {
		ip[i]++
		if ip[i] != 0 {
			return
		}
	}
}

// BadLine 无法识别的行（导入时用于提示用户）
type BadLine struct {
	Line int
	Text string
}

// ParseAll 解析多行文本：txt 一行一个，csv 一行可取多个逗号/分号/空白分隔的字段。
// 注释（# 之后）与空行忽略；首行若完全不含数字（典型表头）静默忽略。
// 返回去重后的目标（保持出现顺序）与无法识别的行列表。
func ParseAll(text string) ([]Target, []BadLine) {
	text = strings.TrimPrefix(text, "\uFEFF")
	seen := make(map[string]bool)
	var out []Target
	var bad []BadLine
	for i, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(strings.TrimSuffix(raw, "\r"))
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}
		if line == "" {
			continue
		}
		hits := 0
		for _, field := range splitFields(line) {
			t, err := Parse(field)
			if err != nil {
				continue
			}
			hits++
			if seen[t.Text] {
				continue
			}
			seen[t.Text] = true
			out = append(out, t)
		}
		if hits == 0 {
			// 首行无数字 → 视为 CSV 表头，不报错
			if i == 0 && !strings.ContainsAny(line, "0123456789") {
				continue
			}
			bad = append(bad, BadLine{Line: i + 1, Text: line})
		}
	}
	return out, bad
}

// splitFields 按 CSV / 空白分隔符切分一行（兼容中英文逗号分号、制表符）
func splitFields(line string) []string {
	return strings.FieldsFunc(line, func(r rune) bool {
		switch r {
		case ',', ';', '\t', ' ', '，', '；', '　':
			return true
		}
		return false
	})
}

func validDomain(s string) bool {
	if len(s) == 0 || len(s) > 253 || !strings.Contains(s, ".") {
		return false
	}
	parts := strings.Split(s, ".")
	// 顶级域必须含字母：避免把 999.1.1.1 这类写错的 IP 当成域名放过去
	if !strings.ContainsAny(parts[len(parts)-1], "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") {
		return false
	}
	for _, part := range parts {
		if part == "" || len(part) > 63 {
			return false
		}
		for _, r := range part {
			if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
				return false
			}
		}
	}
	return true
}
