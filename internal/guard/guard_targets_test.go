package guard

import (
	"fmt"
	"net"
	"strings"
	"testing"

	"muster/internal/model"
)

func mustIP(t *testing.T, s string) net.IP {
	t.Helper()
	ip := net.ParseIP(s)
	if ip == nil {
		t.Fatalf("坏 IP: %s", s)
	}
	return ip
}

func TestRangeAndMaskFormsAccepted(t *testing.T) {
	g, err := New(privateSettings(), false)
	if err != nil {
		t.Fatal(err)
	}
	// 私网范围 / 子网掩码写法 / 简写范围都应被护栏接受
	if err := g.AddTargets([]string{
		"192.168.10.1-192.168.10.20",
		"10.20.0.0/255.255.0.0",
		"172.16.5.10-20",
	}); err != nil {
		t.Fatalf("私网范围/掩码目标应放行: %v", err)
	}
	if g.Count() != 3 {
		t.Fatalf("Count = %d, want 3", g.Count())
	}
}

func TestRangeOutsidePrivateOrWhitelistRejected(t *testing.T) {
	g, _ := New(privateSettings(), false)
	if err := g.AddTargets([]string{"8.8.8.1-8.8.8.5"}); err == nil {
		t.Fatal("公网范围未解锁应拒绝")
	}

	// 公网解锁 + 白名单只有 8.8.8.0/24：范围内含白名单外地址应整体拒绝
	s := model.Settings{Whitelist: "8.8.8.0/24", AllowPublic: true, MaxRate: 200}
	g2, err := New(s, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := g2.AddTargets([]string{"8.8.8.1-8.8.8.5"}); err != nil {
		t.Fatalf("白名单内公网范围应放行: %v", err)
	}
	if err := g2.AddTargets([]string{"8.8.7.250-8.8.8.5"}); err == nil {
		t.Fatal("超出白名单的公网范围应拒绝")
	}
	if !g2.CheckIP(mustIP(t, "8.8.8.4")) {
		t.Fatal("白名单范围内 IP 应通过 CheckIP")
	}
	if g2.CheckIP(mustIP(t, "8.8.9.4")) {
		t.Fatal("白名单外 IP 不应通过 CheckIP")
	}
}

func TestWhitelistAcceptsRangeAndMask(t *testing.T) {
	s := model.Settings{Whitelist: "8.8.8.0/255.255.255.0\n1.1.1.1-1.1.1.3\n", AllowPublic: true, MaxRate: 200}
	g, err := New(s, true)
	if err != nil {
		t.Fatalf("白名单支持掩码/范围写法: %v", err)
	}
	if !g.CheckIP(mustIP(t, "8.8.8.9")) || !g.CheckIP(mustIP(t, "1.1.1.2")) {
		t.Fatal("白名单覆盖的 IP 应放行")
	}
	if g.CheckIP(mustIP(t, "1.1.1.4")) {
		t.Fatal("范围外 IP 应拒绝")
	}
}

func TestInvalidWhitelistEntryFails(t *testing.T) {
	s := model.Settings{Whitelist: "8.8.8.1-8.8.8.5-8.8.8.9", MaxRate: 200}
	if _, err := New(s, false); err == nil {
		t.Fatal("白名单里的非法条目应报错")
	}
}

func TestTargetIPsExpandsCIDRAndRange(t *testing.T) {
	g, _ := New(privateSettings(), false)
	if err := g.AddTargets([]string{"192.168.1.0/30", "10.0.0.1-10.0.0.3"}); err != nil {
		t.Fatal(err)
	}
	ips, err := g.TargetIPs()
	if err != nil {
		t.Fatal(err)
	}
	want := "192.168.1.0,192.168.1.1,192.168.1.2,192.168.1.3,10.0.0.1,10.0.0.2,10.0.0.3"
	if got := strings.Join(ips, ","); got != want {
		t.Fatalf("展开 = %s\nwant %s", got, want)
	}
}

// 白名单与请求目标是同一份（前端默认行为），以及重叠目标，都只能展开成一份主机列表，
// 否则每个目标会被扫两遍，存活/端口/资产统计全部翻倍。
func TestDuplicateAndOverlappingTargetsDeduped(t *testing.T) {
	s := model.Settings{Whitelist: "192.168.1.10\n192.168.2.0/30", MaxRate: 200}
	g, err := New(s, false)
	if err != nil {
		t.Fatal(err)
	}
	// 请求目标与白名单完全重复 + 再加一个落在网段内的单个 IP + 网段的掩码写法
	if err := g.AddTargets([]string{
		"192.168.1.10",
		"192.168.2.0/30",
		"192.168.2.0/255.255.255.252",
		"192.168.2.1",
	}); err != nil {
		t.Fatal(err)
	}
	if g.Count() != 3 {
		t.Fatalf("Count = %d, want 3（重复写法被跳过，网段内的单个 IP 仍是一条目标）", g.Count())
	}
	ips, err := g.TargetIPs()
	if err != nil {
		t.Fatal(err)
	}
	want := "192.168.1.10,192.168.2.0,192.168.2.1,192.168.2.2,192.168.2.3"
	if got := strings.Join(ips, ","); got != want {
		t.Fatalf("展开 = %s\nwant %s", got, want)
	}
}

func TestTargetIPsTooManyHosts(t *testing.T) {
	g, _ := New(privateSettings(), false)
	if err := g.AddTargets([]string{"10.0.0.0/8"}); err != nil {
		t.Fatalf("私网大网段应被护栏接受（留给展开阶段限制）: %v", err)
	}
	if _, err := g.TargetIPs(); err == nil {
		t.Fatal("超过单次上限的展开应报错")
	}
	// 多个中等网段累计超限也要报错（5 个 /16 = 327680 > 65536）
	g2, _ := New(privateSettings(), false)
	for i := 0; i < 5; i++ {
		if err := g2.AddTargets([]string{fmt.Sprintf("10.%d.0.0/16", i+1)}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := g2.TargetIPs(); err == nil {
		t.Fatal("累计主机数超过上限应报错")
	}
}

func TestAddTargetsErrorMentionsBadInput(t *testing.T) {
	g, _ := New(privateSettings(), false)
	err := g.AddTargets([]string{"192.168.1.1", "999.999.1.1"})
	if err == nil {
		t.Fatal("非法目标应报错")
	}
	if !strings.Contains(err.Error(), "999.999.1.1") {
		t.Fatalf("错误信息应指出非法目标: %v", err)
	}
}
