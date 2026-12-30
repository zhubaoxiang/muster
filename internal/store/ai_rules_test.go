package store

import (
	"testing"
	"time"

	"muster/internal/model"
)

func TestLearnedRulesCRUD(t *testing.T) {
	s := newTestStore(t)
	rules := []model.LearnedRule{
		{Signal: "x-custom-app", Label: "CustomApp", Confidence: 0.9, Source: "llm"},
		{Signal: "x-custom-app", Label: "CustomApp", Confidence: 0.95, Source: "llm"},
		{Signal: "internal-portal", Label: "内部门户", Confidence: 0.8, Source: "llm"},
	}
	if err := s.UpsertLearnedRules(rules); err != nil {
		t.Fatal(err)
	}
	list, err := s.ListLearnedRules()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("len = %d, want 2", len(list))
	}
	for _, r := range list {
		if r.Signal == "x-custom-app" {
			if r.Hits != 2 || r.Confidence < 0.95 {
				t.Fatalf("沉淀规则未累加次数/保留高置信: %+v", r)
			}
			if err := s.DeleteLearnedRule(r.ID); err != nil {
				t.Fatal(err)
			}
		}
	}
	list, _ = s.ListLearnedRules()
	if len(list) != 1 {
		t.Fatalf("删除后 len = %d, want 1", len(list))
	}
}

func TestAISettingsDefaultsAndNormalize(t *testing.T) {
	s := newTestStore(t)
	cfg, err := s.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	def := cfg.AI
	if !def.EnableLLM || def.Protocol != "openai" || def.Endpoint != "http://127.0.0.1:11434/v1" ||
		def.Model != "qwen2.5:7b" || def.ContextWindow != 32768 || def.MaxTokens != 2048 ||
		def.Temperature != 0.1 || def.TimeoutS != 30 {
		t.Fatalf("AI 默认值异常: %+v", def)
	}

	// 老库里关闭 AI 的设置读取时也应强制启用，并按协议补齐新字段
	cfg.AI.EnableLLM = false
	cfg.AI.Endpoint = "http://localhost:11434"
	cfg.AI.TimeoutS = 999
	cfg.AI.ContextWindow = 10
	cfg.AI.MaxTokens = 99999
	if err := s.SaveSettings(cfg); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetSettings()
	if err != nil {
		t.Fatal(err)
	}
	if !got.AI.EnableLLM || got.AI.Endpoint != "http://localhost:11434/v1" || got.AI.TimeoutS != 30 ||
		got.AI.ContextWindow != 32768 || got.AI.MaxTokens != 2048 {
		t.Fatalf("AI 设置归一化异常: %+v", got.AI)
	}

	// Ollama 原生协议不应补 /v1
	got.AI.Protocol = "ollama"
	got.AI.Endpoint = "http://127.0.0.1:11434/v1"
	got.AI.ContextWindow = 8192
	got.AI.MaxTokens = 1024
	got.AI.Temperature = 0
	if err := s.SaveSettings(got); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetSettings()
	if got.AI.Protocol != "ollama" || got.AI.Endpoint != "http://127.0.0.1:11434" ||
		got.AI.ContextWindow != 8192 || got.AI.MaxTokens != 1024 || got.AI.Temperature != 0 {
		t.Fatalf("Ollama 协议归一化异常: %+v", got.AI)
	}
}

func TestGetAssetByKeyAndRelatedAssets(t *testing.T) {
	s := newTestStore(t)
	now := time.Now()
	assets := []model.Asset{
		{Host: "10.0.0.10", Port: 80, Scheme: "http", Title: "门户", Server: "nginx", Fingerprint: []string{"Nginx"}},
		{Host: "10.0.0.10", Port: 3306, Scheme: "tcp", Title: "MySQL", Server: "MySQL 数据库", Fingerprint: []string{"MySQL"}},
		{Host: "10.0.0.11", Port: 80, Scheme: "http", Title: "其他"},
	}
	for i := range assets {
		assets[i].TaskID = "t1"
		assets[i].FirstSeen = now
		assets[i].LastSeen = now
	}
	if err := s.UpsertAssets(assets); err != nil {
		t.Fatal(err)
	}
	a, ok, err := s.GetAssetByKey("10.0.0.10", 80, "http")
	if err != nil || !ok || a.Title != "门户" || len(a.Fingerprint) != 1 {
		t.Fatalf("GetAssetByKey = %+v, %v, %v", a, ok, err)
	}
	if _, ok, err := s.GetAssetByKey("10.0.0.99", 80, "http"); err != nil || ok {
		t.Fatalf("不存在的资产应返回 false: %v, %v", ok, err)
	}
	related, err := s.RelatedAssets("10.0.0.10", 80, 10)
	if err != nil || len(related) != 1 || related[0].Port != 3306 {
		t.Fatalf("RelatedAssets = %+v, %v", related, err)
	}
}
