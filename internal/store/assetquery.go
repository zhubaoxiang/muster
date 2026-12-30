package store

import (
	"encoding/json"
	"strings"

	"muster/internal/ai"
	"muster/internal/model"
)

const (
	defaultAssetPageSize = 50
	maxAssetPageSize     = 200
)

// escapeLike 转义 LIKE 通配符，避免用户输入里的 % _ 被当作模式匹配。
func escapeLike(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `%`, `\%`)
	s = strings.ReplaceAll(s, `_`, `\_`)
	return s
}

// buildAssetWhere 按筛选条件生成 WHERE 子句（含前导空格，无筛选时为空）与参数。
func buildAssetWhere(q model.AssetQuery) (string, []any) {
	var conds []string
	var args []any
	if t := strings.TrimSpace(q.TaskID); t != "" {
		conds = append(conds, "task_id = ?")
		args = append(args, t)
	}
	if kw := strings.ToLower(strings.TrimSpace(q.Keyword)); kw != "" {
		like := "%" + escapeLike(kw) + "%"
		conds = append(conds, `(LOWER(host) LIKE ? ESCAPE '\' OR CAST(port AS TEXT) LIKE ? ESCAPE '\'
			OR LOWER(scheme) LIKE ? ESCAPE '\' OR LOWER(title) LIKE ? ESCAPE '\'
			OR LOWER(server) LIKE ? ESCAPE '\' OR LOWER(task_id) LIKE ? ESCAPE '\'
			OR LOWER(fingerprint) LIKE ? ESCAPE '\')`)
		for i := 0; i < 7; i++ {
			args = append(args, like)
		}
	}
	if p := strings.ToLower(strings.TrimSpace(q.Protocol)); p != "" && p != "all" {
		conds = append(conds, "scheme = ?")
		args = append(args, p)
	}
	switch strings.ToLower(strings.TrimSpace(q.Status)) {
	case "ok":
		conds = append(conds, "(scheme = 'tcp' OR status < 400)")
	case "warn":
		conds = append(conds, "(scheme <> 'tcp' AND status >= 400)")
	}
	if len(conds) == 0 {
		return "", nil
	}
	return " WHERE " + strings.Join(conds, " AND "), args
}

// assetOrderBy 把排序枚举映射为 ORDER BY 子句（白名单，防注入）。
// 末尾统一带 id 兜底：排序键并列时保证顺序稳定，否则 LIMIT/OFFSET 分页会重复或漏条。
func assetOrderBy(sort string) string {
	switch strings.ToLower(strings.TrimSpace(sort)) {
	case "host":
		return "host ASC, port ASC, id ASC"
	case "port":
		return "port ASC, host ASC, id ASC"
	case "risk", "score":
		return "ai_score DESC, id DESC"
	default:
		return "last_seen DESC, id DESC"
	}
}

// scanAssetRows 把资产查询结果集扫描为模型切片（空结果返回空切片而非 nil）。
func (s *Store) scanAssetRows(query string, args ...any) ([]model.Asset, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]model.Asset, 0)
	for rows.Next() {
		var a model.Asset
		var fp, fs, ls string
		if err := rows.Scan(&a.ID, &a.Host, &a.Port, &a.Scheme, &a.Status, &a.Title,
			&a.Server, &fp, &a.TaskID, &fs, &ls, &a.Group, &a.Owner, &a.Importance, &a.Note, &a.AIScore); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(fp), &a.Fingerprint)
		if a.Fingerprint == nil {
			a.Fingerprint = []string{}
		}
		a.FirstSeen = parseTime(fs)
		a.LastSeen = parseTime(ls)
		out = append(out, a)
	}
	return out, rows.Err()
}

const assetSelectCols = `SELECT id, host, port, scheme, status, title, server,
	fingerprint, task_id, first_seen, last_seen, grp, owner, importance, note, ai_score FROM assets`

// QueryAssets 服务端分页查询资产：筛选、排序、分页都在数据库完成，只返回当前页。
// 当前页资产附带实时计算的风险等级/标签（AttachRisk），供列表高亮。
func (s *Store) QueryAssets(q model.AssetQuery) (model.AssetPage, error) {
	if q.Page < 1 {
		q.Page = 1
	}
	if q.PageSize <= 0 {
		q.PageSize = defaultAssetPageSize
	}
	if q.PageSize > maxAssetPageSize {
		q.PageSize = maxAssetPageSize
	}

	where, args := buildAssetWhere(q)
	out := model.AssetPage{Items: make([]model.Asset, 0), Page: q.Page, PageSize: q.PageSize}

	if err := s.db.QueryRow("SELECT COUNT(*) FROM assets"+where, args...).Scan(&out.Total); err != nil {
		return out, err
	}
	if out.Total == 0 {
		return out, nil
	}

	query := assetSelectCols + where + " ORDER BY " + assetOrderBy(q.Sort) + " LIMIT ? OFFSET ?"
	queryArgs := append(append([]any{}, args...), q.PageSize, (q.Page-1)*q.PageSize)
	items, err := s.scanAssetRows(query, queryArgs...)
	if err != nil {
		return out, err
	}
	out.Items = ai.AttachRisk(items)
	if out.Items == nil {
		out.Items = make([]model.Asset, 0)
	}
	return out, nil
}

// ListAssetsByQuery 返回当前筛选与排序条件下的全部资产（不分页），供导出使用。
func (s *Store) ListAssetsByQuery(q model.AssetQuery) ([]model.Asset, error) {
	where, args := buildAssetWhere(q)
	query := assetSelectCols + where + " ORDER BY " + assetOrderBy(q.Sort)
	return s.scanAssetRows(query, args...)
}
