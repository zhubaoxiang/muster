package store

import (
	"path/filepath"
	"testing"
	"time"

	"muster/internal/model"
)

func TestSettingsDefaultsAndLegacyCompat(t *testing.T) {
	s := newTestStore(t)

	// 新库：应带齐默认值（关闭到托盘 / 完成通知默认开，默认模式 fast、并发 50）
	got, err := s.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got.DefaultMode != "fast" || got.DefaultConcurrency != 50 {
		t.Fatalf("默认模式/并发不对: %+v", got)
	}
	if !got.CloseToTray || !got.NotifyOnFinish {
		t.Fatalf("关闭到托盘/完成通知应默认开启: %+v", got)
	}

	// 老库：settings 里只有旧字段时，新开关要按默认值补齐而不是变成 false
	_, err = s.db.Exec(`INSERT INTO settings(key, value) VALUES ('main', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`,
		`{"whitelist":"10.0.0.1","allowPublic":false,"maxRate":150,"theme":"dark"}`)
	if err != nil {
		t.Fatal(err)
	}
	old, err := s.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if !old.CloseToTray || !old.NotifyOnFinish {
		t.Fatalf("老库缺字段应补默认 true: %+v", old)
	}
	if old.DefaultMode != "fast" || old.DefaultConcurrency != 50 {
		t.Fatalf("老库缺字段应补默认模式/并发: %+v", old)
	}
	if old.MaxRate != 150 || old.Theme != "dark" {
		t.Fatalf("老库已有字段不应被改: %+v", old)
	}

	// 默认并发不能超过并发硬顶
	if err := s.SaveSettings(model.Settings{MaxRate: 30, DefaultConcurrency: 99}); err != nil {
		t.Fatal(err)
	}
	clamped, _ := s.GetSettings()
	if clamped.DefaultConcurrency != 30 {
		t.Fatalf("默认并发应夹到 MaxRate: %+v", clamped)
	}
}

func TestBackupToProducesReadableCopy(t *testing.T) {
	s := newTestStore(t)
	if err := s.UpsertAssets([]model.Asset{
		{Host: "10.0.0.1", Port: 80, Scheme: "http", Status: 200, Title: "A"},
	}); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "backup.db")
	if err := s.BackupTo(dst); err != nil {
		t.Fatalf("BackupTo: %v", err)
	}
	// 备份文件应能独立打开并读到数据
	cp, err := Open(dst)
	if err != nil {
		t.Fatalf("打开备份失败: %v", err)
	}
	defer cp.Close()
	assets, err := cp.ListAssets(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(assets) != 1 || assets[0].Host != "10.0.0.1" {
		t.Fatalf("备份内容不对: %+v", assets)
	}
	_ = cp.Close()
	// 目标已存在时应覆盖成功
	if err := s.BackupTo(dst); err != nil {
		t.Fatalf("覆盖备份失败: %v", err)
	}
}

func TestCleanupHistoryAndOfflineAssets(t *testing.T) {
	s := newTestStore(t)

	// 资产：A 在线（最新变更 changed），B 已下线（最新变更 removed），C 无变更记录（保留）
	if err := s.UpsertAssets([]model.Asset{
		{Host: "10.0.0.1", Port: 80, Scheme: "http", Title: "Online"},
		{Host: "10.0.0.2", Port: 80, Scheme: "http", Title: "Offline"},
		{Host: "10.0.0.3", Port: 80, Scheme: "http", Title: "NoChange"},
	}); err != nil {
		t.Fatal(err)
	}
	old := time.Now().AddDate(0, 0, -60).Format(time.RFC3339)
	recent := time.Now().Format(time.RFC3339)
	insertChange := func(host, typ, at string) {
		t.Helper()
		if _, err := s.db.Exec(`INSERT INTO asset_changes
			(task_id, change_type, host, port, scheme, detail, detected_at) VALUES (?,?,?,?,?,?,?)`,
			"t1", typ, host, 80, "http", "d", at); err != nil {
			t.Fatal(err)
		}
	}
	insertChange("10.0.0.2", "added", old)   // 老记录
	insertChange("10.0.0.2", "removed", old) // 最新是 removed → B 为下线资产
	insertChange("10.0.0.1", "changed", recent)

	if err := s.SaveTask(model.TaskMeta{
		TaskID: "old-task", Mode: "deep", StartedAt: time.Now().AddDate(0, 0, -40), FinishedAt: time.Now().AddDate(0, 0, -40),
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveTask(model.TaskMeta{
		TaskID: "new-task", Mode: "fast", StartedAt: time.Now(), FinishedAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}

	// 只保留 30 天：删 1 个旧任务；B 的两条老变更里「added」被删，但「removed」是该资产
	// 最新一条记录会保留（用于判断下线），A 的最近变更保留；不清资产
	res, err := s.Cleanup(model.CleanupOptions{OlderThanDays: 30})
	if err != nil {
		t.Fatal(err)
	}
	if res.Tasks != 1 || res.Changes != 1 || res.OfflineAssets != 0 {
		t.Fatalf("清理统计不对: %+v", res)
	}

	// 再清理已下线资产：删 B（10.0.0.2），A/C 保留
	res2, err := s.Cleanup(model.CleanupOptions{RemoveOffline: true})
	if err != nil {
		t.Fatal(err)
	}
	if res2.OfflineAssets != 1 {
		t.Fatalf("应清理 1 条下线资产: %+v", res2)
	}
	assets, err := s.ListAssets(10)
	if err != nil {
		t.Fatal(err)
	}
	left := map[string]bool{}
	for _, a := range assets {
		left[a.Host] = true
	}
	if left["10.0.0.2"] || !left["10.0.0.1"] || !left["10.0.0.3"] {
		t.Fatalf("资产清理结果不对: %+v", left)
	}
}

func TestSettingsPortSelectionCustomNames(t *testing.T) {
	s := newTestStore(t)
	sel := model.PortSelection{
		Disabled: []int{80, 80, 0, 70000},
		Extra: []model.PortInfo{
			{Port: 8081, Name: "  业务网关 "},
			{Port: 8081, Name: "重复端口丢弃"},
			{Port: 0, Name: "非法端口"},
			{Port: 9999, Name: ""},
		},
	}
	if err := s.SaveSettings(model.Settings{
		MaxRate: 100, DefaultConcurrency: 20, Theme: "light", DefaultMode: "fast",
		FastPorts: sel,
	}); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.FastPorts.Disabled) != 1 || got.FastPorts.Disabled[0] != 80 {
		t.Fatalf("禁用端口归一化不对: %+v", got.FastPorts.Disabled)
	}
	if len(got.FastPorts.Extra) != 2 {
		t.Fatalf("自定义端口归一化应为 2 条: %+v", got.FastPorts.Extra)
	}
	if got.FastPorts.Extra[0].Port != 8081 || got.FastPorts.Extra[0].Name != "业务网关" {
		t.Fatalf("自定义端口服务名未被保留/修剪: %+v", got.FastPorts.Extra[0])
	}
	if got.FastPorts.Extra[1].Port != 9999 || got.FastPorts.Extra[1].Name != "" {
		t.Fatalf("无服务名自定义端口不对: %+v", got.FastPorts.Extra[1])
	}
}
