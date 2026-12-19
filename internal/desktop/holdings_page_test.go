package desktop

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/pkg/trading"
)

// fakeHoldingsWrite is the service of the 持仓与交易 page: it reads the
// positions and the ledger, and it records the writes the page makes. A
// write can be held open, so that a test can look at the page while it
// runs.
type fakeHoldingsWrite struct {
	mu        sync.Mutex
	holdings  []Holding
	trades    []trading.Trade
	recorded  []TradeInput
	deleted   []int64
	recordErr error

	recordStarted chan TradeInput
	release       chan struct{}
}

func (f *fakeHoldingsWrite) Holdings(context.Context) ([]Holding, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]Holding(nil), f.holdings...), nil
}

func (f *fakeHoldingsWrite) Trades(context.Context) ([]trading.Trade, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]trading.Trade(nil), f.trades...), nil
}

func (f *fakeHoldingsWrite) RecordTrade(_ context.Context, in TradeInput) error {
	f.mu.Lock()
	f.recorded = append(f.recorded, in)
	f.mu.Unlock()
	if f.recordStarted != nil {
		f.recordStarted <- in
	}
	if f.release != nil {
		<-f.release
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.recordErr
}

func (f *fakeHoldingsWrite) DeleteTrade(_ context.Context, id int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, id)
	return nil
}

func (f *fakeHoldingsWrite) recordedInputs() []TradeInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]TradeInput(nil), f.recorded...)
}

func (f *fakeHoldingsWrite) deletedIDs() []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]int64(nil), f.deleted...)
}

// fillTradeForm types a trade into the form of the 持仓与交易 page.
func fillTradeForm(t *testing.T, tt *ui.Tester, code, price, qty string) {
	t.Helper()
	for _, field := range []struct{ label, value string }{
		{"代码", code},
		{"价格", price},
		{"数量", qty},
	} {
		if err := tt.Focus(field.label); err != nil {
			t.Fatalf("the form has no %q field: %v; texts %q", field.label, err, tt.Texts())
		}
		tt.Type(field.value)
	}
}

// TestTheHoldingsPageDoesNotPanicWithoutTheKernel opens the 持仓与交易
// page when the kernel does not offer the holdings service: the page
// says so, and writing a trade does not take the process down.
func TestTheHoldingsPageDoesNotPanicWithoutTheKernel(t *testing.T) {
	tt := ui.NewTester(func() { HoldingsPage(nil)("") }, 1280, 1800)
	settle(tt)

	if !tt.HasText("内核不可用") {
		t.Fatalf("the page does not say the kernel is missing; texts %q", tt.Texts())
	}
	if err := tt.Click("记录"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("无法记录交易") {
		t.Fatalf("the page does not say that it cannot record a trade; texts %q", tt.Texts())
	}
}

// TestTheHoldingsPageRecordsTheTradeInTheBackground records a trade while
// the write is held open: the page keeps the values the form had when
// the user pressed the button, the window stays usable while the write
// runs, and the page says that the trade was recorded when it ends.
func TestTheHoldingsPageRecordsTheTradeInTheBackground(t *testing.T) {
	svc := &fakeHoldingsWrite{recordStarted: make(chan TradeInput, 1), release: make(chan struct{})}
	tt := ui.NewTester(func() { HoldingsPage(svc)("") }, 1280, 1800)
	settle(tt)

	fillTradeForm(t, tt, "600519", "12.50", "100")
	if err := tt.Click("记录"); err != nil {
		t.Fatal(err)
	}

	select {
	case in := <-svc.recordStarted:
		if in.Code != "600519" || in.Price != 12.5 || in.Quantity != 100 {
			t.Fatalf("the write got %+v, want the values the form had at submit", in)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the write never reached the service")
	}

	// The window does not wait for the write: the form still takes the
	// focus and the page keeps answering.
	if err := tt.Focus("原因"); err != nil {
		t.Fatalf("the form is frozen while the write runs: %v", err)
	}
	tt.Type("测试")
	tt.Frame()

	close(svc.release)
	settle(tt)

	if !tt.HasText("记录成功") {
		t.Fatalf("the page does not report the write; texts %q", tt.Texts())
	}
	if got := svc.recordedInputs(); len(got) != 1 {
		t.Fatalf("the page recorded %d trades, want one", len(got))
	}
}

// TestTheHoldingsPageSaysWhenTheWriteFails checks that a write that
// fails is reported, and that the page does not say it succeeded. The
// failure is the one of a write that waited for the data file lock: the
// page has to tell the user that it gave up on the lock.
func TestTheHoldingsPageSaysWhenTheWriteFails(t *testing.T) {
	svc := &fakeHoldingsWrite{recordErr: errors.New("等待数据文件锁超时（另一进程可能正在写入）: context deadline exceeded")}
	tt := ui.NewTester(func() { HoldingsPage(svc)("") }, 1280, 1800)
	settle(tt)

	fillTradeForm(t, tt, "600519", "12.50", "100")
	if err := tt.Click("记录"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if !tt.HasText("记录失败") {
		t.Fatalf("the page does not report the failed write; texts %q", tt.Texts())
	}
	if !tt.HasText("等待数据文件锁超时") {
		t.Fatalf("the page does not say that it waited for the data lock; texts %q", tt.Texts())
	}
	if tt.HasText("记录成功") {
		t.Fatalf("the page claims a failed write succeeded; texts %q", tt.Texts())
	}
}

// TestTheHoldingsPageDeletesTheTradeAfterTheConfirmation checks the
// delete: it asks first, it writes after the answer, and it says that
// the trade is gone.
func TestTheHoldingsPageDeletesTheTradeAfterTheConfirmation(t *testing.T) {
	svc := &fakeHoldingsWrite{trades: []trading.Trade{
		{ID: 7, Code: "600519", Action: trading.TradeSell, Price: 10, Quantity: 100},
	}}
	tt := ui.NewTester(func() { HoldingsPage(svc)("") }, 1280, 1800)
	settle(tt)

	if err := tt.Click("删除 7"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("确认删除选中的交易记录") {
		t.Fatalf("the page deletes without asking; texts %q", tt.Texts())
	}
	if got := svc.deletedIDs(); len(got) != 0 {
		t.Fatalf("the page deleted %v before the confirmation", got)
	}

	if err := tt.Click("确认"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := svc.deletedIDs(); len(got) != 1 || got[0] != 7 {
		t.Fatalf("the page deleted %v, want the trade the user named", got)
	}
	if !tt.HasText("已删除交易记录") {
		t.Fatalf("the page does not report the delete; texts %q", tt.Texts())
	}
}
