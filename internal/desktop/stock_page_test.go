package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/pkg/storage"
	"github.com/sjzsdu/tongstock/pkg/tdx/protocol"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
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

// quoteCountingStock records which quote read the detail page chose.
type quoteCountingStock struct {
	*fakeStock
	quote, detail, bars int
}

func (f *quoteCountingStock) StockQuote(ctx context.Context, code string) (StockDetail, error) {
	f.quote++
	return f.fakeStock.StockDetail(ctx, code)
}

func (f *quoteCountingStock) StockDetail(ctx context.Context, code string) (StockDetail, error) {
	f.detail++
	return f.fakeStock.StockDetail(ctx, code)
}

func (f *quoteCountingStock) DailyKlines(ctx context.Context, code string) (KlineSeries, error) {
	f.bars++
	return f.fakeStock.DailyKlines(ctx, code)
}

func TestTheDetailPageUsesTheFinanceFreeQuoteRead(t *testing.T) {
	stock := &quoteCountingStock{fakeStock: sampleStock()}
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)

	if stock.quote != 1 || stock.detail != 0 || stock.bars != 1 {
		t.Fatalf("reads quote=%d detail=%d bars=%d, want 1/0/1", stock.quote, stock.detail, stock.bars)
	}
	if !tt.HasText("贵州茅台") {
		t.Fatalf("the page does not show the quote; texts %q", tt.Texts())
	}
}

func TestTheStockDetailPageShowsTheQuoteTheChartAndTheFinance(t *testing.T) {
	tt := ui.NewTester(stockView(StockDetailPage(sampleStock(), nil), "600519"), 1280, 800)
	settle(tt)

	for _, want := range []string{
		"贵州茅台", "600519", "1452.00", "+1.86%", "+26.50",
		"今开", "1436.00", "最高", "1458.80", "最低", "1430.20", "昨收", "1425.50",
		"成交量", "2.84 万手", "数据日期", "2026-12-18",
		"财务摘要", "财务数据：可用", "迷你日 K · 新鲜度 新鲜",
	} {
		if !tt.HasText(want) {
			t.Errorf("the page does not show %q; texts %q", want, tt.Texts())
		}
	}
	// The date of the data belongs to the shell's top bar, which shows it for
	// every page: the chart above does not write it again.
	if tt.HasText("迷你日 K · 数据日期") {
		t.Errorf("the overview writes the date of the data above the chart; texts %q", tt.Texts())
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
	if !tt.HasText("无网络") {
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

	if !tt.HasText("内核不可用") {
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

// The tags and the six cells fold away, and the quote stays: the reader
// keeps the stock and its price in view while the tab takes the room.
func TestTheBasicInformationFoldsAwayForTheTab(t *testing.T) {
	tt := ui.NewTester(stockView(StockDetailPage(sampleStock(), nil), "600519"), 1280, 800)
	settle(tt)

	if !tt.HasText("收起基础信息") {
		t.Fatalf("the page offers no fold; texts %q", tt.Texts())
	}
	if !tt.HasText("今开") {
		t.Fatalf("the six cells are missing before the fold; texts %q", tt.Texts())
	}
	if err := tt.Click("收起基础信息"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("今开") {
		t.Errorf("the six cells stay after the fold; texts %q", tt.Texts())
	}
	for _, want := range []string{"贵州茅台", "1452.00", "展开基础信息"} {
		if !tt.HasText(want) {
			t.Errorf("the folded head does not keep %q; texts %q", want, tt.Texts())
		}
	}
	if err := tt.Click("展开基础信息"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("今开") || !tt.HasText("收起基础信息") {
		t.Errorf("the cells do not come back; texts %q", tt.Texts())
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

func TestFinancePrefersTheLocalSnapshotAndLabelsItsSource(t *testing.T) {
	payload, err := json.Marshal(protocol.FinanceInfo{JingZiChan: 1234, UpdatedDate: 20260930})
	if err != nil {
		t.Fatal(err)
	}
	facade := newCacheOnlyFacade(t, func(s *storage.Storage) {
		if _, err := s.DB().Exec(`INSERT INTO finance_snapshot(code,payload,source_updated_at,updated_at) VALUES('000001',?,?,?)`,
			string(payload), int64(1765800000), int64(1765800000)); err != nil {
			t.Fatal(err)
		}
	})
	view, err := facade.Finance("000001")
	if err != nil {
		t.Fatalf("Finance from the local snapshot: %v", err)
	}
	if view.Source != financeSourceSnapshot {
		t.Errorf("Source = %q, want %q", view.Source, financeSourceSnapshot)
	}
	if view.JingZiChan != 1234 || view.UpdatedDate != "2026-09-30" {
		t.Errorf("view = %+v, want the seeded snapshot", view)
	}
	if view.DataDate == "" {
		t.Error("DataDate is empty; the source must say when the snapshot is from")
	}
}

func TestFinanceFallbackSaysWhyTheSnapshotAndTDXAreUnavailable(t *testing.T) {
	facade := newCacheOnlyFacade(t, nil)
	_, err := facade.Finance("000001")
	if err == nil {
		t.Fatal("Finance without a snapshot or TDX must fail")
	}
	for _, want := range []string{"离线模式", "本地快照", "通达信"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not explain %q", err, want)
		}
	}
}

// asyncWatchlistStock is a detail service that is also a watchlist writer:
// it blocks the add until the test releases it, so that the running state
// and the finished state can be checked.
type asyncWatchlistStock struct {
	*fakeStock
	entered chan struct{}
	release chan struct{}
	added   []string
	addErr  error
}

func (f *asyncWatchlistStock) AddWatchlist(code, name, group, note string) (watchlist.WatchlistStock, error) {
	close(f.entered)
	<-f.release
	f.added = append(f.added, code)
	if f.addErr != nil {
		return watchlist.WatchlistStock{}, f.addErr
	}
	return watchlist.WatchlistStock{Code: code, Name: name, Group: group, Note: note}, nil
}

func TestTheAddToWatchlistButtonOpensTheGroupDialog(t *testing.T) {
	stock := &asyncWatchlistStock{
		fakeStock: sampleStock(),
		entered:   make(chan struct{}),
		release:   make(chan struct{}),
	}
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)

	if err := tt.Click("加自选"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("添加自选股") || !tt.HasText("600519 贵州茅台") {
		t.Fatalf("加自选没有打开选择分组的弹框；texts %q", tt.Texts())
	}
	if len(stock.added) != 0 {
		t.Fatalf("弹框还没确认就写入了 %v", stock.added)
	}

	if err := tt.Click("添加"); err != nil {
		t.Fatal(err)
	}
	<-stock.entered
	tt.Frame()
	info, ok := tt.AccessNamed("添加")
	if !ok || !info.Disabled {
		t.Fatalf("添加在加入期间没有禁用（found=%v disabled=%v）", ok, info.Disabled)
	}
	if !tt.HasText("正在加入自选…") {
		t.Fatalf("页面没有显示进行中的提示；texts %q", tt.Texts())
	}

	close(stock.release)
	settle(tt)
	if len(stock.added) != 1 || stock.added[0] != "600519" {
		t.Fatalf("后台加入了 %v，期望 600519", stock.added)
	}
	if !tt.HasText("已加入自选") {
		t.Fatalf("页面没有显示成功提示；texts %q", tt.Texts())
	}
	info, ok = tt.AccessNamed("加自选")
	if !ok || info.Disabled {
		t.Fatalf("加自选在完成后没有恢复（found=%v disabled=%v）", ok, info.Disabled)
	}
	if tt.HasText("添加自选股") {
		t.Fatalf("成功后弹框没有关闭；texts %q", tt.Texts())
	}
}

func TestTheAddToWatchlistFailureShowsAChineseError(t *testing.T) {
	stock := &asyncWatchlistStock{
		fakeStock: sampleStock(),
		entered:   make(chan struct{}),
		release:   make(chan struct{}),
		addErr:    errors.New("数据文件被占用"),
	}
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)
	if err := tt.Click("加自选"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("添加"); err != nil {
		t.Fatal(err)
	}
	<-stock.entered
	close(stock.release)
	settle(tt)
	if !tt.HasText("加自选失败：数据文件被占用") {
		t.Fatalf("页面没有显示失败提示；texts %q", tt.Texts())
	}
	info, ok := tt.AccessNamed("添加")
	if !ok || info.Disabled {
		t.Fatalf("失败后添加没有恢复（found=%v disabled=%v）", ok, info.Disabled)
	}
}

func TestTheDataNoteOnlyShowsForDegradedReads(t *testing.T) {
	cases := []struct {
		name, freshness, reason string
		want                    bool
	}{
		{"fresh reason", "fresh", "日K 已更新到 2026-12-18", false},
		{"no reason", "fresh", "", false},
		{"degraded fresh", "fresh", "降级读取本地快照", true},
		{"rollback", "fresh", "回退到上一交易日", true},
		{"cached", "stale", "使用缓存", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := stockNeedsDataNote(StockDetail{Freshness: c.freshness, Reason: c.reason})
			if got != c.want {
				t.Fatalf("stockNeedsDataNote(%q, %q) = %v, want %v", c.freshness, c.reason, got, c.want)
			}
		})
	}
}
