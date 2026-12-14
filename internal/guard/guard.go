// Package guard 目标护栏：白名单 + 私网锁定。
// 这是引擎发包前的最后一道硬校验，不依赖 UI，UI 被绕过也扫不出去。
//
// 校验模型：
//   - 设置里的白名单条目：无条件入列（它们就是白名单本身）
//   - 本次请求的目标：必须能被「私网范围 + 白名单」吸收，否则拒绝
//   - 公网探测 = 设置解锁 且 请求解锁，两者缺一不可
//
// 目标书写形式由 internal/targets 统一解析：单 IP / CIDR（含子网掩码写法）/
// IP 范围 / 域名，白名单与请求目标支持同一套写法。
package guard

import (
	"encoding/binary"
	"fmt"
	"net"
	"strings"

	"muster/internal/model"
	"muster/internal/targets"
)

// Guard 探测目标护栏
type Guard struct {
	targets     []targets.Target // 允许的目标（白名单 + 本次请求）
	resolvedIPs []net.IP         // 域名解析出的 IP，仅用于公网模式放行（不重复作为扫描目标）
	seen        map[string]bool  // 目标去重：白名单与请求目标常是同一份，重复入列会重复扫描
	allowPublic bool             // 公网解锁开关（设置解锁 && 请求解锁）
}

// New 构造护栏。settings.Whitelist 里的条目无条件加入白名单。
func New(s model.Settings, requestAllowPublic bool) (*Guard, error) {
	g := &Guard{allowPublic: s.AllowPublic && requestAllowPublic, seen: map[string]bool{}}
	for _, line := range strings.Split(s.Whitelist, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		t, err := targets.Parse(line)
		if err != nil {
			return nil, fmt.Errorf("白名单条目 %q 无效: %w", line, err)
		}
		if err := g.add(t, true); err != nil {
			return nil, fmt.Errorf("白名单条目 %q 无效: %w", line, err)
		}
	}
	return g, nil
}

// AddTargets 把本次请求的目标并入护栏（必须被私网/已有白名单吸收）。
func (g *Guard) AddTargets(list []string) error {
	for _, raw := range list {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		t, err := targets.Parse(raw)
		if err != nil {
			return fmt.Errorf("目标 %q 无效: %w", raw, err)
		}
		if err := g.add(t, false); err != nil {
			return err
		}
	}
	return nil
}

// add 入列并校验。trusted=true 表示来自白名单设置，直接入列。
func (g *Guard) add(t targets.Target, trusted bool) error {
	// 同一目标重复出现直接跳过：前端会把目标同时存进白名单并作为请求目标提交，
	// 不去重会导致每个目标被扫描两遍、统计数字翻倍。
	key := t.Kind.String() + "\x00" + t.Text
	if g.seen == nil {
		g.seen = map[string]bool{}
	}
	if g.seen[key] {
		return nil
	}
	if !trusted {
		switch t.Kind {
		case targets.KindIP:
			if !g.ipAllowed(t.IP) {
				return g.reject(t.Text)
			}
		case targets.KindCIDR:
			// 网段首尾都要在允许范围内（公网模式要求整个网段被白名单覆盖）
			if !g.ipAllowed(t.Net.IP) || !g.ipAllowed(lastIP(t.Net)) {
				return g.reject(t.Text)
			}
		case targets.KindRange:
			if !g.ipAllowed(t.From) || !g.ipAllowed(t.To) {
				return g.reject(t.Text)
			}
		case targets.KindDomain:
			// 请求里的域名：解析后所有 IP 都必须通过（私网模式查私网，公网模式查白名单网段）
			ips, err := net.LookupIP(t.Domain)
			if err != nil {
				return fmt.Errorf("域名 %s 解析失败：请求中的域名必须当前可解析", t.Domain)
			}
			for _, ip := range ips {
				if !g.ipAllowed(ip) {
					return g.reject(t.Domain)
				}
			}
			// 解析结果单独留档：公网模式下引擎逐 IP 调 CheckIP 才能放行
			g.resolvedIPs = append(g.resolvedIPs, ips...)
		}
	}
	g.seen[key] = true
	g.targets = append(g.targets, t)
	return nil
}

// CheckIP 运行时逐 IP 校验。引擎发包前必须调用，false 则丢弃并记日志。
func (g *Guard) CheckIP(ip net.IP) bool { return g.ipAllowed(ip) }

// CheckHost 校验一个主机名/IP 字符串。IP 直接判；域名要求命中白名单域名
// 且解析出的所有 IP 都通过。
func (g *Guard) CheckHost(host string) bool {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if ip := net.ParseIP(host); ip != nil {
		return g.ipAllowed(ip)
	}
	for _, t := range g.targets {
		if t.Kind != targets.KindDomain {
			continue
		}
		if host == t.Domain || strings.HasSuffix(host, "."+t.Domain) {
			return true // 入列时已验证
		}
	}
	return false
}

func (g *Guard) ipAllowed(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if isPrivate(ip) {
		return true
	}
	if !g.allowPublic {
		return false
	}
	return g.covered(ip)
}

// covered 判断 IP 是否落在已入列的目标 / 白名单内（单 IP、网段、范围）。
func (g *Guard) covered(ip net.IP) bool {
	for _, t := range g.targets {
		switch t.Kind {
		case targets.KindIP:
			if t.IP.Equal(ip) {
				return true
			}
		case targets.KindCIDR:
			if t.Net.Contains(ip) {
				return true
			}
		case targets.KindRange:
			if inRange(t.From, t.To, ip) {
				return true
			}
		}
	}
	for _, e := range g.resolvedIPs {
		if e.Equal(ip) {
			return true
		}
	}
	return false
}

// isPrivate 判断是否属于允许的本地范围：
// RFC1918 私网、环回、链路本地。公网永远需要显式解锁且命中白名单。
func isPrivate(ip net.IP) bool {
	privateNets := []string{
		"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16",
		"127.0.0.0/8", "169.254.0.0/16",
	}
	for _, s := range privateNets {
		_, n, _ := net.ParseCIDR(s)
		if n.Contains(ip) {
			return true
		}
	}
	// IPv6 本地：::1 与 fc00::/7
	if ip.To4() == nil {
		if ip.Equal(net.ParseIP("::1")) {
			return true
		}
		if _, n, _ := net.ParseCIDR("fc00::/7"); n.Contains(ip) {
			return true
		}
	}
	return false
}

func (g *Guard) reject(t string) error {
	if !g.allowPublic {
		return fmt.Errorf("目标 %q 不在私网范围内。公网探测需在设置中解锁并加入白名单", t)
	}
	return fmt.Errorf("目标 %q 不在白名单内", t)
}

// Count 可用目标数量（网段 / 范围算 1 条）
func (g *Guard) Count() int {
	return len(g.targets)
}

// TargetIPs 展开所有目标为待探测的 host 列表：单 IP 原样、域名保持原样（解析在引擎做）、
// CIDR 与 IP 范围逐个展开为具体 IP。展开总量超过 targets.MaxHosts 时报错，
// 避免用户误填大网段把内网打爆。
func (g *Guard) TargetIPs() ([]string, error) {
	out := make([]string, 0, len(g.targets))
	// 重叠目标（如 192.168.1.0/24 与 192.168.1.10、相邻范围）展开后也要去重
	dup := map[string]bool{}
	appendUnique := func(hosts ...string) {
		for _, h := range hosts {
			if dup[h] {
				continue
			}
			dup[h] = true
			out = append(out, h)
		}
	}
	for _, t := range g.targets {
		if t.Kind == targets.KindDomain {
			appendUnique(t.Domain)
			continue
		}
		if len(out)+int(t.HostCount()) > targets.MaxHosts {
			return nil, fmt.Errorf("目标 %s 展开后主机总数超过单次上限 %d，请拆分为更小的网段分批扫描", t.Text, targets.MaxHosts)
		}
		ips, err := t.Expand(targets.MaxHosts)
		if err != nil {
			return nil, err
		}
		appendUnique(ips...)
	}
	return out, nil
}

// lastIP 返回网段的最后一个地址（用于检查整个网段是否被允许）
func lastIP(n *net.IPNet) net.IP {
	if v4 := n.IP.To4(); v4 != nil {
		mask := n.Mask
		if len(mask) == 16 {
			mask = mask[12:]
		}
		out := make(net.IP, 4)
		for i := 0; i < 4; i++ {
			out[i] = v4[i] | ^mask[i]
		}
		return out
	}
	out := make(net.IP, len(n.IP))
	for i := range n.IP {
		out[i] = n.IP[i] | ^n.Mask[i]
	}
	return out
}

// inRange 判断 IP 是否在 [from, to] 区间内（IPv4）
func inRange(from, to, ip net.IP) bool {
	f, t, x := from.To4(), to.To4(), ip.To4()
	if f == nil || t == nil || x == nil {
		return false
	}
	v := binary.BigEndian.Uint32(x)
	return v >= binary.BigEndian.Uint32(f) && v <= binary.BigEndian.Uint32(t)
}
