package desktop

import (
	"context"
	"errors"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// stockView is the view of the detail page of a code: the page of the
// shell is built around the code of its route.
func stockView(page shell.Page, code string) func() {
	return func() { page(code) }
}

// fakeStock is the stock the detail page reads: the quote of one stock and
// the bars of its chart.
type fakeStock struct {
	detail    StockDetail
	detailErr error
	bars      KlineSeries
	barsErr   error
}

func (f *fakeStock) StockDetail(_ context.Context, code string) (StockDetail, error) {
	if f.detailErr != nil {
		return StockDetail{}, f.detailErr
	}
	d := f.detail
	d.Code = code
	return d, nil
}

func (f *fakeStock) DailyKlines(context.Context, string) (KlineSeries, error) {
	return f.bars, f.barsErr
}

func (f *fakeStock) Klines(context.Context, string, string) (KlineSeries, error) {
	return f.bars, f.barsErr
}

func sampleStock() *fakeStock {
	return &fakeStock{
		detail: StockDetail{
			Name: "贵州茅台", Price: 1452.00, LastClose: 1425.50, ChangePct: 1.86,
			Open: 1436.00, High: 1458.80, Low: 1430.20, Volume: 28400,
			DataDate: "2026-12-18", Freshness: "fresh", KlineCount: 120,
			FinanceAvailable: true,
			Reason:           "日K 已更新到 2026-12-18",
		},
		bars: KlineSeries{
			Code: "600519", DataDate: "2026-12-18", Freshness: "fresh",
			Points: []KlinePoint{
				{Time: "2026-12-16", Open: 1430, High: 1445, Low: 1425, Close: 1440, Volume: 20000},
				{Time: "2026-12-17", Open: 1440, High: 1460, Low: 1436, Close: 1438, Volume: 21000},
				{Time: "2026-12-18", Open: 1436, High: 1458.8, Low: 1430.2, Close: 1452, Volume: 28400},
			},
		},
	}
}

func TestTheStockDetailPageShowsTheQuoteTheChartAndTheFinance(t *testing.T) {
	tt := ui.NewTester(stockView(StockDetailPage(sampleStock(), nil), "600519"), 1280, 800)
	settle(tt)

	for _, want := range []string{
		"贵州茅台", "600519", "1452.00", "+1.86%", "+26.50",
		"今开", "1436.00", "最高", "1458.80", "最低", "1430.20", "昨收", "1425.50",
		"成交量", "2.84 万手", "数据日期", "2026-12-18",
		"财务摘要", "财务数据：可用", "数据日期 2026-12-18 · 新鲜度 新鲜",
	} {
		if !tt.HasText(want) {
			t.Errorf("the page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

func TestTheStockDetailPageShowsAFailedChartWithoutFailingThePage(t *testing.T) {
	stock := sampleStock()
	stock.barsErr = errors.New("无网络")

	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)

	if !tt.HasText("贵州茅台") {
		t.Fatalf("the page does not show the quote; texts %q", tt.Texts())
	}
	if !tt.HasText("日K 读取失败：无网络") {
		t.Fatalf("the page does not say that the chart failed; texts %q", tt.Texts())
	}
	if tt.HasText("查询失败") {
		t.Fatalf("the page fails as a whole; texts %q", tt.Texts())
	}
}

func TestTheStockDetailPageShowsTheErrorStateWhenTheQuoteCannotBeRead(t *testing.T) {
	stock := sampleStock()
	stock.detailErr = errors.New("内核不可用")

	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)

	if !tt.HasText("查询失败：内核不可用") {
		t.Fatalf("the page shows no error; texts %q", tt.Texts())
	}
}

func TestTheStockDetailPageShowsAFailedFinanceInItsOwnLine(t *testing.T) {
	stock := sampleStock()
	stock.detail.FinanceAvailable = false
	stock.detail.FinanceError = "财务数据缺失"

	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)

	if !tt.HasText("财务数据：读取失败（财务数据缺失）") {
		t.Fatalf("the page does not say that the finance failed; texts %q", tt.Texts())
	}
	if !tt.HasText("贵州茅台") {
		t.Fatalf("the page fails as a whole; texts %q", tt.Texts())
	}
}

func TestTheQuoteGridHasThreeColumnsInANarrowWindow(t *testing.T) {
	cases := []struct {
		width float32
		want  int
	}{
		{1440, 6},
		{1280, 6},
		{1200, 3},
		{1100, 3},
		{960, 2},
		{800, 2},
	}
	for _, c := range cases {
		if got := quoteGridColumns(c.width); got != c.want {
			t.Errorf("quoteGridColumns(%v) = %d, want %d", c.width, got, c.want)
		}
	}
}
