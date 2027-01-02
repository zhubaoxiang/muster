// Package export 把资产列表格式化为可下载的报告文件（CSV / HTML）。
// 只做纯格式化，不涉及文件对话框与落盘，便于单测与复用。
package export

import (
	"bytes"
	"encoding/csv"
	"html"
	"strconv"
	"strings"
	"time"

	"muster/internal/model"
)

const timeLayout = "2006-01-02 15:04:05"

func fmtTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.Format(timeLayout)
}

// csvColumns 导出列顺序（同时被 CSV 与 HTML 表头使用）。
// 前 11 列保持历史顺序以兼容已有导入脚本，新列追加在末尾。
var csvColumns = []string{
	"ID", "主机", "端口", "协议", "状态码", "标题", "服务", "指纹", "首次发现", "最近发现", "任务ID",
	"分组", "责任人", "重要度", "AI评分", "备注",
}

// CSV 返回带 UTF-8 BOM 的 CSV 字节，Excel/WPS 直接打开中文不乱码。
func CSV(assets []model.Asset) []byte {
	var buf bytes.Buffer
	buf.Write([]byte{0xEF, 0xBB, 0xBF}) // UTF-8 BOM
	w := csv.NewWriter(&buf)
	_ = w.Write(csvColumns)
	for _, a := range assets {
		_ = w.Write([]string{
			strconv.FormatInt(a.ID, 10),
			a.Host,
			strconv.Itoa(a.Port),
			a.Scheme,
			strconv.Itoa(a.Status),
			a.Title,
			a.Server,
			strings.Join(a.Fingerprint, " | "),
			fmtTime(a.FirstSeen),
			fmtTime(a.LastSeen),
			a.TaskID,
			a.Group,
			a.Owner,
			importanceText(a.Importance),
			scoreText(a.AIScore),
			a.Note,
		})
	}
	w.Flush()
	return buf.Bytes()
}

// HTML 返回一份自包含的 HTML 报告（内联样式，可离线打开与打印）。
func HTML(assets []model.Asset) []byte {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>点兵 · 资产清单</title>
<style>
  :root { color-scheme: light; }
  * { box-sizing: border-box; }
  body { margin: 0; padding: 28px; font-family: -apple-system, "Segoe UI", "Microsoft YaHei", sans-serif; color: #1f2328; background: #f4f5f7; }
  .wrap { max-width: 1200px; margin: 0 auto; background: #fff; border: 1px solid #e3e6ea; border-radius: 12px; padding: 24px 28px; }
  h1 { font-size: 20px; margin: 0 0 4px; }
  .meta { font-size: 13px; color: #6b7280; margin-bottom: 18px; }
  .meta b { color: #185fa5; }
  table { width: 100%; border-collapse: collapse; font-size: 13px; }
  th, td { padding: 8px 10px; border-bottom: 1px solid #eceef1; text-align: left; vertical-align: top; }
  th { background: #fafbfc; font-weight: 600; color: #4b5563; position: sticky; top: 0; }
  tr:hover td { background: #fafbfc; }
  .mono { font-family: Consolas, "SFMono-Regular", monospace; }
  .tag { display: inline-block; background: #eeedfe; color: #3c3489; font-size: 12px; padding: 1px 8px; border-radius: 999px; margin: 1px 4px 1px 0; }
  .dim { color: #9aa3ad; }
  .ok { color: #0f6e56; }
  .warn { color: #a32d2d; }
  .empty { text-align: center; color: #9aa3ad; padding: 32px 0; }
  footer { margin-top: 16px; font-size: 12px; color: #9aa3ad; text-align: right; }
  @media print { body { background: #fff; padding: 0; } .wrap { border: 0; } }
</style>
</head>
<body>
<div class="wrap">
  <h1>点兵 · AI 资产测绘 — 资产清单</h1>
  <div class="meta">共 <b>` + strconv.Itoa(len(assets)) + `</b> 条资产 · 导出时间 ` + html.EscapeString(fmtTime(time.Now())) + `</div>
  <table>
    <thead><tr>`)
	for _, c := range csvColumns {
		b.WriteString("<th>" + html.EscapeString(c) + "</th>")
	}
	b.WriteString(`</tr></thead>
    <tbody>`)
	for _, a := range assets {
		b.WriteString("<tr>")
		b.WriteString("<td class=\"mono\">" + html.EscapeString(strconv.FormatInt(a.ID, 10)) + "</td>")
		b.WriteString("<td class=\"mono\">" + html.EscapeString(a.Host) + "</td>")
		b.WriteString("<td class=\"mono\">" + html.EscapeString(strconv.Itoa(a.Port)) + "</td>")
		b.WriteString("<td>" + html.EscapeString(a.Scheme) + "</td>")
		b.WriteString("<td>" + statusCell(a) + "</td>")
		b.WriteString("<td>" + html.EscapeString(a.Title) + "</td>")
		b.WriteString("<td>" + html.EscapeString(a.Server) + "</td>")
		b.WriteString("<td>" + fingerprintCell(a.Fingerprint) + "</td>")
		b.WriteString("<td class=\"dim\">" + html.EscapeString(fmtTime(a.FirstSeen)) + "</td>")
		b.WriteString("<td class=\"dim\">" + html.EscapeString(fmtTime(a.LastSeen)) + "</td>")
		b.WriteString("<td class=\"mono dim\">" + html.EscapeString(a.TaskID) + "</td>")
		b.WriteString("<td>" + html.EscapeString(a.Group) + "</td>")
		b.WriteString("<td>" + html.EscapeString(a.Owner) + "</td>")
		b.WriteString("<td>" + html.EscapeString(importanceText(a.Importance)) + "</td>")
		b.WriteString("<td>" + scoreCell(a.AIScore) + "</td>")
		b.WriteString("<td>" + html.EscapeString(a.Note) + "</td>")
		b.WriteString("</tr>")
	}
	if len(assets) == 0 {
		b.WriteString(`<tr><td colspan="` + strconv.Itoa(len(csvColumns)) + `" class="empty">暂无资产</td></tr>`)
	}
	b.WriteString(`</tbody>
  </table>
  <footer>由点兵 · AI 资产测绘生成</footer>
</div>
</body>
</html>`)
	return []byte(b.String())
}

// statusCell 与 UI 保持一致：TCP 资产显示「TCP开放」，HTTP 资产按状态码着色。
func statusCell(a model.Asset) string {
	if a.Scheme == "tcp" {
		return `<span class="ok">TCP开放</span>`
	}
	cls := "ok"
	if a.Status >= 400 {
		cls = "warn"
	}
	return `<span class="` + cls + `">` + html.EscapeString(strconv.Itoa(a.Status)) + `</span>`
}

// importanceText 把重要度枚举转成中文，导出报表更易读。
func importanceText(v string) string {
	switch v {
	case "critical":
		return "关键"
	case "high":
		return "高"
	case "medium":
		return "中"
	case "low":
		return "低"
	default:
		return ""
	}
}

// scoreText 未评分（-1）导出为空，避免把占位值当成真实分数。
func scoreText(score int) string {
	if score < 0 {
		return ""
	}
	return strconv.Itoa(score)
}

func scoreCell(score int) string {
	if score < 0 {
		return `<span class="dim">—</span>`
	}
	cls := "ok"
	if score >= 60 {
		cls = "warn"
	}
	return `<span class="` + cls + `">` + strconv.Itoa(score) + `</span>`
}

func fingerprintCell(fp []string) string {
	if len(fp) == 0 {
		return `<span class="dim">—</span>`
	}
	var b strings.Builder
	for _, f := range fp {
		b.WriteString(`<span class="tag">` + html.EscapeString(f) + `</span>`)
	}
	return b.String()
}
