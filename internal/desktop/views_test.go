package desktop

import (
	"context"
	"runtime"
	"sync"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/dashboard"
	"github.com/sjzsdu/tongstock/internal/positiondecision"
	"github.com/sjzsdu/tongstock/internal/selection"
)

type fakeData struct {
	today  *dashboard.Today
	detail StockDetail
	queue  SellQueue
	err    error
	calls  int
}

func (f *fakeData) Today(context.Context) (*dashboard.Today, error) { f.calls++; return f.today, f.err }
func (f *fakeData) StockDetail(_ context.Context, code string) (StockDetail, error) {
	f.calls++
	d := f.detail
	d.Code = code
	return d, f.err
}
func (f *fakeData) SellQueue(context.Context) (SellQueue, error) { f.calls++; return f.queue, f.err }
func (f *fakeData) Page(context.Context, string) (PageData, error) {
	return PageData{}, nil
}
func (f *fakeData) IsOffline() bool { return false }

type fakeSync struct {
	mu       sync.Mutex
	started  []string
	cancel   int
	cancelCh chan struct{}
	hold     bool
}

func (f *fakeSync) Start(codes []string) (<-chan SyncProgress, error) {
	if len(codes) == 0 {
		return nil, context.Canceled
	}
	f.started = codes
	ch := make(chan SyncProgress, 4)
	stop := make(chan struct{})
	f.mu.Lock()
	f.cancelCh = stop
	f.mu.Unlock()
	ch <- SyncProgress{Done: 1, Total: 2, Code: codes[0], Message: "000001 成功 1 / 失败 0"}
	if f.hold {
		go func() {
			<-stop
			ch <- SyncProgress{Done: 1, Total: 2, Message: "已取消", Err: "canceled", Ended: true}
			close(ch)
		}()
	} else {
		ch <- SyncProgress{Done: 2, Total: 2, Message: "同步完成", Ended: true}
		close(ch)
	}
	return ch, nil
}
func (f *fakeSync) Cancel() {
	f.mu.Lock()
	f.cancel++
	stop := f.cancelCh
	f.cancelCh = nil
	f.mu.Unlock()
	if stop != nil {
		close(stop)
	}
}
func (f *fakeSync) cancelCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.cancel
}

// settle gives a NewAsync fetch (which runs on its own goroutine) a few frames
// to deliver its result to the main thread.
func settle(tt *ui.Tester) {
	for i := 0; i < 200; i++ {
		runtime.Gosched()
		tt.Frame()
	}
}

func sampleToday() *dashboard.Today {
	return &dashboard.Today{
		Data:    dashboard.DataStatus{LatestKlineDate: "2026-12-16", LatestSnapshotID: "snap-1", SnapshotStatus: "ready"},
		Methods: dashboard.MethodStatus{Verified: 3, Observing: 2},
		Selection: &dashboard.SelectionStatus{
			SnapshotDate: "2026-12-16", CandidateCount: 1, BuyCount: 1,
			Candidates: []selection.Candidate{{Rank: 1, Code: "000001", Action: "buy", Score: 88.5, DataDate: "2026-12-16"}},
		},
		Health: dashboard.Health{Overall: "ok"},
	}
}

func TestTodayViewShowsCandidatesAndSyncProgress(t *testing.T) {
	data := &fakeData{today: sampleToday()}
	syncSvc := &fakeSync{}
	tt := ui.NewTester(TodayView(data, syncSvc), 960, 680)
	settle(tt)

	for _, want := range []string{"今日决策", "数据日期 2026-12-16", "#1 000001", "同步进度：空闲"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts %q", want, tt.Texts())
		}
	}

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

func TestTodayViewCanCancelSync(t *testing.T) {
	data := &fakeData{today: sampleToday()}
	syncSvc := &fakeSync{hold: true}
	tt := ui.NewTester(TodayView(data, syncSvc), 960, 680)
	settle(tt)
	if err := tt.Focus("同步代码输入"); err != nil {
		t.Fatal(err)
	}
	tt.Type("000001,600519")
	if err := tt.Click("同步数据"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("1/2 000001 成功") {
		t.Fatalf("running progress missing; texts %q", tt.Texts())
	}
	if err := tt.Click("取消同步"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if syncSvc.cancelCount() != 1 {
		t.Fatalf("Cancel called %d times, want 1", syncSvc.cancelCount())
	}
	if !tt.HasText("1/2 已取消") {
		t.Fatalf("cancel progress missing; texts %q", tt.Texts())
	}
}

func TestTodayViewShowsErrorState(t *testing.T) {
	data := &fakeData{err: context.DeadlineExceeded}
	tt := ui.NewTester(TodayView(data, &fakeSync{}), 960, 680)
	settle(tt)
	if !tt.HasText("加载失败") {
		t.Fatalf("error state missing; texts %q", tt.Texts())
	}
}

func TestStockDetailViewShowsSameFields(t *testing.T) {
	data := &fakeData{detail: StockDetail{
		Name: "平安银行", Price: 12.34, LastClose: 12.00, ChangePct: 2.83,
		DataDate: "2026-12-16", Freshness: "fresh", KlineCount: 120, FinanceAvailable: true,
	}}
	tt := ui.NewTester(StockDetailView(data), 820, 620)
	settle(tt)
	for _, want := range []string{"个股详情", "平安银行", "数据日期 2026-12-16", "现价 12.34", "涨跌幅 2.83%", "日K 120 根"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts %q", want, tt.Texts())
		}
	}
}

func TestSellQueueViewShowsDecisionsAndEmptyState(t *testing.T) {
	data := &fakeData{queue: SellQueue{Run: positiondecision.Run{
		ID: "run-1", RunHash: "hash-1", SnapshotDate: "2026-12-16",
		Decisions: []SellDecision{{Code: "600519", Name: "贵州茅台", Action: "reduce", Priority: "high", Quantity: 100, CurrentPrice: 1500, ReturnPct: 12.5}},
	}}}
	tt := ui.NewTester(SellQueueView(data), 900, 640)
	settle(tt)
	for _, want := range []string{"持仓卖出", "600519 贵州茅台", "数量 100", "收益 12.50%"} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts %q", want, tt.Texts())
		}
	}

	empty := ui.NewTester(SellQueueView(&fakeData{queue: SellQueue{Note: "还没有持仓决策运行"}}), 900, 640)
	settle(empty)
	if !empty.HasText("还没有持仓决策运行") {
		t.Fatalf("empty state missing; texts %q", empty.Texts())
	}
}

// Verify the read-only facade contract can be bound without MyGo rejecting
// any of its method types (it panics at startup otherwise).
func TestBoundFacadeIsBindable(t *testing.T) {
	mygo.Bind(&BoundFacade{})
}
