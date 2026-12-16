package main

import "testing"

// 绑定方法可能在 OnStartup 之前被前端调用；构造 App 时就必须能安全查询存储。
func TestBindingsUsableBeforeStartup(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	a := NewApp()
	if a.store != nil {
		defer a.store.Close()
	}
	if a.store == nil {
		t.Fatal("NewApp 应同步打开数据库，避免前端抢在 OnStartup 前调用时看到空存储")
	}
	if _, err := a.GetAssets(10); err != nil {
		t.Fatalf("启动前调用 GetAssets 失败: %v", err)
	}
	if _, err := a.GetChanges(10); err != nil {
		t.Fatalf("启动前调用 GetChanges 失败: %v", err)
	}
	if _, err := a.GetTasks(); err != nil {
		t.Fatalf("启动前调用 GetTasks 失败: %v", err)
	}
	if _, err := a.GetSettings(); err != nil {
		t.Fatalf("启动前调用 GetSettings 失败: %v", err)
	}
}
