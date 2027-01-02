package desktop

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/dailyreview"
	"github.com/sjzsdu/tongstock/internal/dashboard"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/internal/positiondecision"
	"github.com/sjzsdu/tongstock/internal/selection"
	"github.com/sjzsdu/tongstock/pkg/stockpool"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// fakeDashboardService is what the 决策 pages of the shell read, beside
// what the shell's other pages read: the day's dashboard read model and
// the decisions of the last run.
type fakeDashboardService struct {
	*fakeShellService
	today *dashboard.Today
	queue SellQueue
}

func (f *fakeDashboardService) Today(context.Context) (*dashboard.Today, error) {
	return f.today, nil
}

func (f *fakeDashboardService) SellQueue(context.Context) (SellQueue, error) { return f.queue, nil }

// sampleQueue is the decisions the 持仓卖出 page reads.
func sampleQueue() SellQueue {
	return SellQueue{Run: positiondecision.Run{
		ID: "run-1", RunHash: "hash-1", EngineVersion: "v4", SnapshotDate: "2026-12-16",
		Decisions: []SellDecision{{
			Code: "600519", Name: "贵州茅台", Action: "reduce", Priority: "high",
			Quantity: 100, Cost: 1400, CurrentPrice: 1500, ReturnPct: 12.5,
			Inferred: true, Executable: true, SnapshotID: "snap-1", MethodID: "m-1",
			Facts:           []positiondecision.Fact{{Detail: "跌破 20 日线"}},
			CounterEvidence: []string{"量能未放大"},
			Explanation:     "减仓一半，跌破 20 日线且量能未放大。",
		}},
	}, Note: "最新一次持仓决策运行"}
}

// fullyMountedShell mounts every page the desktop mounts, the way main.go does:
// the routes of the sidebar are all real pages, none a placeholder.
func fullyMountedShell(t *testing.T) (*shell.Shell, *ui.Tester) {
	t.Helper()
	svc := &fakeExtra{fakeDashboardService: &fakeDashboardService{
		fakeShellService: &fakeShellService{stock: sampleStock(), pages: &fakePages{page: samplePage()}},
		today:            sampleToday(),
		queue:            sampleQueue(),
	}}
	sh := shell.New(shell.Options{})
	MountShellPages(sh, svc, &fakeOpener{})
	MountListPages(sh, svc)
	MountExtraPages(sh, svc)
	MountActionPages(sh, svc)
	MountHomePages(sh, svc)
	MountDashboardPages(sh, svc, &fakeSync{})
	MountResearchPages(sh, svc)
	MountReviewPages(sh, svc)
	MountSimPages(sh, svc)
	MountAIPages(sh, &fakeAI{avail: true})
	// The configuration page is editable, as cmd/tongstock-desktop
	// registers it after the dashboard pages.
	sh.Register(shell.RouteSettings, SettingsPage(&fakeSettings{view: sampleSettingsView()}))
	tt := ui.NewTester(sh.View(), 1280, 800)
	settle(tt)
	return sh, tt
}

// fullyMountedShellWithAI mounts every page, including the AI’s, with
// the assistant the caller supplies.
func fullyMountedShellWithAI(t *testing.T, ai AIService) (*shell.Shell, *ui.Tester) {
	t.Helper()
	svc := &fakeExtra{fakeDashboardService: &fakeDashboardService{
		fakeShellService: &fakeShellService{stock: sampleStock(), pages: &fakePages{page: samplePage()}},
		today:            sampleToday(),
		queue:            sampleQueue(),
	}}
	sh := shell.New(shell.Options{})
	MountShellPages(sh, svc, &fakeOpener{})
	MountListPages(sh, svc)
	MountExtraPages(sh, svc)
	MountActionPages(sh, svc)
	MountHomePages(sh, svc)
	MountDashboardPages(sh, svc, &fakeSync{})
	MountResearchPages(sh, svc)
	MountReviewPages(sh, svc)
	MountSimPages(sh, svc)
	MountAIPages(sh, ai)
	sh.Register(shell.RouteSettings, SettingsPage(&fakeSettings{view: sampleSettingsView()}))
	tt := ui.NewTester(sh.View(), 1280, 800)
	settle(tt)
	return sh, tt
}

// fakeExtra is the function service the remaining pages read and write: the
// writable watchlist and pools, the market snapshots, the blocks, the news
// topics, the quality gates and the two runs of the daily chain. Everything
// answers with an empty, successful result, which is what the pages render
// as their empty state.
type fakeExtra struct{ *fakeDashboardService }

func (f *fakeExtra) AddWatchlist(code, name, group, note string) (watchlist.WatchlistStock, error) {
	return watchlist.WatchlistStock{Code: code, Name: name, Group: group, Note: note}, nil
}

func (f *fakeExtra) RemoveWatchlist(string) error              { return nil }
func (f *fakeExtra) UpdateWatchlistNote(string, string) error  { return nil }
func (f *fakeExtra) UpdateWatchlistGroup(string, string) error { return nil }
func (f *fakeExtra) AddWatchlistGroup(string) error            { return nil }
func (f *fakeExtra) RenameWatchlistGroup(string, string) error { return nil }
func (f *fakeExtra) DeleteWatchlistGroup(string) (int, error)  { return 0, nil }

func (f *fakeExtra) SavePool(in PoolInput) (stockpool.StockPool, error) {
	return stockpool.StockPool{ID: in.ID, Name: in.Name}, nil
}
func (f *fakeExtra) DeletePool(string) error { return nil }
func (f *fakeExtra) PoolDetail(string) (PoolDetail, error) {
	return PoolDetail{}, nil
}

func (f *fakeExtra) MarketSnapshots(context.Context, string) ([]MarketSnapshotRow, error) {
	return nil, nil
}
func (f *fakeExtra) BuildSnapshot(context.Context, string) (SnapshotResult, error) {
	return SnapshotResult{}, nil
}
func (f *fakeExtra) FreezeSnapshot(context.Context, string) (SnapshotResult, error) {
	return SnapshotResult{}, nil
}
func (f *fakeExtra) BuildFeatures(context.Context, string) (ActionResult, error) {
	return ActionResult{}, nil
}

func (f *fakeExtra) BlockSummaries(string) ([]BlockSummary, error) { return nil, nil }
func (f *fakeExtra) BlockDetail(string, string) (BlockDetail, error) {
	return BlockDetail{}, nil
}
func (f *fakeExtra) BlocksOfStock(string) ([]BlockMemberRow, error) { return nil, nil }
func (f *fakeExtra) SearchBlocks(string) ([]BlockChoice, error)     { return nil, nil }

func (f *fakeExtra) Universe(string, string) (UniverseView, error) { return UniverseView{}, nil }

// NewsPage is the media stream of the 新闻热点 page: the fake answers with
// an empty stream, which is what the page renders as its empty state.
func (f *fakeExtra) NewsPage(context.Context, NewsFeedQuery) (NewsPageView, error) {
	return NewsPageView{}, nil
}

func (f *fakeExtra) QualityVerify(context.Context) ([]GateRow, error)    { return nil, nil }
func (f *fakeExtra) Acceptance(context.Context) ([]AcceptanceRow, error) { return nil, nil }
func (f *fakeExtra) RunSelection(context.Context) (ActionResult, error)  { return ActionResult{}, nil }
func (f *fakeExtra) RunPositionDecision(context.Context) (ActionResult, error) {
	return ActionResult{}, nil
}
func (f *fakeExtra) SeedMethods() (<-chan SyncProgress, error) {
	ch := make(chan SyncProgress)
	close(ch)
	return ch, nil
}

// 每日复盘页面的替身：空记录，写入一律成功。
func (f *fakeExtra) ReviewRecord(context.Context, string) (ReviewView, error) {
	return ReviewView{Date: "2026-12-16", Horizons: []int{1, 3, 5, 10, 20}}, nil
}
func (f *fakeExtra) AddReviewStock(_ context.Context, date, code string, price float64, note string) (dailyreview.Stock, error) {
	return dailyreview.Stock{Date: date, Code: code, AddedPrice: price, Note: note}, nil
}
func (f *fakeExtra) RemoveReviewStock(context.Context, string, string) error { return nil }
func (f *fakeExtra) ImportReviewCandidates(_ context.Context, date string) (ReviewImportResult, error) {
	return ReviewImportResult{Date: date, Message: "已导入 0 只"}, nil
}
func (f *fakeExtra) SetReviewHorizons(context.Context, string) error { return nil }

// TestEverySidebarRouteShowsARealPage walks the sidebar's nine entries and
// the routes the tray and the 前往 menu point at: none may land on the
// placeholder the shell shows for a route no page is mounted on (review
// round 1, B1).
func TestEverySidebarRouteShowsARealPage(t *testing.T) {
	sh, tt := fullyMountedShell(t)

	for _, nav := range shell.NavItems() {
		sh.Navigate(nav.Path)
		settle(tt)
		if tt.HasText("页面内容尚未接入。") {
			t.Errorf("%s (%s) 仍是占位页；texts %q", nav.Title, nav.Path, tt.Texts())
		}
	}
}

// TestTheDefaultRouteIsTheHomePage pins what the shell opens on.
func TestTheDefaultRouteIsTheHomePage(t *testing.T) {
	sh, tt := fullyMountedShell(t)

	if got := sh.Router().Path(); got != shell.RouteHome {
		t.Fatalf("the shell opens on %q, want %q", got, shell.RouteHome)
	}
	if !tt.HasText("主要指数") {
		t.Fatalf("the shell does not open on the home page; texts %q", tt.Texts())
	}
}

// TestTheTodayPageLeadsWithTheStateOfTheDay pins what the first screen
// says: the state of the day in one line, then the data, the methods, the
// candidates and the positions, and then the table of the candidates. The
// page is read from top to bottom, so the order matters as much as the words.
func TestTheTodayPageLeadsWithTheStateOfTheDay(t *testing.T) {
	tt := ui.NewTester(func() { TodayPage(&fakeData{today: sampleToday()}, &fakeSync{}, nil)("") }, 1280, 800)
	settle(tt)

	for _, want := range []string{
		"今天有 1 个候选，其中 1 个可买入",
		"数据日期 2026-12-16",
		"正常",
		"数据", "2026-12-16",
		"方法", "3 验证 · 2 观察",
		"候选", "1 个",
		"持仓", "2 只",
		"今日候选 · 1 个（1 个可买入）",
		"排名", "代码", "动作", "得分", "买入窗口", "仓位上限", "数据日期",
		"#1", "000001",
	} {
		if !tt.HasText(want) {
			t.Errorf("the today page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

// TestTheTodayPageSaysWhyItHasNothingToShow checks that a day with
// nothing to show says why in the first band itself, and offers the next
// step: the user must not have to read three tiles to find out what is
// missing.
func TestTheTodayPageSaysWhyItHasNothingToShow(t *testing.T) {
	today := sampleToday()
	today.Selection = nil
	today.Empty = dashboard.EmptyState{
		Reason:  dashboard.ReasonNoVerifiedMethods,
		Title:   "还没有通过验证的方法",
		Message: "方法库里有 3 个方法，但没有一个通过验证门槛（其中 3 个被拒绝）。",
		Actions: []dashboard.Action{{Kind: dashboard.ActionSeedMethods, Label: "载入内置示例方法", Primary: true}},
	}
	today.Brief = dashboard.Brief{
		Title:   "还没有通过验证的方法",
		Detail:  today.Empty.Message,
		Tone:    dashboard.BriefAttention,
		Actions: today.Empty.Actions,
	}
	tt := ui.NewTester(func() { TodayPage(&fakeData{today: today}, &fakeSync{}, nil)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("还没有通过验证的方法") {
		t.Fatalf("the page does not lead with the state; texts %q", tt.Texts())
	}
	if !tt.HasText("方法库里有 3 个方法，但没有一个通过验证门槛（其中 3 个被拒绝）。") {
		t.Fatalf("the page does not say what is missing; texts %q", tt.Texts())
	}
	if !tt.HasText("载入内置示例方法") {
		t.Fatalf("the page does not offer the next step; texts %q", tt.Texts())
	}
}

// TestTheTodayPageStartsTheSyncTheBriefAsksFor checks that the button
// the read model names really starts the work: a day that says
// 「现在同步行情」 must not leave the user with a button that does nothing.
func TestTheTodayPageStartsTheSyncTheBriefAsksFor(t *testing.T) {
	today := sampleToday()
	today.Selection = nil
	today.Empty = dashboard.EmptyState{
		Reason:  dashboard.ReasonDataNotSynced,
		Title:   "行情数据尚未就绪",
		Message: "库内最新交易日 2026-12-21 尚未构建快照（最近快照 2026-12-18）",
		Actions: []dashboard.Action{
			{Kind: dashboard.ActionSync, Label: "现在同步行情", Primary: true},
			{Kind: dashboard.ActionResearch, Label: "先了解方法机制"},
		},
	}
	today.Brief = dashboard.Brief{
		Title:   "行情数据未就绪",
		Detail:  today.Empty.Message,
		Tone:    dashboard.BriefBlocked,
		Actions: today.Empty.Actions,
	}
	tt := ui.NewTester(func() { TodayPage(&fakeData{today: today}, &fakeSync{}, nil)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("未就绪") {
		t.Fatalf("a day that is not ready does not say so; texts %q", tt.Texts())
	}
	if !tt.HasText("库内最新交易日 2026-12-21 尚未构建快照") {
		t.Fatalf("the page does not say what the data lacks; texts %q", tt.Texts())
	}
	if err := tt.Click("现在同步行情"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("同步：1/1 初始化完成") {
		t.Fatalf("the next step did not start the sync; texts %q", tt.Texts())
	}
}

// TestTheTodayPageSaysWhatNeedsDoingWhenAPositionMustBeSold checks that a
// position that has to be sold is the first thing the page asks of the
// user, and that its button takes them there.
func TestTheTodayPageSaysWhatNeedsDoingWhenAPositionMustBeSold(t *testing.T) {
	today := sampleToday()
	today.Positions = dashboard.PositionStatus{HoldingCount: 3, UrgentActions: 2, LatestRunDate: "2026-12-16"}
	var route string
	tt := ui.NewTester(func() {
		TodayPage(&fakeData{today: today}, &fakeSync{}, func(p string) { route = p })("")
	}, 1280, 800)
	settle(tt)

	if !tt.HasText("今日待办") {
		t.Fatalf("the page does not ask for what has to be done; texts %q", tt.Texts())
	}
	if !tt.HasText("持仓里有 2 只需要减仓或退出") {
		t.Fatalf("the page does not say how many; texts %q", tt.Texts())
	}
	if err := tt.Click("查看卖出队列"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if route != shell.RoutePositions {
		t.Fatalf("the todo went to %q, want %q", route, shell.RoutePositions)
	}
}

// TestTheTodayPageOpensTheExclusionsWhereTheActionSays checks that
// 「查看排除原因」 opens the card of the reasons: the action has to take the
// user where it says.
func TestTheTodayPageOpensTheExclusionsWhereTheActionSays(t *testing.T) {
	today := sampleToday()
	today.Selection.ExclusionCounts = map[string]int{"insufficient_data": 12, "method_not_eligible": 288}
	today.Selection.SampleExclusions = []selection.Exclusion{
		{Code: "000001", ReasonCode: "insufficient_data", Detail: "missing features: gap_pct"},
	}
	today.Brief = dashboard.Brief{
		Title:   "今天没有方法通过证据门槛",
		Detail:  "本次扫描 5200 只股票、5 个通过资格的方法，没有一只同时满足证据门槛。",
		Tone:    dashboard.BriefNeutral,
		Actions: []dashboard.Action{{Kind: dashboard.ActionViewExclusions, Label: "查看排除原因", Primary: true}},
	}
	tt := ui.NewTester(func() { TodayPage(&fakeData{today: today}, &fakeSync{}, nil)("") }, 1280, 800)
	settle(tt)

	if tt.HasText("missing features: gap_pct") {
		t.Fatalf("the exclusions are open when the page opens; texts %q", tt.Texts())
	}
	if err := tt.Click("查看排除原因"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("missing features: gap_pct") {
		t.Fatalf("the action did not open the exclusions; texts %q", tt.Texts())
	}
	if !tt.HasText("数据不足（缺特征）") {
		t.Fatalf("the reason is not in the Chinese of the user; texts %q", tt.Texts())
	}
}

func TestTheTodayPageCandidateRowGoesToTheDetailPage(t *testing.T) {
	var route string
	tt := ui.NewTester(func() {
		TodayPage(&fakeData{today: sampleToday()}, &fakeSync{}, func(p string) { route = p })("")
	}, 1280, 800)
	settle(tt)

	if err := tt.Click("000001"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if route != shell.StockPath("000001") {
		t.Fatalf("the candidate code went to %q, want %q", route, shell.StockPath("000001"))
	}
}

// fakeCandidateAdder is the write path of 今日候选: it records every add
// the page sends to 每日复盘 and 自选股.
type fakeCandidateAdder struct {
	*fakeData
	mu     sync.Mutex
	codes  [][]string
	notes  []string
	result ScreenAddResult
	err    error
}

func (f *fakeCandidateAdder) AddHitsToReview(_ context.Context, codes []string, note string) (ScreenAddResult, error) {
	f.mu.Lock()
	f.codes = append(f.codes, append([]string(nil), codes...))
	f.notes = append(f.notes, note)
	f.mu.Unlock()
	if f.err != nil {
		return ScreenAddResult{}, f.err
	}
	if f.result.Message == "" {
		return ScreenAddResult{Message: "已加入复盘"}, nil
	}
	return f.result, nil
}

func (f *fakeCandidateAdder) AddHitsToWatchlist(_ context.Context, codes []string, note string) (ScreenAddResult, error) {
	f.mu.Lock()
	f.codes = append(f.codes, append([]string(nil), codes...))
	f.notes = append(f.notes, note)
	f.mu.Unlock()
	if f.err != nil {
		return ScreenAddResult{}, f.err
	}
	if f.result.Message == "" {
		return ScreenAddResult{Message: "已加入自选"}, nil
	}
	return f.result, nil
}

func (f *fakeCandidateAdder) calls() ([][]string, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([][]string(nil), f.codes...), append([]string(nil), f.notes...)
}

// TestTheTodayPageAddsOneCandidateToReview checks that every candidate row
// can be added to 每日复盘 on its own, with the source note filled in
// automatically.
func TestTheTodayPageAddsOneCandidateToReview(t *testing.T) {
	svc := &fakeCandidateAdder{
		fakeData: &fakeData{today: sampleToday()},
		result:   ScreenAddResult{Message: "已加入 2026-12-16 复盘 1 只"},
	}
	tt := ui.NewTester(func() { TodayPage(svc, &fakeSync{}, nil)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("加复盘 000001"); err != nil {
		t.Fatal(err)
	}
	settleUntil(tt, func() bool { return tt.HasText("已加入 2026-12-16 复盘 1 只") })

	codes, notes := svc.calls()
	if len(codes) != 1 || len(codes[0]) != 1 || codes[0][0] != "000001" {
		t.Fatalf("the row add sent %v, want 000001", codes)
	}
	if len(notes) != 1 || notes[0] != "今日候选（2026-12-16）" {
		t.Fatalf("the row add sent note %v, want the automatic source", notes)
	}
}

// TestTheTodayPageAddsOneCandidateToWatchlist checks that every candidate row
// can be added to 自选股 on its own, with the source note filled in
// automatically.
func TestTheTodayPageAddsOneCandidateToWatchlist(t *testing.T) {
	svc := &fakeCandidateAdder{
		fakeData: &fakeData{today: sampleToday()},
		result:   ScreenAddResult{Message: "已加入自选 1 只"},
	}
	tt := ui.NewTester(func() { TodayPage(svc, &fakeSync{}, nil)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("加自选 000001"); err != nil {
		t.Fatal(err)
	}
	settleUntil(tt, func() bool { return tt.HasText("已加入自选 1 只") })

	codes, notes := svc.calls()
	if len(codes) != 1 || len(codes[0]) != 1 || codes[0][0] != "000001" {
		t.Fatalf("the row add sent %v, want 000001", codes)
	}
	if len(notes) != 1 || notes[0] != "今日候选（2026-12-16）" {
		t.Fatalf("the row add sent note %v, want the automatic source", notes)
	}
}

// TestTheTodayPageBatchAddsChosenCandidatesToReview checks that several
// chosen candidates are added to 复盘 in one write, and that choosing rows
// does not open their detail pages.
func TestTheTodayPageBatchAddsChosenCandidatesToReview(t *testing.T) {
	today := sampleToday()
	today.Selection.CandidateCount = 2
	today.Selection.BuyCount = 1
	today.Selection.Candidates = []selection.Candidate{
		{Rank: 1, Code: "000001", Action: "buy", Score: 88.5, DataDate: "2026-12-16"},
		{Rank: 2, Code: "600519", Action: "watch", Score: 80.0, DataDate: "2026-12-16"},
	}
	svc := &fakeCandidateAdder{
		fakeData: &fakeData{today: today},
		result:   ScreenAddResult{Message: "已加入 2026-12-16 复盘 2 只"},
	}
	var routes []string
	tt := ui.NewTester(func() {
		TodayPage(svc, &fakeSync{}, func(p string) { routes = append(routes, p) })("")
	}, 1280, 800)
	settle(tt)

	if err := tt.Click("#1"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.HoldModifiers(ui.Cmd)
	if err := tt.Click("#2"); err != nil {
		t.Fatal(err)
	}
	tt.HoldModifiers(0)
	settle(tt)
	if !tt.HasText("批量加复盘 (2)") {
		t.Fatalf("the two rows were not chosen; texts %q", tt.Texts())
	}

	if err := tt.Click("批量加复盘 (2)"); err != nil {
		t.Fatal(err)
	}
	settleUntil(tt, func() bool { return tt.HasText("已加入 2026-12-16 复盘 2 只") })

	codes, notes := svc.calls()
	if len(codes) != 1 || len(codes[0]) != 2 || codes[0][0] != "000001" || codes[0][1] != "600519" {
		t.Fatalf("the batch add sent %v, want both chosen codes", codes)
	}
	if len(notes) != 1 || notes[0] != "今日候选（2026-12-16）" {
		t.Fatalf("the batch add sent note %v, want the automatic source", notes)
	}
	if len(routes) != 0 {
		t.Fatalf("choosing rows opened the detail page: %q", routes)
	}
	if !tt.HasText("批量加复盘 (0)") {
		t.Fatalf("the selection was not cleared after the batch add; texts %q", tt.Texts())
	}
}

// TestTheTodayPageBatchAddsChosenCandidatesToWatchlist checks that several
// chosen candidates are added to 自选股 in one write, and that choosing rows
// does not open their detail pages.
func TestTheTodayPageBatchAddsChosenCandidatesToWatchlist(t *testing.T) {
	today := sampleToday()
	today.Selection.CandidateCount = 2
	today.Selection.BuyCount = 1
	today.Selection.Candidates = []selection.Candidate{
		{Rank: 1, Code: "000001", Action: "buy", Score: 88.5, DataDate: "2026-12-16"},
		{Rank: 2, Code: "600519", Action: "watch", Score: 80.0, DataDate: "2026-12-16"},
	}
	svc := &fakeCandidateAdder{
		fakeData: &fakeData{today: today},
		result:   ScreenAddResult{Message: "已加入自选 2 只"},
	}
	var routes []string
	tt := ui.NewTester(func() {
		TodayPage(svc, &fakeSync{}, func(p string) { routes = append(routes, p) })("")
	}, 1280, 800)
	settle(tt)

	if err := tt.Click("#1"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.HoldModifiers(ui.Cmd)
	if err := tt.Click("#2"); err != nil {
		t.Fatal(err)
	}
	tt.HoldModifiers(0)
	settle(tt)
	if !tt.HasText("批量加自选 (2)") {
		t.Fatalf("the two rows were not chosen; texts %q", tt.Texts())
	}

	if err := tt.Click("批量加自选 (2)"); err != nil {
		t.Fatal(err)
	}
	settleUntil(tt, func() bool { return tt.HasText("已加入自选 2 只") })

	codes, notes := svc.calls()
	if len(codes) != 1 || len(codes[0]) != 2 || codes[0][0] != "000001" || codes[0][1] != "600519" {
		t.Fatalf("the batch add sent %v, want both chosen codes", codes)
	}
	if len(notes) != 1 || notes[0] != "今日候选（2026-12-16）" {
		t.Fatalf("the batch add sent note %v, want the automatic source", notes)
	}
	if len(routes) != 0 {
		t.Fatalf("choosing rows opened the detail page: %q", routes)
	}
	if !tt.HasText("批量加自选 (0)") {
		t.Fatalf("the selection was not cleared after the batch add; texts %q", tt.Texts())
	}
}

// TestTheTodayPageKeepsTheWorkLogClosedUntilOpened checks that the work log
// of the day is the detail the user asks for, not the summary of the page:
// it is closed when the page opens, opens on its button, and closes again.
func TestTheTodayPageKeepsTheWorkLogClosedUntilOpened(t *testing.T) {
	today := sampleToday()
	for i := 1; i <= 7; i++ {
		today.WorkLog.Available = true
		today.WorkLog.Lines = append(today.WorkLog.Lines, dashboard.WorkLogLine{
			Key: fmt.Sprintf("log-%d", i), Label: "日志", Detail: fmt.Sprintf("第 %d 条", i), Value: i,
		})
	}
	tt := ui.NewTester(func() { TodayPage(&fakeData{today: today}, &fakeSync{}, nil)("") }, 1280, 800)
	settle(tt)

	if tt.HasText("第 1 条") {
		t.Fatalf("the work log is open when the page opens; texts %q", tt.Texts())
	}
	if !tt.HasText("展开运行记录") {
		t.Fatalf("the closed work log has no way to open it; texts %q", tt.Texts())
	}
	if err := tt.Click("展开运行记录"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if !tt.HasText("第 1 条") || !tt.HasText("第 7 条") {
		t.Fatalf("the work log does not open; texts %q", tt.Texts())
	}
	if err := tt.Click("收起运行记录"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if tt.HasText("第 1 条") {
		t.Fatalf("the work log does not close again; texts %q", tt.Texts())
	}
}

func TestTheTodayPageStartsTheSyncAndShowsItsProgress(t *testing.T) {
	data := &fakeData{today: sampleToday()}
	syncSvc := &fakeSync{}
	tt := ui.NewTester(func() { TodayPage(data, syncSvc, nil)("") }, 1280, 800)
	settle(tt)

	// The sync box lives in the folded 「数据与工具」 card: the user
	// opens it when they need it.
	if err := tt.Click("展开数据与工具"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Focus("同步代码输入"); err != nil {
		t.Fatal(err)
	}
	tt.Type("000001,600519")
	if err := tt.Click("同步数据"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if len(syncSvc.started) != 2 || syncSvc.started[0] != "000001" || syncSvc.started[1] != "600519" {
		t.Fatalf("sync started with %v", syncSvc.started)
	}
	if !tt.HasText("2/2 同步完成") {
		t.Fatalf("progress not shown; texts %q", tt.Texts())
	}
}

func TestTheSellQueuePageShowsTheRunMetaAndTheDecisions(t *testing.T) {
	tt := ui.NewTester(func() { SellQueuePage(&fakeData{queue: sampleQueue()})("") }, 1280, 800)
	settle(tt)

	for _, want := range []string{
		"持仓卖出", "决策运行 run-1", "引擎 v4", "决策 1 条",
		"减仓", "（推断）", "优先级 高", "600519", "贵州茅台", "数量 100", "收益 +12.50%",
		"事实: 跌破 20 日线", "反证: 量能未放大", "减仓一半，跌破 20 日线且量能未放大。",
		"记录卖出成交",
	} {
		if !tt.HasText(want) {
			t.Errorf("the sell queue page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

func TestTheSellQueuePageShowsTheEmptyNote(t *testing.T) {
	tt := ui.NewTester(func() { SellQueuePage(&fakeData{queue: SellQueue{Note: "还没有持仓决策运行"}})("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("还没有持仓决策运行") {
		t.Fatalf("the empty note is missing; texts %q", tt.Texts())
	}
}

// fakeSellWrite is the 持仓卖出 page's service with the write side: it holds
// the decisions, records what the confirmation wrote, and can fail or hold
// that write open.
type fakeSellWrite struct {
	*fakePages
	mu         sync.Mutex
	queue      SellQueue
	queueCalls int
	recorded   []TradeInput
	recordErr  error
	started    chan TradeInput
	release    chan struct{}
}

func (f *fakeSellWrite) Today(context.Context) (*dashboard.Today, error) { return nil, nil }

func (f *fakeSellWrite) SellQueue(context.Context) (SellQueue, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.queueCalls++
	return f.queue, nil
}

func (f *fakeSellWrite) RecordTrade(_ context.Context, in TradeInput) error {
	f.mu.Lock()
	f.recorded = append(f.recorded, in)
	f.mu.Unlock()
	if f.started != nil {
		f.started <- in
	}
	if f.release != nil {
		<-f.release
	}
	return f.recordErr
}

func (f *fakeSellWrite) trades() []TradeInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]TradeInput(nil), f.recorded...)
}

func (f *fakeSellWrite) reads() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.queueCalls
}

func newFakeSellWrite(err error) *fakeSellWrite {
	return &fakeSellWrite{fakePages: &fakePages{page: samplePage()}, queue: sampleQueue(), recordErr: err}
}

// TestTheSellQueuePageRecordsTheTradeAndCloses checks the happy path of the
// confirmation: the trade is written, the dialog closes and the queue is read
// again.
func TestTheSellQueuePageRecordsTheTradeAndCloses(t *testing.T) {
	svc := newFakeSellWrite(nil)
	tt := ui.NewTester(func() { SellQueuePage(svc)("") }, 1280, 900)
	settle(tt)

	if err := tt.Click("记录卖出成交"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	before := svc.reads()
	if err := tt.Click("确认"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	trades := svc.trades()
	if len(trades) != 1 {
		t.Fatalf("the page wrote %+v, want one trade", trades)
	}
	got := trades[0]
	if got.Code != "600519" || got.Action != "sell" || got.Quantity != 100 {
		t.Fatalf("the page wrote %+v, want the decision's code and quantity", got)
	}
	if tt.HasText("确认") {
		t.Fatalf("the dialog stays after a written trade; texts %q", tt.Texts())
	}
	if svc.reads() <= before {
		t.Fatalf("the queue was not refreshed: %d reads before, %d after", before, svc.reads())
	}
}

// TestTheSellQueuePageKeepsTheDialogOnAFailedWrite checks the failure path:
// the dialog stays, with the error of the write, and the queue is not read
// again.
func TestTheSellQueuePageKeepsTheDialogOnAFailedWrite(t *testing.T) {
	svc := newFakeSellWrite(errors.New("dblock: 等待写锁超时"))
	tt := ui.NewTester(func() { SellQueuePage(svc)("") }, 1280, 900)
	settle(tt)

	if err := tt.Click("记录卖出成交"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	before := svc.reads()
	if err := tt.Click("确认"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if !tt.HasText("记录卖出成交失败：dblock: 等待写锁超时") {
		t.Fatalf("the dialog does not show the error; texts %q", tt.Texts())
	}
	if !tt.HasText("确认") {
		t.Fatalf("the dialog closed on a failed write; texts %q", tt.Texts())
	}
	if svc.reads() != before {
		t.Fatalf("the queue was refreshed after a failed write: %d reads, want %d", svc.reads(), before)
	}
}

// TestTheSellQueuePageSnapshotsTheConfirmationAndDisablesIt types nothing,
// holds the write open, edits the price and checks that the write keeps the
// values of the confirmation while its button is off.
func TestTheSellQueuePageSnapshotsTheConfirmationAndDisablesIt(t *testing.T) {
	svc := newFakeSellWrite(nil)
	svc.started = make(chan TradeInput, 1)
	svc.release = make(chan struct{})
	tt := ui.NewTester(func() { SellQueuePage(svc)("") }, 1280, 900)
	settle(tt)

	if err := tt.Click("记录卖出成交"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("确认"); err != nil {
		t.Fatal(err)
	}
	select {
	case in := <-svc.started:
		if in.Quantity != 100 {
			t.Fatalf("the write got %+v, want the decision's quantity", in)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the write never reached the service")
	}

	if err := tt.Focus("数量"); err != nil {
		t.Fatal(err)
	}
	tt.Type("9")
	tt.Frame()
	if info, ok := tt.AccessNamed("确认"); !ok || !info.Disabled {
		t.Fatalf("the confirm button is not off while the write runs (found=%v disabled=%v)", ok, info.Disabled)
	}

	before := svc.reads()
	close(svc.release)
	settle(tt)

	got := svc.trades()
	if len(got) != 1 || got[0].Quantity != 100 {
		t.Fatalf("the write got %+v, want the quantity the confirmation held", got)
	}
	if tt.HasText("确认") {
		t.Fatalf("the dialog stays after the write; texts %q", tt.Texts())
	}
	if svc.reads() <= before {
		t.Fatalf("the queue was not refreshed after the write: %d reads", svc.reads())
	}
}

// queueWithOneDecision is the queue of the 持仓卖出 page with one decision
// the test names: the action it calls for and whether the run says it may
// be executed.
func queueWithOneDecision(action string, executable bool) SellQueue {
	q := sampleQueue()
	d := q.Run.Decisions[0]
	d.Action = action
	d.Executable = executable
	q.Run.Decisions = []SellDecision{d}
	return q
}

// TestTheSellCardOffersNoTradeForAHold checks that a decision to hold has
// no trade behind it: the page says 暂不操作 instead of offering the
// button that records one, and the button it offers is off.
func TestTheSellCardOffersNoTradeForAHold(t *testing.T) {
	tt := ui.NewTester(func() { SellQueuePage(&fakeData{queue: queueWithOneDecision("hold", false)})("") }, 1280, 800)
	settle(tt)

	if tt.HasText("记录卖出成交") {
		t.Fatalf("the page offers to record a trade for a hold; texts %q", tt.Texts())
	}
	if !tt.HasText("暂不操作") {
		t.Fatalf("the page does not say there is nothing to do; texts %q", tt.Texts())
	}
	info, ok := tt.AccessNamed("暂不操作")
	if !ok {
		t.Fatalf("the no-op button is not on the page; texts %q", tt.Texts())
	}
	if !info.Disabled {
		t.Fatal("the no-op button of a hold is clickable")
	}
}

// TestTheSellCardOffersNoTradeForARunThatMayNotExecute checks that a
// decision the run does not say may be executed has no button that
// records a trade, whatever it calls for.
func TestTheSellCardOffersNoTradeForARunThatMayNotExecute(t *testing.T) {
	tt := ui.NewTester(func() { SellQueuePage(&fakeData{queue: queueWithOneDecision("reduce", false)})("") }, 1280, 800)
	settle(tt)

	if tt.HasText("记录卖出成交") {
		t.Fatalf("the page offers to record a trade the run may not execute; texts %q", tt.Texts())
	}
	if !tt.HasText("暂不操作") {
		t.Fatalf("the page does not say there is nothing to do; texts %q", tt.Texts())
	}
}

// TestTheSellCardOffersTheTradeForAnExit checks that a decision to exit
// that the run says is executable may record the trade.
func TestTheSellCardOffersTheTradeForAnExit(t *testing.T) {
	tt := ui.NewTester(func() { SellQueuePage(&fakeData{queue: queueWithOneDecision("exit", true)})("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("记录卖出成交") {
		t.Fatalf("the page does not offer to record the trade of an exit; texts %q", tt.Texts())
	}
	if tt.HasText("暂不操作") {
		t.Fatalf("the page says there is nothing to do for an exit; texts %q", tt.Texts())
	}
	info, ok := tt.AccessNamed("记录卖出成交")
	if !ok {
		t.Fatal("the record button is not on the page")
	}
	if info.Disabled {
		t.Fatal("the record button of an executable exit is off")
	}
}

// TestTheSellCardShowsTheBasisIdsShortWithTheWholeOneOnHover checks the
// ids a decision rests on: the first characters of each, the whole one
// where the pointer rests, and one button that copies them all.
func TestTheSellCardShowsTheBasisIdsShortWithTheWholeOneOnHover(t *testing.T) {
	q := sampleQueue()
	q.Run.Decisions[0].SnapshotID = "snap-1234567890"
	tt := ui.NewTester(func() { SellQueuePage(&fakeData{queue: q})("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("snap-123") {
		t.Fatalf("the page does not show the start of the snapshot id; texts %q", tt.Texts())
	}
	for _, text := range tt.Texts() {
		if text == "snap-1234567890" {
			t.Fatalf("the whole id is written out on the page: %q", text)
		}
	}
	if err := tt.Hover("snap-123"); err != nil {
		t.Fatalf("the id cannot be hovered: %v", err)
	}
	for i := 0; i < 60; i++ {
		tt.Frame()
	}
	if !tt.HasText("snap-1234567890") {
		t.Fatalf("the tooltip does not hold the whole id; texts %q", tt.Texts())
	}
	if err := tt.Click("复制"); err != nil {
		t.Fatalf("the copy button cannot be clicked: %v", err)
	}
	settle(tt)
	if got := tt.Clipboard(); !strings.Contains(got, "snap-1234567890") {
		t.Fatalf("the clipboard holds %q, want the whole id", got)
	}
}

// TestTheTodayPageScrollsAtNarrowHeight checks that the header of the
// page stays put and the body under it scrolls at 960x640, so that the
// last card of the day is reachable in a short window.
func TestTheTodayPageScrollsAtNarrowHeight(t *testing.T) {
	today := sampleToday()
	// A day with a long run log is taller than a short window: the body
	// under the header has to scroll to reach the last card.
	for i := 1; i <= 8; i++ {
		today.WorkLog.Available = true
		today.WorkLog.Lines = append(today.WorkLog.Lines, dashboard.WorkLogLine{
			Key: fmt.Sprintf("log-%d", i), Label: "日志", Detail: fmt.Sprintf("第 %d 条", i), Value: i,
		})
	}
	tt := ui.NewTester(func() { TodayPage(&fakeData{today: today}, &fakeSync{}, nil)("") }, 960, 640)
	settle(tt)

	headerBefore, ok := tt.Find("今日决策")
	if !ok {
		t.Fatal("the header is not on the page")
	}
	if err := tt.Click("展开运行记录"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	bottomBefore, ok := tt.Find("展开数据与工具")
	if !ok {
		t.Fatalf("the last card is not on the page; texts %q", tt.Texts())
	}
	clickAfterScrollProbe(t, tt, "展开数据与工具", 640)

	headerAfter, ok := tt.Find("今日决策")
	if !ok || headerAfter != headerBefore {
		t.Fatalf("the header scrolled with the body: before %v after %v (found=%v)", headerBefore, headerAfter, ok)
	}
	bottomAfter, ok := tt.Find("展开数据与工具")
	if !ok || bottomAfter.Y >= bottomBefore.Y {
		t.Fatalf("the body did not scroll: bottom before %v after %v (found=%v)", bottomBefore, bottomAfter, ok)
	}
}

// TestTheSellQueuePageScrollsAtNarrowHeight checks that the header of the
// 持仓卖出 page stays put and the decisions under it scroll at 960x640,
// so that the last decision is reachable in a short window.
func TestTheSellQueuePageScrollsAtNarrowHeight(t *testing.T) {
	// A queue of decisions long enough that the window cannot hold it.
	q := sampleQueue()
	first := q.Run.Decisions[0]
	decisions := make([]SellDecision, 0, 6)
	for i := 0; i < 6; i++ {
		d := first
		d.Code = fmt.Sprintf("6005%02d", i)
		d.Name = fmt.Sprintf("股票 %d", i)
		decisions = append(decisions, d)
	}
	q.Run.Decisions = decisions
	tt := ui.NewTester(func() { SellQueuePage(&fakeData{queue: q})("") }, 960, 640)
	settle(tt)

	headerBefore, ok := tt.Find("持仓卖出")
	if !ok {
		t.Fatal("the header is not on the page")
	}
	lastBefore, ok := tt.Find("股票 0")
	if !ok {
		t.Fatalf("the last decision is not on the page; texts %q", tt.Texts())
	}
	if lastBefore.Y < 640 {
		t.Fatalf("the last decision starts inside the window already: %v", lastBefore)
	}
	clickAfterScrollProbe(t, tt, "股票 0", 640)

	headerAfter, ok := tt.Find("持仓卖出")
	if !ok || headerAfter != headerBefore {
		t.Fatalf("the header scrolled with the body: before %v after %v (found=%v)", headerBefore, headerAfter, ok)
	}
	lastAfter, ok := tt.Find("股票 0")
	if !ok || lastAfter.Y >= lastBefore.Y {
		t.Fatalf("the body did not scroll: last before %v after %v (found=%v)", lastBefore, lastAfter, ok)
	}
}

// TestTheTodayPagePaginatesLongCandidateLists checks that more than 20
// candidates are reachable: the first page shows 20, the rest is on the next
// page, and chosen rows survive moving between pages.
func TestTheTodayPagePaginatesLongCandidateLists(t *testing.T) {
	today := sampleToday()
	cands := make([]selection.Candidate, 25)
	for i := range cands {
		cands[i] = selection.Candidate{
			Rank: i + 1, Code: fmt.Sprintf("%06d", i+1), Action: "buy",
			Score: 80, DataDate: "2026-12-16",
		}
	}
	today.Selection.CandidateCount = len(cands)
	today.Selection.BuyCount = len(cands)
	today.Selection.Candidates = cands

	svc := &fakeCandidateAdder{
		fakeData: &fakeData{today: today},
		result:   ScreenAddResult{Message: "已加入 2026-12-16 复盘 1 只"},
	}
	tt := ui.NewTester(func() {
		TodayPage(svc, &fakeSync{}, nil)("")
	}, 1280, 800)
	settle(tt)

	if !tt.HasText("今日候选 · 25 个（25 个可买入）") {
		t.Fatalf("the title does not show all candidates; texts %q", tt.Texts())
	}
	if !tt.HasText("第 1 / 2 页 · 共 25 个候选（显示第 1–20 个）") {
		t.Fatalf("the page does not show pagination; texts %q", tt.Texts())
	}
	if !tt.HasExactText("000001") || !tt.HasExactText("000020") || tt.HasExactText("000025") {
		t.Fatalf("the first page should show candidates 1–20 only; texts %q", tt.Texts())
	}

	// Choosing a row on page one must still count after turning the page.
	if err := tt.Click("#1"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("批量加复盘 (1)") {
		t.Fatalf("the first row was not chosen; texts %q", tt.Texts())
	}
	clickAfterScrollProbe(t, tt, "下一页", 800)
	if err := tt.Click("下一页"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if !tt.HasText("第 2 / 2 页 · 共 25 个候选（显示第 21–25 个）") {
		t.Fatalf("the page did not advance; texts %q", tt.Texts())
	}
	if !tt.HasExactText("000025") || tt.HasExactText("000001") {
		t.Fatalf("the second page should show candidates 21–25 only; texts %q", tt.Texts())
	}
	if !tt.HasText("批量加复盘 (1)") {
		t.Fatalf("the choice across pages was lost; texts %q", tt.Texts())
	}

	if err := tt.Click("上一页"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasExactText("000001") || tt.HasExactText("000025") {
		t.Fatalf("going back did not restore the first page; texts %q", tt.Texts())
	}
}

func TestCandidatePageRangeClamps(t *testing.T) {
	r := candidatePageRangeOf(25, 9, 20)
	if r.index != 1 || r.count != 2 || r.start != 20 || r.end != 25 {
		t.Fatalf("out-of-range page = %+v, want last page 20..25", r)
	}
	r = candidatePageRangeOf(3, -1, 20)
	if r.index != 0 || r.count != 1 || r.start != 0 || r.end != 3 {
		t.Fatalf("negative page = %+v, want first page 0..3", r)
	}
	r = candidatePageRangeOf(0, 0, 20)
	if r.index != 0 || r.count != 1 || r.start != 0 || r.end != 0 {
		t.Fatalf("empty list = %+v, want empty first page", r)
	}
}
