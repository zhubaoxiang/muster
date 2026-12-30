// Package ai 三档分析器：规则指纹（档1）→ 本地 Ollama（档2）→ 云 API（档3）。
// 档 1 内置兜底，毫秒级零成本；档 2 把规则零命中的灰色目标批量送 LLM 并把结论沉淀回规则库。
package ai

import (
	"context"
	"regexp"
	"strings"
	"sync"

	"muster/internal/model"
)

// ProbeInput 交给分析器的一次探测结果（归一化后的最小集合）
type ProbeInput struct {
	URL       string            `json:"url"`
	Status    int               `json:"status"`
	Title     string            `json:"title"`
	Server    string            `json:"server"`
	Headers   map[string]string `json:"headers"`
	BodySniff string            `json:"bodySniff"` // body 前 8KB
}

// Analyzer 归一化打标接口。返回技术栈/组件标签列表。
type Analyzer interface {
	Analyze(in ProbeInput) []string
}

// ---------- 档 1：规则指纹 ----------

type rule struct {
	name    string
	check   func(in ProbeInput) bool
}

// RuleAnalyzer 规则指纹库。目标覆盖常见 Web 服务器/中间件/框架/组件。
type RuleAnalyzer struct {
	rules []rule
}

func NewRuleAnalyzer() *RuleAnalyzer {
	r := &RuleAnalyzer{}
	// header 键一律用小写——探测层（webprobe）存表时已把键统一 ToLower
	header := func(k, v string) func(ProbeInput) bool {
		return func(in ProbeInput) bool {
			return strings.Contains(strings.ToLower(in.Headers[k]), v)
		}
	}
	// hasHeader 只判断头存在且非空（不要传 v="" 给 header，Contains 对空串恒真）
	hasHeader := func(k string) func(ProbeInput) bool {
		return func(in ProbeInput) bool { return in.Headers[k] != "" }
	}
	body := func(kw string) func(ProbeInput) bool {
		kwLower := strings.ToLower(kw)
		return func(in ProbeInput) bool { return strings.Contains(strings.ToLower(in.BodySniff), kwLower) }
	}

	r.rules = []rule{
		{"Nginx", header("server", "nginx")},
		{"Apache", header("server", "apache")},
		{"IIS", header("server", "iis")},
		{"Tomcat", func(in ProbeInput) bool {
			return strings.Contains(strings.ToLower(in.Server), "tomcat") ||
				strings.Contains(strings.ToLower(in.Server), "coyote")
		}},
		{"Jetty", header("server", "jetty")},
		{"WebLogic", body("weblogic")},
		{"PHP", header("x-powered-by", "php")},
		{"ASP.NET", header("x-powered-by", "asp.net")},
		{"Jenkins", hasHeader("x-jenkins")},
		{"GitLab", func(in ProbeInput) bool {
			return strings.Contains(strings.ToLower(in.Title), "gitlab")
		}},
		{"Swagger", body("swagger-ui")},
		{"Spring Boot", func(in ProbeInput) bool {
			// 新版 Spring Boot 已移除 X-Application-Context，whitelabel 错误页是更稳的特征
			return hasHeader("x-application-context")(in) || body("whitelabel error page")(in)
		}},
		{"ThinkPHP", body("thinkphp")},
		{"WordPress", body("wp-content")},
		{"Vue", func(in ProbeInput) bool {
			return strings.Contains(in.BodySniff, `id="app"`) && strings.Contains(in.BodySniff, "/assets/")
		}},
		{"React", func(in ProbeInput) bool {
			return body("__next")(in) || body("reactroot")(in)
		}},
		{"Kibana", body("kibana")},
		{"Grafana", body("grafana")},
		{"MinIO", func(in ProbeInput) bool { return in.Headers["x-minio-deploy"] != "" || body("minio")(in) }},
		{"Harbor", body("harbor")},
		{"Druid", body("druid")},
		{"Nacos", body("nacos")},
		{"phpMyAdmin", body("phpmyadmin")},
		{"Login-Form", body("type=\"password\"")},
	}
	return r
}

func (r *RuleAnalyzer) Analyze(in ProbeInput) []string {
	var out []string
	for _, rl := range r.rules {
		if rl.check(in) {
			out = append(out, rl.name)
		}
	}
	return out
}

var titleRe = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)

// ExtractTitle 从 HTML body 提取标题
func ExtractTitle(body string) string {
	m := titleRe.FindStringSubmatch(body)
	if len(m) < 2 {
		return ""
	}
	return strings.TrimSpace(m[1])
}

// ---------- 档 2/3：LLM 兜底 + 规则沉淀 ----------

// RuleStore 沉淀规则持久化接口（由 store.Store 实现，避免 ai 反向依赖 store）。
type RuleStore interface {
	ListLearnedRules() ([]model.LearnedRule, error)
	UpsertLearnedRules([]model.LearnedRule) error
}

// TieredAnalyzer 组合分析器：规则（内置 + 沉淀）先跑，零命中且开启 LLM 档时
// 把灰色目标入队，扫描结束后批量送 LLM，识别结论沉淀回规则库。
type TieredAnalyzer struct {
	Rules     *RuleAnalyzer
	LLM       *LLMClient
	EnableLLM bool
	store     RuleStore
	learned   []model.LearnedRule
	mu        sync.Mutex
	pending   []ProbeInput
	seenURL   map[string]bool
}

const maxPending = 512

// NewTieredAnalyzer 构造不带 LLM 的规则分析器（兼容既有调用与测试）。
func NewTieredAnalyzer(enableLLM bool) *TieredAnalyzer {
	return NewTieredAnalyzerWithConfig(model.AISettings{EnableLLM: enableLLM}, nil)
}

// NewTieredAnalyzerWithConfig 按设置构造分析器，并加载已沉淀的规则。
func NewTieredAnalyzerWithConfig(cfg model.AISettings, rs RuleStore) *TieredAnalyzer {
	t := &TieredAnalyzer{
		Rules:     NewRuleAnalyzer(),
		EnableLLM: cfg.EnableLLM,
		store:     rs,
		seenURL:   map[string]bool{},
	}
	if cfg.EnableLLM {
		t.LLM = NewLLMClient(cfg)
	}
	if rs != nil {
		if rules, err := rs.ListLearnedRules(); err == nil {
			t.learned = rules
		}
	}
	return t
}

func (t *TieredAnalyzer) Analyze(in ProbeInput) []string {
	tags := t.Rules.Analyze(in)
	// 沉淀规则复用：命中即零成本打标，不再入 LLM 队列
	for _, r := range t.learned {
		if matchSignal(r.Signal, in) {
			tags = appendUnique(tags, r.Label)
		}
	}
	if t.EnableLLM && t.LLM != nil && len(tags) == 0 && in.URL != "" {
		t.enqueue(in)
	}
	return tags
}

func (t *TieredAnalyzer) enqueue(in ProbeInput) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.seenURL[in.URL] || len(t.pending) >= maxPending {
		return
	}
	t.seenURL[in.URL] = true
	t.pending = append(t.pending, in)
}

// PendingCount 当前待 LLM 批量识别的灰色目标数。
func (t *TieredAnalyzer) PendingCount() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return len(t.pending)
}

// Flush 批量识别队列中的灰色目标，并把结论沉淀为规则。扫描结束后调用，
// 不阻塞探测流水线；LLM 不可用或超时返回 error，调用方降级即可。
func (t *TieredAnalyzer) Flush(ctx context.Context) ([]LLMResult, error) {
	t.mu.Lock()
	batch := t.pending
	t.pending = nil
	t.seenURL = map[string]bool{}
	t.mu.Unlock()
	if len(batch) == 0 || t.LLM == nil {
		return nil, nil
	}
	var all []LLMResult
	newRules := make([]model.LearnedRule, 0)
	for start := 0; start < len(batch); start += 32 {
		end := start + 32
		if end > len(batch) {
			end = len(batch)
		}
		res, err := t.LLM.AnalyzeBatch(ctx, batch[start:end])
		if err != nil {
			return all, err
		}
		for _, r := range res {
			if len(r.Tags) == 0 {
				continue
			}
			all = append(all, r)
			if r.Signal != "" {
				for _, tag := range r.Tags {
					newRules = append(newRules, model.LearnedRule{
						Signal: r.Signal, Label: tag, Confidence: r.Confidence,
						Source: "llm",
					})
				}
			}
		}
	}
	if len(newRules) > 0 {
		// 内存立即生效，下次探测直接命中；持久化失败不影响本次结果
		t.learned = append(t.learned, newRules...)
		if t.store != nil {
			_ = t.store.UpsertLearnedRules(newRules)
		}
	}
	return all, nil
}

func matchSignal(signal string, in ProbeInput) bool {
	if signal == "" {
		return false
	}
	s := strings.ToLower(signal)
	parts := []string{in.Server, in.Title, in.BodySniff}
	for k, v := range in.Headers {
		parts = append(parts, k+"="+v, v)
	}
	hay := strings.ToLower(strings.Join(parts, " "))
	return strings.Contains(hay, s)
}

func appendUnique(tags []string, tag string) []string {
	for _, t := range tags {
		if strings.EqualFold(t, tag) {
			return tags
		}
	}
	return append(tags, tag)
}
