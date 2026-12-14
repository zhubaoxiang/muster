package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"muster/internal/model"
)

// GetDataInfo 返回数据库文件位置与大小，供设置页展示。
func (a *App) GetDataInfo() (model.DataInfo, error) {
	path := a.dbPath
	if path == "" {
		path = dbFile()
	}
	info := model.DataInfo{Path: path}
	if fi, err := os.Stat(path); err == nil {
		info.SizeBytes = fi.Size()
	}
	return info, nil
}

// OpenDataDir 在资源管理器中打开数据库所在文件夹（方便手动备份）。
func (a *App) OpenDataDir() error {
	path := a.dbPath
	if path == "" {
		return fmt.Errorf("存储未初始化")
	}
	if err := exec.Command("explorer.exe", filepath.Dir(path)).Start(); err != nil {
		return fmt.Errorf("打开数据目录失败: %w", err)
	}
	return nil
}

// BackupDatabase 弹出保存对话框，用 SQLite VACUUM INTO 导出一份一致的数据库副本。
// 用户取消时返回空字符串且无错误。
func (a *App) BackupDatabase() (string, error) {
	if a.store == nil {
		return "", fmt.Errorf("存储未初始化")
	}
	if a.ctx == nil {
		return "", fmt.Errorf("应用未初始化")
	}
	stamp := time.Now().Format("20060102-150405")
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "备份数据库",
		DefaultFilename: "muster-backup-" + stamp + ".db",
		Filters:         []runtime.FileFilter{{DisplayName: "SQLite 数据库 (*.db)", Pattern: "*.db"}},
	})
	if err != nil {
		return "", fmt.Errorf("选择保存位置失败: %w", err)
	}
	if path == "" {
		return "", nil // 用户取消
	}
	if !strings.HasSuffix(strings.ToLower(path), ".db") {
		path += ".db"
	}
	if err := a.store.BackupTo(path); err != nil {
		return "", err
	}
	return path, nil
}

// CleanupData 清理历史数据：按天数清理任务/变更记录，以及清理已下线的资产。
// 扫描进行中禁止清理，避免与引擎写入冲突。
func (a *App) CleanupData(opts model.CleanupOptions) (model.CleanupResult, error) {
	if a.store == nil {
		return model.CleanupResult{}, fmt.Errorf("存储未初始化")
	}
	a.mu.Lock()
	running := a.cancel != nil
	a.mu.Unlock()
	if running {
		return model.CleanupResult{}, fmt.Errorf("扫描进行中，请等待完成或先停止任务")
	}
	if opts.OlderThanDays < 0 {
		opts.OlderThanDays = 0
	}
	if opts.OlderThanDays == 0 && !opts.RemoveOffline {
		return model.CleanupResult{}, fmt.Errorf("请选择要清理的内容")
	}
	return a.store.Cleanup(opts)
}
