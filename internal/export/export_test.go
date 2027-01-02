package export

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"muster/internal/model"
)

func sampleAssets() []model.Asset {
	ts := time.Date(2026, 12, 14, 15, 38, 0, 0, time.UTC)
	return []model.Asset{
		{ID: 1, Host: "192.168.1.1", Port: 80, Scheme: "http", Status: 200,
			Title: "路由器, \"登录\"\n页", Server: "nginx", Fingerprint: []string{"Nginx", "A|B"},
			TaskID: "t1", FirstSeen: ts, LastSeen: ts,
			Group: "生产网", Owner: "张三", Importance: "critical", AIScore: 88, Note: "核心设备"},
		{ID: 2, Host: "10.0.0.5", Port: 22, Scheme: "tcp", Status: 0,
			Title: "", Server: "", Fingerprint: nil, TaskID: "t2", FirstSeen: ts, LastSeen: ts, AIScore: -1},
	}
}

func TestCSV_BOMAndHeader(t *testing.T) {
	got := CSV(sampleAssets())
	if !bytes.HasPrefix(got, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("CSV 缺少 UTF-8 BOM")
	}
	firstLine := strings.SplitN(string(got), "\n", 2)[0]
	for _, col := range csvColumns {
		if !strings.Contains(firstLine, col) {
			t.Errorf("表头缺少列 %q", col)
		}
	}
}

func TestCSV_RoundTrip(t *testing.T) {
	got := CSV(sampleAssets())
	r := csv.NewReader(bytes.NewReader(got))
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatalf("CSV 解析失败: %v", err)
	}
	if len(rows) != 3 { // 1 表头 + 2 数据
		t.Fatalf("期望 3 行，得到 %d", len(rows))
	}
	if len(rows[0]) != len(csvColumns) {
		t.Fatalf("表头列数不符: %d", len(rows[0]))
	}
	// 含逗号/引号/换行的标题应被完整还原
	if rows[1][5] != "路由器, \"登录\"\n页" {
		t.Errorf("标题转义后未正确还原: %q", rows[1][5])
	}
	// 指纹用 | 连接
	if rows[1][7] != "Nginx | A|B" {
		t.Errorf("指纹列不符: %q", rows[1][7])
	}
	// 时间格式
	if rows[1][9] != "2026-12-14 15:38:00" {
		t.Errorf("时间格式不符: %q", rows[1][9])
	}
	// 空指纹上传应为 ""
	if rows[2][7] != "" {
		t.Errorf("空指纹列应为空: %q", rows[2][7])
	}
	// 追加列：业务标注与 AI 评分（未评分输出空串）
	if rows[1][11] != "生产网" || rows[1][12] != "张三" || rows[1][13] != "关键" ||
		rows[1][14] != "88" || rows[1][15] != "核心设备" {
		t.Errorf("业务标注/AI 评分列异常: %v", rows[1][11:])
	}
	if rows[2][13] != "" || rows[2][14] != "" {
		t.Errorf("未标注资产的新列应为空: %v", rows[2][11:])
	}
}

func TestHTML_ContentAndEscape(t *testing.T) {
	got := string(HTML(sampleAssets()))
	for _, want := range []string{"<!DOCTYPE html>", "资产清单", "192.168.1.1", "TCP开放", "路由器", "Nginx"} {
		if !strings.Contains(got, want) {
			t.Errorf("HTML 缺少内容 %q", want)
		}
	}
	// HTML 特殊字符应被转义，避免破坏结构
	if strings.Contains(got, `路由器, "登录"<br>页`) {
		t.Error("HTML 未转义资产内容")
	}
	if !strings.Contains(got, "路由器, &#34;登录&#34;") {
		t.Error("HTML 引号未转义为实体")
	}
	if strings.Contains(got, `class="empty"`) {
		t.Error("有资产时不应渲染空态")
	}
	for _, want := range []string{"生产网", "张三", "关键", ">88<", "核心设备"} {
		if !strings.Contains(got, want) {
			t.Errorf("HTML 缺少业务标注/评分内容 %q", want)
		}
	}
}

func TestHTML_Empty(t *testing.T) {
	got := string(HTML(nil))
	if !strings.Contains(got, "暂无资产") {
		t.Error("空资产列表应渲染空态提示")
	}
}
