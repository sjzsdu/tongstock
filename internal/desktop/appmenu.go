package desktop

import (
	"strconv"

	"github.com/egoist/mygo"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// MenuOptions is what the app's menu bar and its tray need from the window:
// where to go, which window to bring to the front, and which auxiliary
// window to open.
type MenuOptions struct {
	// Navigate takes the user to a route of the shell.
	Navigate func(path string)
	// FocusMain brings the main window to the front.
	FocusMain func()
	// OpenChartWindow opens the K-line chart in a window of its own.
	OpenChartWindow func()
	// OpenPalette opens the search and command palette. When it is nil,
	// the shell's active palette is used.
	OpenPalette func(query string)
}

// BuildMenu makes the app's menu bar: 文件 / 前往 / 窗口 / 帮助
// (desktop-shell flow.md). The 前往 menu holds the sidebar's own entries, so
// that the menu bar and the sidebar show the same navigation.
func BuildMenu(opts MenuOptions) *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu},
		{Label: "文件", Submenu: []*mygo.MenuItem{
			{Label: "搜索…", Accelerator: "CmdOrCtrl+K", Click: func(*mygo.MenuItem, *mygo.Window) {
				if opts.OpenPalette != nil {
					opts.OpenPalette("")
					return
				}
				shell.OpenPalette("")
			}},
			{Label: "在独立窗口打开 K 线", Accelerator: "CmdOrCtrl+Shift+K", Click: func(*mygo.MenuItem, *mygo.Window) {
				if opts.OpenChartWindow != nil {
					opts.OpenChartWindow()
				}
			}},
		}},
		{Label: "前往", Submenu: goMenuItems(opts)},
		{Role: mygo.RoleWindowMenu},
		{Label: "帮助", Submenu: []*mygo.MenuItem{
			{Label: "关于 TongStock", Role: mygo.RoleAbout},
		}},
	})
}

// BuildTrayMenu makes the tray's menu: the two pages the user opens the app
// for, and the way out (desktop-shell flow.md).
func BuildTrayMenu(opts MenuOptions) *mygo.Menu {
	return mygo.NewMenu([]*mygo.MenuItem{
		{Label: "今日决策", Click: goTo(opts, shell.RouteToday)},
		{Label: "持仓卖出", Click: goTo(opts, shell.RoutePositions)},
		{Role: mygo.RoleQuit},
	})
}

// goMenuItems are the 前往 menu's entries: the sidebar's own, in the same
// order, so that the two never drift apart.
func goMenuItems(opts MenuOptions) []*mygo.MenuItem {
	navs := shell.NavItems()
	items := make([]*mygo.MenuItem, 0, len(navs))
	for i, nav := range navs {
		item := &mygo.MenuItem{
			Label: nav.Title,
			Click: goTo(opts, nav.Path),
		}
		if i < 9 {
			item.Accelerator = "CmdOrCtrl+" + strconv.Itoa(i+1)
		}
		items = append(items, item)
	}
	return items
}

// goTo makes the handler of an entry that takes the user to a route: it
// goes there and brings the main window to the front.
func goTo(opts MenuOptions, path string) func(*mygo.MenuItem, *mygo.Window) {
	return func(*mygo.MenuItem, *mygo.Window) {
		if opts.Navigate != nil {
			opts.Navigate(path)
		}
		if opts.FocusMain != nil {
			opts.FocusMain()
		}
	}
}
