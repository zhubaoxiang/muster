package main

import "testing"

func TestGetBuiltinPorts(t *testing.T) {
	a := NewApp()
	if a.store != nil {
		defer a.store.Close()
	}
	got := a.GetBuiltinPorts()
	if len(got.Fast) == 0 {
		t.Error("快速端口集不应为空")
	}
	if len(got.Deep) == 0 {
		t.Error("深度端口集不应为空")
	}
	// 每个端口都要有非空服务名（未收录的填「未知服务」）
	for _, p := range got.Fast {
		if p.Port < 1 || p.Name == "" {
			t.Errorf("快速端口项异常: %+v", p)
		}
	}
	// 抽查几个已知端口的服务名
	byPort := map[int]string{}
	for _, p := range got.Fast {
		byPort[p.Port] = p.Name
	}
	for _, p := range got.Deep {
		byPort[p.Port] = p.Name
	}
	for port, want := range map[int]string{22: "SSH 远程登录", 80: "HTTP 网页服务", 3306: "MySQL 数据库"} {
		if byPort[port] != want {
			t.Errorf("端口 %d 服务名 = %q, want %q", port, byPort[port], want)
		}
	}
}
