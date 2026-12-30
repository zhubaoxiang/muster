package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"muster/internal/model"
)

func TestParseFingerprintReply(t *testing.T) {
	reply := "```json\n" + `[{"index":0,"tags":["Grafana","  "],"confidence":0.92,"reason":"title 命中","signal":"Grafana"},
{"index":1,"tags":["猜的"],"confidence":0.3,"reason":"低置信"}]` + "\n```"
	inputs := []ProbeInput{
		{URL: "http://1.1.1.1:3000", Title: "Grafana"},
		{URL: "http://1.1.1.1:8080", Title: "未知"},
	}
	res := parseFingerprintReply(reply, inputs)
	if len(res) != 2 {
		t.Fatalf("len = %d, want 2", len(res))
	}
	if len(res[0].Tags) != 1 || res[0].Tags[0] != "Grafana" {
		t.Fatalf("tags[0] = %v, want [Grafana]", res[0].Tags)
	}
	if res[0].Signal != "Grafana" || res[0].URL != inputs[0].URL {
		t.Fatalf("unexpected result[0]: %+v", res[0])
	}
	if len(res[1].Tags) != 0 {
		t.Fatalf("低置信应被丢弃, got %v", res[1].Tags)
	}
}

func TestLLMAnalyzeBatchHTTP(t *testing.T) {
	var gotAuth string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" {
			t.Errorf("path = %s", r.URL.Path)
		}
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"[{\"index\":0,\"tags\":[\"Harbor\"],\"confidence\":0.95,\"reason\":\"body 含 harbor\",\"signal\":\"harbor\"}]"}}]}`))
	}))
	defer srv.Close()

	c := NewLLMClient(model.AISettings{
		EnableLLM: true, Endpoint: srv.URL + "/v1", Model: "qwen2.5:7b", APIKey: "sk-test", TimeoutS: 5,
	})
	res, err := c.AnalyzeBatch(context.Background(), []ProbeInput{{URL: "http://127.0.0.1:8080", BodySniff: "harbor"}})
	if err != nil {
		t.Fatalf("AnalyzeBatch: %v", err)
	}
	if len(res) != 1 || len(res[0].Tags) != 1 || res[0].Tags[0] != "Harbor" {
		t.Fatalf("res = %+v", res)
	}
	if gotAuth != "Bearer sk-test" {
		t.Fatalf("auth = %q", gotAuth)
	}
	msgs, ok := gotBody["messages"].([]any)
	if !ok || len(msgs) != 2 {
		t.Fatalf("messages = %v", gotBody["messages"])
	}
	if !strings.Contains(msgs[1].(map[string]any)["content"].(string), "harbor") {
		t.Fatalf("user prompt 未包含 body 特征")
	}
}

type memRuleStore struct {
	rules []model.LearnedRule
}

func (m *memRuleStore) ListLearnedRules() ([]model.LearnedRule, error) { return m.rules, nil }
func (m *memRuleStore) UpsertLearnedRules(in []model.LearnedRule) error {
	m.rules = append(m.rules, in...)
	return nil
}

func TestTieredAnalyzerLearnedRuleReuse(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"[{\"index\":0,\"tags\":[\"CustomApp\"],\"confidence\":0.9,\"signal\":\"x-custom-app\"}]"}}]}`))
	}))
	defer srv.Close()

	rs := &memRuleStore{}
	a := NewTieredAnalyzerWithConfig(model.AISettings{
		EnableLLM: true, Endpoint: srv.URL + "/v1", Model: "qwen2.5:7b", TimeoutS: 5,
	}, rs)
	in := ProbeInput{URL: "http://127.0.0.1:9000", Headers: map[string]string{"x-custom-app": "1"}}
	if tags := a.Analyze(in); len(tags) != 0 || a.PendingCount() != 1 {
		t.Fatalf("首次应入 LLM 队列: tags=%v pending=%d", tags, a.PendingCount())
	}
	res, err := a.Flush(context.Background())
	if err != nil || len(res) != 1 {
		t.Fatalf("Flush: %v, %+v", err, res)
	}
	if len(rs.rules) != 1 || rs.rules[0].Label != "CustomApp" {
		t.Fatalf("未沉淀规则: %+v", rs.rules)
	}
	if tags := a.Analyze(in); len(tags) != 1 || tags[0] != "CustomApp" {
		t.Fatalf("沉淀规则未命中: %v", tags)
	}
	if a.PendingCount() != 0 {
		t.Fatalf("命中沉淀规则不应再入队")
	}
}
