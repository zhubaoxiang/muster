// Package store SQLite 存储层：单文件库，资产批量 upsert。
package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	_ "modernc.org/sqlite" // 纯 Go 驱动，无需 CGO

	"muster/internal/model"
)

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, err
		}
	}
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	// 回填历史 tcp 资产的空 Server（老版本未回填服务名）。幂等：只更新空值，
	// 填过后查询命中 0 行，开销可忽略；恢复备份/导入旧数据后下次启动仍会自动补齐。
	if err := s.backfillTCPServer(); err != nil {
		// 回填失败不影响启动，仅记录，下次启动会重试
		fmt.Fprintf(os.Stderr, "回填 Server 失败: %v\n", err)
	}
	return s, nil
}

// backfillTCPServer 给 tcp 资产补上中文服务名，assets 与快照表一起回填，
// 避免下次变更监控把「空→中文」误报成服务变更。幂等，可安全重复执行。
// 处理三类记录：server 为空的（老版本未回填）、旧回退文案「端口 N」的、
// 以及旧占位标签「应用服务」的——重算后若仍无真实服务名则清空，交前端显示「—」。
func (s *Store) backfillTCPServer() error {
	rows, err := s.db.Query(`SELECT id, port FROM assets WHERE scheme='tcp'
		AND (server='' OR server IS NULL OR server LIKE '端口 %' OR server='应用服务')`)
	if err != nil {
		return err
	}
	type row struct {
		id   int64
		port int
	}
	var targets []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.id, &r.port); err != nil {
			rows.Close()
			return err
		}
		targets = append(targets, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}

	// 快照表按 (host,port,scheme) 定位，单独查一批
	snapRows, err := s.db.Query(`SELECT host, port FROM asset_snapshot WHERE scheme='tcp'
		AND (server='' OR server IS NULL OR server LIKE '端口 %' OR server='应用服务')`)
	if err != nil {
		return err
	}
	type snapRow struct {
		host string
		port int
	}
	var snaps []snapRow
	for snapRows.Next() {
		var r snapRow
		if err := snapRows.Scan(&r.host, &r.port); err != nil {
			snapRows.Close()
			return err
		}
		snaps = append(snaps, r)
	}
	snapRows.Close()
	if err := snapRows.Err(); err != nil {
		return err
	}

	if len(targets) == 0 && len(snaps) == 0 {
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.Prepare(`UPDATE assets SET server=? WHERE id=?`)
	if err != nil {
		return err
	}
	for _, r := range targets {
		if _, err := stmt.Exec(model.ServiceNameCN(r.port), r.id); err != nil {
			stmt.Close()
			return err
		}
	}
	stmt.Close()
	snapStmt, err := tx.Prepare(`UPDATE asset_snapshot SET server=? WHERE host=? AND port=? AND scheme='tcp'`)
	if err != nil {
		return err
	}
	for _, r := range snaps {
		if _, err := snapStmt.Exec(model.ServiceNameCN(r.port), r.host, r.port); err != nil {
			snapStmt.Close()
			return err
		}
	}
	snapStmt.Close()
	return tx.Commit()
}

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS assets (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			host TEXT NOT NULL,
			port INTEGER NOT NULL,
			scheme TEXT NOT NULL DEFAULT '',
			status INTEGER NOT NULL DEFAULT 0,
			title TEXT NOT NULL DEFAULT '',
			server TEXT NOT NULL DEFAULT '',
			fingerprint TEXT NOT NULL DEFAULT '[]',
			task_id TEXT NOT NULL DEFAULT '',
			first_seen TEXT NOT NULL,
			last_seen TEXT NOT NULL,
			grp TEXT NOT NULL DEFAULT '',
			owner TEXT NOT NULL DEFAULT '',
			importance TEXT NOT NULL DEFAULT '',
			note TEXT NOT NULL DEFAULT '',
			UNIQUE(host, port, scheme)
		)`,
		// 老库补列（幂等）：忽略「duplicate column」错误
		`ALTER TABLE assets ADD COLUMN grp TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE assets ADD COLUMN owner TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE assets ADD COLUMN importance TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE assets ADD COLUMN note TEXT NOT NULL DEFAULT ''`,
		`ALTER TABLE assets ADD COLUMN ai_score INTEGER NOT NULL DEFAULT -1`,
		`CREATE INDEX IF NOT EXISTS idx_assets_task ON assets(task_id)`,
		`CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS tasks (
			task_id TEXT PRIMARY KEY,
			mode TEXT NOT NULL DEFAULT '',
			full_range INTEGER NOT NULL DEFAULT 0,
			port_count INTEGER NOT NULL DEFAULT 0,
			hosts_alive INTEGER NOT NULL DEFAULT 0,
			ports_open INTEGER NOT NULL DEFAULT -1,
			assets_found INTEGER NOT NULL DEFAULT 0,
			started_at TEXT NOT NULL,
			finished_at TEXT NOT NULL DEFAULT ''
		)`,
		// 上一轮扫描结束时的资产快照，作为下一轮 diff 的基准
		`CREATE TABLE IF NOT EXISTS asset_snapshot (
			host TEXT NOT NULL,
			port INTEGER NOT NULL,
			scheme TEXT NOT NULL,
			status INTEGER NOT NULL DEFAULT 0,
			title TEXT NOT NULL DEFAULT '',
			server TEXT NOT NULL DEFAULT '',
			fingerprint TEXT NOT NULL DEFAULT '[]',
			task_id TEXT NOT NULL DEFAULT '',
			PRIMARY KEY(host, port, scheme)
		)`,
		`CREATE TABLE IF NOT EXISTS asset_changes (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			task_id TEXT NOT NULL,
			change_type TEXT NOT NULL,
			host TEXT NOT NULL,
			port INTEGER NOT NULL,
			scheme TEXT NOT NULL,
			detail TEXT NOT NULL DEFAULT '',
			detected_at TEXT NOT NULL
		)`,
		`CREATE INDEX IF NOT EXISTS idx_assets_ai_score ON assets(ai_score DESC)`,
		`CREATE INDEX IF NOT EXISTS idx_changes_task ON asset_changes(task_id)`,
		`CREATE INDEX IF NOT EXISTS idx_changes_time ON asset_changes(detected_at)`,
		// LLM 识别结论沉淀规则：同类 banner 下次直接走规则，零成本复用
		`CREATE TABLE IF NOT EXISTS ai_rules (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			signal TEXT NOT NULL,
			label TEXT NOT NULL,
			confidence REAL NOT NULL DEFAULT 0.8,
			hits INTEGER NOT NULL DEFAULT 1,
			source TEXT NOT NULL DEFAULT 'llm',
			created_at TEXT NOT NULL,
			UNIQUE(signal, label)
		)`,
		// AI 风险评分明细：分数冗余到 assets.ai_score 供排序，理由/建议/依据存这里
		`CREATE TABLE IF NOT EXISTS asset_risk_scores (
			host TEXT NOT NULL,
			port INTEGER NOT NULL,
			scheme TEXT NOT NULL,
			score INTEGER NOT NULL,
			level TEXT NOT NULL DEFAULT '',
			reason TEXT NOT NULL DEFAULT '',
			advice TEXT NOT NULL DEFAULT '',
			evidence TEXT NOT NULL DEFAULT '',
			rule_level TEXT NOT NULL DEFAULT '',
			model TEXT NOT NULL DEFAULT '',
			scored_at TEXT NOT NULL,
			PRIMARY KEY(host, port, scheme)
		)`,
	}
	for _, q := range stmts {
		if _, err := s.db.Exec(q); err != nil {
			// ALTER ADD COLUMN 在列已存在（新库或已迁移过的库）时报 duplicate column，
			// 这是幂等迁移的预期情况，忽略；其余错误视为失败。
			if strings.HasPrefix(q, "ALTER TABLE") &&
				(strings.Contains(strings.ToLower(err.Error()), "duplicate column") ||
					strings.Contains(strings.ToLower(err.Error()), "already exists")) {
				continue
			}
			return fmt.Errorf("建表失败: %w", err)
		}
	}
	return nil
}

// UpsertAssets 批量写入（同一事务，500 条/批）。重复资产只更新 last_seen 与内容。
func (s *Store) UpsertAssets(assets []model.Asset) error {
	if len(assets) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// 注意：INSERT 列与 ON CONFLICT 更新列都不含 grp/owner/importance/note——
	// 这四个是人工标注，重扫时绝不能被探测结果覆盖（新资产走 DEFAULT ''）。
	stmt, err := tx.Prepare(`INSERT INTO assets
		(host, port, scheme, status, title, server, fingerprint, task_id, first_seen, last_seen)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(host, port, scheme) DO UPDATE SET
			status = excluded.status,
			title = excluded.title,
			server = excluded.server,
			fingerprint = excluded.fingerprint,
			task_id = excluded.task_id,
			last_seen = excluded.last_seen`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	now := time.Now().Format(time.RFC3339)
	for _, a := range assets {
		fp, err := json.Marshal(a.Fingerprint)
		if err != nil {
			fp = []byte("[]")
		}
		if _, err := stmt.Exec(a.Host, a.Port, a.Scheme, a.Status, a.Title, a.Server,
			string(fp), a.TaskID, now, now); err != nil {
			return fmt.Errorf("写入资产 %s:%d 失败: %w", a.Host, a.Port, err)
		}
	}
	return tx.Commit()
}

func (s *Store) ListAssets(limit int) ([]model.Asset, error) {
	rows, err := s.db.Query(`SELECT id, host, port, scheme, status, title, server,
		fingerprint, task_id, first_seen, last_seen, grp, owner, importance, note, ai_score
		FROM assets ORDER BY last_seen DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	// 必须初始化为空切片而非 nil：nil slice 会被 JSON 序列化成 null，
	// 前端拿到 null 后调 .length / .filter 会抛错导致整页白屏。
	out := make([]model.Asset, 0)
	for rows.Next() {
		var a model.Asset
		var fp, fs, ls string
		// modernc/sqlite 返回 TEXT 为 string，手动解析为 time.Time
		if err := rows.Scan(&a.ID, &a.Host, &a.Port, &a.Scheme, &a.Status, &a.Title,
			&a.Server, &fp, &a.TaskID, &fs, &ls, &a.Group, &a.Owner, &a.Importance, &a.Note, &a.AIScore); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(fp), &a.Fingerprint)
		if a.Fingerprint == nil {
			a.Fingerprint = []string{} // nil 会序列化成 null，前端 v-for/?.length 都按空数组处理更稳
		}
		a.FirstSeen = parseTime(fs)
		a.LastSeen = parseTime(ls)
		out = append(out, a)
	}
	return out, rows.Err()
}

// UpdateAssetMeta 更新单条资产的人工标注字段。按 (host, port, scheme) 定位，
// 与 AssetKey 唯一键一致。只改这四个标注列，不触碰探测数据。
func (s *Store) UpdateAssetMeta(host string, port int, scheme string, m model.AssetMeta) error {
	_, err := s.db.Exec(`UPDATE assets SET grp=?, owner=?, importance=?, note=?
		WHERE host=? AND port=? AND scheme=?`, m.Group, m.Owner, m.Importance, m.Note, host, port, scheme)
	return err
}

// AssetKey 资产唯一键，与 assets 表的 UNIQUE(host, port, scheme) 对应。
func AssetKey(host string, port int, scheme string) string {
	return host + "|" + strconv.Itoa(port) + "|" + scheme
}

// PrepareSnapshot 把当前资产全量复制为快照，作为本轮扫描的对比基准。
// 由 App 层单任务锁保证不会与扫描并发执行。
func (s *Store) PrepareSnapshot() error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM asset_snapshot`); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO asset_snapshot
		(host, port, scheme, status, title, server, fingerprint, task_id)
		SELECT host, port, scheme, status, title, server, fingerprint, task_id FROM assets`); err != nil {
		return err
	}
	return tx.Commit()
}

type snapAsset struct {
	host, scheme, title, server, fingerprint, taskID string
	port, status                                     int
}

// ComputeChanges 对比上一轮快照与本轮发现，写入变更记录，并把快照刷新为扫描后状态。
// found 的 key 为 AssetKey；scanned 为本轮实际扫描过的主机集合——只有该范围内的
// 资产才可能被判为 removed，避免把未扫描的历史资产误报为下线。
func (s *Store) ComputeChanges(taskID string, found map[string]model.Asset, scanned map[string]bool) (int, error) {
	rows, err := s.db.Query(`SELECT host, port, scheme, status, title, server, fingerprint, task_id FROM asset_snapshot`)
	if err != nil {
		return 0, err
	}
	snaps := map[string]snapAsset{}
	for rows.Next() {
		var x snapAsset
		if err := rows.Scan(&x.host, &x.port, &x.scheme, &x.status, &x.title, &x.server, &x.fingerprint, &x.taskID); err != nil {
			rows.Close()
			return 0, err
		}
		snaps[AssetKey(x.host, x.port, x.scheme)] = x
	}
	rows.Close()

	now := time.Now()
	stamp := now.Format(time.RFC3339)
	var changes []model.AssetChange

	// 新发现 / 内容变化
	for key, cur := range found {
		old, ok := snaps[key]
		if !ok {
			changes = append(changes, model.AssetChange{
				TaskID: taskID, ChangeType: "added", Host: cur.Host, Port: cur.Port,
				Scheme: cur.Scheme, Detail: "新发现资产", DetectedAt: now,
			})
			continue
		}
		if d := diffDetail(old.status, old.title, old.server, old.fingerprint, cur); d != "" {
			changes = append(changes, model.AssetChange{
				TaskID: taskID, ChangeType: "changed", Host: cur.Host, Port: cur.Port,
				Scheme: cur.Scheme, Detail: d, DetectedAt: now,
			})
		}
	}
	// 扫描范围内消失的资产
	for key, old := range snaps {
		if !scanned[old.host] {
			continue
		}
		if _, ok := found[key]; ok {
			continue
		}
		changes = append(changes, model.AssetChange{
			TaskID: taskID, ChangeType: "removed", Host: old.host, Port: old.port,
			Scheme: old.scheme, Detail: "资产在扫描范围内消失", DetectedAt: now,
		})
	}

	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	chStmt, err := tx.Prepare(`INSERT INTO asset_changes
		(task_id, change_type, host, port, scheme, detail, detected_at) VALUES (?,?,?,?,?,?,?)`)
	if err != nil {
		return 0, err
	}
	defer chStmt.Close()
	for _, c := range changes {
		if _, err := chStmt.Exec(c.TaskID, c.ChangeType, c.Host, c.Port, c.Scheme, c.Detail, stamp); err != nil {
			return 0, err
		}
	}

	// 刷新快照：保留不在本轮扫描范围内的历史资产 + 本轮发现的资产。
	// 这样消失的资产不会在下一轮被重复报 removed。
	if _, err := tx.Exec(`DELETE FROM asset_snapshot`); err != nil {
		return 0, err
	}
	snapStmt, err := tx.Prepare(`INSERT INTO asset_snapshot
		(host, port, scheme, status, title, server, fingerprint, task_id) VALUES (?,?,?,?,?,?,?,?)`)
	if err != nil {
		return 0, err
	}
	defer snapStmt.Close()
	for _, old := range snaps {
		if scanned[old.host] {
			continue // 在扫描范围内但没被发现 = 已消失，从快照剔除
		}
		if _, err := snapStmt.Exec(old.host, old.port, old.scheme, old.status, old.title,
			old.server, old.fingerprint, old.taskID); err != nil {
			return 0, err
		}
	}
	for _, cur := range found {
		fp, _ := json.Marshal(cur.Fingerprint)
		task := cur.TaskID
		if _, err := snapStmt.Exec(cur.Host, cur.Port, cur.Scheme, cur.Status, cur.Title,
			cur.Server, string(fp), task); err != nil {
			return 0, err
		}
	}
	return len(changes), tx.Commit()
}

// diffDetail 生成人类可读的字段变化详情，无变化返回空串。
func diffDetail(oldStatus int, oldTitle, oldServer, oldFP string, cur model.Asset) string {
	var parts []string
	if oldStatus != cur.Status {
		parts = append(parts, fmt.Sprintf("状态码 %d → %d", oldStatus, cur.Status))
	}
	if oldTitle != cur.Title {
		parts = append(parts, fmt.Sprintf("标题「%s」→「%s」", trunc(oldTitle, 40), trunc(cur.Title, 40)))
	}
	if oldServer != cur.Server {
		parts = append(parts, fmt.Sprintf("服务「%s」→「%s」", trunc(oldServer, 40), trunc(cur.Server, 40)))
	}
	fp, _ := json.Marshal(cur.Fingerprint)
	if oldFP != string(fp) {
		parts = append(parts, fmt.Sprintf("指纹 %s → %s", trunc(oldFP, 60), trunc(string(fp), 60)))
	}
	return strings.Join(parts, "；")
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// ListChanges 按时间倒序返回变更记录。
func (s *Store) ListChanges(limit int) ([]model.AssetChange, error) {
	if limit <= 0 || limit > 2000 {
		limit = 200
	}
	rows, err := s.db.Query(`SELECT id, task_id, change_type, host, port, scheme, detail, detected_at
		FROM asset_changes ORDER BY detected_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// 空切片而非 nil，避免序列化成 null 让前端崩溃
	out := make([]model.AssetChange, 0)
	for rows.Next() {
		var c model.AssetChange
		var at string
		if err := rows.Scan(&c.ID, &c.TaskID, &c.ChangeType, &c.Host, &c.Port, &c.Scheme, &c.Detail, &at); err != nil {
			return nil, err
		}
		c.DetectedAt = parseTime(at)
		out = append(out, c)
	}
	return out, rows.Err()
}

// ListTasks 按开始时间倒序返回任务审计列表。
func (s *Store) ListTasks(limit int) ([]model.TaskMeta, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := s.db.Query(`SELECT task_id, mode, full_range, port_count, hosts_alive, ports_open,
		assets_found, started_at, finished_at FROM tasks ORDER BY started_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	// 空切片而非 nil，避免序列化成 null 让前端崩溃
	out := make([]model.TaskMeta, 0)
	for rows.Next() {
		var t model.TaskMeta
		var fullRange, portsOpen int
		var started, finished string
		if err := rows.Scan(&t.TaskID, &t.Mode, &fullRange, &t.PortCount, &t.HostsAlive,
			&portsOpen, &t.AssetsFound, &started, &finished); err != nil {
			return nil, err
		}
		t.FullRange = fullRange != 0
		t.PortsOpen = portsOpen
		t.StartedAt = parseTime(started)
		t.FinishedAt = parseTime(finished)
		out = append(out, t)
	}
	return out, rows.Err()
}

func parseTime(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// SaveTask 保存/更新任务审计记录（任务结束时调一次）
func (s *Store) SaveTask(t model.TaskMeta) error {
	fin := ""
	if !t.FinishedAt.IsZero() {
		fin = t.FinishedAt.Format(time.RFC3339)
	}
	_, err := s.db.Exec(`INSERT INTO tasks
		(task_id, mode, full_range, port_count, hosts_alive, ports_open, assets_found, started_at, finished_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(task_id) DO UPDATE SET
			mode = excluded.mode, full_range = excluded.full_range,
			port_count = excluded.port_count, hosts_alive = excluded.hosts_alive,
			ports_open = excluded.ports_open, assets_found = excluded.assets_found,
			finished_at = excluded.finished_at`,
		t.TaskID, t.Mode, boolToInt(t.FullRange), t.PortCount, t.HostsAlive,
		t.PortsOpen, t.AssetsFound, t.StartedAt.Format(time.RFC3339), fin)
	return err
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (s *Store) GetSettings() (model.Settings, error) {
	var out model.Settings
	row := s.db.QueryRow(`SELECT value FROM settings WHERE key = 'main'`)
	var raw string
	if err := row.Scan(&raw); err != nil {
		if err == sql.ErrNoRows {
			return defaultSettings(), nil // 默认值
		}
		return out, err
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return defaultSettings(), nil
	}
	// 兼容老库：新加的开关老设置里没有对应 key，按默认值补齐
	var present map[string]json.RawMessage
	if err := json.Unmarshal([]byte(raw), &present); err == nil {
		if _, ok := present["defaultMode"]; !ok {
			out.DefaultMode = "fast"
		}
		if _, ok := present["defaultConcurrency"]; !ok {
			out.DefaultConcurrency = 50
		}
		if _, ok := present["closeToTray"]; !ok {
			out.CloseToTray = true
		}
		if _, ok := present["notifyOnFinish"]; !ok {
			out.NotifyOnFinish = true
		}
		if _, ok := present["notifyOnChanges"]; !ok {
			out.NotifyOnChanges = true
		}
		if _, ok := present["scheduleEnabled"]; !ok {
			out.ScheduleEnabled = false
		}
		if _, ok := present["scheduleIntervalH"]; !ok {
			out.ScheduleIntervalH = 24
		}
		if _, ok := present["scheduleMode"]; !ok {
			out.ScheduleMode = "fast"
		}
		if _, ok := present["ai"]; !ok {
			out.AI = defaultAISettings()
		}
	}
	normalizeSettings(&out)
	return out, nil
}

func defaultAISettings() model.AISettings {
	return model.AISettings{
		EnableLLM:     true,
		Protocol:      "openai",
		Endpoint:      "http://127.0.0.1:11434/v1",
		Model:         "qwen2.5:7b",
		ContextWindow: 32768,
		MaxTokens:     2048,
		Temperature:   0.1,
		TimeoutS:      30,
	}
}

// defaultSettings 新装/老库缺字段时的默认值
func defaultSettings() model.Settings {
	return model.Settings{
		MaxRate: 200, Theme: "light",
		DefaultMode: "fast", DefaultConcurrency: 50,
		CloseToTray: true, NotifyOnFinish: true, NotifyOnChanges: true,
		ScheduleEnabled: false, ScheduleIntervalH: 24, ScheduleMode: "fast",
		AI:        defaultAISettings(),
		FastPorts: model.PortSelection{Disabled: []int{}, Extra: []model.PortInfo{}},
		DeepPorts: model.PortSelection{Disabled: []int{}, Extra: []model.PortInfo{}},
	}
}

// normalizeSettings 归一化并夹紧非法/越界值，读取与写入共用
func normalizeSettings(s *model.Settings) {
	if s.MaxRate <= 0 || s.MaxRate > 200 {
		s.MaxRate = 200
	}
	if s.Theme != "dark" {
		s.Theme = "light"
	}
	if s.DefaultMode != "deep" {
		s.DefaultMode = "fast"
	}
	if s.DefaultConcurrency <= 0 {
		s.DefaultConcurrency = 50
	}
	if s.DefaultConcurrency > s.MaxRate {
		s.DefaultConcurrency = s.MaxRate
	}
	if s.ScheduleIntervalH < 1 || s.ScheduleIntervalH > 720 {
		s.ScheduleIntervalH = 24
	}
	if s.ScheduleMode != "deep" {
		s.ScheduleMode = "fast"
	}
	normalizeAISettings(&s.AI)
	normalizePortSelection(&s.FastPorts)
	normalizePortSelection(&s.DeepPorts)
}

func normalizeAISettings(a *model.AISettings) {
	// AI 是本产品的核心能力，默认固定启用；保留字段兼容历史配置
	a.EnableLLM = true
	switch strings.ToLower(strings.TrimSpace(a.Protocol)) {
	case "ollama":
		a.Protocol = "ollama"
	case "anthropic":
		a.Protocol = "anthropic"
	default:
		a.Protocol = "openai"
	}
	a.Endpoint = strings.TrimRight(strings.TrimSpace(a.Endpoint), "/")
	if a.Endpoint == "" {
		if a.Protocol == "ollama" {
			a.Endpoint = "http://127.0.0.1:11434"
		} else {
			a.Endpoint = "http://127.0.0.1:11434/v1"
		}
	}
	// 按协议归一化路径前缀：OpenAI/Anthropic 走 /v1，Ollama 原生走 /api
	if a.Protocol == "ollama" {
		a.Endpoint = strings.TrimSuffix(a.Endpoint, "/v1")
	} else if !strings.HasSuffix(a.Endpoint, "/v1") {
		a.Endpoint += "/v1"
	}
	if strings.TrimSpace(a.Model) == "" {
		a.Model = "qwen2.5:7b"
	}
	a.Model = strings.TrimSpace(a.Model)
	a.APIKey = strings.TrimSpace(a.APIKey)
	if a.ContextWindow < 1024 || a.ContextWindow > 1048576 {
		a.ContextWindow = 32768
	}
	if a.MaxTokens < 128 || a.MaxTokens > 32768 {
		a.MaxTokens = 2048
	}
	if a.MaxTokens >= a.ContextWindow {
		a.MaxTokens = a.ContextWindow / 2
	}
	if a.Temperature < 0 || a.Temperature > 1 {
		a.Temperature = 0.1
	}
	if a.TimeoutS < 3 || a.TimeoutS > 120 {
		a.TimeoutS = 30
	}
}

// normalizePortSelection 过滤非法端口（1-65535）、去重、保证非 nil（JSON 序列化为 []）。
func normalizePortSelection(p *model.PortSelection) {
	p.Disabled = normalizePortList(p.Disabled)
	p.Extra = normalizePortInfoList(p.Extra)
}

// normalizePortInfoList 归一化自定义端口清单：过滤非法端口、按端口去重、修剪服务名空白。
func normalizePortInfoList(in []model.PortInfo) []model.PortInfo {
	out := make([]model.PortInfo, 0, len(in))
	seen := map[int]bool{}
	for _, e := range in {
		if e.Port < 1 || e.Port > 65535 || seen[e.Port] {
			continue
		}
		seen[e.Port] = true
		out = append(out, model.PortInfo{Port: e.Port, Name: strings.TrimSpace(e.Name)})
	}
	return out
}

func normalizePortList(in []int) []int {
	out := make([]int, 0, len(in))
	seen := map[int]bool{}
	for _, v := range in {
		if v < 1 || v > 65535 || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	return out
}

func (s *Store) SaveSettings(v model.Settings) error {
	normalizeSettings(&v)
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(`INSERT INTO settings(key, value) VALUES ('main', ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value`, string(raw))
	return err
}

// BackupTo 用 VACUUM INTO 生成一致的数据库副本（包含 WAL 中尚未 checkpoint 的数据）。
func (s *Store) BackupTo(dst string) error {
	if dir := filepath.Dir(dst); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("创建备份目录失败: %w", err)
		}
	}
	if fi, err := os.Stat(dst); err == nil {
		if fi.IsDir() {
			return fmt.Errorf("备份路径 %s 是文件夹", dst)
		}
		if err := os.Remove(dst); err != nil {
			return fmt.Errorf("覆盖已有备份失败: %w", err)
		}
	}
	// VACUUM INTO 的目标路径不能用参数占位符，需转义单引号后拼接
	escaped := strings.ReplaceAll(dst, "'", "''")
	if _, err := s.db.Exec(`VACUUM INTO '` + escaped + `'`); err != nil {
		return fmt.Errorf("备份数据库失败: %w", err)
	}
	return nil
}

// Cleanup 按选项清理历史数据，返回各项删除条数。
// 先执行「清理已下线资产」再按时间删变更记录，否则会丢失判定下线所需的最后一条变更。
func (s *Store) Cleanup(opts model.CleanupOptions) (model.CleanupResult, error) {
	var res model.CleanupResult
	tx, err := s.db.Begin()
	if err != nil {
		return res, err
	}
	defer func() { _ = tx.Rollback() }()

	if opts.RemoveOffline {
		r, err := tx.Exec(`DELETE FROM assets WHERE EXISTS (
			SELECT 1 FROM asset_changes c
			WHERE c.host = assets.host AND c.port = assets.port AND c.scheme = assets.scheme
			  AND c.change_type = 'removed'
			  AND c.id = (SELECT MAX(c2.id) FROM asset_changes c2
			              WHERE c2.host = c.host AND c2.port = c.port AND c2.scheme = c.scheme)
		)`)
		if err != nil {
			return res, fmt.Errorf("清理已下线资产失败: %w", err)
		}
		if n, _ := r.RowsAffected(); n > 0 {
			res.OfflineAssets = int(n)
		}
	}

	if opts.OlderThanDays > 0 {
		cutoff := time.Now().AddDate(0, 0, -opts.OlderThanDays).Format(time.RFC3339)
		r, err := tx.Exec(`DELETE FROM tasks WHERE started_at < ?`, cutoff)
		if err != nil {
			return res, fmt.Errorf("清理任务历史失败: %w", err)
		}
		if n, _ := r.RowsAffected(); n > 0 {
			res.Tasks = int(n)
		}
		// 每个资产保留最新一条变更记录：它标记该资产当前状态（例如最后一条是 removed
		// 表示已下线），删掉会导致后续无法判断哪些资产已下线，因此过期行只清非最新记录。
		r, err = tx.Exec(`DELETE FROM asset_changes WHERE detected_at < ?
			AND id NOT IN (SELECT MAX(id) FROM asset_changes GROUP BY host, port, scheme)`, cutoff)
		if err != nil {
			return res, fmt.Errorf("清理变更记录失败: %w", err)
		}
		if n, _ := r.RowsAffected(); n > 0 {
			res.Changes = int(n)
		}
	}
	return res, tx.Commit()
}

func (s *Store) Close() error { return s.db.Close() }
