package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/text/encoding/simplifiedchinese"

	"muster/internal/model"
	"muster/internal/targets"
)

// maxImportSize 导入文件大小上限：目标文本行都很短，5MB 已足够容纳数十万行
const maxImportSize = 5 << 20

// ImportTargets 从 txt / csv 文件导入目标范围：弹出原生打开对话框，读取文件并解析。
// 一行一个目标（csv 允许一行多个逗号分隔字段），支持单 IP、CIDR / 子网掩码、
// IP 范围、域名；注释（# 起）与空行忽略。返回归一化并去重后的目标和无法识别的行。
// 用户取消对话框时返回空结果且无错误。
func (a *App) ImportTargets() (model.ImportResult, error) {
	empty := model.ImportResult{Targets: []string{}, Skipped: []string{}}
	if a.ctx == nil {
		return empty, fmt.Errorf("应用未初始化")
	}
	path, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "导入目标范围（TXT / CSV）",
		Filters: []runtime.FileFilter{
			{DisplayName: "目标列表 (*.txt;*.csv)", Pattern: "*.txt;*.csv"},
			{DisplayName: "文本文件 (*.txt)", Pattern: "*.txt"},
			{DisplayName: "CSV 文件 (*.csv)", Pattern: "*.csv"},
			{DisplayName: "所有文件 (*.*)", Pattern: "*.*"},
		},
	})
	if err != nil {
		return empty, fmt.Errorf("选择文件失败: %w", err)
	}
	if path == "" {
		return empty, nil // 用户取消
	}
	return readTargetFile(path)
}

// readTargetFile 读取并解析目标文件。独立于对话框，便于单测。
func readTargetFile(path string) (model.ImportResult, error) {
	res := model.ImportResult{Targets: []string{}, Skipped: []string{}}
	info, err := os.Stat(path)
	if err != nil {
		return res, fmt.Errorf("读取文件失败: %w", err)
	}
	if info.IsDir() {
		return res, fmt.Errorf("请选择 txt / csv 文件，而不是文件夹")
	}
	if info.Size() > maxImportSize {
		return res, fmt.Errorf("文件过大（%.1f MB），单文件上限 5 MB，请拆分后导入", float64(info.Size())/(1<<20))
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return res, fmt.Errorf("读取文件失败: %w", err)
	}

	parsed, bad := targets.ParseAll(decodeText(data))
	for _, t := range parsed {
		res.Targets = append(res.Targets, t.Text)
	}
	res.Total = len(res.Targets)
	res.File = filepath.Base(path)
	for i, b := range bad {
		if i >= 20 {
			res.Skipped = append(res.Skipped, fmt.Sprintf("… 另有 %d 行无法识别", len(bad)-i))
			break
		}
		res.Skipped = append(res.Skipped, fmt.Sprintf("第 %d 行：%s", b.Line, truncateRunes(b.Text, 60)))
	}
	return res, nil
}

// decodeText 把文件字节转成 UTF-8 文本：优先 UTF-8（去 BOM），
// 非法 UTF-8 时按 GB18030 解码——Excel 默认「CSV（逗号分隔）」在中文 Windows 上就是 GBK。
func decodeText(data []byte) string {
	if len(data) >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF {
		data = data[3:]
	}
	if utf8.Valid(data) {
		return string(data)
	}
	if out, err := simplifiedchinese.GB18030.NewDecoder().Bytes(data); err == nil {
		return string(out)
	}
	return string(data)
}

// truncateRunes 按字符（非字节）截断，避免把中文截成半个字
func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	r := []rune(s)
	return strings.TrimSpace(string(r[:max])) + "…"
}
