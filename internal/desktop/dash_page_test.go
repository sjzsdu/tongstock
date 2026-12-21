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

func (f *fakeExtra) BlockSummaries(string) ([]BlockSummary, error) { return nil, nil }
func (f *fakeExtra) BlockDetail(string, string) (BlockDetail, error) {
	return BlockDetail{}, nil
}
func (f *fakeExtra) BlocksOfStock(string) ([]BlockMemberRow, error) { return nil, nil }

func (f *fakeExtra) Universe(string, string) (UniverseView, error) { return UniverseView{}, nil }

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
		"方法健康", "验证 3 · 观察 2 · 系统健康 正常",
		"持仓概览", "选股概览",
		"排名", "代码", "动作", "得分", "买入窗口", "仓位上限", "数据日期",
		"#1", "000001", "买入",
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
	if !tt.HasText("展开工作日志") {
		t.Fatalf("the closed work log has no way to open it; texts %q", tt.Texts())
	}
	if err := tt.Click("展开工作日志"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if !tt.HasText("第 1 条") || !tt.HasText("第 7 条") {
		t.Fatalf("the work log does not open; texts %q", tt.Texts())
	}
	if err := tt.Click("收起工作日志"); err != nil {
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
	tt := ui.NewTester(func() { TodayPage(&fakeData{today: sampleToday()}, &fakeSync{}, nil)("") }, 960, 640)
	settle(tt)

	headerBefore, ok := tt.Find("今日决策")
	if !ok {
		t.Fatal("the header is not on the page")
	}
	bottomBefore, ok := tt.Find("同步进度：空闲")
	if !ok {
		t.Fatalf("the sync card is not on the page; texts %q", tt.Texts())
	}
	clickAfterScrollProbe(t, tt, "同步进度：空闲", 640)

	headerAfter, ok := tt.Find("今日决策")
	if !ok || headerAfter != headerBefore {
		t.Fatalf("the header scrolled with the body: before %v after %v (found=%v)", headerBefore, headerAfter, ok)
	}
	bottomAfter, ok := tt.Find("同步进度：空闲")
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
