package store

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"muster/internal/model"
)

func TestComputeChanges(t *testing.T) {
	s := newTestStore(t)

	// 扫描前：库里有 A（Old / Nginx）和 C（本轮将消失）
	before := []model.Asset{
		{Host: "10.0.0.1", Port: 80, Scheme: "http", Status: 200, Title: "Old", Server: "nginx", Fingerprint: []string{"Nginx"}},
		{Host: "10.0.0.3", Port: 80, Scheme: "http", Status: 200, Title: "Gone", Fingerprint: []string{"Apache"}},
	}
	if err := s.UpsertAssets(before); err != nil {
		t.Fatal(err)
	}
	if err := s.PrepareSnapshot(); err != nil {
		t.Fatal(err)
	}

	// 本轮：A 标题/指纹变化（changed）、B 新发现（added）、C 未出现（removed）
	found := map[string]model.Asset{
		AssetKey("10.0.0.1", 80, "http"): {
			Host: "10.0.0.1", Port: 80, Scheme: "http", Status: 200, Title: "New",
			Server: "nginx", Fingerprint: []string{"Nginx", "Vue"}, TaskID: "t2",
		},
		AssetKey("10.0.0.2", 443, "https"): {
			Host: "10.0.0.2", Port: 443, Scheme: "https", Status: 200, Title: "New Site",
			Fingerprint: []string{"TLS"}, TaskID: "t2",
		},
	}
	scanned := map[string]bool{"10.0.0.1": true, "10.0.0.2": true, "10.0.0.3": true}

	n, err := s.ComputeChanges("t2", found, scanned)
	if err != nil {
		t.Fatalf("ComputeChanges: %v", err)
	}
	if n != 3 {
		t.Fatalf("期望 3 条变更，得到 %d", n)
	}

	changes, err := s.ListChanges(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(changes) != 3 {
		t.Fatalf("ListChanges 期望 3，得到 %d", len(changes))
	}

	counts := map[string]int{}
	for _, c := range changes {
		counts[c.ChangeType]++
		if c.TaskID != "t2" {
			t.Errorf("taskID 错误: %q", c.TaskID)
		}
		if c.Host == "10.0.0.1" && c.ChangeType == "changed" {
			if !strings.Contains(c.Detail, "标题") || !strings.Contains(c.Detail, "指纹") {
				t.Errorf("changed 详情缺少字段: %q", c.Detail)
			}
		}
	}
	if counts["added"] != 1 || counts["changed"] != 1 || counts["removed"] != 1 {
		t.Errorf("变更类型统计错误: %v", counts)
	}

	// 快照已刷新为扫描后状态，同样输入不应重复报变更
	n2, err := s.ComputeChanges("t3", found, scanned)
	if err != nil {
		t.Fatal(err)
	}
	if n2 != 0 {
		t.Errorf("重复计算应无变更，得到 %d", n2)
	}
}

func TestComputeChangesIgnoresOutOfScope(t *testing.T) {
	s := newTestStore(t)
	if err := s.UpsertAssets([]model.Asset{{Host: "192.168.1.1", Port: 80, Scheme: "http", Status: 200}}); err != nil {
		t.Fatal(err)
	}
	if err := s.PrepareSnapshot(); err != nil {
		t.Fatal(err)
	}
	// 扫描范围只有 10.0.0.1，库里的 192.168.1.1 不应被误报下线
	n, err := s.ComputeChanges("t1", map[string]model.Asset{}, map[string]bool{"10.0.0.1": true})
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Errorf("范围外资产不应产生变更，得到 %d", n)
	}
}

func TestListTasks(t *testing.T) {
	s := newTestStore(t)
	now := time.Now()
	if err := s.SaveTask(model.TaskMeta{TaskID: "t1", Mode: "fast", AssetsFound: 3, StartedAt: now}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveTask(model.TaskMeta{TaskID: "t2", Mode: "deep", FullRange: true, AssetsFound: 9,
		StartedAt: now.Add(time.Minute), FinishedAt: now.Add(2 * time.Minute)}); err != nil {
		t.Fatal(err)
	}
	tasks, err := s.ListTasks(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != 2 {
		t.Fatalf("期望 2 条任务，得到 %d", len(tasks))
	}
	if tasks[0].TaskID != "t2" {
		t.Errorf("应按开始时间倒序，首条为 %q", tasks[0].TaskID)
	}
	if !tasks[0].FullRange || tasks[0].PortsOpen != 0 {
		t.Errorf("t2 字段解析错误: %+v", tasks[0])
	}
}

// 白屏回归：空库时三个列表接口必须返回 []（序列化为空数组），不能是 nil（序列化为 null）。
// 前端拿到 null 后 .length 直接抛 TypeError，整个 Vue 组件渲染失败 → 白屏。
func TestEmptyListsMarshalToArray(t *testing.T) {
	s := newTestStore(t)

	cases := []struct {
		name string
		get  func() (any, error)
	}{
		{"ListAssets", func() (any, error) { return s.ListAssets(10) }},
		{"ListChanges", func() (any, error) { return s.ListChanges(10) }},
		{"ListTasks", func() (any, error) { return s.ListTasks(10) }},
	}
	for _, c := range cases {
		v, err := c.get()
		if err != nil {
			t.Fatalf("%s 出错: %v", c.name, err)
		}
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("%s 序列化失败: %v", c.name, err)
		}
		if got := string(b); got != "[]" {
			t.Errorf("%s 空库应序列化为 []，实际为 %s（nil slice 会变成 null 导致前端白屏）", c.name, got)
		}
	}
}
