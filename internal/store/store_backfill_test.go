package store

import (
	"fmt"
	"path/filepath"
	"testing"

	"muster/internal/model"
)

func TestBackfillTCPServer(t *testing.T) {
	p := filepath.Join(t.TempDir(), "backfill.db")

	// 用原生 SQL 造一批历史数据（模拟老版本：server 全空），绕过 UpsertAssets。
	s, err := Open(p)
	if err != nil {
		t.Fatal(err)
	}
	seed := []struct {
		host   string
		port   int
		scheme string
		server string
	}{
		{"10.0.0.1", 22, "tcp", ""},
		{"10.0.0.1", 3306, "tcp", ""},
		{"10.0.0.1", 12345, "tcp", ""},           // 未收录端口，回填后应为空
		{"10.0.0.4", 5666, "tcp", "端口 5666"},     // 旧版回退文案，映射扩容后纠正为真实服务名
		{"10.0.0.4", 50447, "tcp", "端口 50447"},   // 旧版回退文案，仍无法识别则清空
		{"10.0.0.5", 9999, "tcp", "应用服务"},        // 旧占位标签，通用端口应清空
		{"10.0.0.5", 9000, "tcp", "应用服务"},        // 旧占位标签，通用端口应清空
		{"10.0.0.2", 80, "http", ""},             // http 空 server 不应被回填
		{"10.0.0.3", 443, "https", "nginx/1.24"}, // 已有 server 不动
	}
	for _, a := range seed {
		if _, err := s.db.Exec(`INSERT INTO assets(host,port,scheme,status,title,server,fingerprint,task_id,first_seen,last_seen)
			VALUES(?,?,?,0,'',?,'[]','t-old','2026-01-01 00:00:00','2026-01-01 00:00:00')`,
			a.host, a.port, a.scheme, a.server); err != nil {
			t.Fatal(err)
		}
	}
	_ = s.Close()

	// 重新打开：触发回填
	s, err = Open(p)
	if err != nil {
		t.Fatal(err)
	}
	assets, err := s.ListAssets(100)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, a := range assets {
		got[fmt.Sprintf("%s:%d", a.Host, a.Port)] = a.Server
	}
	check := func(host string, port int, want string) {
		key := fmt.Sprintf("%s:%d", host, port)
		if got[key] != want {
			t.Errorf("%s server = %q, want %q", key, got[key], want)
		}
	}
	check("10.0.0.1", 22, "SSH 远程登录")
	check("10.0.0.1", 3306, "MySQL 数据库")
	check("10.0.0.1", 12345, "")         // 未收录端口保持空，交前端显示「—」
	check("10.0.0.4", 5666, "NRPE 监控代理") // 旧「端口 N」纠正为真实服务名
	check("10.0.0.4", 50447, "")         // 旧「端口 N」仍无法识别，清空
	check("10.0.0.5", 9999, "")          // 旧「应用服务」占位标签清空
	check("10.0.0.5", 9000, "")          // 旧「应用服务」占位标签清空
	check("10.0.0.2", 80, "")            // http 不回填
	check("10.0.0.3", 443, "nginx/1.24") // 已有值不动
	_ = s.Close()

	// 再次打开：幂等，不重复回填；http 的空 server 仍保持为空
	s, err = Open(p)
	if err != nil {
		t.Fatal(err)
	}
	assets2, err := s.ListAssets(100)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range assets2 {
		if a.Host == "10.0.0.2" && a.Port == 80 && a.Server != "" {
			t.Errorf("http 空 server 不应被回填，实际 %q", a.Server)
		}
		if a.Host == "10.0.0.1" && a.Port == 22 && a.Server != "SSH 远程登录" {
			t.Errorf("重复打开破坏了已回填的值: %q", a.Server)
		}
	}
	_ = s.Close()

	// 恢复备份场景：中途新增的空 tcp 资产，下次打开仍会被补齐
	s, err = Open(p)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.db.Exec(`INSERT INTO assets(host,port,scheme,status,title,server,fingerprint,task_id,first_seen,last_seen)
		VALUES('10.0.0.9',6379,'tcp',0,'','','[]','t-new','2026-02-01 00:00:00','2026-02-01 00:00:00')`)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	s, err = Open(p)
	if err != nil {
		t.Fatal(err)
	}
	assets3, err := s.ListAssets(100)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range assets3 {
		if a.Host == "10.0.0.9" && a.Port == 6379 && a.Server != "Redis 缓存服务" {
			t.Errorf("新增的空 tcp 资产未被回填，实际 %q", a.Server)
		}
	}
	_ = s.Close()
}

func TestServiceNameCNSharedWithModel(t *testing.T) {
	// 确保 engine 侧与 store 回填用的是同一份映射（单一真相源）
	if got := model.ServiceNameCN(6379); got != "Redis 缓存服务" {
		t.Errorf("model.ServiceNameCN(6379) = %q", got)
	}
}
