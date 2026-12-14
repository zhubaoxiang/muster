package main

import (
	"fmt"
	"os"

	"golang.org/x/sys/windows/registry"
)

const (
	autoStartRunKey    = `Software\Microsoft\Windows\CurrentVersion\Run`
	autoStartValueName = "Muster"
)

// setAutoStart 按开关写入/移除当前用户的开机启动项（HKCU\...\Run，无需管理员权限）。
func setAutoStart(enable bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, autoStartRunKey, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return fmt.Errorf("打开开机启动注册表项失败: %w", err)
	}
	defer k.Close()
	if !enable {
		if err := k.DeleteValue(autoStartValueName); err != nil && err != registry.ErrNotExist {
			return fmt.Errorf("移除开机启动项失败: %w", err)
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取程序路径失败: %w", err)
	}
	if err := k.SetStringValue(autoStartValueName, `"`+exe+`"`); err != nil {
		return fmt.Errorf("写入开机启动项失败: %w", err)
	}
	return nil
}
