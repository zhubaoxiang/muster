package engine

import (
	"net/http"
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

func TestServiceNameCN(t *testing.T) {
	cases := map[int]string{
		22:    "SSH 远程登录",
		80:    "HTTP 网页服务",
		443:   "HTTPS 网页服务",
		5666:  "NRPE 监控代理",
		2181:  "ZooKeeper 协调服务",
		3306:  "MySQL 数据库",
		3389:  "RDP 远程桌面",
		6379:  "Redis 缓存服务",
		9092:  "Kafka 消息服务",
		9418:  "Git 版本控制",
		27017: "MongoDB 数据库",
		8888:  "HTTP 备用端口",
	}
	for port, want := range cases {
		if got := serviceNameCN(port); got != want {
			t.Errorf("serviceNameCN(%d) = %q, want %q", port, got, want)
		}
	}
	// 未收录端口返回空串，不拿「端口 N」冒充服务名
	if got := serviceNameCN(12345); got != "" {
		t.Errorf("未收录端口应返回空串，得到 %q", got)
	}
	if got := serviceNameCN(50447); got != "" {
		t.Errorf("随机高端口应返回空串，得到 %q", got)
	}
}

func TestServerBannerFallback(t *testing.T) {
	cases := []struct {
		name string
		hdr  map[string]string
		want string
	}{
		{"真实 Server 优先", map[string]string{"Server": "nginx/1.24", "X-Powered-By": "PHP/8.1"}, "nginx/1.24"},
		{"Server 缺失用 X-Powered-By", map[string]string{"X-Powered-By": "PHP/8.1"}, "PHP/8.1"},
		{"Server 为空白用辅助头", map[string]string{"Server": "  ", "X-AspNet-Version": "4.0.30319"}, "4.0.30319"},
		{"辅助头按优先级", map[string]string{"X-Powered-By": "Express", "X-Generator": "Drupal"}, "Express"},
		{"全部缺失留空", map[string]string{"Content-Type": "text/html"}, ""},
	}
	for _, c := range cases {
		h := make(map[string][]string)
		for k, v := range c.hdr {
			h[http.CanonicalHeaderKey(k)] = []string{v}
		}
		if got := serverBanner(h); got != c.want {
			t.Errorf("%s: serverBanner = %q, want %q", c.name, got, c.want)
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
