package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := NewApp()

	err := wails.Run(&options.App{
		Title:     "点兵 · AI 资产测绘",
		Width:     1280,
		Height:    860,
		MinWidth:  1024,
		MinHeight: 720,
		// 关闭窗口默认隐藏到托盘（扫描任务不中断），由 App.onBeforeClose 按设置决定
		// 是隐藏到托盘还是直接退出；真正退出也可走托盘菜单的「退出」。
		HideWindowOnClose: false,
		OnBeforeClose:     app.onBeforeClose,
		// 单实例：重复启动时第二个进程把参数发给已运行的实例后自动退出，
		// 并由 onSecondInstanceLaunch 把已有窗口显示、还原、聚焦到前台。
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "muster-asset-mapping",
			OnSecondInstanceLaunch: app.onSecondInstanceLaunch,
		},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
		},
		OnStartup:  app.startup,
		OnShutdown: app.shutdown,
		Bind: []interface{}{
			app,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
