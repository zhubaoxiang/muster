// Package engine 探测流水线：解析目标 → Web 探测 → 归一化打标 → 批量入库。
// 首期只挂 webprobe 一个阶段；端口扫描(naabu)与深度探测(nuclei)按同一
// Stage 接口在二期接入，流水线结构不变。
package engine

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"muster/internal/ai"
	"muster/internal/guard"
	"muster/internal/model"
	"muster/internal/store"
)

// Stage 流水线阶段接口，二期 naabu/nuclei 按此接入
type Stage interface {
	Name() string
	Run(ctx context.Context, hosts []string, ports []int, out chan<- model.Asset, progress func(done, total int, current string)) error
}

type Engine struct {
	guard    *guard.Guard
	store    *store.Store
	maxRate  int
	fastSel  model.PortSelection // 快速模式端口集自定义
	deepSel  model.PortSelection // 深度模式端口集自定义
	analyzer *ai.TieredAnalyzer
	probe    *WebProber
}

func New(g *guard.Guard, st *store.Store, maxRate int) *Engine {
	return NewWithPortSets(g, st, maxRate, model.PortSelection{}, model.PortSelection{})
}

// NewWithPortSets 在创建引擎时注入端口集自定义（来自设置）。
func NewWithPortSets(g *guard.Guard, st *store.Store, maxRate int, fastSel, deepSel model.PortSelection) *Engine {
	return NewWithAI(g, st, maxRate, fastSel, deepSel, model.AISettings{})
}

// NewWithAI 按设置启用 LLM 兜底打标与规则沉淀，引擎与 WebProber 共享分析器。
func NewWithAI(g *guard.Guard, st *store.Store, maxRate int, fastSel, deepSel model.PortSelection, aiCfg model.AISettings) *Engine {
	if maxRate <= 0 {
		maxRate = 200
	}
	if maxRate > 200 {
		maxRate = 200 // 硬顶，UI 调不过这里
	}
	var rs ai.RuleStore
	if st != nil {
		rs = st
	}
	analyzer := ai.NewTieredAnalyzerWithConfig(aiCfg, rs)
	return &Engine{
		guard:    g,
		store:    st,
		maxRate:  maxRate,
		fastSel:  fastSel,
		deepSel:  deepSel,
		analyzer: analyzer,
		probe:    NewWebProberWithAnalyzer(g, maxRate, analyzer),
	}
}

// scanConcurrency 端口扫描并发数：纯 TCP connect 比 HTTP 请求轻得多，可用更高并发
func scanConcurrency(maxRate int) int {
	c := maxRate * 2
	if c < 100 {
		c = 100
	}
	if c > 500 {
		c = 500
	}
	return c
}

// Run 执行完整任务。emit 回调推进度，内部 panic 由调用方 recover。
func (e *Engine) Run(ctx context.Context, taskID string, req model.ScanRequest, emit func(model.Progress)) {
	defer func() {
		emit(model.Progress{TaskID: taskID, Stage: "finished"})
	}()

	hosts, err := e.guard.TargetIPs()
	if err != nil {
		emit(model.Progress{TaskID: taskID, Stage: "failed", Error: err.Error()})
		return
	}
	if len(hosts) == 0 {
		emit(model.Progress{TaskID: taskID, Stage: "failed", Error: "无可探测目标"})
		return
	}

	// 域名收敛为 IP，保证逐 IP 过护栏；解析失败的域名跳过并上报。
	// 域名解析结果可能与显式目标重复，这里统一去重，避免同一主机被扫两遍。
	var resolved []string
	resolvedSeen := map[string]bool{}
	addResolved := func(h string) {
		if resolvedSeen[h] {
			return
		}
		resolvedSeen[h] = true
		resolved = append(resolved, h)
	}
	skipped := 0
	for _, h := range hosts {
		if ip := net.ParseIP(h); ip != nil {
			if e.guard.CheckIP(ip) {
				addResolved(h)
			}
			continue
		}
		ips, err := net.LookupIP(h)
		if err != nil {
			skipped++
			continue
		}
		for _, ip := range ips {
			if e.guard.CheckIP(ip) {
				addResolved(ip.String())
			}
		}
	}
	if skipped > 0 {
		emit(model.Progress{TaskID: taskID, Stage: "resolve", Current: fmt.Sprintf("%d 个域名解析失败已跳过", skipped)})
	}
	if len(resolved) == 0 {
		emit(model.Progress{TaskID: taskID, Stage: "failed", Error: "目标解析后无可用 IP"})
		return
	}

	// 变更监控：以扫描前的资产状态作为对比基准；本轮实际扫描的主机集合用于判定下线
	if err := e.store.PrepareSnapshot(); err != nil {
		emit(model.Progress{TaskID: taskID, Stage: "store-error", Error: "快照失败: " + err.Error()})
	}
	scanned := map[string]bool{}
	for _, h := range resolved {
		scanned[h] = true
	}
	foundAssets := map[string]model.Asset{}

	ports := req.Ports
	if req.Mode == "deep" && req.FullRange {
		// 全端口 1-65535：TCP Connect 方式可行，量级 = 主机数 × 65535，
		// 局域网内 RST 响应快（毫秒级），主要耗时在防火墙 DROP 的 1s 超时
		ports = make([]int, 0, 65535)
		for p := 1; p <= 65535; p++ {
			ports = append(ports, p)
		}
	} else if len(ports) == 0 {
		// 表单留空：按模式取内置端口集，再套用设置里的禁用/自定义派生最终集合。
		if req.Mode == "deep" {
			ports = model.ResolvePorts(TopPorts, e.deepSel)
		} else {
			ports = model.ResolvePorts(model.DefaultPorts, e.fastSel)
		}
	}
	sort.Ints(ports)

	// 自定义端口服务名：用户在设置里为端口填写的名称，扫描到该 tcp 端口时优先用它，
	// 覆盖内置端口映射（如自定义 8081 → 业务网关）。
	customPortNames := map[int]string{}
	curSel := e.fastSel
	if req.Mode == "deep" {
		curSel = e.deepSel
	}
	for _, ex := range curSel.Extra {
		if name := strings.TrimSpace(ex.Name); name != "" {
			customPortNames[ex.Port] = name
		}
	}

	// 任务审计：记录实际扫描范围与结果统计，事后可查库核查
	meta := model.TaskMeta{
		TaskID: taskID, Mode: req.Mode, FullRange: req.FullRange,
		PortCount: len(ports), PortsOpen: -1, StartedAt: time.Now(),
	}
	var aliveCount, openCount, found int
	defer func() {
		meta.HostsAlive = aliveCount
		meta.PortsOpen = openCount
		meta.AssetsFound = found
		meta.FinishedAt = time.Now()
		_ = e.store.SaveTask(meta)
		// 被取消的扫描数据不完整，跳过 diff 避免误报下线
		if ctx.Err() == nil {
			if n, err := e.store.ComputeChanges(taskID, foundAssets, scanned); err != nil {
				emit(model.Progress{TaskID: taskID, Stage: "store-error", Error: "变更计算失败: " + err.Error()})
			} else if n > 0 {
				emit(model.Progress{TaskID: taskID, Stage: "changes", Found: n,
					Current: fmt.Sprintf("检测到 %d 处变更", n)})
			}
		}
	}()

	// produce 按模式选择流水线：fast = Web 端口直探；deep = 主机发现 → 端口扫描 → Web 探测 → tcp 资产
	produce := func(out chan<- model.Asset) error {
		if req.Mode != "deep" {
			aliveCount = len(resolved)
			return e.probe.Run(ctx, resolved, ports, out, func(done, total int, current string) {
				emit(model.Progress{TaskID: taskID, Stage: "web-probe", Done: done, Total: total, Current: current})
			})
		}
		// 阶段 1：主机发现（TCP 探活）
		alive := HostDiscover(ctx, resolved, e.maxRate, func(done, total int, current string) {
			emit(model.Progress{TaskID: taskID, Stage: "host-discovery", Done: done, Total: total, Current: current})
		})
		aliveCount = len(alive)
		emit(model.Progress{TaskID: taskID, Stage: "host-discovery", Current: fmt.Sprintf("存活主机 %d/%d", len(alive), len(resolved))})
		if len(alive) == 0 {
			return nil
		}
		// 阶段 2：TCP Connect 端口扫描
		open := ScanPorts(ctx, alive, ports, scanConcurrency(e.maxRate), func(done, total int, current string) {
			emit(model.Progress{TaskID: taskID, Stage: "port-scan", Done: done, Total: total, Current: current})
		})
		openCount = len(open)
		emit(model.Progress{TaskID: taskID, Stage: "port-scan", Current: fmt.Sprintf("开放端口 %d 个", len(open))})
		if len(open) == 0 {
			return nil
		}
		// 阶段 3：Web 探测（只探开放端口）
		httpPorts := e.probe.RunOpen(ctx, open, out, func(done, total int, current string) {
			emit(model.Progress{TaskID: taskID, Stage: "web-probe", Done: done, Total: total, Current: current})
		})
		// 阶段 4：未响应 HTTP 的开放端口记为 tcp 资产（SSH/SMB/RDP 等）
		var tcpOpen []OpenPort
		for _, op := range open {
			if !httpPorts[op.Host+":"+fmt.Sprint(op.Port)] {
				tcpOpen = append(tcpOpen, op)
			}
		}
		// 对 tcp 端口并发抓服务 banner，解析真实服务/版本作为指纹。
		// 只对开放且非 HTTP 的端口做，数量少、超时短，不会显著拖慢扫描。
		banners := GrabBanners(ctx, tcpOpen, scanConcurrency(e.maxRate), e.guard,
			func(done, total int, current string) {
				emit(model.Progress{TaskID: taskID, Stage: "banner-grab", Done: done, Total: total, Current: current})
			})
		emit(model.Progress{TaskID: taskID, Stage: "banner-grab", Current: fmt.Sprintf("服务指纹 %d 个", len(banners))})
		for _, op := range tcpOpen {
			name := serviceTitle(op.Port)
			serverName := serviceNameCN(op.Port) // 回填中文服务名，避免 Server 列空白
			if custom, ok := customPortNames[op.Port]; ok {
				serverName = custom // 用户自定义服务名优先
			}
			fp := []string{"tcp-open", name} // 抓不到 banner 时用端口名兜底
			if tags := banners[op.Host+":"+fmt.Sprint(op.Port)]; len(tags) > 0 {
				fp = tags // 真实服务指纹优先，如 OpenSSH 8.9p1
			}
			out <- model.Asset{
				Host:        op.Host,
				Port:        op.Port,
				Scheme:      "tcp",
				Title:       name,
				Server:      serverName,
				Fingerprint: fp,
			}
		}
		return nil
	}

	results := make(chan model.Asset, 512)
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer close(results) // 探测结束（含被取消）关闭通道，消费端自然退出
		defer wg.Done()
		if err := produce(results); err != nil && ctx.Err() == nil {
			emit(model.Progress{TaskID: taskID, Stage: "failed", Error: err.Error()})
		}
	}()

	// 消费端：AI 打标 + 批量入库（每 50 条一批）
	batch := make([]model.Asset, 0, 50)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		if err := e.store.UpsertAssets(batch); err != nil {
			emit(model.Progress{TaskID: taskID, Stage: "store-error", Error: err.Error()})
		}
		batch = batch[:0]
	}
	for a := range results {
		found++
		a.TaskID = taskID
		a.FirstSeen = time.Now()
		a.LastSeen = a.FirstSeen
		foundAssets[store.AssetKey(a.Host, a.Port, a.Scheme)] = a
		batch = append(batch, a)
		if len(batch) >= 50 {
			flush()
		}
	}
	wg.Wait()
	flush()
	// AI 档2：把规则零命中的灰色目标批量送 LLM，结论回填指纹并沉淀为规则。
	// 不阻塞探测阶段；LLM 不可用/超时直接降级，仅发一条进度提示。
	if ctx.Err() == nil && e.analyzer.PendingCount() > 0 {
		if res, err := e.analyzer.Flush(ctx); err != nil {
			emit(model.Progress{TaskID: taskID, Stage: "ai-tags", Error: "AI 识别降级: " + err.Error()})
		} else if len(res) > 0 {
			byURL := make(map[string]ai.LLMResult, len(res))
			for _, r := range res {
				byURL[r.URL] = r
			}
			updated := make([]model.Asset, 0, len(byURL))
			for key, a := range foundAssets {
				r, ok := byURL[assetURL(a)]
				if !ok {
					continue
				}
				a.Fingerprint = mergeFingerprint(a.Fingerprint, r.Tags)
				foundAssets[key] = a
				updated = append(updated, a)
			}
			if len(updated) > 0 {
				if err := e.store.UpsertAssets(updated); err != nil {
					emit(model.Progress{TaskID: taskID, Stage: "store-error", Error: err.Error()})
				} else {
					emit(model.Progress{TaskID: taskID, Stage: "ai-tags", Found: len(updated),
						Current: fmt.Sprintf("AI 补充识别 %d 条资产", len(updated))})
				}
			}
		}
	}
	// AI 风险评分：对本轮资产做综合评分（规则基线 + LLM），模型不可用降级为规则分。
	if ctx.Err() == nil && len(foundAssets) > 0 {
		e.scoreAssets(ctx, taskID, foundAssets, emit)
	}
	emit(model.Progress{TaskID: taskID, Stage: "summary", Found: found})
}

const maxScoreAssets = 200

// scoreAssets 在扫描收尾批量评分并落库。限额 200 条，优先覆盖有风险命中的资产。
func (e *Engine) scoreAssets(ctx context.Context, taskID string, foundAssets map[string]model.Asset,
	emit func(model.Progress)) {
	inputs := make([]ai.ScoreInput, 0, len(foundAssets))
	for _, a := range foundAssets {
		inputs = append(inputs, ai.ScoreInput{Asset: a, Findings: ai.EvaluateAsset(a)})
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
	if len(inputs) > maxScoreAssets {
		inputs = inputs[:maxScoreAssets]
	}

	var scores []model.AssetRiskScore
	var err error
	llm := e.analyzer.LLM
	if e.analyzer.EnableLLM && llm != nil && llm.Enabled() {
		scores, err = ai.ScoreBatch(ctx, llm, inputs)
	}
	if err != nil || len(scores) == 0 {
		reason := "AI 未启用或不可用"
		if err != nil {
			reason = err.Error()
		}
		scores = ai.BuildBaselineResults(inputs, "rule")
		emit(model.Progress{TaskID: taskID, Stage: "ai-score", Error: "AI 评分降级为规则基线: " + reason})
	}
	if e.store != nil {
		if err := e.store.UpsertRiskScores(scores); err != nil {
			emit(model.Progress{TaskID: taskID, Stage: "ai-score", Error: "保存 AI 评分失败: " + err.Error()})
			return
		}
	}
	top := 0
	for _, s := range scores {
		if s.Score > top {
			top = s.Score
		}
	}
	emit(model.Progress{TaskID: taskID, Stage: "ai-score", Found: len(scores),
		Current: fmt.Sprintf("AI 风险评分 %d 条 · 最高 %d 分", len(scores), top)})
}

func assetURL(a model.Asset) string {
	if a.Scheme == "" || a.Scheme == "tcp" {
		return ""
	}
	return fmt.Sprintf("%s://%s:%d", a.Scheme, a.Host, a.Port)
}

func mergeFingerprint(old, extra []string) []string {
	out := append([]string{}, old...)
	for _, t := range extra {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		dup := false
		for _, x := range out {
			if strings.EqualFold(x, t) {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, t)
		}
	}
	return out
}
