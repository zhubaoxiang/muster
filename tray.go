package main

import (
	"context"
	_ "embed"
	"strings"
	"time"

	"github.com/getlantern/systray"

	// 标准库 runtime 与 Wails runtime 同名，这里起别名区分
	goruntime "runtime"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"muster/internal/model"
)

// 托盘图标直接复用 Windows 打包图标（含 16/32/48/64/128/256 多尺寸，系统自动选合适尺寸）
//
//go:embed build/windows/icon.ico
var trayIconBytes []byte

// startTray 在 startup（ctx 就绪）后调用，异步启动托盘。
// Windows 上 systray 的窗口创建与消息泵必须在同一 OS 线程，故先锁定该 goroutine 的线程。
func (a *App) startTray() {
	go func() {
		goruntime.LockOSThread()
		systray.Run(a.onTrayReady, a.onTrayExit)
	}()
}

func (a *App) onTrayReady() {
	systray.SetIcon(trayIconBytes)
	systray.SetTooltip("点兵 · AI 资产测绘")

	mShow := systray.AddMenuItem("显示主窗口", "显示并聚焦主窗口")
	systray.AddSeparator()
	mScan := systray.AddMenuItem("开始扫描", "用已保存的目标开始一次快速扫描")
	mStop := systray.AddMenuItem("停止扫描", "停止当前扫描任务")
	mStop.Disable()
	systray.AddSeparator()
	mQuit := systray.AddMenuItem("退出", "完全退出点兵")

	// 菜单状态随扫描状态自动同步
	go a.syncTrayMenu(mScan, mStop)

	// 各菜单项独立 goroutine 消费点击 channel（systray 的回调在消息泵线程，不能阻塞）
	go func() {
		for range mShow.ClickedCh {
			if a.ctx != nil {
				wruntime.WindowShow(a.ctx)
				wruntime.WindowUnminimise(a.ctx)
			}
		}
	}()
	go func() {
		for range mScan.ClickedCh {
			a.trayStartScan()
		}
	}()
	go func() {
		for range mStop.ClickedCh {
			_ = a.StopScan()
		}
	}()
	go func() {
		for range mQuit.ClickedCh {
			systray.Quit()
			if a.ctx != nil {
				wruntime.Quit(a.ctx)
			}
		}
	}()
}

func (a *App) onTrayExit() {
	// 托盘消息循环退出；应用退出时会走 shutdown 关闭数据库
}

// syncTrayMenu 定期检查扫描状态，切换「开始/停止」菜单项可用性。
func (a *App) syncTrayMenu(mScan, mStop *systray.MenuItem) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	lastRunning := false
	for range ticker.C {
		a.mu.Lock()
		running := a.cancel != nil
		a.mu.Unlock()
		if running != lastRunning {
			lastRunning = running
			if running {
				mScan.Disable()
				mStop.Enable()
			} else {
				mScan.Enable()
				mStop.Disable()
			}
		}
	}
}

// trayStartScan 从持久化的设置里读取目标，构造一次快速扫描。
// 不依赖前端表单参数，窗口隐藏时也能在后台启动。
func (a *App) trayStartScan() {
	st, err := a.readyStore()
	if err != nil {
		return
	}
	settings, err := st.GetSettings()
	if err != nil {
		return
	}
	targets := splitTargets(settings.Whitelist)
	if len(targets) == 0 {
		return
	}
	// 按设置里的默认模式/并发/端口构造请求（托盘没有表单，全部取默认值）
	mode := settings.DefaultMode
	if mode != "deep" {
		mode = "fast"
	}
	conc := settings.DefaultConcurrency
	if conc <= 0 || conc > settings.MaxRate {
		conc = settings.MaxRate
	}
	req := model.ScanRequest{
		Targets:     targets,
		Concurrency: conc,
		AllowPublic: settings.AllowPublic,
		Mode:        mode,
	}
	if mode != "deep" {
		req.Ports = parsePortList(settings.DefaultPorts)
	}
	_, _ = a.StartScan(req)
}

// onBeforeClose 关闭窗口时的行为：默认最小化到托盘（扫描不中断），
// 设置里改成「直接退出」时放行关闭，并结束托盘线程避免进程滞留。
func (a *App) onBeforeClose(ctx context.Context) bool {
	if a.store != nil {
		if s, err := a.store.GetSettings(); err == nil && s.CloseToTray {
			wruntime.WindowHide(ctx)
			return true
		}
	}
	systray.Quit()
	return false
}

// splitTargets 与前端一致：按行切分，去空白，忽略空行与 # 注释行。
func splitTargets(raw string) []string {
	var out []string
	for _, line := range strings.Split(raw, "\n") {
		t := strings.TrimSpace(line)
		if t != "" && !strings.HasPrefix(t, "#") {
			out = append(out, t)
		}
	}
	return out
}
