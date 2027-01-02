package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"muster/internal/export"
	"muster/internal/model"
	"muster/internal/store"
)

// newTestApp 在临时目录打开独立数据库，避免触碰用户真实资产库。
func newTestApp(t *testing.T) *App {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return &App{store: st}
}

// mockLLMServer 按 system 提示词分发 OpenAI 兼容响应，避免调用顺序耦合。
func mockLLMServer(t *testing.T) *httptest.Server {
	t.Helper()
	var agentRound int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("unexpected LLM path: %s", r.URL.Path)
		}
		var body struct {
			Messages []struct {
				Role    string `json:"role"`
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		system := ""
		for _, m := range body.Messages {
			if m.Role == "system" {
				system = m.Content
			}
		}
		var content string
		switch {
		case strings.Contains(system, "资产风险分析助手"):
			content = `[{"index":0,"score":92,"reason":"Redis 无认证暴露","advice":"限制来源并开启鉴权"},{"index":1,"score":18,"reason":"普通静态站点","advice":"保持常规巡检"}]`
		case strings.Contains(system, "内网资产安全研判智能体"):
			if atomic.AddInt64(&agentRound, 1) == 1 {
				content = `{"action":"query_asset","args":{"host":"127.0.0.1","port":6379},"thinking":"查看已有指纹"}`
			} else {
				content = `{"action":"finish","summary":"Redis 服务对外暴露且无认证","level":"high","recommendation":"限制来源 IP 并启用鉴权","evidence":["banner=redis"]}`
			}
		default:
			content = "OK"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{"content": content}}},
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestBindingsSmokeFullFlow(t *testing.T) {
	a := newTestApp(t)

	// 1. 默认设置：AI 默认启用
	cfg, err := a.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.AI.EnableLLM || cfg.AI.Protocol != "openai" || cfg.AI.Model != "qwen2.5:7b" {
		t.Fatalf("默认 AI 设置异常: %+v", cfg.AI)
	}

	// 2. 模拟模型服务 + 保存设置
	srv := mockLLMServer(t)
	cfg.AI.Endpoint = srv.URL
	cfg.AI.TimeoutS = 5
	if err := a.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	if msg, err := a.TestAIConnection(cfg.AI); err != nil || !strings.Contains(msg, "连接成功") {
		t.Fatalf("TestAIConnection = %q, %v", msg, err)
	}

	// 3. 写入资产（含中文标题与长指纹）并做业务标注
	now := time.Now()
	assets := []model.Asset{
		{Host: "127.0.0.1", Port: 6379, Scheme: "tcp", Status: 200, Title: "Redis 缓存服务",
			Server: "Redis", Fingerprint: []string{"Redis 7.0"}, TaskID: "t-smoke", FirstSeen: now, LastSeen: now},
		{Host: "127.0.0.1", Port: 8080, Scheme: "http", Status: 200, Title: "内部管理后台",
			Server: "nginx", Fingerprint: []string{"Nginx"}, TaskID: "t-smoke", FirstSeen: now, LastSeen: now},
	}
	if err := a.store.UpsertAssets(assets); err != nil {
		t.Fatal(err)
	}
	if err := a.UpdateAssetMeta("127.0.0.1", 6379, "tcp", model.AssetMeta{
		Group: "生产缓存", Owner: "宝祥", Importance: "critical", Note: "核心缓存",
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.UpdateAssetMeta("", 6379, "tcp", model.AssetMeta{}); err == nil {
		t.Fatal("非法资产参数应被拒绝")
	}

	// 4. 服务端分页、筛选、排序、LIKE 转义
	page, err := a.QueryAssets(model.AssetQuery{Page: 1, PageSize: 1, Sort: "host"})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Items) != 1 {
		t.Fatalf("分页结果异常: total=%d len=%d", page.Total, len(page.Items))
	}
	if page.Items[0].Group != "生产缓存" || page.Items[0].Importance != "critical" {
		t.Fatalf("人工标注未回填: %+v", page.Items[0])
	}
	zero, err := a.QueryAssets(model.AssetQuery{Keyword: "%", Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if zero.Total != 0 {
		t.Fatalf("LIKE 通配符应被转义，实际命中 %d", zero.Total)
	}
	byHost, err := a.QueryAssets(model.AssetQuery{Sort: "host", Page: 1, PageSize: 10})
	if err != nil || len(byHost.Items) != 2 || byHost.Items[0].Port != 6379 {
		t.Fatalf("按主机排序异常: %+v, %v", byHost, err)
	}

	// 5. 大盘 / 风险
	stats, err := a.GetDashboardStats()
	if err != nil || stats.TotalAssets < 2 {
		t.Fatalf("GetDashboardStats 异常: %+v, %v", stats, err)
	}
	findings, err := a.GetRiskFindings()
	if err != nil {
		t.Fatal(err)
	}
	summary, err := a.GetRiskSummary()
	if err != nil {
		t.Fatal(err)
	}
	if summary.Total != len(findings) {
		t.Fatalf("风险汇总与明细不一致: %+v vs %d", summary, len(findings))
	}

	// 6. AI 风险评分（LLM 路径 + 降级路径）
	rescored, err := a.RescoreAssets()
	if err != nil || rescored != 2 {
		t.Fatalf("RescoreAssets = %d, %v", rescored, err)
	}
	scores, err := a.GetAssetRiskScores(10)
	if err != nil || len(scores) != 2 {
		t.Fatalf("GetAssetRiskScores = %d, %v", len(scores), err)
	}
	if scores[0].Host != "127.0.0.1" || scores[0].Score != 92 || scores[0].Reason != "Redis 无认证暴露" {
		t.Fatalf("LLM 评分结果异常: %+v", scores)
	}
	byScore, err := a.QueryAssets(model.AssetQuery{Sort: "score", Page: 1, PageSize: 10})
	if err != nil || len(byScore.Items) != 2 || byScore.Items[0].AIScore < byScore.Items[1].AIScore {
		t.Fatalf("按 AI 评分排序异常: %+v, %v", byScore, err)
	}
	// 模型不可达时降级为规则基线分
	cfg.AI.Endpoint = "http://127.0.0.1:1"
	if err := a.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := a.RescoreAssets(); err != nil {
		t.Fatalf("模型不可达时应降级但不报错: %v", err)
	}
	fallback, err := a.GetAssetRiskScores(10)
	if err != nil || len(fallback) != 2 {
		t.Fatalf("降级评分缺失: %+v, %v", fallback, err)
	}
	for _, r := range fallback {
		if r.Model != "rule" {
			t.Fatalf("降级评分来源应为 rule，实际 %q", r.Model)
		}
	}

	// 7. 沉淀规则 / 定时状态 / 变更与任务
	rules, err := a.GetLearnedRules()
	if err != nil || rules == nil {
		t.Fatalf("GetLearnedRules 异常: %v", err)
	}
	if _, err := a.GetScheduleStatus(); err != nil {
		t.Fatal(err)
	}
	if _, err := a.GetChanges(10); err != nil {
		t.Fatal(err)
	}
	if _, err := a.GetTasks(); err != nil {
		t.Fatal(err)
	}

	// 8. 导出内容（按查询条件）
	rows, err := a.store.ListAssetsByQuery(model.AssetQuery{Keyword: "Redis", Sort: "score"})
	if err != nil || len(rows) != 1 {
		t.Fatalf("导出查询异常: %d, %v", len(rows), err)
	}
	if csv := string(export.CSV(rows)); !strings.Contains(csv, "Redis") || !strings.Contains(csv, "生产缓存") {
		t.Fatalf("CSV 内容异常: %s", csv)
	}
	if html := string(export.HTML(rows)); !strings.Contains(html, "Redis") {
		t.Fatalf("HTML 内容异常")
	}

	// 9. Agent 自主补探（LLM 恢复配置）
	cfg.AI.Endpoint = srv.URL
	if err := a.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	report, err := a.AnalyzeAsset("127.0.0.1", 6379, "tcp")
	if err != nil {
		t.Fatalf("AnalyzeAsset 异常: %v", err)
	}
	if report.Rounds != 2 || !strings.Contains(report.Summary, "Redis") {
		t.Fatalf("Agent 研判结果异常: %+v", report)
	}
	if len(report.Evidence) == 0 {
		t.Fatal("Agent 研判缺少证据")
	}
}
