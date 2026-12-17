package main

import (
	"fmt"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"muster/internal/model"
)

// startScheduler 在 startup 后启动定时巡检循环。
// 采用「每 30 秒检查一次是否到点」的轮询而非 time.Ticker(interval)，
// 这样用户在设置里改周期/开关后能立即生效，无需重启。
func (a *App) startScheduler() {
	if a.scheduleStop != nil {
		return // 幂等
	}
	stop := make(chan struct{})
	a.mu.Lock()
	a.scheduleStop = stop
	a.mu.Unlock()
	go a.schedulerLoop(stop)
}

// stopScheduler 停止调度循环（shutdown 时调用）。
func (a *App) stopScheduler() {
	a.mu.Lock()
	stop := a.scheduleStop
	a.scheduleStop = nil
	a.nextScheduleAt = nil
	a.mu.Unlock()
	if stop != nil {
		close(stop)
	}
}

func (a *App) schedulerLoop(stop <-chan struct{}) {
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()

	var lastRun time.Time
	// 启动时立即计算一次：若开启且上次从未运行，第一次触发设为「现在」，
	// 让定时巡检在开启后很快跑一次，用户能看到效果。
	firstCheck := true

	for {
		if firstCheck {
			firstCheck = false
		} else {
			select {
			case <-stop:
				return
			case <-tick.C:
			}
		}

		if a.store == nil {
			continue
		}
		settings, err := a.store.GetSettings()
		if err != nil {
			a.setScheduleErr(err.Error())
			continue
		}
		if !settings.ScheduleEnabled {
			a.setNextRun(nil)
			a.setScheduleErr("")
			lastRun = time.Time{}
			continue
		}

		interval := time.Duration(settings.ScheduleIntervalH) * time.Hour
		if interval <= 0 {
			interval = 24 * time.Hour
		}
		now := time.Now()
		// 计算下次触发点；首次（lastRun 为零值）立即触发
		if lastRun.IsZero() {
			a.trayStartScanWithMode(settings.ScheduleMode)
			lastRun = now
			next := now.Add(interval)
			a.setNextRun(&next)
			a.setScheduleErr("")
			continue
		}
		if now.Sub(lastRun) >= interval {
			// 只在没有正在运行的任务时触发，避免与手动扫描冲突
			a.mu.Lock()
			running := a.cancel != nil
			a.mu.Unlock()
			if !running {
				a.trayStartScanWithMode(settings.ScheduleMode)
				lastRun = now
				a.setScheduleErr("")
			}
			next := now.Add(interval)
			a.setNextRun(&next)
		} else {
			next := lastRun.Add(interval)
			a.setNextRun(&next)
		}
	}
}

// trayStartScanWithMode 按指定模式用白名单目标发起一次扫描（供定时巡检调用）。
func (a *App) trayStartScanWithMode(mode string) {
	st, err := a.readyStore()
	if err != nil {
		a.setScheduleErr(err.Error())
		return
	}
	settings, err := st.GetSettings()
	if err != nil {
		a.setScheduleErr(err.Error())
		return
	}
	targets := splitTargets(settings.Whitelist)
	if len(targets) == 0 {
		a.setScheduleErr("定时巡检跳过：白名单为空")
		return
	}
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
	if _, err := a.StartScan(req); err != nil {
		a.setScheduleErr(fmt.Sprintf("定时巡检启动失败: %v", err))
	}
}

func (a *App) setNextRun(t *time.Time) {
	a.mu.Lock()
	a.nextScheduleAt = t
	a.mu.Unlock()
}

func (a *App) setScheduleErr(msg string) {
	a.mu.Lock()
	a.scheduleErr = msg
	a.mu.Unlock()
}

// notifyChangesIfEnabled 在扫描发现变更时发送系统通知（若开启）。
func (a *App) notifyChangesIfEnabled(taskID string, changes int) {
	if changes <= 0 || a.ctx == nil || a.store == nil {
		return
	}
	s, err := a.store.GetSettings()
	if err != nil || !s.NotifyOnChanges {
		return
	}
	_ = runtime.SendNotification(a.ctx, runtime.NotificationOptions{
		ID:    "changes-" + taskID,
		Title: "资产发生变更",
		Body:  fmt.Sprintf("本轮发现 %d 处资产变更（任务 %s）", changes, taskID),
	})
}
