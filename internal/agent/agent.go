// Package agent 自主补探智能体：在护栏约束下，由 LLM 规划下一步探测动作、
// 调用受控工具、观察证据并多轮迭代，最终输出结构化研判结论。
// 所有发包目标必须经过 guard 校验，模型不能自由决定扫描范围。
package agent

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"

	"muster/internal/ai"
	"muster/internal/guard"
	"muster/internal/model"
	"muster/internal/store"
)

const (
	maxRounds      = 3
	toolTimeout    = 3 * time.Second
	maxObserveSize = 1500
)

// Agent 受控补探智能体。
type Agent struct {
	guard     *guard.Guard
	store     *store.Store
	llm       *ai.LLMClient
	maxRounds int
}

func New(g *guard.Guard, st *store.Store, cfg model.AISettings) *Agent {
	return &Agent{
		guard:     g,
		store:     st,
		llm:       ai.NewLLMClient(cfg),
		maxRounds: maxRounds,
	}
}

type decision struct {
	Action         string         `json:"action"`
	Args           map[string]any `json:"args"`
	Thinking       string         `json:"thinking"`
	Summary        string         `json:"summary"`
	Level          string         `json:"level"`
	Recommendation string         `json:"recommendation"`
	Evidence       []string       `json:"evidence"`
}

const agentSystem = `你是内网资产安全研判智能体。目标已由用户授权，你只能调用下列受控工具做定向补探，不能虚构未观测到的信息。
可用工具（每轮只选一个）：
- probe_port: {"host":"IP","port":端口} —— 验证端口是否开放
- http_probe: {"host":"IP","port":端口,"path":"/路径"} —— 发起一次 HTTP GET，返回状态码、Server、标题与正文摘要
- query_asset: {"host":"IP","port":端口} —— 查询已有资产指纹与人工标注
- related_assets: {"host":"IP"} —— 查看同主机其他已发现资产
- finish: 证据足够时输出最终结论

每轮只输出一个 JSON 对象，不要解释文字、不要 markdown：
{"action":"工具名","args":{},"thinking":"简述为何选这个动作"}
证据足够时输出：
{"action":"finish","summary":"一句话结论","level":"high|medium|low|info","recommendation":"处置建议","evidence":["关键依据1","关键依据2"]}
安全红线：只分析给定目标，禁止探测未授权主机；path 必须是合法路径；level 只能取 high/medium/low/info。`

// Run 执行多轮研判。任何一轮 LLM 失败都降级返回已收集的证据，不抛错阻塞 UI。
func (a *Agent) Run(ctx context.Context, asset model.Asset, findings []model.RiskFinding) (model.AgentReport, error) {
	report := model.AgentReport{
		Target:      fmt.Sprintf("%s:%d", asset.Host, asset.Port),
		Evidence:    []string{},
		Level:       "info",
		Model:       a.llm.ModelName(),
		GeneratedAt: time.Now().Format(time.RFC3339),
	}
	if !a.llm.Enabled() {
		return report, fmt.Errorf("AI 未启用，请先在设置中开启 LLM 分析")
	}
	evidence := make([]string, 0, a.maxRounds+2)
	evidence = append(evidence, fmt.Sprintf("已知资产：%s:%d 协议=%s 状态码=%d 标题=%q 服务=%q 指纹=%v",
		asset.Host, asset.Port, asset.Scheme, asset.Status, asset.Title, asset.Server, asset.Fingerprint))
	for _, f := range findings {
		if f.Host == asset.Host && f.Port == asset.Port {
			evidence = append(evidence, fmt.Sprintf("规则风险：%s（%s）%s", f.Title, f.Level, f.Detail))
		}
	}

	for round := 1; round <= a.maxRounds; round++ {
		prompt := buildUserPrompt(report.Target, evidence, round >= a.maxRounds)
		reply, err := a.llm.Chat(ctx, agentSystem, prompt)
		if err != nil {
			report.Rounds = round - 1
			report.Summary = "AI 研判中断：" + err.Error()
			report.Evidence = evidence
			return report, err
		}
		d, ok := parseDecision(reply)
		if !ok {
			report.Rounds = round
			report.Summary = "AI 返回格式无法解析，已展示已收集证据"
			report.Evidence = evidence
			return report, fmt.Errorf("AI 输出不是合法 JSON")
		}
		if d.Action == "finish" || d.Action == "" {
			report.Rounds = round
			report.Summary = strings.TrimSpace(d.Summary)
			if report.Summary == "" {
				report.Summary = "研判完成"
			}
			report.Level = normalizeLevel(d.Level)
			report.Recommendation = strings.TrimSpace(d.Recommendation)
			report.Evidence = appendUnique(evidence, d.Evidence...)
			return report, nil
		}
		obs := a.callTool(ctx, d)
		if d.Thinking != "" {
			evidence = append(evidence, fmt.Sprintf("第%d轮思考：%s", round, trunc(cleanLine(d.Thinking), 160)))
		}
		evidence = append(evidence, fmt.Sprintf("第%d轮工具 %s → %s", round, d.Action, trunc(cleanLine(obs), maxObserveSize)))
	}
	report.Rounds = a.maxRounds
	report.Summary = "达到最大补探轮次，已汇总观测证据"
	report.Evidence = evidence
	return report, nil
}

func buildUserPrompt(target string, evidence []string, lastRound bool) string {
	var sb strings.Builder
	sb.WriteString("研判目标：" + target + "\n")
	if lastRound {
		sb.WriteString("这是最后一轮，请直接输出 finish 结论。\n")
	}
	sb.WriteString("已收集证据：\n")
	for i, e := range evidence {
		sb.WriteString(fmt.Sprintf("%d. %s\n", i+1, e))
	}
	sb.WriteString("\n请输出下一步动作或 finish JSON：")
	return sb.String()
}

func parseDecision(reply string) (decision, bool) {
	start := strings.Index(reply, "{")
	end := strings.LastIndex(reply, "}")
	if start < 0 || end <= start {
		return decision{}, false
	}
	var d decision
	if err := json.Unmarshal([]byte(reply[start:end+1]), &d); err != nil {
		return decision{}, false
	}
	return d, true
}

// callTool 白名单式工具调度，所有网络动作先过 guard。
func (a *Agent) callTool(ctx context.Context, d decision) string {
	switch d.Action {
	case "probe_port":
		host, port, err := parseTarget(d.Args)
		if err != nil {
			return "参数错误：" + err.Error()
		}
		if !a.guard.CheckHost(host) {
			return "拒绝：目标不在允许范围内"
		}
		conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, fmt.Sprint(port)), toolTimeout)
		if err != nil {
			return fmt.Sprintf("%s:%d 端口关闭或不可达", host, port)
		}
		_ = conn.Close()
		return fmt.Sprintf("%s:%d 端口开放", host, port)

	case "http_probe":
		host, port, err := parseTarget(d.Args)
		if err != nil {
			return "参数错误：" + err.Error()
		}
		if !a.guard.CheckHost(host) {
			return "拒绝：目标不在允许范围内"
		}
		return a.httpProbe(ctx, host, port, stringArg(d.Args, "path"))

	case "query_asset":
		host, port, err := parseTarget(d.Args)
		if err != nil {
			return "参数错误：" + err.Error()
		}
		if !a.guard.CheckHost(host) {
			return "拒绝：目标不在允许范围内"
		}
		if a.store == nil {
			return "资产库不可用"
		}
		scheme := stringArg(d.Args, "scheme")
		if scheme == "" {
			scheme = "http"
		}
		asset, ok, err := a.store.GetAssetByKey(host, port, scheme)
		if err != nil {
			return "查询失败：" + err.Error()
		}
		if !ok {
			return fmt.Sprintf("资产库无 %s:%d 记录", host, port)
		}
		return fmt.Sprintf("标题=%q 服务=%q 指纹=%v 分组=%q 重要度=%q 备注=%q",
			asset.Title, asset.Server, asset.Fingerprint, asset.Group, asset.Importance, asset.Note)

	case "related_assets":
		host := strings.TrimSpace(stringArg(d.Args, "host"))
		if host == "" || !a.guard.CheckHost(host) {
			return "拒绝：目标不在允许范围内"
		}
		if a.store == nil {
			return "资产库不可用"
		}
		exclude := 0
		if p, ok := d.Args["excludePort"]; ok {
			if v, ok := toInt(p); ok {
				exclude = v
			}
		}
		list, err := a.store.RelatedAssets(host, exclude, 12)
		if err != nil {
			return "查询失败：" + err.Error()
		}
		if len(list) == 0 {
			return "同主机无其他资产"
		}
		parts := make([]string, 0, len(list))
		for _, x := range list {
			parts = append(parts, fmt.Sprintf("%d/%s %s %v", x.Port, x.Scheme, x.Server, x.Fingerprint))
		}
		return strings.Join(parts, "; ")

	default:
		return "未知工具：" + d.Action
	}
}

func (a *Agent) httpProbe(ctx context.Context, host string, port int, path string) string {
	if path == "" {
		path = "/"
	}
	if !strings.HasPrefix(path, "/") || strings.Contains(path, "..") || strings.Contains(path, "//") {
		return "拒绝：非法路径"
	}
	scheme := "http"
	if port == 443 || port == 8443 {
		scheme = "https"
	}
	url := fmt.Sprintf("%s://%s:%d%s", scheme, host, port, path)
	client := &http.Client{
		Timeout: toolTimeout,
		Transport: &http.Transport{
			TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
			DisableKeepAlives:   true,
			DialContext:         (&net.Dialer{Timeout: toolTimeout}).DialContext,
			TLSHandshakeTimeout: toolTimeout,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 2 {
				return http.ErrUseLastResponse
			}
			if !a.guard.CheckHost(req.URL.Hostname()) {
				return fmt.Errorf("重定向目标 %s 不在允许范围内", req.URL.Hostname())
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "请求构造失败：" + err.Error()
	}
	req.Header.Set("User-Agent", "muster-agent/0.1")
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Sprintf("HTTP 请求失败: %v", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	text := stripTags(string(body))
	return fmt.Sprintf("URL=%s STATUS=%d SERVER=%q BODY=%q", url, resp.StatusCode, resp.Header.Get("Server"), text)
}

func parseTarget(args map[string]any) (string, int, error) {
	host := strings.TrimSpace(stringArg(args, "host"))
	if host == "" {
		return "", 0, fmt.Errorf("缺少 host")
	}
	port, ok := toInt(args["port"])
	if !ok || port < 1 || port > 65535 {
		return "", 0, fmt.Errorf("port 必须是 1-65535")
	}
	return host, port, nil
}

func stringArg(args map[string]any, key string) string {
	if args == nil {
		return ""
	}
	if v, ok := args[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
		return fmt.Sprint(v)
	}
	return ""
}

func toInt(v any) (int, bool) {
	switch x := v.(type) {
	case float64:
		return int(x), true
	case int:
		return x, true
	case json.Number:
		n, err := x.Int64()
		return int(n), err == nil
	case string:
		var n int
		_, err := fmt.Sscanf(x, "%d", &n)
		return n, err == nil
	default:
		return 0, false
	}
}

func normalizeLevel(l string) string {
	switch strings.ToLower(strings.TrimSpace(l)) {
	case "high", "medium", "low", "info":
		return strings.ToLower(strings.TrimSpace(l))
	default:
		return "info"
	}
}

var scriptStyleRe = regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>|<style\b[^>]*>.*?</style>`)

func stripTags(s string) string {
	s = scriptStyleRe.ReplaceAllString(s, " ")
	var b strings.Builder
	skip := 0
	for _, r := range s {
		switch {
		case r == '<':
			skip++
		case r == '>':
			if skip > 0 {
				skip--
			}
		case skip == 0:
			b.WriteRune(r)
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func cleanLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// trunc 按 rune 截断，避免中文证据被切坏 UTF-8 编码。
func trunc(s string, n int) string {
	r := []rune(s)
	if n <= 0 {
		return ""
	}
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func appendUnique(dst []string, extra ...string) []string {
	for _, x := range extra {
		x = strings.TrimSpace(x)
		if x == "" {
			continue
		}
		dup := false
		for _, y := range dst {
			if y == x {
				dup = true
				break
			}
		}
		if !dup {
			dst = append(dst, x)
		}
	}
	return dst
}
