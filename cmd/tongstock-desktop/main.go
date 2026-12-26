// Command tongstock-desktop is the MyGo native-UI desktop app. It opens one
// window: the shell, with its sidebar, its top bar and the router the
// pages show in. It starts no webview and listens on no HTTP port.
//
// The windows of the former layout are gone: every page is a route of the
// shell now. The one window beside the main one is the K-line chart the
// user opens in a window of its own.
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/sjzsdu/tongstock/assets"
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
	// The top bar's 上次刷新时间 outlives a session: it is read from the
	// app's own cache table and written back whenever a sync ends.
	sync.SetRefreshPersistence(facade.LastRefresh, facade.SetLastRefresh)
	// 「数据更新后自动重验」：全市场数据更新完，用新数据把方法库里每个
	// 方法重新验证一遍。开关在设置页，默认关闭；开着时每次全市场同步
	// 结束都会触发一次全池回测，所以失败只记日志，不打断界面。
	sync.SetFullSyncHook(func() {
		if err := facade.AutoRevalidateMethodsIfEnabled(); err != nil {
			log.Printf("数据更新后自动重验方法失败：%v", err)
		}
	})

	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) { sync.Cancel() })

	// The shell is the window's chrome and the router behind it. The pages
	// it shows are mounted by the issues that migrate them.
	desktopShell := shell.New(shell.Options{Backend: desktop.NewShellBackend(facade, sync)})

	// The pages follow the shell's data: when a sync ends they read their
	// rows again on their own, which is what a刷新 button in the head of
	// every page used to ask for.
	desktop.FollowShellData(desktopShell)

	// The periodic sync of the watched codes: it only ever starts a sync
	// on the window's main thread, so it waits for the window to exist
	// and stops when the app quits.
	stopAutoSync := desktop.StartAutoSync(facade, sync, desktopShell.Post)
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) { stopAutoSync() })

	// The pages already in the shell: the detail page of a stock and its
	// K-line page. The K-line page opens the window of its own.
	chartWindow := desktop.NewAuxChartWindow(facade)
	desktop.MountShellPages(desktopShell, facade, chartWindow)

	// The research/market list pages: 方法 / 范式 / 信号 / 自选 / 股票池,
	// whose rows drill into the detail page of a stock.
	desktop.MountListPages(desktopShell, facade)

	// The function pages the CLI still owned: writable 自选股 / 股票池,
	// 市场快照 / 板块 / 证券主数据 / 新闻热点 / 质量与验收.
	desktop.MountExtraPages(desktopShell, facade)

	// The pages whose list is driven by an action: 信号筛选 runs the
	// selection, 我的选股方法 loads the built-in methods.
	desktop.MountActionPages(desktopShell, facade)

	// 首页（默认路由）：主要指数、新闻热点、热点股票；指数卡片进入指数详情。
	desktop.MountHomePages(desktopShell, facade)

	// The 决策 pages and the settings page: 今日决策, 持仓卖出 and 配置.
	// Every route of the sidebar is a real page now.
	desktop.MountDashboardPages(desktopShell, facade, sync)

	// The configuration page is editable now: it replaces the read-only
	// list the dashboard pages mounted.
	desktopShell.Register(shell.RouteSettings, desktop.SettingsPage(facade))

	// The AI research workbench and the holdings and trading pages: the
	// research page runs the method research, the holdings page records
	// the trades.
	desktop.MountResearchPages(desktopShell, facade)
	desktop.MountHoldingsPages(desktopShell, facade)
	// 模拟炒股：虚拟账户按真实 A 股规则买卖。
	desktop.MountSimPages(desktopShell, facade)
	// 每日复盘：每个交易日一条记录，可加股票、导入当天选股候选。
	desktop.MountReviewPages(desktopShell, facade)

	mygo.App.WhenReady(func() {
		// The icon of the app: the Dock icon on macOS, the window icon on
		// Windows and Linux. The packaged app carries the same icon in its
		// bundle; this keeps the development build in step with it.
		if err := mygo.App.Dock.SetIcon(assets.App()); err != nil {
			log.Printf("设置应用图标失败（不影响主窗口）: %v", err)
		}

		// The main window is the only window the app opens by itself.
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

		// The beautified face of an F10 column is a document shown in a web
		// view inside this window: the host needs the window to make it.
		desktop.SetF10HTMLWindow(main)

		// The menu bar and the tray speak the shell's language: the 前往
		// menu holds the sidebar's own entries, the tray holds the two
		// pages the user opens the app for, and the one window beside the
		// main one is the K-line chart, opened only when the user asks.
		opts := desktop.MenuOptions{
			Navigate:        desktopShell.Navigate,
			FocusMain:       func() { main.Show(); main.Focus() },
			OpenChartWindow: func() { chartWindow.OpenChart("") },
		}

		mygo.App.SetMenu(desktop.BuildMenu(opts))

		tray, err := mygo.NewTray(mygo.TrayOptions{
			ID:             "tongstock",
			ToolTip:        "TongStock 桌面端",
			Icon:           assets.Tray(),
			IconIsTemplate: assets.TrayIsTemplate(),
			Menu:           desktop.BuildTrayMenu(opts),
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
