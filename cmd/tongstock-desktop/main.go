// Command tongstock-desktop is the MyGo native-UI desktop app. It opens three
// windows (今日决策 / 个股详情 / 持仓卖出) that call the same shared kernel as
// the CLI; it starts no webview and listens on no HTTP port.
package main

import (
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/app/stockdata"
	"github.com/sjzsdu/tongstock/internal/desktop"
	"github.com/sjzsdu/tongstock/pkg/config"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	// MyGo keeps one desktop process; the advisory lock marks the shared
	// SQLite file as in use so a second process cannot double-write it.
	if !mygo.App.RequestSingleInstanceLock() {
		log.Println("TongStock 桌面端已在运行，已退出本次启动")
		return
	}
	lock, err := desktop.AcquireDataLock()
	if err != nil {
		log.Fatalf("无法启动桌面端: %v", err)
	}
	defer lock.Release()

	facade, err := desktop.NewFacade(cfg, stockdata.RequireFresh)
	if err != nil {
		log.Fatalf("初始化桌面内核失败: %v", err)
	}
	defer func() { _ = facade.Close() }()

	// Native UI calls the facade directly; binding the same read-only methods
	// gives a typed IPC surface for any future non-native view.
	mygo.Bind(desktop.NewBoundFacade(facade))
	sync := facade.SyncController()

	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) { sync.Cancel() })

	mygo.App.WhenReady(func() {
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
		show := func(w *mygo.Window) func(*mygo.MenuItem, *mygo.Window) {
			return func(*mygo.MenuItem, *mygo.Window) {
				if w != nil && !w.IsDestroyed() {
					w.Show()
					w.Focus()
				}
			}
		}

		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{Label: "窗口", Submenu: []*mygo.MenuItem{
				{Label: "今日决策", Click: show(today)},
				{Label: "个股详情", Click: show(detail)},
				{Label: "持仓卖出", Click: show(sell)},
			}},
			{Role: mygo.RoleWindowMenu},
		}))

		tray, err := mygo.NewTray(mygo.TrayOptions{
			ToolTip: "TongStock 桌面端",
			Menu: mygo.NewMenu([]*mygo.MenuItem{
				{Label: "今日决策", Click: show(today)},
				{Label: "个股详情", Click: show(detail)},
				{Label: "持仓卖出", Click: show(sell)},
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
