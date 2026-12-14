package store

import (
	"path/filepath"
	"testing"
	"time"

	"muster/internal/model"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open 失败: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

func TestOpenCreatesSchema(t *testing.T) {
	s := newTestStore(t)
	for _, table := range []string{"assets", "settings", "tasks"} {
		var name string
		err := s.db.QueryRow(`SELECT name FROM sqlite_master WHERE type='table' AND name=?`, table).Scan(&name)
		if err != nil {
			t.Fatalf("表 %s 未创建: %v", table, err)
		}
	}
}

func TestUpsertAssetsAndList(t *testing.T) {
	s := newTestStore(t)
	assets := []model.Asset{
		{Host: "10.0.0.1", Port: 80, Scheme: "http", Status: 200, Title: "A", Fingerprint: []string{"nginx"}},
		{Host: "10.0.0.1", Port: 443, Scheme: "https", Status: 200, Title: "B", Fingerprint: []string{"tls"}},
		{Host: "10.0.0.2", Port: 22, Scheme: "tcp", Status: 0, Title: "SSH", Fingerprint: []string{"tcp-open"}},
	}
	if err := s.UpsertAssets(assets); err != nil {
		t.Fatalf("UpsertAssets 失败: %v", err)
	}
	got, err := s.ListAssets(10)
	if err != nil {
		t.Fatalf("ListAssets 失败: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("期望 3 条资产，实际 %d", len(got))
	}
	if got[0].Title == "" || got[0].FirstSeen.IsZero() {
		t.Fatalf("资产字段未正确回读: %+v", got[0])
	}
	if len(got[0].Fingerprint) == 0 {
		t.Fatal("Fingerprint 未持久化")
	}
}

func TestUpsertAssetsDedup(t *testing.T) {
	s := newTestStore(t)
	first := model.Asset{Host: "10.0.0.1", Port: 80, Scheme: "http", Title: "旧标题", Fingerprint: []string{"old"}}
	if err := s.UpsertAssets([]model.Asset{first}); err != nil {
		t.Fatal(err)
	}
	// 相同 (host, port, scheme) 再写一次，应更新而非新增
	second := model.Asset{Host: "10.0.0.1", Port: 80, Scheme: "http", Title: "新标题", Fingerprint: []string{"new"}}
	if err := s.UpsertAssets([]model.Asset{second}); err != nil {
		t.Fatal(err)
	}
	got, err := s.ListAssets(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("唯一约束未生效，期望 1 条，实际 %d", len(got))
	}
	if got[0].Title != "新标题" || got[0].Fingerprint[0] != "new" {
		t.Fatalf("未执行 UPDATE: %+v", got[0])
	}
}

func TestUpsertAssetsEmpty(t *testing.T) {
	s := newTestStore(t)
	if err := s.UpsertAssets(nil); err != nil {
		t.Fatalf("空切片不应报错: %v", err)
	}
}

func TestSettingsDefaultAndRoundTrip(t *testing.T) {
	s := newTestStore(t)
	def, err := s.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if def.MaxRate != 200 {
		t.Fatalf("默认 MaxRate 期望 200，实际 %d", def.MaxRate)
	}
	if def.Theme != "light" {
		t.Fatalf("默认 Theme 期望 light，实际 %q", def.Theme)
	}

	want := model.Settings{Whitelist: "10.0.0.0/24\n192.168.1.1", AllowPublic: true, MaxRate: 50, Theme: "dark"}
	if err := s.SaveSettings(want); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.Whitelist != want.Whitelist || got.AllowPublic != want.AllowPublic || got.MaxRate != want.MaxRate || got.Theme != want.Theme {
		t.Fatalf("设置回读不一致: got %+v want %+v", got, want)
	}
}

// TestSettingsLegacyNoTheme 模拟老库（JSON 里没有 theme 字段），读取时应补默认 light
func TestSettingsLegacyNoTheme(t *testing.T) {
	s := newTestStore(t)
	// 直接写入老格式 JSON（无 theme 字段）
	_, err := s.db.Exec(`INSERT INTO settings(key, value) VALUES ('main', ?)`,
		`{"whitelist":"10.0.0.1","allowPublic":false,"maxRate":200}`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.Theme != "light" {
		t.Fatalf("老库缺 theme 时应补默认 light，实际 %q", got.Theme)
	}
}

func TestSaveTaskUpsert(t *testing.T) {
	s := newTestStore(t)
	started := time.Now().Add(-time.Minute).Truncate(time.Second)
	meta := model.TaskMeta{
		TaskID: "t1", Mode: "deep", FullRange: true, PortCount: 65535,
		HostsAlive: 2, PortsOpen: 14, AssetsFound: 9, StartedAt: started,
	}
	if err := s.SaveTask(meta); err != nil {
		t.Fatal(err)
	}
	meta.PortsOpen = 20
	meta.FinishedAt = time.Now().Truncate(time.Second)
	if err := s.SaveTask(meta); err != nil {
		t.Fatal(err)
	}
	var n int
	var ports, assets int
	err := s.db.QueryRow(`SELECT COUNT(*), MAX(ports_open), MAX(assets_found) FROM tasks WHERE task_id='t1'`).Scan(&n, &ports, &assets)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("同一 task_id 应只有 1 条审计记录，实际 %d", n)
	}
	if ports != 20 || assets != 9 {
		t.Fatalf("更新未生效: ports=%d assets=%d", ports, assets)
	}
}

func TestListAssetsRespectsLimit(t *testing.T) {
	s := newTestStore(t)
	assets := make([]model.Asset, 30)
	for i := range assets {
		assets[i] = model.Asset{Host: "10.0.0.1", Port: 1000 + i, Scheme: "tcp", Title: "svc"}
	}
	if err := s.UpsertAssets(assets); err != nil {
		t.Fatal(err)
	}
	got, err := s.ListAssets(5)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 5 {
		t.Fatalf("limit 未生效，期望 5，实际 %d", len(got))
	}
}
