package targets

import (
	"strings"
	"testing"
)

func TestParseForms(t *testing.T) {
	cases := []struct {
		in   string
		kind Kind
		text string
	}{
		{"192.168.1.10", KindIP, "192.168.1.10"},
		{" 10.0.0.5 ", KindIP, "10.0.0.5"},
		{`"172.16.3.1"`, KindIP, "172.16.3.1"}, // CSV 引号
		{"192.168.1.0/24", KindCIDR, "192.168.1.0/24"},
		{"192.168.1.5/24", KindCIDR, "192.168.1.0/24"},            // 主机位归零
		{"192.168.1.0/255.255.255.0", KindCIDR, "192.168.1.0/24"}, // 子网掩码写法
		{"10.1.2.3/255.255.0.0", KindCIDR, "10.1.0.0/16"},         // 子网掩码写法
		{"192.168.1.10/32", KindCIDR, "192.168.1.10/32"},          // 掩码 32
		{"192.168.1.10-192.168.1.20", KindRange, "192.168.1.10-192.168.1.20"},
		{"192.168.1.10-20", KindRange, "192.168.1.10-192.168.1.20"}, // 简写
		{"192.168.1.10~12", KindRange, "192.168.1.10-192.168.1.12"}, // ~ 分隔
		{"192.168.1.10-192.168.1.10", KindRange, "192.168.1.10-192.168.1.10"},
		{"nas.home.lan", KindDomain, "nas.home.lan"},
		{"My-Host.Home.LAN", KindDomain, "my-host.home.lan"}, // 带连字符的域名不当作范围
		{"fe80::1", KindIP, "fe80::1"},
	}
	for _, c := range cases {
		got, err := Parse(c.in)
		if err != nil {
			t.Errorf("Parse(%q) 报错: %v", c.in, err)
			continue
		}
		if got.Kind != c.kind || got.Text != c.text {
			t.Errorf("Parse(%q) = {%s %q}, want {%s %q}", c.in, got.Kind, got.Text, c.kind, c.text)
		}
	}
}

func TestParseRejects(t *testing.T) {
	for _, in := range []string{
		"", "   ", "not a target!", "192.168.1.10-192.168.1.5", // 起点大于终点
		"192.168.1.10-300",        // 简写右端越界
		"192.168.1.0/255.0.255.0", // 非连续掩码
		"192.168.1.0/33",
		"999.1.1.1",
	} {
		if got, err := Parse(in); err == nil {
			t.Errorf("Parse(%q) 应报错，实际得到 %+v", in, got)
		}
	}
}

func TestHostCountAndExpand(t *testing.T) {
	cases := []struct {
		in    string
		count int64
		first string
		last  string
	}{
		{"192.168.1.10", 1, "192.168.1.10", "192.168.1.10"},
		{"192.168.1.0/30", 4, "192.168.1.0", "192.168.1.3"},
		{"192.168.1.0/255.255.255.252", 4, "192.168.1.0", "192.168.1.3"},
		{"10.0.0.1-10.0.0.3", 3, "10.0.0.1", "10.0.0.3"},
		{"10.0.0.5-5", 1, "10.0.0.5", "10.0.0.5"},
	}
	for _, c := range cases {
		tgt, err := Parse(c.in)
		if err != nil {
			t.Fatal(err)
		}
		if got := tgt.HostCount(); got != c.count {
			t.Errorf("%s HostCount = %d, want %d", c.in, got, c.count)
		}
		ips, err := tgt.Expand(1024)
		if err != nil {
			t.Fatalf("%s Expand 报错: %v", c.in, err)
		}
		if int64(len(ips)) != c.count {
			t.Errorf("%s 展开 %d 个，want %d", c.in, len(ips), c.count)
		}
		if ips[0] != c.first || ips[len(ips)-1] != c.last {
			t.Errorf("%s 展开边界 = %s..%s, want %s..%s", c.in, ips[0], ips[len(ips)-1], c.first, c.last)
		}
	}
}

func TestExpandLimit(t *testing.T) {
	tgt, err := Parse("10.0.0.0/8") // 1600 万
	if err != nil {
		t.Fatal(err)
	}
	if tgt.HostCount() <= MaxHosts {
		t.Fatalf("10.0.0.0/8 主机数应超过 MaxHosts")
	}
	if _, err := tgt.Expand(MaxHosts); err == nil {
		t.Fatal("超限网段展开应报错")
	}

	// /16 刚好等于上限，应允许
	big, _ := Parse("10.1.0.0/16")
	if big.HostCount() != MaxHosts {
		t.Fatalf("/16 主机数 = %d, want %d", big.HostCount(), MaxHosts)
	}
	ips, err := big.Expand(MaxHosts)
	if err != nil || len(ips) != MaxHosts {
		t.Fatalf("/16 展开应成功: len=%d err=%v", len(ips), err)
	}
	if ips[0] != "10.1.0.0" || ips[len(ips)-1] != "10.1.255.255" {
		t.Fatalf("/16 展开边界错误: %s %s", ips[0], ips[len(ips)-1])
	}
}

func TestDomainExpandReturnsItself(t *testing.T) {
	tgt, err := Parse("nas.home.lan")
	if err != nil {
		t.Fatal(err)
	}
	got, err := tgt.Expand(10)
	if err != nil || len(got) != 1 || got[0] != "nas.home.lan" {
		t.Fatalf("域名展开应为自身: %v %v", got, err)
	}
}

func TestParseAllText(t *testing.T) {
	text := "\uFEFF# 内网资产\n192.168.1.0/24\n\n192.168.1.10\n192.168.1.10  # 重复行\n10.0.0.1-10.0.0.5\n"
	got, bad := ParseAll(text)
	if len(bad) != 0 {
		t.Fatalf("不应有坏行: %v", bad)
	}
	want := []string{"192.168.1.0/24", "192.168.1.10", "10.0.0.1-10.0.0.5"}
	if len(got) != len(want) {
		t.Fatalf("解析 %d 条，want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].Text != want[i] {
			t.Errorf("第 %d 条 = %q, want %q", i, got[i].Text, want[i])
		}
	}
}

func TestParseAllCSV(t *testing.T) {
	// 表头 + 备注列 + 中文逗号 + 坏行
	text := "ip,备注\n192.168.1.1,核心网关\n10.0.0.0/255.255.0.0,办公网段\n10.0.0.9-20,打印机组\n这不是目标\n"
	got, bad := ParseAll(text)
	var gotTexts []string
	for _, g := range got {
		gotTexts = append(gotTexts, g.Text)
	}
	joined := strings.Join(gotTexts, "|")
	want := "192.168.1.1|10.0.0.0/16|10.0.0.9-10.0.0.20"
	if joined != want {
		t.Errorf("CSV 解析 = %q, want %q", joined, want)
	}
	if len(bad) != 1 || bad[0].Line != 5 {
		t.Fatalf("坏行识别错误: %+v", bad)
	}
}

func TestParseAllHeaderOnlyIgnored(t *testing.T) {
	// 首行无数字按表头静默忽略，不算坏行
	_, bad := ParseAll("ip,remark\n192.168.1.1,ok\n")
	if len(bad) != 0 {
		t.Fatalf("表头不应计入坏行: %+v", bad)
	}
}
