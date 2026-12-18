// Command tongstock-desktop is the MyGo native-UI desktop app. It opens three
// windows (今日决策 / 个股详情 / 持仓卖出) that call the same shared kernel as
// the CLI; it starts no webview and listens on no HTTP port.
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/assets"
	"github.com/sjzsdu/tongstock/internal/app/stockdata"
	"github.com/sjzsdu/tongstock/internal/desktop"
	"github.com/sjzsdu/tongstock/pkg/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	// MyGo keeps one desktop process. The shared write lock is taken per
	// write task (see SyncController), not for the whole session, so a CLI
	// command can run while the desktop is open.
	if !mygo.App.RequestSingleInstanceLock() {
		log.Println("TongStock 桌面端已在运行，已退出本次启动")
		return
	}

	facade, err := desktop.NewFacade(cfg, stockdata.RequireFresh)
	if err != nil {
		log.Fatalf("初始化桌面内核失败: %v", err)
	}
	defer func() { _ = facade.Close() }()

	// The desktop app is the only long-lived process after the HTTP transport
	// was removed. Start the four migrated background schedulers here; a
	// failure degrades background work but must not block opening the UI.
	if err := facade.StartBackground(); err != nil {
		log.Printf("后台任务启动失败（不影响主界面）: %v", err)
	}

	// Native UI calls the facade directly; binding the same read-only methods
	// gives a typed IPC surface for any future non-native view.
	mygo.Bind(desktop.NewBoundFacade(facade))
	sync := facade.SyncController()

	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) { sync.Cancel() })

	mygo.App.WhenReady(func() {
		// The icon of the app: the Dock icon on macOS, the window icon on
		// Windows and Linux. The packaged app carries the same icon in its
		// bundle; this keeps the development build in step with it.
		if err := mygo.App.Dock.SetIcon(assets.App()); err != nil {
			log.Printf("设置应用图标失败（不影响主窗口）: %v", err)
		}

		today := mygo.NewWindow(mygo.WindowOptions{
			Title: "今日决策", Width: 960, Height: 680,
			Content: ui.View(desktop.TodayView(facade, sync)),
		})
		detail := mygo.NewWindow(mygo.WindowOptions{
			Title: "个股详情", Width: 820, Height: 620,
			Content: ui.View(desktop.StockDetailView(facade)),
		})
		sell := mygo.NewWindow(mygo.WindowOptions{
			Title: "持仓卖出", Width: 900, Height: 640,
			Content: ui.View(desktop.SellQueueView(facade)),
		})

		// P3: the remaining Web pages are migrated as native views. Every
		// window reads only through the facade; no transport/webview involved.
		type pageSpec struct {
			title, id     string
			width, height int
		}
		pages := []pageSpec{
			{"我的选股方法", desktop.PageMethods, 900, 640},
			{"自选股", desktop.PageWatchlist, 900, 640},
			{"范式库", desktop.PageParadigms, 940, 680},
			{"信号筛选", desktop.PageSelection, 940, 680},
			{"股票池", desktop.PageBlocks, 900, 640},
			{"配置", desktop.PageSettings, 820, 620},
		}
		pageWindows := make(map[string]*mygo.Window, len(pages))
		for _, spec := range pages {
			spec := spec
			pageWindows[spec.id] = mygo.NewWindow(mygo.WindowOptions{
				Title: spec.title, Width: spec.width, Height: spec.height,
				Content: ui.View(desktop.PageView(facade, spec.id)),
			})
		}
		kline := mygo.NewWindow(mygo.WindowOptions{
			Title: "K 线与指标图", Width: 960, Height: 640,
			Content: ui.View(desktop.KlineView(facade)),
		})

		show := func(w *mygo.Window) func(*mygo.MenuItem, *mygo.Window) {
			return func(*mygo.MenuItem, *mygo.Window) {
				if w != nil && !w.IsDestroyed() {
					w.Show()
					w.Focus()
				}
			}
		}
		showPage := func(id string) func(*mygo.MenuItem, *mygo.Window) { return show(pageWindows[id]) }

		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{Label: "决策", Submenu: []*mygo.MenuItem{
				{Label: "今日决策", Click: show(today)},
				{Label: "持仓卖出", Click: show(sell)},
			}},
			{Label: "研究与管理", Submenu: []*mygo.MenuItem{
				{Label: "我的选股方法", Click: showPage(desktop.PageMethods)},
				{Label: "范式库", Click: showPage(desktop.PageParadigms)},
				{Label: "信号筛选", Click: showPage(desktop.PageSelection)},
			}},
			{Label: "行情工具", Submenu: []*mygo.MenuItem{
				{Label: "个股详情", Click: show(detail)},
				{Label: "自选股", Click: showPage(desktop.PageWatchlist)},
				{Label: "股票池", Click: showPage(desktop.PageBlocks)},
				{Label: "K 线图", Click: show(kline)},
			}},
			{Label: "系统", Submenu: []*mygo.MenuItem{
				{Label: "配置", Click: showPage(desktop.PageSettings)},
			}},
			{Role: mygo.RoleWindowMenu},
		}))

		tray, err := mygo.NewTray(mygo.TrayOptions{
			ID:             "tongstock",
			ToolTip:        "TongStock 桌面端",
			Icon:           assets.Tray(),
			IconIsTemplate: assets.TrayIsTemplate(),
			Menu: mygo.NewMenu([]*mygo.MenuItem{
				{Label: "今日决策", Click: show(today)},
				{Label: "个股详情", Click: show(detail)},
				{Label: "持仓卖出", Click: show(sell)},
				{Label: "我的选股方法", Click: showPage(desktop.PageMethods)},
				{Label: "信号筛选", Click: showPage(desktop.PageSelection)},
				{Label: "K 线图", Click: show(kline)},
				mygo.Separator(),
				{Role: mygo.RoleQuit},
			}),
		})
		if err != nil {
			log.Printf("创建托盘图标失败（不影响主窗口）: %v", err)
		} else {
			_ = tray
		}
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
