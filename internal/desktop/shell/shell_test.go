package shell

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// fakeBackend is a backend with the facts a test wants the chrome to show.
type fakeBackend struct {
	offline bool
	status  Status
	err     error
	syncing *ui.Signal[bool]
	// refreshErr is what Refresh answers with; refreshCalls counts how
	// often the top bar's button asked for one, and refreshSteps is what the
	// sync it started reports before it ends.
	refreshErr   error
	refreshCalls int
	refreshSteps []Progress
}

func newFakeBackend() *fakeBackend {
	return &fakeBackend{syncing: ui.NewSignal(false)}
}

func (b *fakeBackend) IsOffline() bool                        { return b.offline }
func (b *fakeBackend) Status(context.Context) (Status, error) { return b.status, b.err }
func (b *fakeBackend) Syncing() ui.Reader[bool]               { return b.syncing }
func (b *fakeBackend) Refresh() (<-chan Progress, error) {
	b.refreshCalls++
	if b.refreshErr != nil {
		return nil, b.refreshErr
	}
	ch := make(chan Progress, len(b.refreshSteps))
	for _, p := range b.refreshSteps {
		ch <- p
	}
	close(ch)
	return ch, nil
}

// settle gives a NewAsync fetch, which runs on its own goroutine, a few
// frames to deliver its result to the main thread.
func settle(tt *ui.Tester) {
	for i := 0; i < 200; i++ {
		runtime.Gosched()
		tt.Frame()
	}
}

func TestSidebarHasFiveGroupsAndSeventeenEntries(t *testing.T) {
	want := []struct {
		group, path, title string
	}{
		{"今日", RouteHome, "首页"},
		{"今日", RouteToday, "今日决策"},
		{"今日", RouteReview, "每日复盘"},
		{"行情", RouteWatchlist, "自选股"},
		{"行情", RoutePools, "股票池"},
		{"行情", RouteChart, "K 线与指标"},
		{"行情", RouteBlocks, "板块"},
		{"行情", RouteTopics, "新闻热点"},
		{"选股", RouteMethods, "我的选股方法"},
		{"选股", RouteSelection, "信号筛选"},
		{"选股", RouteResearch, "AI 研究工作台"},
		{"选股", RouteAI, "AI 助手"},
		{"交易", RoutePositions, "持仓卖出"},
		{"交易", RouteSim, "模拟炒股"},
		{"系统", RouteUniverse, "证券主数据"},
		{"系统", RouteOps, "质量与验收"},
		{"系统", RouteSettings, "配置"},
	}
	if len(navGroups) != 5 {
		t.Fatalf("the sidebar has %d groups, want 5", len(navGroups))
	}
	if len(navItems) != len(want) {
		t.Fatalf("the sidebar has %d entries, want %d", len(navItems), len(want))
	}
	i := 0
	for _, g := range navGroups {
		for _, item := range g.Items {
			if i >= len(want) {
				t.Fatalf("the sidebar has more entries than %d", len(want))
			}
			w := want[i]
			if g.Title != w.group || item.Path != w.path || item.Title != w.title {
				t.Fatalf("entry %d is %s/%s/%q, want %s/%s/%q",
					i, g.Title, item.Path, item.Title, w.group, w.path, w.title)
			}
			if item.Icon == nil {
				t.Fatalf("entry %q has no icon", item.Title)
			}
			i++
		}
	}
}

func TestRouteTitleShowsTheCodeOfARoute(t *testing.T) {
	cases := map[string]string{
		RouteHome:       "首页",
		RouteToday:      "今日决策",
		"/index/000001": "指数详情 · 000001",
		RoutePositions:  "持仓卖出",
		RouteSettings:   "配置",
		"/stock/600519": "个股详情 · 600519",
		"/chart/000001": "K 线与指标 · 000001",
		"/nothing/here": "TongStock",
	}
	for path, want := range cases {
		if got := routeTitle(path); got != want {
			t.Errorf("routeTitle(%q) = %q, want %q", path, got, want)
		}
	}
}

func TestNavPathForKeepsTheChartEntryChosen(t *testing.T) {
	if got := navPathFor(RouteChart); got != RouteChart {
		t.Errorf("navPathFor(%q) = %q, want %q", RouteChart, got, RouteChart)
	}
	if got := navPathFor("/chart/600519"); got != RouteChart {
		t.Errorf("navPathFor of a stock's chart = %q, want %q", got, RouteChart)
	}
	if got := navPathFor("/stock/600519"); got != "" {
		t.Errorf("navPathFor of a stock = %q, want none", got)
	}
}

// The market snapshot page is not an entry of the sidebar: the entry that
// owns it is 质量与验收, where the page is entered from.
func TestNavPathForKeepsTheOpsEntryChosenForTheMarketSnapshot(t *testing.T) {
	if got := navPathFor(RouteMarket); got != RouteOps {
		t.Errorf("navPathFor(%q) = %q, want %q", RouteMarket, got, RouteOps)
	}
}

func TestShellShowsTheSidebarAndTheTopBar(t *testing.T) {
	backend := newFakeBackend()
	backend.status = Status{DataDate: "2026-12-18", Freshness: FreshnessOK}
	s := New(Options{Backend: backend})

	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	for _, want := range []string{
		"TongStock", "搜索股票",
		"今日决策", "持仓卖出", "模拟炒股", "我的选股方法", "信号筛选", "新闻热点",
		"AI 研究工作台", "自选股", "股票池", "K 线与指标", "板块", "证券主数据",
		"质量与验收", "配置",
		"数据日期 2026-12-18", "新鲜",
	} {
		if !tt.HasText(want) {
			t.Errorf("the shell does not show %q; texts %q", want, tt.Texts())
		}
	}
}

func TestShellShowsTheOfflineBanner(t *testing.T) {
	backend := newFakeBackend()
	backend.offline = true
	s := New(Options{Backend: backend})

	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if !tt.HasText("离线模式：当前只显示本地缓存，联网后重启可刷新") {
		t.Fatalf("the offline banner is missing; texts %q", tt.Texts())
	}
}

func TestShellHidesTheOfflineBannerWhenOnline(t *testing.T) {
	s := New(Options{Backend: newFakeBackend()})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if tt.HasText("离线模式") {
		t.Fatalf("the offline banner shows while online; texts %q", tt.Texts())
	}
}

func TestSidebarCollapsesBelowTheNarrowWidth(t *testing.T) {
	backend := newFakeBackend()
	backend.status = Status{DataDate: "2026-12-18", Freshness: FreshnessOK}
	s := New(Options{Backend: backend})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if !tt.HasText("持仓卖出") {
		t.Fatalf("the sidebar does not show its labels; texts %q", tt.Texts())
	}
	if !tt.HasText("数据日期 2026-12-18") {
		t.Fatalf("the top bar does not show the data date; texts %q", tt.Texts())
	}

	tt.Resize(NarrowWidth-40, 800)
	settle(tt)

	if tt.HasText("持仓卖出") {
		t.Fatalf("the sidebar keeps its labels in a narrow window; texts %q", tt.Texts())
	}
	// The data date drops its label and keeps the value, on one line.
	if !tt.HasText("2026-12-18") {
		t.Fatalf("the top bar lost the data date in a narrow window; texts %q", tt.Texts())
	}
	if tt.HasText("数据日期") {
		t.Fatalf("the top bar keeps the label of the data date in a narrow window; texts %q", tt.Texts())
	}
}

func TestSidebarEntryGoesToItsRoute(t *testing.T) {
	s := New(Options{Backend: newFakeBackend()})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if err := tt.Click("持仓卖出"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if got := s.Router().Path(); got != RoutePositions {
		t.Fatalf("the router shows %q, want %q", got, RoutePositions)
	}
}

func TestSearchGoesToTheStockRoute(t *testing.T) {
	s := New(Options{Backend: newFakeBackend()})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if err := tt.Focus("搜索股票"); err != nil {
		t.Fatal(err)
	}
	tt.Type("600519")
	tt.KeyPress(0, ui.KeyEnter)
	settle(tt)

	if got := s.Router().Path(); got != "/stock/600519" {
		t.Fatalf("the router shows %q, want %q", got, "/stock/600519")
	}
	if rect, ok := tt.Find("个股详情 · 600519"); ok && rect.Y < TopBarHeight {
		t.Fatalf("the top bar shows the route title at y=%v; texts %q", rect.Y, tt.Texts())
	}
}

func TestTheTopBarShowsNoRouteTitle(t *testing.T) {
	s := New(Options{Backend: newFakeBackend()})
	s.Register(RouteStock, func(code string) {
		ui.Text("股票页面的内容")
	})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	s.Navigate("/stock/600519")
	settle(tt)

	if !tt.HasText("股票页面的内容") {
		t.Fatalf("the page did not show; texts %q", tt.Texts())
	}
	// The route's title is the accessible name of the page, which stands
	// below the top bar; the bar itself does not show it.
	if rect, ok := tt.Find("个股详情 · 600519"); ok && rect.Y < TopBarHeight {
		t.Fatalf("the top bar shows the route title at y=%v; texts %q", rect.Y, tt.Texts())
	}
}

func TestSearchWithoutACodeShowsAnErrorBesideTheBox(t *testing.T) {
	s := New(Options{Backend: newFakeBackend()})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if err := tt.Focus("搜索股票"); err != nil {
		t.Fatal(err)
	}
	tt.KeyPress(0, ui.KeyEnter)
	settle(tt)

	if !tt.HasText("请输入股票代码或名称") {
		t.Fatalf("the search box shows no error; texts %q", tt.Texts())
	}
	if got := s.Router().Path(); got != RouteHome {
		t.Fatalf("the router shows %q, want %q", got, RouteHome)
	}
}

func TestSidebarShowsTheUrgentActionsBadge(t *testing.T) {
	backend := newFakeBackend()
	backend.status = Status{DataDate: "2026-12-18", Freshness: FreshnessOK, UrgentActions: 3}
	s := New(Options{Backend: backend})

	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if !tt.HasText("紧急动作 3") {
		t.Fatalf("the sidebar shows no badge; texts %q", tt.Texts())
	}
}

func TestSidebarShowsNoBadgeWithoutUrgentActions(t *testing.T) {
	backend := newFakeBackend()
	backend.status = Status{DataDate: "2026-12-18", Freshness: FreshnessOK}
	s := New(Options{Backend: backend})

	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if tt.HasText("紧急动作") {
		t.Fatalf("the sidebar shows a badge without urgent actions; texts %q", tt.Texts())
	}
}

func TestSidebarShowsTheDotOfARunningSync(t *testing.T) {
	backend := newFakeBackend()
	backend.syncing.Set(true)
	s := New(Options{Backend: backend})

	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if _, ok := tt.AccessNamed("同步中"); !ok {
		t.Fatalf("the sidebar shows no dot of a running sync")
	}
}

func TestThePagesArePlaceholdersUntilTheyAreMounted(t *testing.T) {
	s := New(Options{Backend: newFakeBackend()})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if !tt.HasText("页面内容尚未接入。") {
		t.Fatalf("the page shows no placeholder; texts %q", tt.Texts())
	}
}

func TestAMountedPageReplacesThePlaceholder(t *testing.T) {
	s := New(Options{Backend: newFakeBackend()})
	s.Register(RouteHome, func(code string) {
		ui.Text("首页的真实内容")
	})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if !tt.HasText("首页的真实内容") {
		t.Fatalf("the mounted page does not show; texts %q", tt.Texts())
	}
	if tt.HasText("页面内容尚未接入。") {
		t.Fatalf("the placeholder is still there; texts %q", tt.Texts())
	}
}

func TestTheKeyboardGoesBackAndForward(t *testing.T) {
	s := New(Options{Backend: newFakeBackend()})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if err := tt.Click("持仓卖出"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := s.Router().Path(); got != RoutePositions {
		t.Fatalf("the router shows %q, want %q", got, RoutePositions)
	}

	// The router binds the brackets with Command on macOS, and the
	// arrows with Alt elsewhere (ui/router.go:1148).
	back, forward := ui.KeyLeft, ui.KeyRight
	mods := ui.Alt
	if runtime.GOOS == "darwin" {
		back, forward = ui.KeyBracketLeft, ui.KeyBracketRight
		mods = ui.Super
	}

	tt.KeyPress(mods, back)
	settle(tt)
	if got := s.Router().Path(); got != RouteHome {
		t.Fatalf("after going back the router shows %q, want %q", got, RouteHome)
	}

	tt.KeyPress(mods, forward)
	settle(tt)
	if got := s.Router().Path(); got != RoutePositions {
		t.Fatalf("after going forward the router shows %q, want %q", got, RoutePositions)
	}
}

func TestTheTopBarGoesBackToThePageBefore(t *testing.T) {
	s := New(Options{Backend: newFakeBackend()})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	// A stock opened from a list leaves the sidebar with no entry chosen:
	// the top bar's button is then the way back.
	s.Navigate("/stock/600519")
	settle(tt)
	if got := s.Router().Path(); got != "/stock/600519" {
		t.Fatalf("the router shows %q, want the stock page", got)
	}

	if err := tt.Click("← 返回"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := s.Router().Path(); got != RouteHome {
		t.Fatalf("after going back the router shows %q, want %q", got, RouteHome)
	}
}

func TestTheKeyboardMovesBetweenTheEntries(t *testing.T) {
	s := New(Options{Backend: newFakeBackend()})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if err := tt.Focus("模拟炒股"); err != nil {
		t.Fatal(err)
	}
	tt.KeyPress(0, ui.KeyUp)
	tt.KeyPress(0, ui.KeyEnter)
	settle(tt)

	if got := s.Router().Path(); got != RoutePositions {
		t.Fatalf("the router shows %q, want %q", got, RoutePositions)
	}
}

func TestTheEntriesAreOptionsOfAList(t *testing.T) {
	s := New(Options{Backend: newFakeBackend()})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	all := tt.AccessAll()
	optionRole := -1
	chosen := 0
	for _, info := range all {
		if info.Selected {
			optionRole = int(info.Role)
			chosen++
			if info.Name != "首页" {
				t.Fatalf("the entry marked as chosen is %q, want %q", info.Name, "首页")
			}
		}
	}
	if chosen != 1 {
		t.Fatalf("%d entries are marked as chosen, want 1", chosen)
	}
	options := 0
	for _, info := range all {
		if int(info.Role) == optionRole {
			options++
		}
	}
	if options != len(navItems) {
		t.Fatalf("the sidebar has %d entries for assistive technology, want %d", options, len(navItems))
	}
}

func TestTheCollapsedEntryShowsItsNameInATooltip(t *testing.T) {
	s := New(Options{Backend: newFakeBackend()})
	tt := ui.NewTester(s.View(), 1000, 700)
	settle(tt)

	// The sidebar is an icon column now; the entry of 每日复盘 is the
	// third one, under the entries of 首页 and 今日决策.
	tt.MoveTo(ui.Point{X: 25, Y: 131})
	tt.Advance(2 * time.Second)
	settle(tt)

	if !tt.HasText("每日复盘") {
		t.Fatalf("the collapsed entry shows no tooltip; texts %q", tt.Texts())
	}
}

func TestTheStatusThatCannotBeReadLeavesTheBadgesAway(t *testing.T) {
	backend := newFakeBackend()
	backend.err = context.DeadlineExceeded
	s := New(Options{Backend: backend})

	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if !tt.HasText("数据状态读取失败") {
		t.Fatalf("the top bar shows no error; texts %q", tt.Texts())
	}
	if tt.HasText("紧急动作") {
		t.Fatalf("the sidebar shows a badge of a state it cannot read; texts %q", tt.Texts())
	}
}

func TestReduceMotionMakesThePagesReplaceEachOtherAtOnce(t *testing.T) {
	s := New(Options{Backend: newFakeBackend()})
	tt := ui.NewTesterWith(s.View(), 1280, 800, ui.TesterOptions{
		Preferences: ui.Preferences{ReduceMotion: true},
	})
	settle(tt)

	if got := s.Router().Transition; got != ui.PageNone {
		t.Fatalf("the router's transition is %v, want %v", got, ui.PageNone)
	}
}

func TestCmdOrCtrlKOpensThePalette(t *testing.T) {
	old := paletteOpenerFn()
	defer SetPaletteOpener(old)
	calls := 0
	SetPaletteOpener(func(query string) {
		calls++
		if query != "" {
			t.Errorf("the shortcut passed %q, want an empty query", query)
		}
	})

	s := New(Options{Backend: newFakeBackend()})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	tt.KeyPress(ui.Cmd, ui.KeyK)
	settle(tt)
	if calls != 1 {
		t.Fatalf("the palette was opened %d times, want 1", calls)
	}
}

func TestRouteChangesAreRecordedAsRecentVisits(t *testing.T) {
	old := recentRecorderFn()
	defer SetRecentRecorder(old)
	var visits []string
	SetRecentRecorder(func(route, code string) { visits = append(visits, route+":"+code) })

	s := New(Options{Backend: newFakeBackend()})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if len(visits) != 1 || visits[0] != RouteHome+":" {
		t.Fatalf("the start route was not recorded: %q", visits)
	}
	if err := tt.Click("持仓卖出"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(visits) != 2 || visits[1] != RoutePositions+":" {
		t.Fatalf("the new route was not recorded: %q", visits)
	}
}

func TestTopBarButtonOpensThePalette(t *testing.T) {
	old := paletteOpenerFn()
	defer SetPaletteOpener(old)
	calls := 0
	SetPaletteOpener(func(string) { calls++ })

	s := New(Options{Backend: newFakeBackend()})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if err := tt.Click("搜索 / 命令"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if calls != 1 {
		t.Fatalf("the palette was opened %d times, want 1", calls)
	}
}

func TestThePagesSlideWhenTheDesktopAllowsTheMotion(t *testing.T) {
	s := New(Options{Backend: newFakeBackend()})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if got := s.Router().Transition; got != ui.PageAuto {
		t.Fatalf("the router's transition is %v, want %v", got, ui.PageAuto)
	}
}

func TestTheTopBarOffersTheRefreshAndTheLastRefreshTime(t *testing.T) {
	backend := newFakeBackend()
	backend.status = Status{DataDate: "2026-12-18", Freshness: FreshnessOK, RefreshedAt: "15:04"}
	s := New(Options{Backend: backend})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	for _, want := range []string{"刷新数据", "数据日期 2026-12-18 · 刷新 15:04"} {
		if !tt.HasText(want) {
			t.Errorf("the top bar does not show %q; texts %q", want, tt.Texts())
		}
	}

	if err := tt.Click("刷新数据"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if backend.refreshCalls != 1 {
		t.Fatalf("刷新数据 started %d refreshes, want 1", backend.refreshCalls)
	}
}

// TestTheTopBarSaysTheDateAndTheRefreshInOneLine checks that the date of the
// data and the time it was last refreshed are one statement, not two clocks
// beside each other, and that a date with no refresh stays a date alone.
func TestTheTopBarSaysTheDateAndTheRefreshInOneLine(t *testing.T) {
	backend := newFakeBackend()
	backend.status = Status{DataDate: "2026-12-18", Freshness: FreshnessOK}
	s := New(Options{Backend: backend})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if !tt.HasText("数据日期 2026-12-18") {
		t.Fatalf("the top bar does not show the data date; texts %q", tt.Texts())
	}
	if tt.HasText("刷新 ") {
		t.Fatalf("the top bar says a refresh nothing has done; texts %q", tt.Texts())
	}

	// A refresh on a later day keeps its own date: the clock alone would
	// read as if today's data were in.
	backend.status = Status{DataDate: "2026-12-18", Freshness: FreshnessOK, RefreshedAt: "12-24 09:20"}
	s.Refresh()
	settle(tt)
	if !tt.HasText("数据日期 2026-12-18 · 刷新 12-24 09:20") {
		t.Fatalf("the top bar does not date the refresh of an earlier day; texts %q", tt.Texts())
	}
	if tt.HasText("上次刷新") {
		t.Fatalf("the top bar says the refresh twice; texts %q", tt.Texts())
	}
}

func TestTheRefreshIsDisabledWhileASyncRuns(t *testing.T) {
	backend := newFakeBackend()
	backend.syncing.Set(true)
	s := New(Options{Backend: backend})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	// The button is there but takes no click while the sync runs.
	_ = tt.Click("刷新数据")
	settle(tt)
	if backend.refreshCalls != 0 {
		t.Fatalf("刷新数据 started %d refreshes while syncing, want 0", backend.refreshCalls)
	}
}

func TestAFailedRefreshIsSaidUnderTheBar(t *testing.T) {
	backend := newFakeBackend()
	backend.refreshErr = errors.New("离线模式下不能刷新数据；请联网后重启桌面端")
	s := New(Options{Backend: backend})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if err := tt.Click("刷新数据"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if !tt.HasText("刷新失败：离线模式下不能刷新数据；请联网后重启桌面端") {
		t.Fatalf("the top bar shows no reason for the failed refresh; texts %q", tt.Texts())
	}
}

func TestTheChromeAsksAgainWhenASyncEnds(t *testing.T) {
	backend := newFakeBackend()
	backend.status = Status{DataDate: "2026-12-18", Freshness: FreshnessOK}
	s := New(Options{Backend: backend})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if tt.HasText("上次刷新") {
		t.Fatalf("the top bar shows a last refresh before anything refreshed; texts %q", tt.Texts())
	}

	backend.syncing.Set(true)
	settle(tt)
	backend.status = Status{DataDate: "2026-12-18", Freshness: FreshnessOK, RefreshedAt: "15:04"}
	backend.syncing.Set(false)
	settle(tt)

	if !tt.HasText("数据日期 2026-12-18 · 刷新 15:04") {
		t.Fatalf("the top bar did not ask again when the sync ended; texts %q", tt.Texts())
	}
}

// TestTheTopBarClearsTheRefreshLineWhenItEnds checks that a finished refresh
// does not leave a second "刷新完成" banner under the bar; the refreshed-at
// time remains in the compact data status line.
func TestTheTopBarClearsTheRefreshLineWhenItEnds(t *testing.T) {
	backend := newFakeBackend()
	backend.status = Status{DataDate: "2026-12-23", Freshness: FreshnessOK, RefreshedAt: "12:14"}
	backend.refreshSteps = []Progress{
		{Done: 300, Total: 1200, Message: "日线 300/1200"},
		{Message: "初始化完成：行情基准已是最新（2026-12-23）", Ended: true},
	}
	s := New(Options{Backend: backend})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if err := tt.Click("刷新数据"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	// A successful refresh gives the status line back to the data date and
	// refreshed-at time instead of leaving a completion message below it.
	if tt.HasText("刷新完成") || tt.HasText("初始化完成：行情基准已是最新（2026-12-23）") {
		t.Fatalf("the top bar keeps a completion banner after refresh; texts %q", tt.Texts())
	}
	if tt.HasText("同步中 300/1200（25%）") {
		t.Fatalf("the top bar keeps a progress of a refresh that ended; texts %q", tt.Texts())
	}
	if !tt.HasText("数据日期 2026-12-23 · 刷新 12:14") {
		t.Fatalf("the top bar loses the compact data status after refresh; texts %q", tt.Texts())
	}
}

// TestTheTopBarDatesAnIntradayBarAsIntraday checks that the date of a bar that
// is still being formed is marked: the bar never passes a half day off as a
// close.
func TestTheTopBarDatesAnIntradayBarAsIntraday(t *testing.T) {
	backend := newFakeBackend()
	backend.status = Status{DataDate: "2026-12-24", Intraday: true, Freshness: FreshnessOK, RefreshedAt: "12:31"}
	s := New(Options{Backend: backend})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	if !tt.HasText("数据日期 2026-12-24（盘中） · 刷新 12:31") {
		t.Fatalf("the top bar does not mark the intraday bar; texts %q", tt.Texts())
	}
}

func TestDataProgressText(t *testing.T) {
	cases := []struct {
		done, total int
		want        string
	}{
		{0, 0, "正在同步数据…"},
		{1, 4, "同步中 1/4（25%）"},
		{5200, 5200, "同步中 5200/5200（100%）"},
	}
	for _, c := range cases {
		if got := dataProgressText(c.done, c.total); got != c.want {
			t.Errorf("dataProgressText(%d, %d) = %q, want %q", c.done, c.total, got, c.want)
		}
	}
}
