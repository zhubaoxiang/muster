package store

import (
	"testing"
	"time"

	"muster/internal/model"
)

func TestRiskScoresPersistenceAndSort(t *testing.T) {
	s := newTestStore(t)
	now := time.Now()
	assets := []model.Asset{
		{Host: "10.0.0.1", Port: 80, Scheme: "http", Title: "web"},
		{Host: "10.0.0.2", Port: 6379, Scheme: "tcp", Title: "redis"},
		{Host: "10.0.0.3", Port: 8080, Scheme: "http", Title: "admin"},
	}
	for i := range assets {
		assets[i].FirstSeen, assets[i].LastSeen = now, now
	}
	if err := s.UpsertAssets(assets); err != nil {
		t.Fatal(err)
	}

	scores := []model.AssetRiskScore{
		{Host: "10.0.0.1", Port: 80, Scheme: "http", Score: 12, Level: "low", Reason: "普通站点", Model: "qwen2.5:7b"},
		{Host: "10.0.0.2", Port: 6379, Scheme: "tcp", Score: 92, Level: "critical", Reason: "Redis 无认证暴露", Model: "qwen2.5:7b"},
		{Host: "10.0.0.3", Port: 8080, Scheme: "http", Score: 55, Level: "medium", Reason: "管理后台", Model: "rule"},
	}
	if err := s.UpsertRiskScores(scores); err != nil {
		t.Fatal(err)
	}

	list, err := s.GetRiskScores(10)
	if err != nil || len(list) != 3 {
		t.Fatalf("GetRiskScores = %+v, %v", list, err)
	}
	if list[0].Score != 92 || list[0].Reason != "Redis 无认证暴露" || list[2].Score != 12 {
		t.Fatalf("评分排序异常: %+v", list)
	}
	one, ok, err := s.GetRiskScore("10.0.0.2", 6379, "tcp")
	if err != nil || !ok || one.Level != "critical" {
		t.Fatalf("GetRiskScore = %+v, %v, %v", one, ok, err)
	}

	page, err := s.QueryAssets(model.AssetQuery{Sort: "risk", Page: 1, PageSize: 10})
	if err != nil || len(page.Items) != 3 {
		t.Fatalf("QueryAssets(risk) = %+v, %v", page, err)
	}
	if page.Items[0].Port != 6379 || page.Items[0].AIScore != 92 || page.Items[2].Port != 80 {
		t.Fatalf("按评分排序异常: %+v", page.Items)
	}

	// 重扫不应覆盖已保存的 AI 评分
	upd := assets[0]
	upd.Title = "web-v2"
	upd.LastSeen = now.Add(time.Minute)
	if err := s.UpsertAssets([]model.Asset{upd}); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.GetAssetByKey("10.0.0.1", 80, "http")
	if err != nil || !ok || got.Title != "web-v2" || got.AIScore != 12 {
		t.Fatalf("重扫不应覆盖 ai_score: %+v, %v, %v", got, ok, err)
	}
}
