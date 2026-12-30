package store

import (
	"database/sql"
	"time"

	"muster/internal/model"
)

// UpsertRiskScores 批量写入 AI 风险评分明细，并把分数冗余到 assets.ai_score 供排序/展示。
func (s *Store) UpsertRiskScores(in []model.AssetRiskScore) error {
	if len(in) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	stmt, err := tx.Prepare(`INSERT INTO asset_risk_scores
		(host, port, scheme, score, level, reason, advice, evidence, rule_level, model, scored_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(host, port, scheme) DO UPDATE SET
			score = excluded.score,
			level = excluded.level,
			reason = excluded.reason,
			advice = excluded.advice,
			evidence = excluded.evidence,
			rule_level = excluded.rule_level,
			model = excluded.model,
			scored_at = excluded.scored_at`)
	if err != nil {
		return err
	}
	defer stmt.Close()

	upd, err := tx.Prepare(`UPDATE assets SET ai_score = ? WHERE host = ? AND port = ? AND scheme = ?`)
	if err != nil {
		return err
	}
	defer upd.Close()

	now := time.Now().Format(time.RFC3339)
	for _, r := range in {
		if r.Score < 0 {
			r.Score = 0
		}
		if r.Score > 100 {
			r.Score = 100
		}
		if r.ScoredAt == "" {
			r.ScoredAt = now
		}
		if _, err := stmt.Exec(r.Host, r.Port, r.Scheme, r.Score, r.Level, r.Reason,
			r.Advice, r.Evidence, r.RuleLevel, r.Model, r.ScoredAt); err != nil {
			return err
		}
		if _, err := upd.Exec(r.Score, r.Host, r.Port, r.Scheme); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GetRiskScores 按分数从高到低返回 AI 风险评分，limit<=0 时默认 50，上限 500。
func (s *Store) GetRiskScores(limit int) ([]model.AssetRiskScore, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 500 {
		limit = 500
	}
	rows, err := s.db.Query(`SELECT host, port, scheme, score, level, reason, advice,
		evidence, rule_level, model, scored_at FROM asset_risk_scores
		ORDER BY score DESC, host ASC, port ASC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]model.AssetRiskScore, 0)
	for rows.Next() {
		var r model.AssetRiskScore
		if err := rows.Scan(&r.Host, &r.Port, &r.Scheme, &r.Score, &r.Level, &r.Reason,
			&r.Advice, &r.Evidence, &r.RuleLevel, &r.Model, &r.ScoredAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// GetRiskScore 查询单条资产的评分明细。
func (s *Store) GetRiskScore(host string, port int, scheme string) (model.AssetRiskScore, bool, error) {
	var r model.AssetRiskScore
	err := s.db.QueryRow(`SELECT host, port, scheme, score, level, reason, advice,
		evidence, rule_level, model, scored_at FROM asset_risk_scores
		WHERE host = ? AND port = ? AND scheme = ?`, host, port, scheme).Scan(
		&r.Host, &r.Port, &r.Scheme, &r.Score, &r.Level, &r.Reason,
		&r.Advice, &r.Evidence, &r.RuleLevel, &r.Model, &r.ScoredAt)
	if err == sql.ErrNoRows {
		return model.AssetRiskScore{}, false, nil
	}
	if err != nil {
		return model.AssetRiskScore{}, false, err
	}
	return r, true, nil
}
