package main

import (
	"context"
	"fmt"
	"sort"
	"time"

	"muster/internal/agent"
	"muster/internal/ai"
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
	llm := ai.NewLLMClient(settings.AI)
	if !llm.Enabled() {
		return model.AgentReport{}, fmt.Errorf("模型未配置完整，请在设置中填写服务地址与模型名")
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

// TestAIConnection 用传入的模型配置发一次最小请求，验证协议/地址/密钥/模型是否可用。
// 接收前端草稿配置，用户无需先保存即可测试。
func (a *App) TestAIConnection(cfg model.AISettings) (string, error) {
	llm := ai.NewLLMClient(cfg)
	if !llm.Enabled() {
		return "", fmt.Errorf("请先填写服务地址与模型名")
	}
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := cfg.TimeoutS
	if timeout < 3 || timeout > 120 {
		timeout = 30
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()
	if _, err := llm.Chat(ctx, "只回复 OK", "ping"); err != nil {
		return "", fmt.Errorf("连接失败: %w", err)
	}
	return fmt.Sprintf("连接成功 · %s · %s", llm.Protocol(), llm.ModelName()), nil
}

// GetAssetRiskScores 按分数从高到低返回 AI 风险评分，供风险页榜单展示。
func (a *App) GetAssetRiskScores(limit int) ([]model.AssetRiskScore, error) {
	st, err := a.readyStore()
	if err != nil {
		return nil, err
	}
	return st.GetRiskScores(limit)
}

// RescoreAssets 对当前资产库重新做 AI 风险评分（最多 200 条，优先有风险命中的资产）。
// 模型不可用或失败时降级为规则基线分，保证始终有可解释的分数。
func (a *App) RescoreAssets() (int, error) {
	st, err := a.readyStore()
	if err != nil {
		return 0, err
	}
	assets, err := st.ListAssets(2000)
	if err != nil {
		return 0, err
	}
	inputs := make([]ai.ScoreInput, 0, len(assets))
	for _, asset := range assets {
		inputs = append(inputs, ai.ScoreInput{Asset: asset, Findings: ai.EvaluateAsset(asset)})
	}
	sort.Slice(inputs, func(i, j int) bool {
		ri, rj := len(inputs[i].Findings), len(inputs[j].Findings)
		if ri != rj {
			return ri > rj
		}
		if inputs[i].Asset.Host != inputs[j].Asset.Host {
			return inputs[i].Asset.Host < inputs[j].Asset.Host
		}
		return inputs[i].Asset.Port < inputs[j].Asset.Port
	})
	if len(inputs) > 200 {
		inputs = inputs[:200]
	}
	settings, err := st.GetSettings()
	if err != nil {
		return 0, err
	}
	llm := ai.NewLLMClient(settings.AI)
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	var scores []model.AssetRiskScore
	if llm.Enabled() {
		if res, err2 := ai.ScoreBatch(ctx, llm, inputs); err2 == nil {
			scores = res
		}
	}
	if len(scores) == 0 {
		scores = ai.BuildBaselineResults(inputs, "rule")
	}
	if err := st.UpsertRiskScores(scores); err != nil {
		return 0, err
	}
	return len(scores), nil
}
