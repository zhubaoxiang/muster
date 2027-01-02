package agent

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf8"

	"muster/internal/guard"
	"muster/internal/model"
)

func TestParseDecision(t *testing.T) {
	d, ok := parseDecision("```json\n{\"action\":\"finish\",\"summary\":\"仅内网暴露\",\"level\":\"high\"}\n```")
	if !ok || d.Action != "finish" || d.Level != "high" {
		t.Fatalf("parseDecision = %+v, %v", d, ok)
	}
	if _, ok := parseDecision("不是 JSON"); ok {
		t.Fatal("非法输出应返回 false")
	}
}

func TestGuardBlocksOutOfScope(t *testing.T) {
	g, err := guard.New(model.Settings{Whitelist: "127.0.0.1"}, false)
	if err != nil {
		t.Fatal(err)
	}
	a := New(g, nil, model.AISettings{Endpoint: "http://127.0.0.1:11434/v1", Model: "qwen2.5:7b"})
	for _, tool := range []string{"probe_port", "http_probe", "query_asset"} {
		got := a.callTool(context.Background(), decision{
			Action: tool,
			Args:   map[string]any{"host": "8.8.8.8", "port": float64(80)},
		})
		if !strings.Contains(got, "拒绝") {
			t.Fatalf("%s 未拦截越界目标: %s", tool, got)
		}
	}
	got := a.callTool(context.Background(), decision{Action: "related_assets", Args: map[string]any{"host": "8.8.8.8"}})
	if !strings.Contains(got, "拒绝") {
		t.Fatalf("related_assets 未拦截越界目标: %s", got)
	}
}

func TestAgentRunLoop(t *testing.T) {
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&calls, 1)
		var reply string
		if n == 1 {
			reply = `{"action":"query_asset","args":{"host":"127.0.0.1","port":8080},"thinking":"先查已有资产"}`
		} else {
			reply = `{"action":"finish","summary":"疑似管理后台暴露","level":"medium","recommendation":"限制来源 IP","evidence":["端口开放","标题含登录"]}`
		}
		_, _ = fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, reply)
	}))
	defer srv.Close()

	g, _ := guard.New(model.Settings{Whitelist: "127.0.0.1"}, false)
	a := New(g, nil, model.AISettings{
		EnableLLM: true, Endpoint: srv.URL + "/v1", Model: "qwen2.5:7b", TimeoutS: 5,
	})
	report, err := a.Run(context.Background(), model.Asset{
		Host: "127.0.0.1", Port: 8080, Scheme: "http", Title: "后台登录",
	}, nil)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if report.Rounds != 2 || report.Level != "medium" || report.Summary != "疑似管理后台暴露" {
		t.Fatalf("report = %+v", report)
	}
	if report.Recommendation != "限制来源 IP" || len(report.Evidence) < 3 {
		t.Fatalf("缺少建议或证据: %+v", report)
	}
	if atomic.LoadInt32(&calls) != 2 {
		t.Fatalf("calls = %d, want 2", calls)
	}
}

func TestHelpers(t *testing.T) {
	if _, _, err := parseTarget(map[string]any{"host": "127.0.0.1", "port": float64(70000)}); err == nil {
		t.Fatal("越界端口应报错")
	}
	if got := stripTags("<html><script>alert(1)</script><b>Hello</b>  World</html>"); got != "Hello World" {
		t.Fatalf("stripTags = %q", got)
	}
	if got := normalizeLevel("HIGH"); got != "high" {
		t.Fatalf("normalizeLevel = %q", got)
	}
	if got := trunc("中文证据原文abcdef", 4); got != "中文证据…" || !utf8.ValidString(got) {
		t.Fatalf("trunc 中文按 rune 截断异常: %q", got)
	}
}
