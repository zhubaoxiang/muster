package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/simplifiedchinese"
)

func writeTemp(t *testing.T, name string, data []byte) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestReadTargetFileTXT(t *testing.T) {
	p := writeTemp(t, "targets.txt", []byte(strings.Join([]string{
		"# 内网目标",
		"192.168.1.0/24",
		"10.0.0.5",
		"10.0.0.10-10.0.0.20",
		"192.168.1.100-120",
		"192.168.2.0/255.255.255.0",
		"",
		"乱七八糟的一行",
	}, "\r\n")))

	res, err := readTargetFile(p)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"192.168.1.0/24", "10.0.0.5", "10.0.0.10-10.0.0.20", "192.168.1.100-192.168.1.120", "192.168.2.0/24"}
	if strings.Join(res.Targets, "|") != strings.Join(want, "|") {
		t.Fatalf("目标 = %v, want %v", res.Targets, want)
	}
	if res.Total != 5 || res.File != "targets.txt" {
		t.Fatalf("Total=%d File=%q", res.Total, res.File)
	}
	if len(res.Skipped) != 1 || !strings.Contains(res.Skipped[0], "第 8 行") {
		t.Fatalf("坏行提示 = %v", res.Skipped)
	}
}

func TestReadTargetFileCSVGBK(t *testing.T) {
	// 中文 Windows 下 Excel 另存的 CSV 是 GBK：模拟一封带表头与备注列的 GBK 文件
	utf8Text := "IP地址,归属\n10.0.0.1,核心交换机\n172.16.0.0/16,办公网段\n"
	gbk, err := simplifiedchinese.GBK.NewEncoder().Bytes([]byte(utf8Text))
	if err != nil {
		t.Fatal(err)
	}
	p := writeTemp(t, "targets.csv", gbk)

	res, err := readTargetFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(res.Targets, "|") != "10.0.0.1|172.16.0.0/16" {
		t.Fatalf("GBK CSV 解析 = %v", res.Targets)
	}
	if len(res.Skipped) != 0 {
		t.Fatalf("表头应被静默忽略，实际: %v", res.Skipped)
	}
}

func TestReadTargetFileEmptyAndBOM(t *testing.T) {
	// 只有 BOM 与空行
	p := writeTemp(t, "empty.txt", []byte("\uFEFF\n\n# only comment\n"))
	res, err := readTargetFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if res.Targets == nil || len(res.Targets) != 0 {
		t.Fatalf("空文件应返回空切片而非 nil: %#v", res.Targets)
	}
	if res.Skipped == nil {
		t.Fatal("Skipped 应为空切片而非 nil（避免 JSON null 打挂前端）")
	}
}

func TestReadTargetFileMissing(t *testing.T) {
	if _, err := readTargetFile(filepath.Join(t.TempDir(), "nope.txt")); err == nil {
		t.Fatal("不存在的文件应报错")
	}
}

func TestDecodeTextUTF8PassThrough(t *testing.T) {
	if got := decodeText([]byte("\uFEFF10.0.0.1\n")); got != "10.0.0.1\n" {
		t.Fatalf("BOM 应被去掉: %q", got)
	}
}
