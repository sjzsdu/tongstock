// Command tongstock-desktop is the MyGo native-UI desktop app. It opens one
// window: the shell, with its sidebar, its top bar and the router the
// pages show in. It starts no webview and listens on no HTTP port.
//
// The pages of the shell are mounted by the issues that migrate them; the
// old windows of the former layout are still there, opened from the menu
// and the tray, until the issue that retires them takes them down.
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/app/stockdata"
	"github.com/sjzsdu/tongstock/internal/desktop"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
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
	sync := desktop.NewTrackedSync(facade.SyncController())

	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) { sync.Cancel() })

	// The shell is the window's chrome and the router behind it. The pages
	// it shows are mounted by the issues that migrate them.
	desktopShell := shell.New(shell.Options{Backend: desktop.NewShellBackend(facade, sync)})

	// The pages this issue delivers: the detail page of a stock and its
	// K-line page. The K-line page opens the window of its own.
	chartWindow := desktop.NewAuxChartWindow(facade)
	desktop.MountShellPages(desktopShell, facade, chartWindow)

	// The research/market list pages: 方法 / 范式 / 信号 / 自选 / 股票池,
	// whose rows drill into the detail page of a stock.
	desktop.MountListPages(desktopShell, facade)

	mygo.App.WhenReady(func() {
		main := mygo.NewWindow(mygo.WindowOptions{
			Title: "TongStock", Width: 1280, Height: 800,
			MinWidth: 960, MinHeight: 640,
			// The window remembers where it was and how big it was.
			StateKey:        "tongstock-main",
			BackgroundColor: "#0b1220",
			Content:         desktopShell.Content(),
		})

		// The window of the K-line page is a child of the main window: it
		// closes with it, as the window model asks.
		chartWindow.SetMainWindow(main)

		// The windows of the former layout are still there, opened when the
		// user asks for one from the menu or the tray. They are no longer
		// opened all at once at startup, which is what the shell replaces;
		// the issue that retires them takes them down with the pages they
		// hold.
		windows := map[string]*mygo.Window{}
		open := func(title string, width, height int, makeContent func() mygo.Content) func(*mygo.MenuItem, *mygo.Window) {
			return func(*mygo.MenuItem, *mygo.Window) {
				w, ok := windows[title]
				if !ok || w.IsDestroyed() {
					w = mygo.NewWindow(mygo.WindowOptions{
						Title: title, Width: width, Height: height, Content: makeContent(),
					})
					windows[title] = w
				}
				w.Show()
				w.Focus()
			}
		}
		showMain := func(*mygo.MenuItem, *mygo.Window) {
			if main != nil && !main.IsDestroyed() {
				main.Show()
				main.Focus()
			}
		}

		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{Label: "决策", Submenu: []*mygo.MenuItem{
				{Label: "今日决策", Click: open("今日决策", 960, 680, func() mygo.Content {
					return ui.View(desktop.TodayView(facade, sync))
				})},
				{Label: "持仓卖出", Click: open("持仓卖出", 900, 640, func() mygo.Content {
					return ui.View(desktop.SellQueueView(facade))
				})},
			}},
			{Label: "研究与管理", Submenu: []*mygo.MenuItem{
				{Label: "我的选股方法", Click: open("我的选股方法", 900, 640, func() mygo.Content {
					return ui.View(desktop.PageView(facade, desktop.PageMethods))
				})},
				{Label: "范式库", Click: open("范式库", 940, 680, func() mygo.Content {
					return ui.View(desktop.PageView(facade, desktop.PageParadigms))
				})},
				{Label: "信号筛选", Click: open("信号筛选", 940, 680, func() mygo.Content {
					return ui.View(desktop.PageView(facade, desktop.PageSelection))
				})},
			}},
			{Label: "行情工具", Submenu: []*mygo.MenuItem{
				{Label: "个股详情", Click: open("个股详情", 820, 620, func() mygo.Content {
					return ui.View(desktop.StockDetailView(facade))
				})},
				{Label: "自选股", Click: open("自选股", 900, 640, func() mygo.Content {
					return ui.View(desktop.PageView(facade, desktop.PageWatchlist))
				})},
				{Label: "股票池", Click: open("股票池", 900, 640, func() mygo.Content {
					return ui.View(desktop.PageView(facade, desktop.PageBlocks))
				})},
				{Label: "K 线图", Click: open("K 线与指标图", 960, 640, func() mygo.Content {
					return ui.View(desktop.KlineView(facade))
				})},
			}},
			{Label: "系统", Submenu: []*mygo.MenuItem{
				{Label: "配置", Click: open("配置", 820, 620, func() mygo.Content {
					return ui.View(desktop.PageView(facade, desktop.PageSettings))
				})},
			}},
			{Role: mygo.RoleWindowMenu},
		}))

		tray, err := mygo.NewTray(mygo.TrayOptions{
			ToolTip: "TongStock 桌面端",
			Menu: mygo.NewMenu([]*mygo.MenuItem{
				{Label: "主窗口", Click: showMain},
				{Label: "今日决策", Click: open("今日决策", 960, 680, func() mygo.Content {
					return ui.View(desktop.TodayView(facade, sync))
				})},
				{Label: "个股详情", Click: open("个股详情", 820, 620, func() mygo.Content {
					return ui.View(desktop.StockDetailView(facade))
				})},
				{Label: "持仓卖出", Click: open("持仓卖出", 900, 640, func() mygo.Content {
					return ui.View(desktop.SellQueueView(facade))
				})},
				{Label: "我的选股方法", Click: open("我的选股方法", 900, 640, func() mygo.Content {
					return ui.View(desktop.PageView(facade, desktop.PageMethods))
				})},
				{Label: "信号筛选", Click: open("信号筛选", 940, 680, func() mygo.Content {
					return ui.View(desktop.PageView(facade, desktop.PageSelection))
				})},
				{Label: "K 线图", Click: open("K 线与指标图", 960, 640, func() mygo.Content {
					return ui.View(desktop.KlineView(facade))
				})},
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
