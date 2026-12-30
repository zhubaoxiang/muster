package main

import (
	"strings"
	"testing"
	"time"

	"muster/internal/model"
)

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

func TestTestAIConnectionValidation(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	a := NewApp()
	if a.store != nil {
		defer a.store.Close()
	}
	if _, err := a.TestAIConnection(model.AISettings{Protocol: "openai"}); err == nil {
		t.Fatal("缺少地址与模型时应直接报配置错误")
	}
	_, err := a.TestAIConnection(model.AISettings{
		Protocol: "openai", Endpoint: "http://127.0.0.1:1/v1", Model: "m", TimeoutS: 3,
	})
	if err == nil || !strings.Contains(err.Error(), "连接失败") {
		t.Fatalf("不可达地址应返回连接失败: %v", err)
	}
}

func TestRescoreAssetsFallback(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())
	a := NewApp()
	if a.store != nil {
		defer a.store.Close()
	}
	now := time.Now()
	if err := a.store.UpsertAssets([]model.Asset{
		{Host: "10.0.0.9", Port: 3306, Scheme: "tcp", FirstSeen: now, LastSeen: now},
	}); err != nil {
		t.Fatal(err)
	}
	n, err := a.RescoreAssets()
	if err != nil || n != 1 {
		t.Fatalf("RescoreAssets = %d, %v", n, err)
	}
	list, err := a.GetAssetRiskScores(10)
	if err != nil || len(list) != 1 {
		t.Fatalf("GetAssetRiskScores = %+v, %v", list, err)
	}
	if list[0].Score < 65 || list[0].Model != "rule" || list[0].Reason == "" {
		t.Fatalf("模型不可用时未正确降级为规则基线: %+v", list[0])
	}
}
