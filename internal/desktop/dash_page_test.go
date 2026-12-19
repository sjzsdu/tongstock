package desktop

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/dashboard"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/internal/positiondecision"
	"github.com/sjzsdu/tongstock/pkg/stockpool"
	"github.com/sjzsdu/tongstock/pkg/trading"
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
			Inferred: true, SnapshotID: "snap-1", MethodID: "m-1",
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
	MountDashboardPages(sh, svc, &fakeSync{})
	MountResearchPages(sh, svc)
	MountHoldingsPages(sh, svc)
	// The configuration page is editable, as cmd/tongstock-desktop
	// registers it after the dashboard pages.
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

func (f *fakeExtra) SavePool(in PoolInput) (stockpool.StockPool, error) {
	return stockpool.StockPool{ID: in.ID, Name: in.Name}, nil
}
func (f *fakeExtra) DeletePool(string) error { return nil }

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

func (f *fakeExtra) Blocks(string) ([]BlockRow, error) { return nil, nil }
func (f *fakeExtra) BlockMembers(string, string) ([]BlockMemberRow, error) {
	return nil, nil
}
func (f *fakeExtra) BlocksOfStock(string) ([]BlockMemberRow, error) { return nil, nil }

func (f *fakeExtra) Universe(string) (UniverseView, error) { return UniverseView{}, nil }

func (f *fakeExtra) HotTopics(context.Context, string) (TopicView, error) { return TopicView{}, nil }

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

// TestTheDefaultRouteIsTheTodayPage pins what the shell opens on.
func TestTheDefaultRouteIsTheTodayPage(t *testing.T) {
	sh, tt := fullyMountedShell(t)

	if got := sh.Router().Path(); got != shell.RouteToday {
		t.Fatalf("the shell opens on %q, want %q", got, shell.RouteToday)
	}
	if !tt.HasText("今日决策") {
		t.Fatalf("the shell does not open on the today page; texts %q", tt.Texts())
	}
}

func TestTheTodayPageShowsTheSummaryCardsAndTheCandidates(t *testing.T) {
	tt := ui.NewTester(func() { TodayPage(&fakeData{today: sampleToday()}, &fakeSync{}, nil)("") }, 1280, 800)
	settle(tt)

	for _, want := range []string{
		"方法健康", "验证 3 · 观察 2 · 系统健康 ok",
		"持仓概览", "选股概览",
		"排名", "代码", "动作", "得分", "买入窗口", "仓位上限", "数据日期",
		"#1", "000001", "buy",
	} {
		if !tt.HasText(want) {
			t.Errorf("the today page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

func TestTheTodayPageSaysWhyTheListIsEmpty(t *testing.T) {
	today := sampleToday()
	today.Selection = nil
	today.Empty = dashboard.EmptyState{Reason: "no_methods", Title: "还没有选股方法", Message: "方法由自动研究/挖掘生成后在列表中展示。"}
	tt := ui.NewTester(func() { TodayPage(&fakeData{today: today}, &fakeSync{}, nil)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("还没有选股方法") || !tt.HasText("方法由自动研究/挖掘生成后在列表中展示。") {
		t.Fatalf("the empty-reason card is missing; texts %q", tt.Texts())
	}
}

func TestTheTodayPageCandidateRowGoesToTheDetailPage(t *testing.T) {
	var route string
	tt := ui.NewTester(func() {
		TodayPage(&fakeData{today: sampleToday()}, &fakeSync{}, func(p string) { route = p })("")
	}, 1280, 800)
	settle(tt)

	if err := tt.Click("#1"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if route != shell.StockPath("000001") {
		t.Fatalf("the candidate row went to %q, want %q", route, shell.StockPath("000001"))
	}
}

func TestTheTodayPageExpandsTheWorkLogBeyondFiveLines(t *testing.T) {
	today := sampleToday()
	for i := 1; i <= 7; i++ {
		today.WorkLog.Available = true
		today.WorkLog.Lines = append(today.WorkLog.Lines, dashboard.WorkLogLine{
			Key: fmt.Sprintf("log-%d", i), Label: "日志", Detail: fmt.Sprintf("第 %d 条", i), Value: i,
		})
	}
	tt := ui.NewTester(func() { TodayPage(&fakeData{today: today}, &fakeSync{}, nil)("") }, 1280, 800)
	settle(tt)

	if tt.HasText("第 6 条") {
		t.Fatalf("the work log shows more than five lines before it is expanded; texts %q", tt.Texts())
	}
	if err := tt.Click("展开其余 2 条"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if !tt.HasText("第 6 条") || !tt.HasText("第 7 条") {
		t.Fatalf("the work log does not expand; texts %q", tt.Texts())
	}
}

func TestTheTodayPageStartsTheSyncAndShowsItsProgress(t *testing.T) {
	data := &fakeData{today: sampleToday()}
	syncSvc := &fakeSync{}
	tt := ui.NewTester(func() { TodayPage(data, syncSvc, nil)("") }, 1280, 800)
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
		"reduce（推断）", "600519", "贵州茅台", "数量 100", "收益 +12.50%",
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

func (f *fakeSellWrite) Holdings(context.Context) ([]Holding, error) { return nil, nil }

func (f *fakeSellWrite) Trades(context.Context) ([]trading.Trade, error) { return nil, nil }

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

func (f *fakeSellWrite) DeleteTrade(context.Context, int64) error { return nil }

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
	if got.Code != "600519" || got.Action != "sell" || got.Quantity != 100 || got.Price != 1500 {
		t.Fatalf("the page wrote %+v, want the decision's code, quantity and price", got)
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
		if in.Quantity != 100 || in.Price != 1500 {
			t.Fatalf("the write got %+v, want the decision's quantity and price", in)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the write never reached the service")
	}

	if err := tt.Focus("价格"); err != nil {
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
	if len(got) != 1 || got[0].Price != 1500 {
		t.Fatalf("the write got %+v, want the price the confirmation held", got)
	}
	if tt.HasText("确认") {
		t.Fatalf("the dialog stays after the write; texts %q", tt.Texts())
	}
	if svc.reads() <= before {
		t.Fatalf("the queue was not refreshed after the write: %d reads", svc.reads())
	}
}
