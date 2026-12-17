package store

import (
	"time"

	"muster/internal/ai"
	"muster/internal/model"
)

var riskLevelNames = map[string]string{"high": "高危", "medium": "中危", "low": "低危"}

// GetDashboardStats 一次查询聚合出大盘所需的全部分布与趋势数据。
// 风险相关的分布直接复用 ai 规则层，避免两套判定逻辑漂移。
func (s *Store) GetDashboardStats() (model.DashboardStats, error) {
	var st model.DashboardStats

	// 资产总量 / 去重主机 / 去重端口
	if err := s.db.QueryRow(`SELECT COUNT(*), COUNT(DISTINCT host), COUNT(DISTINCT port) FROM assets`).
		Scan(&st.TotalAssets, &st.TotalHosts, &st.TotalPorts); err != nil {
		return st, err
	}

	// 协议分布
	st.SchemeDist = s.nameCount(`SELECT COALESCE(NULLIF(scheme,''),'other') AS k, COUNT(*) AS c
		FROM assets GROUP BY k ORDER BY c DESC`)

	// 端口 Top 10
	st.TopPorts = s.nameCount(`SELECT CAST(port AS TEXT) AS k, COUNT(*) AS c
		FROM assets GROUP BY port ORDER BY c DESC, port ASC LIMIT 10`)

	// 服务 Top 10（排除空服务）
	st.TopServers = s.nameCount(`SELECT server AS k, COUNT(*) AS c FROM assets
		WHERE server<>'' AND server IS NOT NULL GROUP BY server ORDER BY c DESC LIMIT 10`)

	// 业务分组分布（含未标注）
	st.TopGroups = s.nameCount(`SELECT CASE WHEN grp='' OR grp IS NULL THEN '未分组' ELSE grp END AS k,
		COUNT(*) AS c FROM assets GROUP BY k ORDER BY c DESC LIMIT 10`)

	// 重要度分布
	st.ImportanceDist = s.nameCount(`SELECT CASE WHEN importance='' OR importance IS NULL
		THEN '未标注' ELSE importance END AS k, COUNT(*) AS c FROM assets GROUP BY k ORDER BY c DESC`)

	// 风险分布（复用 ai 规则，按等级聚合）
	assets, err := s.ListAssets(100000)
	if err != nil {
		return st, err
	}
	findings := ai.EvaluateAssets(assets)
	summary := ai.SummarizeRisk(findings)
	st.RiskDist = []model.NameCount{
		{Name: "高危", Count: summary.High},
		{Name: "中危", Count: summary.Medium},
		{Name: "低危", Count: summary.Low},
	}

	// 近 14 天变更趋势与任务趋势
	st.ChangeTrend = s.dayCount(`SELECT substr(detected_at,1,10) AS d, COUNT(*) AS c
		FROM asset_changes WHERE detected_at>=? GROUP BY d`, 14)
	st.TaskTrend = s.dayCount(`SELECT substr(started_at,1,10) AS d, COUNT(*) AS c
		FROM tasks WHERE started_at>=? GROUP BY d`, 14)

	// 近 7 天变更数
	cutoff7 := time.Now().AddDate(0, 0, -7).Format(time.RFC3339)
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM asset_changes WHERE detected_at>=?`, cutoff7).
		Scan(&st.RecentChanges); err != nil {
		st.RecentChanges = 0
	}

	return st, nil
}

// nameCount 执行 (name, count) 查询，返回非 nil 切片。
func (s *Store) nameCount(q string, args ...any) []model.NameCount {
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return []model.NameCount{}
	}
	defer rows.Close()
	out := make([]model.NameCount, 0)
	for rows.Next() {
		var n model.NameCount
		if err := rows.Scan(&n.Name, &n.Count); err == nil {
			out = append(out, n)
		}
	}
	return out
}

// dayCount 按天计数，并补齐最近 days 天（含 0），保证趋势图 X 轴连续。
func (s *Store) dayCount(q string, days int) []model.DayCount {
	cutoff := time.Now().AddDate(0, 0, -days).Format(time.RFC3339)
	rows, err := s.db.Query(q, cutoff)
	if err != nil {
		return []model.DayCount{}
	}
	byDay := map[string]int{}
	if rows != nil {
		for rows.Next() {
			var d string
			var c int
			if err := rows.Scan(&d, &c); err == nil {
				byDay[d] = c
			}
		}
		rows.Close()
	}
	out := make([]model.DayCount, 0, days)
	today := time.Now()
	for i := days - 1; i >= 0; i-- {
		day := today.AddDate(0, 0, -i).Format("2006-01-02")
		out = append(out, model.DayCount{Day: day, Count: byDay[day]})
	}
	return out
}

// GetRiskFindings 返回全部风险发现（基于当前资产，实时规则计算）。
func (s *Store) GetRiskFindings() ([]model.RiskFinding, error) {
	assets, err := s.ListAssets(5000)
	if err != nil {
		return nil, err
	}
	findings := ai.EvaluateAssets(assets)
	if findings == nil {
		return []model.RiskFinding{}, nil
	}
	return findings, nil
}

// GetRiskSummary 返回风险等级概览统计。
func (s *Store) GetRiskSummary() (model.RiskSummary, error) {
	assets, err := s.ListAssets(100000)
	if err != nil {
		return model.RiskSummary{}, err
	}
	return ai.SummarizeRisk(ai.EvaluateAssets(assets)), nil
}
