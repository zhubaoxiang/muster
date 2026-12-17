package model

import (
	"reflect"
	"testing"
)

func TestResolvePorts(t *testing.T) {
	base := []int{22, 80, 443, 8080}
	cases := []struct {
		name string
		sel  PortSelection
		want []int
	}{
		{"空配置用内置", PortSelection{}, []int{22, 80, 443, 8080}},
		{"禁用内置端口", PortSelection{Disabled: []int{80, 8080}}, []int{22, 443}},
		{"添加自定义端口", PortSelection{Extra: []PortInfo{{Port: 3306, Name: "MySQL 数据库"}, {Port: 9000}}}, []int{22, 80, 443, 3306, 8080, 9000}},
		{"禁用+添加混合", PortSelection{Disabled: []int{443}, Extra: []PortInfo{{Port: 6379}}}, []int{22, 80, 6379, 8080}},
		{"Extra 与内置重复去重", PortSelection{Extra: []PortInfo{{Port: 80}, {Port: 80}, {Port: 3306}}}, []int{22, 80, 443, 3306, 8080}},
		{"Extra 命中 Disabled 被排除", PortSelection{Disabled: []int{3306}, Extra: []PortInfo{{Port: 3306}}}, []int{22, 80, 443, 8080}},
		{"非法端口过滤", PortSelection{Extra: []PortInfo{{Port: 0}, {Port: -1}, {Port: 65536}, {Port: 9999}}}, []int{22, 80, 443, 8080, 9999}},
		{"全部禁用返回空", PortSelection{Disabled: []int{22, 80, 443, 8080}}, []int{}},
	}
	for _, c := range cases {
		got := ResolvePorts(base, c.sel)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: ResolvePorts = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestCustomPortName(t *testing.T) {
	sel := PortSelection{Extra: []PortInfo{{Port: 8081, Name: "业务网关"}, {Port: 9200}}}
	if got := sel.CustomPortName(8081); got != "业务网关" {
		t.Errorf("CustomPortName(8081) = %q, want 业务网关", got)
	}
	if got := sel.CustomPortName(9200); got != "" {
		t.Errorf("CustomPortName(9200) = %q, want 空串", got)
	}
	if got := sel.CustomPortName(80); got != "" {
		t.Errorf("CustomPortName(80) = %q, want 空串", got)
	}
}

func TestResolvePortsReturnsNonNil(t *testing.T) {
	got := ResolvePorts(nil, PortSelection{})
	if got == nil {
		t.Error("ResolvePorts 应返回非 nil 切片")
	}
}

// TestGenericPortsShowEmpty 通用/多用途端口不应被硬套「应用服务」标签，
// 探不出具体服务就返回空串，交前端显示「—」。
func TestGenericPortsShowEmpty(t *testing.T) {
	for _, p := range []int{5000, 6666, 9000, 9001, 9002, 9090, 9595, 9999, 10000} {
		if got := ServiceNameCN(p); got != "" {
			t.Errorf("ServiceNameCN(%d) = %q, want 空串（通用端口不应冒充服务名）", p, got)
		}
	}
	// 已知真实服务仍要能识别，避免误删映射
	if got := ServiceNameCN(7001); got != "WebLogic 应用服务" {
		t.Errorf("ServiceNameCN(7001) = %q, want WebLogic 应用服务", got)
	}
}
