package store

import (
	"database/sql"
	"encoding/json"
	"time"

	"muster/internal/model"
)

// ListLearnedRules 读取 LLM 沉淀的规则库，供分析器启动时加载。
func (s *Store) ListLearnedRules() ([]model.LearnedRule, error) {
	rows, err := s.db.Query(`SELECT id, signal, label, confidence, hits, source, created_at
		FROM ai_rules ORDER BY hits DESC, id DESC LIMIT 2000`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.LearnedRule, 0)
	for rows.Next() {
		var r model.LearnedRule
		if err := rows.Scan(&r.ID, &r.Signal, &r.Label, &r.Confidence, &r.Hits, &r.Source, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// UpsertLearnedRules 沉淀新规则：同特征+同标签已存在则累加命中次数并保留更高置信度。
func (s *Store) UpsertLearnedRules(rules []model.LearnedRule) error {
	if len(rules) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	stmt, err := tx.Prepare(`INSERT INTO ai_rules (signal, label, confidence, hits, source, created_at)
		VALUES (?, ?, ?, 1, ?, ?)
		ON CONFLICT(signal, label) DO UPDATE SET
			hits = hits + 1,
			confidence = MAX(confidence, excluded.confidence)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	now := time.Now().Format(time.RFC3339)
	for _, r := range rules {
		if r.Signal == "" || r.Label == "" {
			continue
		}
		if r.Confidence <= 0 {
			r.Confidence = 0.8
		}
		if r.Source == "" {
			r.Source = "llm"
		}
		if _, err := stmt.Exec(r.Signal, r.Label, r.Confidence, r.Source, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteLearnedRule 删除一条沉淀规则（误判纠正用）。
func (s *Store) DeleteLearnedRule(id int64) error {
	_, err := s.db.Exec(`DELETE FROM ai_rules WHERE id = ?`, id)
	return err
}

// GetAssetByKey 按 (host, port, scheme) 查询单条资产，供 Agent 研判使用。
func (s *Store) GetAssetByKey(host string, port int, scheme string) (model.Asset, bool, error) {
	row := s.db.QueryRow(`SELECT id, host, port, scheme, status, title, server, fingerprint,
		task_id, first_seen, last_seen, grp, owner, importance, note, ai_score
		FROM assets WHERE host = ? AND port = ? AND scheme = ?`, host, port, scheme)
	var a model.Asset
	var fp, fs, ls string
	if err := row.Scan(&a.ID, &a.Host, &a.Port, &a.Scheme, &a.Status, &a.Title, &a.Server,
		&fp, &a.TaskID, &fs, &ls, &a.Group, &a.Owner, &a.Importance, &a.Note, &a.AIScore); err != nil {
		if err == sql.ErrNoRows {
			return model.Asset{}, false, nil
		}
		return model.Asset{}, false, err
	}
	a.FirstSeen, a.LastSeen = parseTime(fs), parseTime(ls)
	a.Fingerprint = []string{}
	_ = json.Unmarshal([]byte(fp), &a.Fingerprint)
	if a.Fingerprint == nil {
		a.Fingerprint = []string{}
	}
	return a, true, nil
}

// RelatedAssets 返回同主机的其他资产（供 Agent 判断主机暴露面）。
func (s *Store) RelatedAssets(host string, excludePort int, limit int) ([]model.Asset, error) {
	if limit <= 0 {
		limit = 20
	}
	rows, err := s.db.Query(`SELECT id, host, port, scheme, status, title, server, fingerprint,
		task_id, first_seen, last_seen, grp, owner, importance, note, ai_score
		FROM assets WHERE host = ? AND port <> ? ORDER BY port ASC LIMIT ?`, host, excludePort, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.Asset, 0)
	for rows.Next() {
		var a model.Asset
		var fp, fs, ls string
		if err := rows.Scan(&a.ID, &a.Host, &a.Port, &a.Scheme, &a.Status, &a.Title, &a.Server,
			&fp, &a.TaskID, &fs, &ls, &a.Group, &a.Owner, &a.Importance, &a.Note, &a.AIScore); err != nil {
			return nil, err
		}
		a.FirstSeen, a.LastSeen = parseTime(fs), parseTime(ls)
		a.Fingerprint = []string{}
		_ = json.Unmarshal([]byte(fp), &a.Fingerprint)
		if a.Fingerprint == nil {
			a.Fingerprint = []string{}
		}
		out = append(out, a)
	}
	return out, rows.Err()
}
