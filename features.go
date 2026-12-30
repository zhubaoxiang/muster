package main

import (
	"context"
	"fmt"
	"time"

	"muster/internal/agent"
	"muster/internal/guard"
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

// ---- AI 智能体（档2 LLM 兜底 + 自主补探）----

// AnalyzeAsset 对单条资产启动自主补探研判：LLM 在护栏内选择工具、多轮补证，
// 输出结构化结论。未启用 AI 时直接返回明确提示，不会发起任何网络请求。
func (a *App) AnalyzeAsset(host string, port int, scheme string) (model.AgentReport, error) {
	st, err := a.readyStore()
	if err != nil {
		return model.AgentReport{}, err
	}
	settings, err := st.GetSettings()
	if err != nil {
		return model.AgentReport{}, err
	}
	if !settings.AI.EnableLLM {
		return model.AgentReport{}, fmt.Errorf("AI 分析未启用，请在设置中开启 LLM 分析并配置本地 Ollama 或兼容 API")
	}
	if host == "" || port < 1 || port > 65535 {
		return model.AgentReport{}, fmt.Errorf("资产定位参数不合法")
	}
	asset, ok, err := st.GetAssetByKey(host, port, scheme)
	if err != nil {
		return model.AgentReport{}, err
	}
	if !ok {
		return model.AgentReport{}, fmt.Errorf("未找到资产 %s:%d", host, port)
	}
	// 护栏：只放行白名单/私网内的目标，Agent 工具不得越界
	g, err := guard.New(settings, false)
	if err != nil {
		return model.AgentReport{}, err
	}
	if err := g.AddTargets([]string{host}); err != nil {
		return model.AgentReport{}, err
	}
	findings, err := st.GetRiskFindings()
	if err != nil {
		return model.AgentReport{}, err
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	// 3 轮补探，每轮最多等 TimeoutS，整体给 3 倍超时兜底
	timeout := settings.AI.TimeoutS * 3
	if timeout < 15 {
		timeout = 15
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()
	return agent.New(g, st, settings.AI).Run(ctx, asset, findings)
}

// GetLearnedRules 返回 LLM 结论沉淀的规则库，供设置页展示与误判纠正。
func (a *App) GetLearnedRules() ([]model.LearnedRule, error) {
	st, err := a.readyStore()
	if err != nil {
		return nil, err
	}
	return st.ListLearnedRules()
}

// DeleteLearnedRule 删除一条沉淀规则。
func (a *App) DeleteLearnedRule(id int64) error {
	st, err := a.readyStore()
	if err != nil {
		return err
	}
	return st.DeleteLearnedRule(id)
}
