package desktop

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// menuItem returns the item of a menu with the given label.
func menuItem(t *testing.T, menu *mygo.Menu, label string) *mygo.MenuItem {
	t.Helper()
	for _, item := range menu.Items() {
		if item.Label == label {
			return item
		}
	}
	t.Fatalf("菜单里没有 %q 这一项", label)
	return nil
}

func TestBuildMenuIsFileGoWindowHelp(t *testing.T) {
	items := BuildMenu(MenuOptions{}).Items()
	if len(items) != 5 {
		t.Fatalf("菜单栏应是 5 项（应用菜单 / 文件 / 前往 / 窗口 / 帮助），实际 %d 项", len(items))
	}
	if items[0].Role != mygo.RoleAppMenu {
		t.Errorf("第一项应是应用菜单，实际 %q", items[0].Role)
	}
	if items[1].Label != "文件" {
		t.Errorf("第二项应是「文件」，实际 %q", items[1].Label)
	}
	if items[2].Label != "前往" {
		t.Errorf("第三项应是「前往」，实际 %q", items[2].Label)
	}
	if items[3].Role != mygo.RoleWindowMenu {
		t.Errorf("第四项应是窗口菜单，实际 %q", items[3].Role)
	}
	if items[4].Label != "帮助" {
		t.Errorf("第五项应是「帮助」，实际 %q", items[4].Label)
	}
}

func TestBuildMenuGoMenuHoldsTheSidebarEntries(t *testing.T) {
	navs := shell.NavItems()
	if len(navs) != 15 {
		t.Fatalf("侧栏应是 15 个导航项，实际 %d 个", len(navs))
	}
	items := menuItem(t, BuildMenu(MenuOptions{}), "前往").Submenu
	if len(items) != len(navs) {
		t.Fatalf("前往菜单应是 %d 项，实际 %d 项", len(navs), len(items))
	}
	for i, nav := range navs {
		if items[i].Label != nav.Title {
			t.Errorf("前往菜单第 %d 项应是 %q，实际 %q", i+1, nav.Title, items[i].Label)
		}
	}
}

func TestBuildMenuGoItemTakesTheUserThere(t *testing.T) {
	var path string
	goMenu := menuItem(t, BuildMenu(MenuOptions{Navigate: func(p string) { path = p }}), "前往")
	for _, item := range goMenu.Submenu {
		item.Click(item, nil)
	}
	if path != shell.RouteSettings {
		t.Errorf("点击「前往」的最后一项应到 %q，实际 %q", shell.RouteSettings, path)
	}
}

func TestBuildMenuFileMenuSearchesAndOpensTheChartWindow(t *testing.T) {
	opened := false
	searched := ""
	file := menuItem(t, BuildMenu(MenuOptions{
		OpenChartWindow: func() { opened = true },
		OpenPalette:     func(query string) { searched = query },
	}), "文件")
	if len(file.Submenu) != 2 {
		t.Fatalf("文件菜单应有 2 项，实际 %d 项", len(file.Submenu))
	}
	if file.Submenu[0].Label != "搜索…" || file.Submenu[0].Accelerator != "CmdOrCtrl+K" {
		t.Errorf("文件菜单第一项应是「搜索… CmdOrCtrl+K」，实际 %q / %q", file.Submenu[0].Label, file.Submenu[0].Accelerator)
	}
	if file.Submenu[1].Label != "在独立窗口打开 K 线" {
		t.Errorf("文件菜单第二项应是「在独立窗口打开 K 线」，实际 %q", file.Submenu[1].Label)
	}
	file.Submenu[0].Click(file.Submenu[0], nil)
	if searched != "" {
		t.Errorf("菜单搜索传入了 %q，应为空", searched)
	}
	file.Submenu[1].Click(file.Submenu[1], nil)
	if !opened {
		t.Error("文件菜单没有打开 K 线的独立窗口")
	}
}

func TestBuildTrayMenuIsTodayPositionsQuit(t *testing.T) {
	items := BuildTrayMenu(MenuOptions{}).Items()
	if len(items) != 3 {
		t.Fatalf("托盘应是 3 项（今日决策 / 持仓卖出 / 退出），实际 %d 项", len(items))
	}
	if items[0].Label != "今日决策" {
		t.Errorf("托盘第一项应是「今日决策」，实际 %q", items[0].Label)
	}
	if items[1].Label != "持仓卖出" {
		t.Errorf("托盘第二项应是「持仓卖出」，实际 %q", items[1].Label)
	}
	if items[2].Role != mygo.RoleQuit {
		t.Errorf("托盘第三项应是退出，实际 %q", items[2].Role)
	}
}

func TestBuildTrayMenuGoesToTheRouteAndShowsTheMainWindow(t *testing.T) {
	var path string
	focused := false
	items := BuildTrayMenu(MenuOptions{
		Navigate:  func(p string) { path = p },
		FocusMain: func() { focused = true },
	}).Items()

	items[0].Click(items[0], nil)
	if path != shell.RouteToday {
		t.Errorf("托盘的「今日决策」应到 %q，实际 %q", shell.RouteToday, path)
	}
	if !focused {
		t.Error("托盘的「今日决策」没有把主窗口带到前面")
	}

	items[1].Click(items[1], nil)
	if path != shell.RoutePositions {
		t.Errorf("托盘的「持仓卖出」应到 %q，实际 %q", shell.RoutePositions, path)
	}
}
