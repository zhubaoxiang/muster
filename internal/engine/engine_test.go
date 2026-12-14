package engine

import (
	"testing"

	"muster/internal/guard"
	"muster/internal/model"
)

func TestScanConcurrencyClamp(t *testing.T) {
	cases := []struct {
		maxRate int
		want    int
	}{
		{-5, 100},  // 负数下钳到下限
		{0, 100},   // 0 -> maxRate*2=0 -> 下限 100
		{10, 100},  // 20 -> 下限 100
		{50, 100},  // 100
		{80, 160},  // 160
		{200, 400}, // 上限内
		{500, 500}, // 硬顶 500
		{9999, 500},
	}
	for _, c := range cases {
		if got := scanConcurrency(c.maxRate); got != c.want {
			t.Errorf("scanConcurrency(%d) = %d, want %d", c.maxRate, got, c.want)
		}
	}
}

func TestNewClampsMaxRate(t *testing.T) {
	g := &guard.Guard{}
	cases := []struct{ in, want int }{
		{0, 200},   // 默认
		{-10, 200}, // 负数
		{50, 50},   // 正常
		{500, 200}, // 超硬顶
	}
	for _, c := range cases {
		e := New(g, nil, c.in)
		if e.maxRate != c.want {
			t.Errorf("New(maxRate=%d).maxRate = %d, want %d", c.in, e.maxRate, c.want)
		}
	}
}

func TestServiceTitle(t *testing.T) {
	cases := map[int]string{
		22:    "SSH",
		80:    "HTTP",
		443:   "HTTPS",
		3306:  "MySQL",
		3389:  "RDP",
		6379:  "Redis",
		27017: "MongoDB",
		8888:  "HTTP-Alt",
		12345: "端口 12345",
	}
	for port, want := range cases {
		if got := serviceTitle(port); got != want {
			t.Errorf("serviceTitle(%d) = %q, want %q", port, got, want)
		}
	}
}

func TestSplitURL(t *testing.T) {
	cases := []struct {
		raw      string
		wantHost string
		wantPort int
	}{
		{"http://10.0.0.1:8080/path", "10.0.0.1", 8080},
		{"https://example.com:443/", "example.com", 443},
		{"http://10.0.0.1", "10.0.0.1", 80},
		{"http://10.0.0.1:8080/path?q=1", "10.0.0.1", 8080}, // 路径与 query 应被剥离
		{"https://example.com", "example.com", 443},         // https 默认 443
	}
	for _, c := range cases {
		got, ok := splitURL(c.raw)
		if !ok {
			t.Errorf("splitURL(%q) 返回 ok=false", c.raw)
			continue
		}
		if got.host != c.wantHost || got.port != c.wantPort {
			t.Errorf("splitURL(%q) = {%q,%d}, want {%q,%d}", c.raw, got.host, got.port, c.wantHost, c.wantPort)
		}
	}
}

func TestSchemeOf(t *testing.T) {
	if got := schemeOf("https://x"); got != "https" {
		t.Errorf("schemeOf https = %q", got)
	}
	if got := schemeOf("http://x"); got != "http" {
		t.Errorf("schemeOf http = %q", got)
	}
}

func TestDefaultPortsSorted(t *testing.T) {
	// Run 会对端口排序，这里确认默认集本身无重复且覆盖常见 Web 端口
	seen := map[int]bool{}
	for _, p := range model.DefaultPorts {
		if seen[p] {
			t.Errorf("默认端口集有重复: %d", p)
		}
		seen[p] = true
	}
	for _, want := range []int{80, 443, 8080, 8443} {
		if !seen[want] {
			t.Errorf("默认端口集缺少 %d", want)
		}
	}
}
