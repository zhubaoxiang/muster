package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"muster/internal/model"
)

func TestBaselineScoreAndLevel(t *testing.T) {
	a := model.Asset{Host: "10.0.0.1", Port: 6379, Scheme: "tcp", Server: "Redis"}
	findings := []model.RiskFinding{{Level: "high", Title: "Redis 缓存暴露"}}
	score := BaselineScore(findings, a)
	if score < 65 || score > 100 {
		t.Fatalf("高危基线分异常: %d", score)
	}
	if LevelFromScore(score) != "high" && LevelFromScore(score) != "critical" {
		t.Fatalf("等级异常: %s", LevelFromScore(score))
	}
	if LevelFromScore(85) != "critical" || LevelFromScore(50) != "medium" || LevelFromScore(5) != "none" {
		t.Fatal("LevelFromScore 边界异常")
	}
	base := BuildBaselineResults([]ScoreInput{{Asset: a, Findings: findings}}, "")
	if len(base) != 1 || base[0].Model != "rule" || base[0].Score != score || base[0].Evidence == "" {
		t.Fatalf("基线结果异常: %+v", base)
	}
}

func TestScoreBatchHTTPAndFallback(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		reply := `[{"index":0,"score":92,"reason":"Redis 默认无认证且对外可达","advice":"限制来源并开启鉴权"},{"index":1,"score":18}]`
		body, _ := json.Marshal(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"content": reply}}},
		})
		_, _ = w.Write(body)
	}))
	defer srv.Close()

	c := NewLLMClient(model.AISettings{
		Protocol: "openai", Endpoint: srv.URL, Model: "qwen2.5:7b", TimeoutS: 5,
	})
	inputs := []ScoreInput{
		{Asset: model.Asset{Host: "10.0.0.1", Port: 6379, Scheme: "tcp", Server: "Redis"},
			Findings: []model.RiskFinding{{Level: "high", Title: "Redis 缓存暴露"}}},
		{Asset: model.Asset{Host: "10.0.0.2", Port: 80, Scheme: "http", Title: "静态站点"}},
	}
	res, err := ScoreBatch(context.Background(), c, inputs)
	if err != nil || len(res) != 2 {
		t.Fatalf("ScoreBatch = %v, %v", res, err)
	}
	if res[0].Score != 92 || res[0].Level != "critical" || res[0].Reason == "" || res[0].Model != "qwen2.5:7b" {
		t.Fatalf("res[0] = %+v", res[0])
	}
	// 第二条缺 reason，应保留基线结果与规则来源
	if res[1].Reason == "" || res[1].Model != "qwen2.5:7b" || res[1].Score < 0 {
		t.Fatalf("res[1] = %+v", res[1])
	}
	if gotBody["max_tokens"] == nil {
		t.Fatalf("请求缺少 max_tokens: %v", gotBody)
	}

	// 服务异常时返回错误，由调用方降级为规则基线
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bad.Close()
	c2 := NewLLMClient(model.AISettings{Endpoint: bad.URL, Model: "m", TimeoutS: 3})
	if _, err := ScoreBatch(context.Background(), c2, inputs); err == nil {
		t.Fatal("服务异常应返回错误")
	}
}
