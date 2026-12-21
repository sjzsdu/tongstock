package desktop

import (
	"context"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/pkg/trading"
)

// fakeHoldings is the holdings service the 持仓与交易 page reads and
// writes: the positions, the trades and what the user recorded.
type fakeHoldings struct {
	holdings []Holding
	trades   []trading.Trade

	mu       sync.Mutex
	recorded []TradeInput
}

func (f *fakeHoldings) Holdings(context.Context) ([]Holding, error) { return f.holdings, nil }

func (f *fakeHoldings) Trades(context.Context) ([]trading.Trade, error) { return f.trades, nil }

func (f *fakeHoldings) RecordTrade(_ context.Context, in TradeInput) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.recorded = append(f.recorded, in)
	return nil
}

func (f *fakeHoldings) DeleteTrade(context.Context, int64) error { return nil }

// recordedTrades are the trades the user recorded so far.
func (f *fakeHoldings) recordedTrades() []TradeInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]TradeInput(nil), f.recorded...)
}

// The 持仓与交易 page shows the positions and the trades of the account.
func TestTheHoldingsPageShowsThePositionsAndTheTrades(t *testing.T) {
	svc := &fakeHoldings{
		holdings: []Holding{{
			Code: "600519", Name: "贵州茅台", Quantity: 100, QuantityKnown: true,
			AverageCost: 1500, CurrentPrice: 1600, PriceKnown: true,
			UnrealizedPnL: 10000, PnLPct: 6.67,
		}},
		trades: []trading.Trade{{
			ID: 1, Code: "600519", Name: "贵州茅台",
			Action: trading.TradeBuy, Price: 1500, Quantity: 100,
		}},
	}
	tt := ui.NewTester(func() { HoldingsPage(svc)("") }, 1280, 800)
	settle(tt)

	for _, want := range []string{"持仓与交易", "600519", "贵州茅台"} {
		if !tt.HasText(want) {
			t.Errorf("the holdings page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

// The 持仓与交易 page records the trade the user writes in its form.
func TestTheHoldingsPageRecordsATrade(t *testing.T) {
	svc := &fakeHoldings{}
	tt := ui.NewTester(func() { HoldingsPage(svc)("") }, 1280, 800)
	settle(tt)

	openTradeForm(t, tt)
	if err := tt.Focus("代码"); err != nil {
		t.Fatalf("the trade form has no code field: %v", err)
	}
	tt.Type("600519")
	if err := tt.Click("记录"); err != nil {
		t.Fatalf("the trade form has no record button: %v", err)
	}
	for i := 0; i < 5 && len(svc.recordedTrades()) == 0; i++ {
		settle(tt)
	}

	recorded := svc.recordedTrades()
	if len(recorded) != 1 || recorded[0].Code != "600519" {
		t.Fatalf("the trade was not recorded: %+v", recorded)
	}
}

// The 股票池 page shows the form of a pool and the table of the pools.
func TestThePoolPageShowsItsFormAndItsTable(t *testing.T) {
	svc := &fakeExtra{fakeDashboardService: &fakeDashboardService{
		fakeShellService: &fakeShellService{stock: sampleStock(), pages: &fakePages{page: samplePage()}},
	}}
	tt := ui.NewTester(func() { PoolPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	for _, want := range []string{"股票池", "新建股票池"} {
		if !tt.HasText(want) {
			t.Errorf("the pools page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

// The 信号筛选 page offers the run of the selection.
func TestTheSelectionPageOffersTheRun(t *testing.T) {
	svc := &fakeExtra{fakeDashboardService: &fakeDashboardService{
		fakeShellService: &fakeShellService{stock: sampleStock(), pages: &fakePages{page: samplePage()}},
	}}
	tt := ui.NewTester(func() { SelectionPage(svc)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("运行选股") {
		t.Errorf("the selection page does not offer the run; texts %q", tt.Texts())
	}
}

// The 我的选股方法 page offers the seed of the built-in methods.
func TestTheMethodsPageOffersTheSeed(t *testing.T) {
	svc := &fakeExtra{fakeDashboardService: &fakeDashboardService{
		fakeShellService: &fakeShellService{stock: sampleStock(), pages: &fakePages{page: samplePage()}},
	}}
	tt := ui.NewTester(func() { MethodsPage(svc)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("载入内置方法") {
		t.Errorf("the methods page does not offer the seed; texts %q", tt.Texts())
	}
}

// The 范式库 page shows the paradigms of the library.
func TestTheParadigmsPageShowsTheLibrary(t *testing.T) {
	svc := &fakePages{page: samplePage()}
	tt := ui.NewTester(func() { ListPage(svc, PageParadigms, nil)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("范式库") {
		t.Errorf("the paradigms page does not show its title; texts %q", tt.Texts())
	}
}
