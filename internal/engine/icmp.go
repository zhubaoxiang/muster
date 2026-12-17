package engine

import (
	"context"
	"os/exec"
	"runtime"
	"strings"
)

// icmpAlive 用系统自带 ping 做 ICMP 探活兜底。
// Windows 下 Linux/Go 原始套接字需要管理员权限，直接调用 ping.exe（-n 1 -w 800）
// 最稳；Unix 用 ping -c 1 -W 1。失败/不可达一律返回 false，不影响主流程。
func icmpAlive(ctx context.Context, host string) bool {
	// 纯 IPv6 带 %zone 的系统 ping 行为不一，跳过避免误判
	if strings.Contains(host, "%") {
		return false
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "ping.exe", "-n", "1", "-w", "800", host)
	} else {
		cmd = exec.CommandContext(ctx, "ping", "-c", "1", "-W", "1", host)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		return false
	}
	text := strings.ToLower(string(out))
	// Windows 中文/英文系统返回码为 0 即通；再校验关键串，防止 0 但「无法访问目标主机」
	if runtime.GOOS == "windows" {
		if strings.Contains(text, "无法访问") || strings.Contains(text, "unreachable") ||
			strings.Contains(text, "请求找不到主机") || strings.Contains(text, "could not find host") {
			return false
		}
		return strings.Contains(text, "ttl=") || strings.Contains(text, "reply from") ||
			strings.Contains(text, "来自") || strings.Contains(text, "回复")
	}
	// Unix：0 且含 "1 received" / "0% packet loss"
	return strings.Contains(text, "1 received") ||
		(strings.Contains(text, "0% packet loss") && !strings.Contains(text, "100% packet loss"))
}
