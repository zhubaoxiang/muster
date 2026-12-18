package main

import (
	"fmt"

	"muster/internal/model"
)

// ---- 资产业务标注（P0-1）----

// UpdateAssetMeta 更新单条资产的人工标注（分组/责任人/重要度/备注）。
// 按 (host, port, scheme) 定位，重扫不会覆盖这些标注。
func (a *App) UpdateAssetMeta(host string, port int, scheme string, meta model.AssetMeta) error {
	st, err := a.readyStore()
	if err != nil {
		return err
	}
	if host == "" || port < 1 || port > 65535 {
		return fmt.Errorf("资产定位参数不合法")
	}
	// 重要度取值夹紧，防止前端绕过校验写入脏值
	switch meta.Importance {
	case "", "critical", "high", "medium", "low":
	default:
		meta.Importance = ""
	}
	return st.UpdateAssetMeta(host, port, scheme, meta)
}

// ---- 资产列表服务端分页 ----

// QueryAssets 资产列表服务端分页查询：筛选、排序、分页均由数据库完成，
// 只返回当前页数据（含总条数），避免资产量大时一次性返回全表。
func (a *App) QueryAssets(q model.AssetQuery) (model.AssetPage, error) {
	st, err := a.readyStore()
	if err != nil {
		return model.AssetPage{}, err
	}
	return st.QueryAssets(q)
}

// ---- 可视化大盘（P0-2）----

// GetDashboardStats 返回大盘聚合数据。
func (a *App) GetDashboardStats() (model.DashboardStats, error) {
	st, err := a.readyStore()
	if err != nil {
		return model.DashboardStats{}, err
	}
	return st.GetDashboardStats()
}

// ---- 风险视角（P0-3）----

// GetRiskFindings 返回全部风险发现，并按等级排序。
func (a *App) GetRiskFindings() ([]model.RiskFinding, error) {
	st, err := a.readyStore()
	if err != nil {
		return nil, err
	}
	return st.GetRiskFindings()
}

// GetRiskSummary 返回风险概览统计。
func (a *App) GetRiskSummary() (model.RiskSummary, error) {
	st, err := a.readyStore()
	if err != nil {
		return model.RiskSummary{}, err
	}
	return st.GetRiskSummary()
}

// ---- 定时巡检状态（P1-b）----

// GetScheduleStatus 返回定时巡检的运行状态，供前端展示下一次扫描时间。
func (a *App) GetScheduleStatus() (model.ScheduleStatus, error) {
	s := model.ScheduleStatus{}
	st, err := a.readyStore()
	if err != nil {
		return s, err
	}
	settings, err := st.GetSettings()
	if err != nil {
		return s, err
	}
	s.Enabled = settings.ScheduleEnabled
	s.IntervalH = settings.ScheduleIntervalH
	s.Mode = settings.ScheduleMode
	a.mu.Lock()
	if a.nextScheduleAt != nil {
		s.NextRun = a.nextScheduleAt.Format("2006-01-02T15:04:05Z07:00")
	}
	s.LastError = a.scheduleErr
	a.mu.Unlock()
	return s, nil
}
