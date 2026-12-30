package ai

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"muster/internal/model"
)

// ScoreInput 单条资产评分输入：资产证据 + 本地规则风险发现。
type ScoreInput struct {
	Asset    model.Asset
	Findings []model.RiskFinding
}

const scoreBatchSize = 20

const riskScoreSystem = `你是内网资产风险分析助手。根据探测证据给出 0-100 的风险分和处置建议。
只输出 JSON 数组，不要解释文字、不要 markdown 代码块，格式：
[{"index":0,"score":78,"reason":"一句话评分理由","advice":"处置建议"}]
评分参考：
- 数据库/缓存/Docker API/未授权管理接口暴露、默认口令组件 → 75-95
- 管理后台、登录入口、版本过旧或敏感信息泄露线索 → 40-70
- 普通 Web 服务且无风险线索 → 10-35
- 规则已判定高危但未确认漏洞时不超过 90，禁止编造 CVE 或漏洞结论
- reason 不超过 60 字，advice 不超过 80 字；证据不足时给保守分并说明依据`

// BaselineScore 规则基线分：无模型时也永远能给出可解释的分数。
func BaselineScore(findings []model.RiskFinding, a model.Asset) int {
	base := 5
	high, medium, low := 0, 0, 0
	for _, f := range findings {
		switch f.Level {
		case "high":
			high++
		case "medium":
			medium++
		case "low":
			low++
		}
	}
	if high > 0 {
		base = 65 + (high-1)*8
	} else if medium > 0 {
		base = 35 + (medium-1)*5
	} else if low > 0 {
		base = 15 + (low-1)*2
	}
	switch a.Importance {
	case "critical":
		base += 10
	case "high":
		base += 5
	}
	return clampScore(base)
}

// LevelFromScore 把 0-100 分映射为等级。
func LevelFromScore(score int) string {
	switch {
	case score >= 80:
		return "critical"
	case score >= 60:
		return "high"
	case score >= 35:
		return "medium"
	case score >= 15:
		return "low"
	default:
		return "none"
	}
}

func clampScore(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}

func evidenceOf(in ScoreInput) string {
	a := in.Asset
	parts := []string{fmt.Sprintf("%s:%d", a.Host, a.Port)}
	if a.Scheme != "" {
		parts = append(parts, a.Scheme)
	}
	if a.Server != "" {
		parts = append(parts, a.Server)
	}
	if a.Title != "" {
		parts = append(parts, a.Title)
	}
	if len(a.Fingerprint) > 0 {
		parts = append(parts, strings.Join(a.Fingerprint, ","))
	}
	for _, f := range in.Findings {
		parts = append(parts, f.Title)
	}
	return truncText(strings.Join(parts, " · "), 240)
}

func baselineResult(in ScoreInput, modelName string) model.AssetRiskScore {
	score := BaselineScore(in.Findings, in.Asset)
	ruleLevel := ""
	for _, f := range in.Findings {
		if ruleLevel == "" || orderLevel(f.Level) < orderLevel(ruleLevel) {
			ruleLevel = f.Level
		}
	}
	reason := "规则基线评分：无明显风险线索"
	if ruleLevel != "" {
		title := in.Findings[0].Title
		for _, f := range in.Findings {
			if f.Level == ruleLevel {
				title = f.Title
				break
			}
		}
		reason = "规则基线评分：命中「" + title + "」"
	}
	return model.AssetRiskScore{
		Host: in.Asset.Host, Port: in.Asset.Port, Scheme: in.Asset.Scheme,
		Score: score, Level: LevelFromScore(score), Reason: reason,
		Advice: "结合业务确认暴露范围，必要时限制来源 IP",
		Evidence: evidenceOf(in), RuleLevel: ruleLevel,
		Model: modelName, ScoredAt: time.Now().Format(time.RFC3339),
	}
}

// BuildBaselineResults 生成规则降级评分，供 LLM 不可用/失败时使用。
func BuildBaselineResults(inputs []ScoreInput, modelName string) []model.AssetRiskScore {
	if modelName == "" {
		modelName = "rule"
	}
	out := make([]model.AssetRiskScore, 0, len(inputs))
	for _, in := range inputs {
		out = append(out, baselineResult(in, modelName))
	}
	return out
}

// ScoreBatch 按批送 LLM 综合评分。严格按输入顺序返回；单条缺失用规则基线补齐。
// 调用方在 err != nil 时可改用 BuildBaselineResults 降级。
func ScoreBatch(ctx context.Context, c *LLMClient, inputs []ScoreInput) ([]model.AssetRiskScore, error) {
	if c == nil || !c.Enabled() || len(inputs) == 0 {
		return nil, fmt.Errorf("LLM 未配置或输入为空")
	}
	out := make([]model.AssetRiskScore, len(inputs))
	for start := 0; start < len(inputs); start += scoreBatchSize {
		end := start + scoreBatchSize
		if end > len(inputs) {
			end = len(inputs)
		}
		batch := inputs[start:end]
		base := BuildBaselineResults(batch, c.ModelName())
		for i := range base {
			out[start+i] = base[i]
		}
		prompt := buildScorePrompt(batch)
		reply, err := c.Chat(ctx, riskScoreSystem, prompt)
		if err != nil {
			return nil, err
		}
		parsed := parseScoreReply(reply, batch, base, c.ModelName())
		for i := range parsed {
			out[start+i] = parsed[i]
		}
	}
	return out, nil
}

func buildScorePrompt(inputs []ScoreInput) string {
	var sb strings.Builder
	for i, in := range inputs {
		a := in.Asset
		sb.WriteString(fmt.Sprintf("[%d] %s:%d scheme=%s status=%d title=%s server=%s\n",
			i, a.Host, a.Port, a.Scheme, a.Status, truncText(a.Title, 100), truncText(a.Server, 100)))
		if len(a.Fingerprint) > 0 {
			sb.WriteString("FINGERPRINT: " + truncText(strings.Join(a.Fingerprint, ", "), 240) + "\n")
		}
		if a.Importance != "" {
			sb.WriteString("IMPORTANCE: " + a.Importance + "\n")
		}
		if len(in.Findings) > 0 {
			sb.WriteString("RULES: ")
			for _, f := range in.Findings {
				sb.WriteString(fmt.Sprintf("%s(%s:%s); ", f.Level, f.Title, truncText(f.Evidence, 60)))
			}
			sb.WriteString("\n")
		}
		sb.WriteString("\n")
	}
	return sb.String()
}

func parseScoreReply(reply string, inputs []ScoreInput, fallback []model.AssetRiskScore, modelName string) []model.AssetRiskScore {
	out := make([]model.AssetRiskScore, len(inputs))
	copy(out, fallback)
	start := strings.Index(reply, "[")
	end := strings.LastIndex(reply, "]")
	if start < 0 || end <= start {
		return out
	}
	var parsed []struct {
		Index  int    `json:"index"`
		Score  int    `json:"score"`
		Reason string `json:"reason"`
		Advice string `json:"advice"`
	}
	if err := json.Unmarshal([]byte(reply[start:end+1]), &parsed); err != nil {
		return out
	}
	for _, p := range parsed {
		if p.Index < 0 || p.Index >= len(inputs) {
			continue
		}
		score := clampScore(p.Score)
		reason := truncText(strings.TrimSpace(p.Reason), 120)
		advice := truncText(strings.TrimSpace(p.Advice), 160)
		// 理由为空说明该条解析质量不足，保留基线结果
		if reason == "" {
			continue
		}
		if advice == "" {
			advice = fallback[p.Index].Advice
		}
		out[p.Index].Score = score
		out[p.Index].Level = LevelFromScore(score)
		out[p.Index].Reason = reason
		out[p.Index].Advice = advice
		out[p.Index].Model = modelName
	}
	return out
}
