package main

import (
	"muster/internal/engine"
	"muster/internal/model"
)

// GetBuiltinPorts 返回内置端口集的完整清单（端口 + 中文服务名），
// 供设置页以可视化清单展示，用户据此勾选启用/禁用或添加自定义端口。
func (a *App) GetBuiltinPorts() model.BuiltinPorts {
	return model.BuiltinPorts{
		Fast: portInfosOf(model.DefaultPorts),
		Deep: portInfosOf(engine.TopPorts),
	}
}

func portInfosOf(ports []int) []model.PortInfo {
	out := make([]model.PortInfo, 0, len(ports))
	for _, p := range ports {
		name := model.ServiceNameCN(p)
		if name == "" {
			name = "未知服务"
		}
		out = append(out, model.PortInfo{Port: p, Name: name})
	}
	return out
}
