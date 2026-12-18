package store

import (
	"testing"
	"time"

	"muster/internal/model"
)

func seedQueryAssets(t *testing.T) *Store {
	t.Helper()
	s := newTestStore(t)
	base := time.Now()
	assets := []model.Asset{
		{Host: "10.0.0.1", Port: 80, Scheme: "http", Status: 200, Title: "路由器", Server: "nginx", Fingerprint: []string{"Nginx"}, TaskID: "t1", FirstSeen: base, LastSeen: base.Add(1 * time.Minute)},
		{Host: "10.0.0.2", Port: 8080, Scheme: "http", Status: 200, Title: "Jenkins", Server: "Jetty", Fingerprint: []string{"Jetty", "Jenkins"}, TaskID: "t1", FirstSeen: base, LastSeen: base.Add(2 * time.Minute)},
		{Host: "10.0.0.3", Port: 443, Scheme: "https", Status: 200, Title: "OA", Server: "Apache", Fingerprint: []string{"Apache"}, TaskID: "t2", FirstSeen: base, LastSeen: base.Add(3 * time.Minute)},
		{Host: "10.0.0.4", Port: 9090, Scheme: "http", Status: 500, Title: "错误页", Server: "Tomcat", Fingerprint: []string{"Tomcat"}, TaskID: "t2", FirstSeen: base, LastSeen: base.Add(4 * time.Minute)},
		{Host: "10.0.0.5", Port: 3306, Scheme: "tcp", Status: 0, Title: "", Server: "MySQL", Fingerprint: []string{"MySQL"}, TaskID: "t1", FirstSeen: base, LastSeen: base.Add(5 * time.Minute)},
	}
	if err := s.UpsertAssets(assets); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestQueryAssetsPagination(t *testing.T) {
	s := seedQueryAssets(t)

	p1, err := s.QueryAssets(model.AssetQuery{Page: 1, PageSize: 2, Sort: "recent"})
	if err != nil {
		t.Fatal(err)
	}
	if p1.Total != 5 {
		t.Errorf("Total=%d, want 5", p1.Total)
	}
	if len(p1.Items) != 2 {
		t.Fatalf("第 1 页条数=%d, want 2", len(p1.Items))
	}
	// recent 排序：last_seen 倒序，第 1 页应是 10.0.0.5 和 10.0.0.4
	if p1.Items[0].Host != "10.0.0.5" || p1.Items[1].Host != "10.0.0.4" {
		t.Errorf("recent 排序第 1 页顺序不对: %s, %s", p1.Items[0].Host, p1.Items[1].Host)
	}
	// 当前页应带风险等级（MySQL 3306 → high）
	if p1.Items[0].RiskLevel != "high" {
		t.Errorf("MySQL 资产应带 high 风险等级, got %q", p1.Items[0].RiskLevel)
	}

	p3, err := s.QueryAssets(model.AssetQuery{Page: 3, PageSize: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(p3.Items) != 1 || p3.Items[0].Host != "10.0.0.1" {
		t.Errorf("第 3 页应剩 1 条 10.0.0.1, got %+v", p3.Items)
	}
	if p3.Total != 5 {
		t.Errorf("第 3 页 Total=%d, want 5", p3.Total)
	}

	// 非法分页参数兜底
	bad, err := s.QueryAssets(model.AssetQuery{Page: 0, PageSize: 0})
	if err != nil {
		t.Fatal(err)
	}
	if bad.Page != 1 || bad.PageSize != defaultAssetPageSize {
		t.Errorf("默认分页参数应夹紧为 page=1 size=%d, got page=%d size=%d", defaultAssetPageSize, bad.Page, bad.PageSize)
	}
	big, err := s.QueryAssets(model.AssetQuery{PageSize: 9999})
	if err != nil {
		t.Fatal(err)
	}
	if big.PageSize != maxAssetPageSize {
		t.Errorf("PageSize 应夹紧到 %d, got %d", maxAssetPageSize, big.PageSize)
	}
}

func TestQueryAssetsFilters(t *testing.T) {
	s := seedQueryAssets(t)

	// 关键词：命中标题 / 指纹
	kw, err := s.QueryAssets(model.AssetQuery{Keyword: "jenkins", PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if kw.Total != 1 || kw.Items[0].Host != "10.0.0.2" {
		t.Errorf("keyword=jenkins 应命中 10.0.0.2, got total=%d items=%v", kw.Total, kw.Items)
	}
	// 关键词里的 LIKE 通配符按字面处理
	pct, err := s.QueryAssets(model.AssetQuery{Keyword: "%", PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if pct.Total != 0 {
		t.Errorf("keyword=%% 应按字面匹配，期望 0 条，got %d", pct.Total)
	}

	// 协议筛选
	httpOnly, err := s.QueryAssets(model.AssetQuery{Protocol: "http", PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if httpOnly.Total != 3 {
		t.Errorf("protocol=http 期望 3 条, got %d", httpOnly.Total)
	}

	// 状态筛选：warn = 非 tcp 且 >=400
	warn, err := s.QueryAssets(model.AssetQuery{Status: "warn", PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if warn.Total != 1 || warn.Items[0].Host != "10.0.0.4" {
		t.Errorf("status=warn 期望只有 10.0.0.4, got total=%d", warn.Total)
	}
	ok, err := s.QueryAssets(model.AssetQuery{Status: "ok", PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if ok.Total != 4 {
		t.Errorf("status=ok 期望 4 条, got %d", ok.Total)
	}

	// 任务筛选
	t2, err := s.QueryAssets(model.AssetQuery{TaskID: "t2", PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if t2.Total != 2 {
		t.Errorf("taskId=t2 期望 2 条, got %d", t2.Total)
	}

	// 排序
	byHost, err := s.QueryAssets(model.AssetQuery{Sort: "host", PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if byHost.Items[0].Host != "10.0.0.1" || byHost.Items[4].Host != "10.0.0.5" {
		t.Errorf("host 排序不对: 首=%s 尾=%s", byHost.Items[0].Host, byHost.Items[4].Host)
	}
	byPort, err := s.QueryAssets(model.AssetQuery{Sort: "port", PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if byPort.Items[0].Port != 80 || byPort.Items[4].Port != 9090 {
		t.Errorf("port 排序不对: 首=%d 尾=%d", byPort.Items[0].Port, byPort.Items[4].Port)
	}
}

func TestListAssetsByQueryIgnoresPaging(t *testing.T) {
	s := seedQueryAssets(t)
	// 带分页参数也应返回全部匹配资产（导出用）
	all, err := s.ListAssetsByQuery(model.AssetQuery{Protocol: "http", Page: 1, PageSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 3 {
		t.Errorf("导出查询应返回全部 3 条 http 资产，忽略分页，got %d", len(all))
	}
}
