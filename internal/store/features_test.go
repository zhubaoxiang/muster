package store

import (
	"testing"
	"time"

	"muster/internal/model"
)

// 人工标注在重扫（upsert）后必须保留。
func TestAssetMetaSurvivesUpsert(t *testing.T) {
	s := newTestStore(t)
	now := time.Now()
	a := model.Asset{Host: "10.0.0.9", Port: 80, Scheme: "http", Title: "旧标题",
		Server: "nginx", Fingerprint: []string{"Nginx"}, TaskID: "t1", FirstSeen: now, LastSeen: now}
	if err := s.UpsertAssets([]model.Asset{a}); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateAssetMeta("10.0.0.9", 80, "http", model.AssetMeta{
		Group: "生产集群", Owner: "张三", Importance: "critical", Note: "核心",
	}); err != nil {
		t.Fatal(err)
	}

	// 模拟重扫：内容变了
	a.Title = "新标题"
	a.TaskID = "t2"
	a.Fingerprint = []string{"Nginx", "Vue"}
	if err := s.UpsertAssets([]model.Asset{a}); err != nil {
		t.Fatal(err)
	}

	list, err := s.ListAssets(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("期望 1 条资产，实际 %d", len(list))
	}
	got := list[0]
	if got.Title != "新标题" {
		t.Errorf("探测字段应更新，Title=%s", got.Title)
	}
	if got.Group != "生产集群" || got.Owner != "张三" || got.Importance != "critical" || got.Note != "核心" {
		t.Errorf("人工标注被重扫覆盖: %+v", got)
	}
}

func TestDashboardStats(t *testing.T) {
	s := newTestStore(t)
	now := time.Now()
	assets := []model.Asset{
		{Host: "10.0.0.1", Port: 80, Scheme: "http", Fingerprint: []string{"Nginx"}, TaskID: "t1", FirstSeen: now, LastSeen: now},
		{Host: "10.0.0.2", Port: 80, Scheme: "http", Fingerprint: []string{"Nginx"}, TaskID: "t1", FirstSeen: now, LastSeen: now},
		{Host: "10.0.0.2", Port: 3306, Scheme: "tcp", Fingerprint: []string{"MySQL"}, TaskID: "t1", FirstSeen: now, LastSeen: now},
	}
	if err := s.UpsertAssets(assets); err != nil {
		t.Fatal(err)
	}
	st, err := s.GetDashboardStats()
	if err != nil {
		t.Fatal(err)
	}
	if st.TotalAssets != 3 {
		t.Errorf("TotalAssets=%d, want 3", st.TotalAssets)
	}
	if st.TotalHosts != 2 {
		t.Errorf("TotalHosts=%d, want 2", st.TotalHosts)
	}
	if st.TotalPorts != 2 {
		t.Errorf("TotalPorts=%d, want 2 (80,3306)", st.TotalPorts)
	}
	if len(st.SchemeDist) != 2 {
		t.Errorf("SchemeDist=%v, want 2 entries", st.SchemeDist)
	}
	if len(st.RiskDist) == 0 || st.RiskDist[0].Count < 1 {
		t.Errorf("RiskDist 应至少含 1 条高危, got %v", st.RiskDist)
	}
	if len(st.ChangeTrend) != 14 || len(st.TaskTrend) != 14 {
		t.Errorf("趋势数组长度应为 14, got change=%d task=%d", len(st.ChangeTrend), len(st.TaskTrend))
	}
}

func TestGetRiskFindings(t *testing.T) {
	s := newTestStore(t)
	now := time.Now()
	assets := []model.Asset{
		{Host: "10.0.0.1", Port: 3306, Scheme: "tcp", Fingerprint: []string{"MySQL"}, Server: "MySQL", TaskID: "t1", FirstSeen: now, LastSeen: now},
		{Host: "10.0.0.2", Port: 6379, Scheme: "tcp", Fingerprint: []string{"Redis"}, Server: "Redis", TaskID: "t1", FirstSeen: now, LastSeen: now},
		{Host: "10.0.0.3", Port: 80, Scheme: "http", Fingerprint: []string{"Nginx"}, Server: "nginx", TaskID: "t1", FirstSeen: now, LastSeen: now},
	}
	if err := s.UpsertAssets(assets); err != nil {
		t.Fatal(err)
	}
	findings, err := s.GetRiskFindings()
	if err != nil {
		t.Fatal(err)
	}
	high := 0
	for _, f := range findings {
		if f.Level == "high" {
			high++
		}
	}
	if high < 2 {
		t.Errorf("MySQL + Redis 应至少 2 条高危, got %d (findings=%v)", high, findings)
	}
	if len(findings) > 1 && findings[0].Level != "high" {
		t.Errorf("首位应为高危, got %s", findings[0].Level)
	}
}
