package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"muster/internal/model"
)

// LLMClient 支持 OpenAI 兼容 / Ollama 原生 / Anthropic Messages 三种协议。
// 默认连本机 Ollama 的 OpenAI 兼容端点，所有调用受 ctx 与超时约束，失败静默降级回规则。
type LLMClient struct {
	protocol      string
	endpoint      string
	model         string
	apiKey        string
	contextWindow int
	maxTokens     int
	temperature   float64
	client        *http.Client
}

// LLMResult 一条灰色目标的 LLM 识别结论。
type LLMResult struct {
	URL        string
	Tags       []string
	Confidence float64
	Reason     string
	Signal     string // 用于沉淀成规则的特征片段
}

func NewLLMClient(cfg model.AISettings) *LLMClient {
	timeout := cfg.TimeoutS
	if timeout < 3 || timeout > 120 {
		timeout = 30
	}
	protocol := strings.ToLower(strings.TrimSpace(cfg.Protocol))
	if protocol != "ollama" && protocol != "anthropic" {
		protocol = "openai"
	}
	endpoint := strings.TrimRight(strings.TrimSpace(cfg.Endpoint), "/")
	if protocol == "ollama" {
		endpoint = strings.TrimSuffix(endpoint, "/v1")
	} else if endpoint != "" && !strings.HasSuffix(endpoint, "/v1") {
		endpoint += "/v1"
	}
	ctxWin := cfg.ContextWindow
	if ctxWin < 1024 || ctxWin > 1048576 {
		ctxWin = 32768
	}
	maxTokens := cfg.MaxTokens
	if maxTokens < 128 || maxTokens > 32768 {
		maxTokens = 2048
	}
	if maxTokens >= ctxWin {
		maxTokens = ctxWin / 2
	}
	temperature := cfg.Temperature
	if temperature < 0 || temperature > 1 {
		temperature = 0.1
	}
	return &LLMClient{
		protocol:      protocol,
		endpoint:      endpoint,
		model:         strings.TrimSpace(cfg.Model),
		apiKey:        strings.TrimSpace(cfg.APIKey),
		contextWindow: ctxWin,
		maxTokens:     maxTokens,
		temperature:   temperature,
		client:        &http.Client{Timeout: time.Duration(timeout) * time.Second},
	}
}

// Protocol 返回当前使用的协议名。
func (c *LLMClient) Protocol() string {
	if c == nil {
		return ""
	}
	return c.protocol
}

// inputBudget 按「上下文窗口 - 最大输出」估算输入字符预算，避免超长 prompt 触发上下文溢出。
// 按每 token ≈ 2 字符保守估算，并设上限防止极端配置打爆内存。
func (c *LLMClient) inputBudget() int {
	avail := c.contextWindow - c.maxTokens
	if avail < 512 {
		avail = 512
	}
	chars := avail * 2
	if chars > 400000 {
		chars = 400000
	}
	return chars
}

func (c *LLMClient) Enabled() bool {
	return c != nil && c.endpoint != "" && c.model != ""
}

// ModelName 返回当前模型名，用于研判报告标注来源。
func (c *LLMClient) ModelName() string {
	if c == nil {
		return ""
	}
	return c.model
}

// Chat 按所选协议发一次对话请求，返回纯文本回复。供 Agent 决策与结构化研判复用。
func (c *LLMClient) Chat(ctx context.Context, system, user string) (string, error) {
	if !c.Enabled() {
		return "", fmt.Errorf("LLM 未配置，请检查服务地址与模型名")
	}
	user = truncateRunes(user, c.inputBudget())
	var url string
	var body map[string]any
	headers := map[string]string{"Content-Type": "application/json"}
	messages := []map[string]string{
		{"role": "system", "content": system},
		{"role": "user", "content": user},
	}
	switch c.protocol {
	case "ollama":
		url = c.endpoint + "/api/chat"
		body = map[string]any{
			"model":    c.model,
			"messages": messages,
			"stream":   false,
			"options": map[string]any{
				"num_ctx":     c.contextWindow,
				"num_predict": c.maxTokens,
				"temperature": c.temperature,
			},
		}
		if c.apiKey != "" {
			headers["Authorization"] = "Bearer " + c.apiKey
		}
	case "anthropic":
		url = c.endpoint + "/messages"
		body = map[string]any{
			"model":       c.model,
			"max_tokens":  c.maxTokens,
			"temperature": c.temperature,
			"system":      system,
			"messages":    []map[string]string{{"role": "user", "content": user}},
		}
		if c.apiKey != "" {
			headers["x-api-key"] = c.apiKey
		}
		headers["anthropic-version"] = "2023-06-01"
	default: // openai 兼容
		url = c.endpoint + "/chat/completions"
		body = map[string]any{
			"model":       c.model,
			"messages":    messages,
			"max_tokens":  c.maxTokens,
			"temperature": c.temperature,
			"stream":      false,
		}
		if c.apiKey != "" {
			headers["Authorization"] = "Bearer " + c.apiKey
		}
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("LLM 服务返回 %d: %s", resp.StatusCode, truncText(string(data), 200))
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return "", fmt.Errorf("解析 LLM 响应失败: %w", err)
	}
	switch c.protocol {
	case "ollama":
		if out.Message.Content == "" {
			return "", fmt.Errorf("LLM 响应无 message.content")
		}
		return out.Message.Content, nil
	case "anthropic":
		if len(out.Content) == 0 {
			return "", fmt.Errorf("LLM 响应无 content")
		}
		return out.Content[0].Text, nil
	default:
		if len(out.Choices) == 0 {
			return "", fmt.Errorf("LLM 响应无 choices")
		}
		return out.Choices[0].Message.Content, nil
	}
}

const fingerprintSystem = `你是资产指纹识别助手。根据 HTTP 响应特征识别服务、组件或设备类型。
只输出 JSON 数组，不要解释文字、不要 markdown 代码块，格式：
[{"index":0,"tags":["Nginx","OpenSSH 9.2"],"confidence":0.9,"reason":"依据","signal":"可复用的特征片段"}]
规则：
- 只输出能从证据中直接确认的标签，禁止猜测；无法确认则 tags 为空数组
- 标签简洁，用通行组件名，不要输出纯端口号
- confidence 取 0~1，低于 0.6 的标签不要输出；最多 5 个标签
- signal 填最能代表该服务的一小段原文（server/title/body 片段），用于后续规则沉淀`

// AnalyzeBatch 批量识别灰色目标。严格按输入顺序返回结果，单条解析失败不影响整批。
func (c *LLMClient) AnalyzeBatch(ctx context.Context, inputs []ProbeInput) ([]LLMResult, error) {
	if !c.Enabled() || len(inputs) == 0 {
		return nil, nil
	}
	var sb strings.Builder
	for i, in := range inputs {
		sb.WriteString(fmt.Sprintf("[%d] URL=%s STATUS=%d SERVER=%s TITLE=%s\n", i,
			truncText(in.URL, 200), in.Status, truncText(in.Server, 120), truncText(in.Title, 120)))
		if len(in.Headers) > 0 {
			sb.WriteString("HEADERS: ")
			n := 0
			for k, v := range in.Headers {
				if n >= 12 {
					break
				}
				sb.WriteString(fmt.Sprintf("%s=%s; ", k, truncText(v, 100)))
				n++
			}
			sb.WriteString("\n")
		}
		if in.BodySniff != "" {
			sb.WriteString("BODY: " + truncText(in.BodySniff, 1200) + "\n")
		}
		sb.WriteString("\n")
	}
	reply, err := c.Chat(ctx, fingerprintSystem, truncateRunes(sb.String(), c.inputBudget()))
	if err != nil {
		return nil, err
	}
	return parseFingerprintReply(reply, inputs), nil
}

// truncateRunes 按字符数截断，避免切坏 UTF-8 多字节字符。
func truncateRunes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

func parseFingerprintReply(reply string, inputs []ProbeInput) []LLMResult {
	start := strings.Index(reply, "[")
	end := strings.LastIndex(reply, "]")
	if start < 0 || end <= start {
		return nil
	}
	var parsed []struct {
		Index      int      `json:"index"`
		Tags       []string `json:"tags"`
		Confidence float64  `json:"confidence"`
		Reason     string   `json:"reason"`
		Signal     string   `json:"signal"`
	}
	if err := json.Unmarshal([]byte(reply[start:end+1]), &parsed); err != nil {
		return nil
	}
	out := make([]LLMResult, len(inputs))
	for _, p := range parsed {
		if p.Index < 0 || p.Index >= len(inputs) {
			continue
		}
		tags := make([]string, 0, len(p.Tags))
		seen := map[string]bool{}
		for _, t := range p.Tags {
			t = strings.TrimSpace(t)
			if t == "" || len(t) > 40 || seen[strings.ToLower(t)] {
				continue
			}
			seen[strings.ToLower(t)] = true
			tags = append(tags, t)
			if len(tags) >= 5 {
				break
			}
		}
		conf := p.Confidence
		if conf < 0.6 || len(tags) == 0 {
			continue
		}
		if conf > 1 {
			conf = 1
		}
		signal := cleanSignal(p.Signal)
		if signal == "" {
			signal = fallbackSignal(inputs[p.Index])
		}
		out[p.Index] = LLMResult{
			URL:        inputs[p.Index].URL,
			Tags:       tags,
			Confidence: conf,
			Reason:     truncText(strings.TrimSpace(p.Reason), 200),
			Signal:     signal,
		}
	}
	return out
}

func cleanSignal(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	return truncText(s, 120)
}

// fallbackSignal 模型没给 signal 时，从探活结果里挑一个够具体的特征。
func fallbackSignal(in ProbeInput) string {
	for _, v := range []string{in.Server, in.Title, in.Headers["x-powered-by"], in.Headers["x-jenkins"], in.BodySniff} {
		v = cleanSignal(v)
		if len(v) >= 3 {
			return v
		}
	}
	return ""
}

// truncText 按 rune 截断，避免中文等多字节字符被切成半个 UTF-8 序列。
func truncText(s string, n int) string {
	s = strings.TrimSpace(s)
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
