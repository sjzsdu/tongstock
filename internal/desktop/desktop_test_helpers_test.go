package desktop

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/dashboard"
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

// StartAll is the one-click bootstrap of the fake sync: the same chain
// the kernel runs — securities master → full-market daily bars → today's
// frozen snapshot.
func (f *fakeSync) StartAll() (<-chan SyncProgress, error) {
	ch := make(chan SyncProgress, 2)
	ch <- SyncProgress{Done: 1, Total: 1, Message: "初始化完成", Ended: true}
	close(ch)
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
		Data: dashboard.DataStatus{
			LatestKlineDate: "2026-12-16", LatestSnapshotDate: "2026-12-16",
			LatestSnapshotID: "snap-1", SnapshotStatus: "ready", Fresh: true,
		},
		Methods: dashboard.MethodStatus{Verified: 3, Observing: 2},
		Selection: &dashboard.SelectionStatus{
			SnapshotDate: "2026-12-16", CandidateCount: 1, BuyCount: 1,
			Candidates: []selection.Candidate{{Rank: 1, Code: "000001", Action: "buy", Score: 88.5, DataDate: "2026-12-16"}},
		},
		Positions: dashboard.PositionStatus{HoldingCount: 2},
		Health:    dashboard.Health{Overall: "ok"},
		Brief: dashboard.Brief{
			Title:  "今天有 1 个候选，其中 1 个可买入",
			Detail: "数据日期 2026-12-16：扫描 5200 只股票，5 个方法通过资格检查。",
			Tone:   dashboard.BriefOK,
		},
	}
}

// bindFacadeOnce binds the facade once for the whole run: MyGo binds a
// service by its name and refuses a second binding of the same name.
var bindFacadeOnce sync.Once

// Verify the read-only facade contract can be bound without MyGo rejecting
// any of its method types (it panics at startup otherwise).
func TestBoundFacadeIsBindable(t *testing.T) {
	bindFacadeOnce.Do(func() { mygo.Bind(&BoundFacade{}) })
}

type fakePages struct {
	page     PageData
	klines   KlineSeries
	pageErr  error
	klineErr error
	// library 与 detail 是方法库页和详情页读的数据。
	library MethodLibraryView
	detail  MethodDetailView
	// calls counts the reads of the page, so a test can see that a page
	// read its rows again when the shell heard the data changed.
	calls atomic.Int32
}

func (f *fakePages) Page(context.Context, string) (PageData, error) {
	f.calls.Add(1)
	return f.page, f.pageErr
}
func (f *fakePages) DailyKlines(context.Context, string) (KlineSeries, error) {
	return f.klines, f.klineErr
}

// MethodLibrary 与 MethodDetail 是方法库页和详情页读的数据。
func (f *fakePages) MethodLibrary(context.Context) (MethodLibraryView, error) {
	return f.library, nil
}

func (f *fakePages) MethodDetail(context.Context, string) (*MethodDetailView, error) {
	detail := f.detail
	return &detail, nil
}

func samplePage() PageData {
	return PageData{
		Title:    "我的选股方法",
		Columns:  []PageColumn{{"id", "ID"}, {"name", "名称"}, {"status", "状态"}},
		DataDate: "2026-12-16",
		Rows: []PageRow{
			{Cells: map[string]string{"id": "m1", "name": "均线突破", "status": "verified"}},
			{Cells: map[string]string{"id": "m2", "name": "放量回踩", "status": "observing"}},
		},
	}
}
