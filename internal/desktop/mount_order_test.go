package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// The writable 自选股 and 股票池 pages carry their own write paths. The
// generic list page of the same routes is mounted before them, so the
// order of the mounts decides which page a route shows: this pins that
// the writable ones are the ones the user gets (P8).
func TestTheWritablePagesAreTheOnesTheRoutesShow(t *testing.T) {
	sh, tt := fullyMountedShell(t)

	sh.Navigate(shell.RouteWatchlist)
	settle(tt)
	if !tt.HasText("筛选与操作") {
		t.Errorf("the watchlist route does not show the writable page; texts %q", tt.Texts())
	}

	sh.Navigate(shell.RoutePools)
	settle(tt)
	if !tt.HasText("新建股票池") {
		t.Errorf("the pools route does not show the writable page; texts %q", tt.Texts())
	}
}

// Every route of the shell shows a real page: the sidebar's entries, the
// ones the rows drill into and the research detail a research id opens.
func TestEveryRouteOfTheShellShowsARealPage(t *testing.T) {
	sh, tt := fullyMountedShell(t)
	for _, path := range []string{
		shell.RouteHome,
		shell.RouteToday,
		shell.RoutePositions,
		shell.RouteHoldings,
		shell.RouteMethods,
		shell.RouteSelection,
		shell.RouteWatchlist,
		shell.RoutePools,
		shell.RouteChart,
		shell.RouteMarket,
		shell.RouteBlocks,
		shell.RouteUniverse,
		shell.RouteTopics,
		shell.RouteResearch,
		shell.RouteOps,
		"/research/r-1",
		"/stock/600519",
		"/chart/600519",
		"/index/000001",
	} {
		sh.Navigate(path)
		settle(tt)
		if got := sh.Router().Path(); got != path {
			t.Errorf("the route %s does not exist; the shell shows %s", path, got)
			continue
		}
		if tt.HasText("页面内容尚未接入。") {
			t.Errorf("%s is still a placeholder; texts %q", path, tt.Texts())
		}
	}
}

// The shell fits a window of 1000px: the sidebar folds and the title of
// the route stays inside the window on every page.
func TestTheShellFitsANarrowWindow(t *testing.T) {
	sh, tt := fullyMountedShell(t)
	tt.Resize(1000, 800)
	settle(tt)

	for _, nav := range shell.NavItems() {
		sh.Navigate(nav.Path)
		settle(tt)
		rect, ok := tt.Find(nav.Title)
		if !ok {
			t.Errorf("%s (%s) has no title in the top bar; texts %q", nav.Title, nav.Path, tt.Texts())
			continue
		}
		if rect.X < 0 || rect.X+rect.W > 1000 {
			t.Errorf("the title of %s does not fit the window of 1000px: %+v", nav.Title, rect)
		}
	}
}

// fakeOffline is a service that knows the kernel runs on cached data only.
type fakeOffline struct{ offline bool }

func (f fakeOffline) IsOffline() bool { return f.offline }

// A page says that it shows cached data only when the kernel is offline,
// and says nothing when it is online.
func TestTheOfflineBannerFollowsTheKernel(t *testing.T) {
	off := ui.NewTester(func() { OfflineBanner(fakeOffline{offline: true}) }, 1280, 800)
	settle(off)
	if !off.HasText("离线模式") {
		t.Errorf("the page does not say that it is offline; texts %q", off.Texts())
	}

	on := ui.NewTester(func() { OfflineBanner(fakeOffline{offline: false}) }, 1280, 800)
	settle(on)
	if on.HasText("离线模式") {
		t.Errorf("the page says that it is offline while it is not; texts %q", on.Texts())
	}
}
