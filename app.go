package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"muster/internal/engine"
	"muster/internal/export"
	"muster/internal/guard"
	"muster/internal/model"
	"muster/internal/store"
)

// App Wails 绑定层：所有暴露给前端的方法都挂在这里。
// 引擎跑在独立 goroutine，任何 panic 都在 Engine 内部 recover，不会带崩 UI。
type App struct {
	ctx     context.Context
	store   *store.Store
	dbPath  string
	initErr error // 数据库打开失败时保存原因，供所有绑定方法直接返回
	mu      sync.Mutex
	cancel  context.CancelFunc

	// 定时巡检（P1-b）：nextScheduleAt 为下次触发时间，scheduleErr 记录最近错误，
	// scheduleStop 用于在 shutdown 时停止调度循环。
	nextScheduleAt *time.Time
	scheduleErr    string
	scheduleStop   chan struct{}
}

func NewApp() *App {
	// 必须在这里同步打开数据库：Wails 的 OnStartup 是独立 goroutine，
	// 前端在窗口加载后可能先调用 GetAssets/GetSettings，那时 startup 还没执行完，
	// 如果存储延迟到 startup 才初始化，前端会看到「存储未初始化」。
	a := &App{}
	a.dbPath = dbFile()
	st, err := store.Open(a.dbPath)
	if err != nil {
		a.initErr = fmt.Errorf("打开数据库失败: %w", err)
		return a
	}
	a.store = st
	return a
}

// readyStore 让所有绑定方法共用同一处存储可用性检查。
func (a *App) readyStore() (*store.Store, error) {
	if a.store != nil {
		return a.store, nil
	}
	if a.initErr != nil {
		return nil, a.initErr
	}
	return nil, fmt.Errorf("存储未初始化")
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	if a.initErr != nil {
		runtime.LogErrorf(ctx, "%v", a.initErr)
		return
	}
	// 通知服务初始化失败不影响主流程（任务结束提醒只是增强功能）
	_ = runtime.InitializeNotifications(ctx)
	// 按已保存的主题初始化原生窗口标题栏（老库默认 light）
	if s, err := a.store.GetSettings(); err == nil {
		applyNativeTheme(ctx, s.Theme)
	}
	// 启动系统托盘（异步，独立于 Wails 主窗口消息循环）
	a.startTray()
	// 启动定时巡检调度循环（按设置里的开关/周期执行，改设置即时生效）
	a.startScheduler()
}

// applyNativeTheme 切换系统标题栏明暗主题（仅影响原生窗口边框/标题栏，不影响 WebView 内容）
func applyNativeTheme(ctx context.Context, theme string) {
	if theme == "dark" {
		runtime.WindowSetDarkTheme(ctx)
	} else {
		runtime.WindowSetLightTheme(ctx)
	}
}

// SetTheme 供前端切换主题时同步原生窗口标题栏；主题本身由前端写进 Settings 持久化
func (a *App) SetTheme(theme string) {
	if a.ctx == nil {
		return
	}
	applyNativeTheme(a.ctx, theme)
}

func (a *App) shutdown(ctx context.Context) {
	a.stopScheduler()
	if ctx != nil {
		runtime.CleanupNotifications(ctx)
	}
	if a.store != nil {
		_ = a.store.Close()
	}
}

// onSecondInstanceLaunch 在用户重复启动程序时由已运行的第一个实例触发。
// 第二个进程此时已把启动参数发过来并自行退出，这里把已有窗口从托盘/最小化
// 状态恢复到前台，让用户感觉只是把程序唤回，而不是"什么都没发生"。
// 该回调运行在独立 goroutine，需兼容 startup 尚未设置 ctx 的极早时刻。
func (a *App) onSecondInstanceLaunch(secondInstanceData options.SecondInstanceData) {
	ctx := a.ctx
	if ctx == nil {
		return
	}
	runtime.WindowUnminimise(ctx) // 若最小化到任务栏则还原
	runtime.WindowShow(ctx)       // 若隐藏到托盘则重新显示并置前
}

func dbFile() string {
	dir, err := os.UserConfigDir()
	if err == nil {
		p := filepath.Join(dir, "muster")
		if err := os.MkdirAll(p, 0o755); err == nil {
			dst := filepath.Join(p, "muster.db")
			// 历史库名按「新 → 旧」排列：dianbing 最近一版，aiasset 更早
			migrateOldDB(dst,
				filepath.Join(dir, "dianbing", "dianbing.db"),
				filepath.Join(dir, "aiasset", "aiasset.db"),
			)
			return dst
		}
	}
	return "muster.db"
}

// migrateOldDB 兼容历史版本库名：首次以新名字运行时，把旧库整体复制过来，资产记录不丢。
// olds 按「新 → 旧」排序，命中第一个存在的就迁移后返回，避免拿更老的库覆盖新数据。
func migrateOldDB(dst string, olds ...string) {
	if _, err := os.Stat(dst); err == nil {
		return // 新库已存在，不迁移
	}
	for _, old := range olds {
		if _, err := os.Stat(old); err != nil {
			continue // 该旧库不存在，看下一个
		}
		// -wal 一并复制，保留尚未 checkpoint 的已提交数据；
		// -shm 只是共享内存索引，由 SQLite 自行重建，复制反而可能引入不一致
		for _, suffix := range []string{"", "-wal"} {
			if data, err := os.ReadFile(old + suffix); err == nil {
				_ = os.WriteFile(dst+suffix, data, 0o644)
			}
		}
		return
	}
}

// StartScan 启动一次探测任务。返回 taskID。
func (a *App) StartScan(req model.ScanRequest) (string, error) {
	st, err := a.readyStore()
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	if a.cancel != nil {
		a.mu.Unlock()
		return "", fmt.Errorf("已有任务在运行，请先停止")
	}

	// 护栏：从设置读白名单 + 本次请求参数做硬校验
	settings, err := st.GetSettings()
	if err != nil {
		a.mu.Unlock()
		return "", err
	}
	g, err := guard.New(settings, req.AllowPublic)
	if err != nil {
		a.mu.Unlock()
		return "", err
	}
	if err := g.AddTargets(req.Targets); err != nil {
		a.mu.Unlock()
		return "", err
	}
	if g.Count() == 0 {
		a.mu.Unlock()
		return "", fmt.Errorf("没有可探测的目标")
	}

	taskID := fmt.Sprintf("t%d", timeNowUnixMilli())
	baseCtx := a.ctx
	if baseCtx == nil {
		baseCtx = context.Background()
	}
	ctx, cancel := context.WithCancel(baseCtx)
	a.cancel = cancel
	a.mu.Unlock()

	eng := engine.NewWithAI(g, a.store, settings.MaxRate, settings.FastPorts, settings.DeepPorts, settings.AI)
	go func() {
		lastFound := 0
		changesFound := 0
		notified := false
		notify := func(errMsg string) {
			if notified {
				return
			}
			notified = true
			a.notifyScanEnd(taskID, lastFound, errMsg)
			// 变更告警独立于「扫描完成」通知，受 notifyOnChanges 单独控制
			a.notifyChangesIfEnabled(taskID, changesFound)
		}
		defer func() {
			if r := recover(); r != nil {
				msg := fmt.Sprintf("%v", r)
				runtime.EventsEmit(baseCtx, "scan:progress", model.Progress{
					TaskID: taskID, Stage: "crashed", Error: msg,
				})
				notify(msg)
			}
			a.mu.Lock()
			a.cancel = nil
			a.mu.Unlock()
		}()
		eng.Run(ctx, taskID, req, func(p model.Progress) {
			if p.Found > lastFound {
				lastFound = p.Found
			}
			// 引擎在 ComputeChanges 后发出 stage=changes 的事件，Found 即变更条数
			if p.Stage == "changes" {
				changesFound = p.Found
			}
			runtime.EventsEmit(a.ctx, "scan:progress", p)
			switch p.Stage {
			case "finished":
				notify("")
			case "failed", "crashed":
				notify(p.Error)
			}
		})
	}()
	return taskID, nil
}

// notifyScanEnd 扫描结束后按设置发送系统通知（窗口收起到托盘时也能知道结果）
func (a *App) notifyScanEnd(taskID string, found int, errMsg string) {
	if a.ctx == nil {
		return
	}
	if a.store != nil {
		if s, err := a.store.GetSettings(); err == nil && !s.NotifyOnFinish {
			return
		}
	}
	title := "扫描完成"
	body := fmt.Sprintf("共发现 %d 条资产（任务 %s）", found, taskID)
	if errMsg != "" {
		title = "扫描中止"
		body = errMsg
	}
	_ = runtime.SendNotification(a.ctx, runtime.NotificationOptions{
		ID: taskID, Title: title, Body: body,
	})
}

// StopScan 停止当前任务
func (a *App) StopScan() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cancel == nil {
		return fmt.Errorf("没有正在运行的任务")
	}
	a.cancel()
	return nil
}

// GetAssets 查询资产列表
func (a *App) GetAssets(limit int) ([]model.Asset, error) {
	st, err := a.readyStore()
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 5000 {
		limit = 500
	}
	return st.ListAssets(limit)
}

// GetChanges 查询资产变更记录（新增 / 内容变化 / 下线）
func (a *App) GetChanges(limit int) ([]model.AssetChange, error) {
	st, err := a.readyStore()
	if err != nil {
		return nil, err
	}
	return st.ListChanges(limit)
}

// GetTasks 查询任务审计列表
func (a *App) GetTasks() ([]model.TaskMeta, error) {
	st, err := a.readyStore()
	if err != nil {
		return nil, err
	}
	return st.ListTasks(100)
}

// ExportAssetsByQuery 按当前筛选条件导出全部匹配资产（服务端查询、不受分页影响），
// 弹出原生保存对话框让用户选路径。返回实际保存路径；用户取消对话框时返回空路径且无错误。
func (a *App) ExportAssetsByQuery(format string, q model.AssetQuery) (string, error) {
	st, err := a.readyStore()
	if err != nil {
		return "", err
	}
	assets, err := st.ListAssetsByQuery(q)
	if err != nil {
		return "", fmt.Errorf("查询资产失败: %w", err)
	}
	var data []byte
	var ext, displayName, pattern string
	switch strings.ToLower(strings.TrimSpace(format)) {
	case "csv":
		data = export.CSV(assets)
		ext, displayName, pattern = ".csv", "CSV 文件 (*.csv)", "*.csv"
	case "html":
		data = export.HTML(assets)
		ext, displayName, pattern = ".html", "HTML 文件 (*.html)", "*.html"
	default:
		return "", fmt.Errorf("不支持的导出格式 %q（仅支持 csv / html）", format)
	}
	if a.ctx == nil {
		return "", fmt.Errorf("应用未初始化")
	}

	stamp := time.Now().Format("20060102-150405")
	path, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "导出资产清单",
		DefaultFilename: "muster-assets-" + stamp + ext,
		Filters:         []runtime.FileFilter{{DisplayName: displayName, Pattern: pattern}},
	})
	if err != nil {
		return "", fmt.Errorf("选择保存位置失败: %w", err)
	}
	if path == "" {
		return "", nil // 用户取消
	}
	// 用户改了文件名却没带扩展名时补上，避免产出无后缀文件
	if !strings.HasSuffix(strings.ToLower(path), ext) {
		path += ext
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", fmt.Errorf("写入文件失败: %w", err)
	}
	return path, nil
}

// GetSettings 读取设置
func (a *App) GetSettings() (model.Settings, error) {
	st, err := a.readyStore()
	if err != nil {
		return model.Settings{}, err
	}
	return st.GetSettings()
}

// SaveSettings 保存设置（白名单 / 扫描默认值 / 系统行为），并同步开机启动项
func (a *App) SaveSettings(s model.Settings) error {
	st, err := a.readyStore()
	if err != nil {
		return err
	}
	if err := st.SaveSettings(s); err != nil {
		return err
	}
	return setAutoStart(s.AutoStart)
}
