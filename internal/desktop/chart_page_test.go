package desktop

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// chartView is the view of the K-line page of a code: the page of the
// shell is built around the code of its route.
func chartView(page shell.Page, code string) func() {
	return func() { page(code) }
}

// fakeOpener is the auxiliary window of the K-line page: it remembers the
// codes it was asked for.
type fakeOpener struct {
	codes []string
}

func (f *fakeOpener) OpenChart(code string) { f.codes = append(f.codes, code) }

func TestTheChartPageShowsTheChartAndOpensItsWindow(t *testing.T) {
	stock := sampleStock()
	opener := &fakeOpener{}

	tt := ui.NewTester(chartView(ChartPage(stock, opener, nil), "600519"), 1280, 800)
	settle(tt)

	for _, want := range []string{"600519", "图表设置", "日K · 成交量", "在独立窗口打开"} {
		if !tt.HasText(want) {
			t.Errorf("the page does not show %q; texts %q", want, tt.Texts())
		}
	}

	// The period, the sub chart and the window of bars are the menu of
	// the settings button rather than rows of chips of their own.
	openChartSettings(t, tt)
	for _, want := range []string{"周期", "周K", "副图", "MACD", "显示", "60根", "全部"} {
		if !tt.HasText(want) {
			t.Errorf("the settings menu does not show %q; texts %q", want, tt.Texts())
		}
	}

	if err := tt.Click("在独立窗口打开"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if len(opener.codes) != 1 || opener.codes[0] != "600519" {
		t.Fatalf("the window was opened for %v, want [600519]", opener.codes)
	}
}

func TestTheChartPageWithoutACodeAsksForOne(t *testing.T) {
	useTempUIState(t)
	tt := ui.NewTester(chartView(ChartPage(sampleStock(), &fakeOpener{}, nil), ""), 1280, 800)
	settle(tt)

	if !tt.HasText("还没有查看过个股 K 线") {
		t.Fatalf("the page does not ask for a code; texts %q", tt.Texts())
	}
	if !tt.HasText("K 线与指标") {
		t.Fatalf("the page does not say what it is; texts %q", tt.Texts())
	}
}

// searchableStock is the K-line page's service with the local securities
// master's search: a name resolves to the stocks the test gives.
type searchableStock struct {
	*fakeStock
	suggestions []StockSuggestion
}

func (s *searchableStock) SearchStocks(context.Context, string) ([]StockSuggestion, error) {
	return s.suggestions, nil
}

// searchChartPage is the K-line page of a code-less route over a stock
// whose master names the suggestions, with what "茅台" typed into the
// search box does.
func searchChartPage(t *testing.T, suggestions []StockSuggestion, query string, routes *[]string) *ui.Tester {
	t.Helper()
	stock := &searchableStock{fakeStock: sampleStock(), suggestions: suggestions}
	navigate := func(path string) { *routes = append(*routes, path) }
	tt := ui.NewTester(chartView(ChartPage(stock, &fakeOpener{}, navigate), ""), 1280, 800)
	settle(tt)
	if err := tt.Focus("K线代码"); err != nil {
		t.Fatal(err)
	}
	tt.Type(query)
	tt.KeyPress(0, ui.KeyEnter)
	settle(tt)
	return tt
}

// TestTheChartPageGoesToTheStockANameNames checks the search of the page:
// a name the master knows opens the K-line page of the one stock it names.
func TestTheChartPageGoesToTheStockANameNames(t *testing.T) {
	var routes []string
	searchChartPage(t, []StockSuggestion{{Code: "600519", Name: "贵州茅台"}}, "茅台", &routes)

	if len(routes) != 1 || routes[0] != "/chart/600519" {
		t.Fatalf("the page went to %v, want [/chart/600519]", routes)
	}
}

// TestTheChartPageOffersTheStocksANameNames checks the other case: a name
// several stocks answer is a choice of the page, and the card the user
// picks opens that stock's K-line page.
func TestTheChartPageOffersTheStocksANameNames(t *testing.T) {
	var routes []string
	tt := searchChartPage(t, []StockSuggestion{
		{Code: "600036", Name: "招商银行"},
		{Code: "601398", Name: "工商银行"},
	}, "银行", &routes)

	for _, want := range []string{"选择个股", "600036 招商银行", "601398 工商银行"} {
		if !tt.HasText(want) {
			t.Errorf("the page does not offer %q; texts %q", want, tt.Texts())
		}
	}
	if err := tt.Click("601398 工商银行"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(routes) != 1 || routes[0] != "/chart/601398" {
		t.Fatalf("the page went to %v, want [/chart/601398]", routes)
	}
}

// TestTheChartPageSaysWhenANameNamesNoStock checks that a name the master
// does not know says so beside the search box.
func TestTheChartPageSaysWhenANameNamesNoStock(t *testing.T) {
	var routes []string
	tt := searchChartPage(t, nil, "不存在", &routes)

	if !tt.HasText("未找到匹配的股票：不存在") {
		t.Fatalf("the page does not say the search failed; texts %q", tt.Texts())
	}
	if len(routes) != 0 {
		t.Fatalf("the page went to %v, want nowhere", routes)
	}
}

// TestTheChartPageOffersTheStocksViewedLately checks the cards under the
// page: the stocks whose K-line page was opened lately, newest first,
// when each was viewed, and none that was not.
func TestTheChartPageOffersTheStocksViewedLately(t *testing.T) {
	useTempUIState(t)
	saveUIState(UIState{Version: uiStateVersion, Visits: []RecentVisit{
		{Route: shell.RouteChartOf, Code: "600519", At: time.Date(2026, 12, 20, 15, 4, 0, 0, time.Local)},
		{Route: shell.RouteChartOf, Code: "600036", At: time.Date(2026, 12, 19, 9, 32, 0, 0, time.Local)},
		{Route: shell.RouteStock, Code: "000001"},
	}})

	var routes []string
	navigate := func(path string) { routes = append(routes, path) }
	tt := ui.NewTester(chartView(ChartPage(sampleStock(), &fakeOpener{}, navigate), ""), 1280, 800)
	settle(tt)
	// The cards read their quotes off the main thread: the stocks are
	// there once that read lands.
	settleUntil(tt, func() bool { return tt.HasText("600519") })

	if !tt.HasText("最近查看") {
		t.Fatalf("the page does not offer the stocks viewed lately; texts %q", tt.Texts())
	}
	for _, want := range []string{"600519", "600036", "12-20 15:04", "12-19 09:32"} {
		if !tt.HasText(want) {
			t.Errorf("the page does not offer %q; texts %q", want, tt.Texts())
		}
	}
	if tt.HasText("000001") {
		t.Errorf("the page offers a stock that was not viewed on the chart; texts %q", tt.Texts())
	}

	if err := tt.Click("600519"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(routes) != 1 || routes[0] != "/chart/600519" {
		t.Fatalf("the card went to %v, want [/chart/600519]", routes)
	}
}

// quoteStock is the chart page's service with the quote read and the
// securities master's search: the cards of the stocks viewed lately show
// what they say of each.
type quoteStock struct {
	*fakeStock
	details map[string]StockDetail
	names   map[string]string
}

func (s *quoteStock) StockQuote(ctx context.Context, code string) (StockDetail, error) {
	if detail, ok := s.details[code]; ok {
		return detail, nil
	}
	return StockDetail{}, errors.New("没有这只股票的行情")
}

func (s *quoteStock) SearchStocks(_ context.Context, query string) ([]StockSuggestion, error) {
	query = strings.TrimSpace(query)
	if name, ok := s.names[query]; ok {
		return []StockSuggestion{{Code: query, Name: name}}, nil
	}
	return nil, nil
}

// TestTheChartPageShowsTheQuoteOfTheStocksViewedLately checks the cards:
// the name of the stock from the securities master, its price and its
// move from the quote, and the visit alone for a stock neither answers
// for.
func TestTheChartPageShowsTheQuoteOfTheStocksViewedLately(t *testing.T) {
	useTempUIState(t)
	saveUIState(UIState{Version: uiStateVersion, Visits: []RecentVisit{
		{Route: shell.RouteChartOf, Code: "600519", At: time.Date(2026, 12, 20, 15, 4, 0, 0, time.Local)},
		{Route: shell.RouteChartOf, Code: "600036", At: time.Date(2026, 12, 19, 9, 32, 0, 0, time.Local)},
	}})

	stock := &quoteStock{
		fakeStock: sampleStock(),
		// The quote of a beat does not carry the name of the stock.
		details: map[string]StockDetail{
			"600519": {Code: "600519", Price: 1452, ChangePct: 0.97},
		},
		names: map[string]string{"600519": "贵州茅台"},
	}
	tt := ui.NewTester(chartView(ChartPage(stock, &fakeOpener{}, nil), ""), 1280, 800)
	settle(tt)
	settleUntil(tt, func() bool { return tt.HasText("贵州茅台") })

	for _, want := range []string{"贵州茅台", "1452.00", "+0.97%", "600519"} {
		if !tt.HasText(want) {
			t.Errorf("the card does not show %q; texts %q", want, tt.Texts())
		}
	}
	// The stock neither answers for keeps the visit as its card.
	if !tt.HasText("12-19 09:32") || !tt.HasText("600036") {
		t.Errorf("the card of the stock without a quote says nothing of the visit; texts %q", tt.Texts())
	}
}

// TestChartRecentCodesKeepsTheChartVisits checks what the cards take:
// the chart pages' codes, each once, at most chartRecentMax of them.
func TestChartRecentCodesKeepsTheChartVisits(t *testing.T) {
	useTempUIState(t)
	visits := []RecentVisit{
		{Route: shell.RouteChartOf, Code: "600519"},
		{Route: shell.RouteChartOf, Code: "600036"},
		{Route: shell.RouteChartOf, Code: "600519"}, // already seen
		{Route: shell.RouteStock, Code: "000001"},   // not the chart page
	}
	for i := 0; i < chartRecentMax+2; i++ {
		visits = append(visits, RecentVisit{Route: shell.RouteChartOf, Code: "30000" + strconv.Itoa(i)})
	}
	saveUIState(UIState{Version: uiStateVersion, Visits: visits})

	got := chartRecentStocks()
	if len(got) != chartRecentMax {
		t.Fatalf("got %d stocks, want %d: %v", len(got), chartRecentMax, got)
	}
	if got[0].Code != "600519" || got[1].Code != "600036" {
		t.Errorf("the stocks are %v, want the newest first", got)
	}
	seen := map[string]bool{}
	for _, stock := range got {
		if seen[stock.Code] {
			t.Errorf("the code %q is offered twice: %v", stock.Code, got)
		}
		seen[stock.Code] = true
	}
}

func TestTheChartPageGoesToTheCodeOfItsInput(t *testing.T) {
	var routes []string
	navigate := func(path string) { routes = append(routes, path) }

	tt := ui.NewTester(chartView(ChartPage(sampleStock(), &fakeOpener{}, navigate), "600519"), 1280, 800)
	settle(tt)

	if err := tt.Focus("K线代码"); err != nil {
		t.Fatal(err)
	}
	tt.Type("000001")
	tt.KeyPress(0, ui.KeyEnter)
	settle(tt)

	if len(routes) != 1 || routes[0] != "/chart/000001" {
		t.Fatalf("the page went to %v, want [/chart/000001]", routes)
	}
}

func TestTheChartPageShowsTheErrorStateWhenTheBarsCannotBeRead(t *testing.T) {
	stock := sampleStock()
	stock.barsErr = errors.New("无网络")

	tt := ui.NewTester(chartView(ChartPage(stock, &fakeOpener{}, nil), "600519"), 1280, 800)
	settle(tt)

	if !tt.HasText("无网络") {
		t.Fatalf("the page shows no error; texts %q", tt.Texts())
	}
	if !tt.HasText("重试") {
		t.Fatalf("the page offers no retry; texts %q", tt.Texts())
	}
}

func TestTheAuxiliaryWindowIsOpenedOnlyOnce(t *testing.T) {
	windows := &fakeWindowFactory{}
	aux := newAuxChartWindow(sampleStock(), windows.open)

	aux.OpenChart("600519")
	aux.OpenChart("000001")

	if windows.made != 1 {
		t.Fatalf("the page made %d windows, want 1", windows.made)
	}
	if windows.shown != 2 {
		t.Fatalf("the window was shown %d times, want 2", windows.shown)
	}
	if aux.code.Peek() != "000001" {
		t.Fatalf("the window shows %q, want %q", aux.code.Peek(), "000001")
	}
}

// TestTheChartPageTellsHowToUseIt checks that the page says what the
// mouse and the keys do, as the tooltip of the tip above the chart: a
// chart that says nothing leaves the user guessing what it is, and the
// tip takes no line of its own.
func TestTheChartPageTellsHowToUseIt(t *testing.T) {
	tt := ui.NewTester(chartView(ChartPage(sampleStock(), &fakeOpener{}, nil), "600519"), 1280, 800)
	settle(tt)

	if !tt.HasText("操作提示") {
		t.Fatalf("the page does not offer the tip; texts %q", tt.Texts())
	}
	if err := tt.Hover("操作提示"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	settle(tt)
	for _, want := range []string{"滚轮缩放", "拖动平移", "悬停查看十字光标", "←/→ 移动", "Esc 取消", "按钮回到最新"} {
		if !tt.HasText(want) {
			t.Errorf("the tip does not say %q; texts %q", want, tt.Texts())
		}
	}
}

// TestTheChartPageShowsEveryPeriodAtTheWidthOfASmallWindow checks that
// every period is inside a window of 960: the settings menu opens over
// the page with room to spare instead of sliding out of sight.
func TestTheChartPageShowsEveryPeriodAtTheWidthOfASmallWindow(t *testing.T) {
	const width = 960
	tt := ui.NewTester(chartView(ChartPage(sampleStock(), &fakeOpener{}, nil), "600519"), width, 800)
	settle(tt)
	openChartSettings(t, tt)

	for _, item := range chartPeriods {
		label := item.label
		rect, ok := tt.Find(label)
		if !ok {
			t.Fatalf("the page does not show the period %q; texts %q", label, tt.Texts())
		}
		if rect.X < 0 || rect.X+rect.W > width {
			t.Errorf("the period %q is at %v, outside the window of %d", label, rect, width)
		}
		t.Logf("the period %q is at x=%v..%v", label, rect.X, rect.X+rect.W)
	}
}

// TestTheChartPageKeepsEveryPeriodInReachInANarrowWindow checks the menu
// itself: in a window too narrow for the chips of old, the settings
// still open and the last of the periods is still to be chosen.
func TestTheChartPageKeepsEveryPeriodInReachInANarrowWindow(t *testing.T) {
	const width = 420
	tt := ui.NewTester(chartView(ChartPage(sampleStock(), &fakeOpener{}, nil), "600519"), width, 800)
	settle(tt)
	openChartSettings(t, tt)

	for _, item := range chartPeriods {
		label := item.label
		rect, ok := tt.Find(label)
		if !ok {
			t.Fatalf("the page does not show the period %q; texts %q", label, tt.Texts())
		}
		if rect.X < 0 || rect.X+rect.W > width {
			t.Errorf("the period %q is at %v, outside the window of %d", label, rect, width)
		}
	}
}

// TestTheChartPageSaysWhatTheSubChartDrawsInATip checks that the note of
// the sub chart is the tooltip of the settings it holds, where it says
// what the lines drawn are without squeezing the row.
func TestTheChartPageSaysWhatTheSubChartDrawsInATip(t *testing.T) {
	tt := ui.NewTester(chartView(ChartPage(sampleStock(), &fakeOpener{}, nil), "600519"), 1280, 800)
	settle(tt)

	const settings = "日K · 成交量"
	if !tt.HasText(settings) {
		t.Fatalf("the page does not say its settings; texts %q", tt.Texts())
	}
	if err := tt.Hover(settings); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	settle(tt)

	const note = "柱 成交量 · 线 5日 / 10日 均量"
	if !tt.HasText(note) {
		t.Fatalf("the page does not say what the sub chart draws; texts %q", tt.Texts())
	}
}

// TestTheChartPageShowsTheSummaryAboveTheChart checks the row above the
// chart: the close of the newest bar, how far it moved, what was traded
// in it, and how many of the bars the window holds.
func TestTheChartPageShowsTheSummaryAboveTheChart(t *testing.T) {
	tt := ui.NewTester(chartView(ChartPage(sampleStock(), &fakeOpener{}, nil), "600519"), 1280, 800)
	settle(tt)

	for _, want := range []string{"最新收盘 1452.00", "涨跌幅 +0.97%", "成交量 2.84 万手", "显示 3/3 根"} {
		if !tt.HasText(want) {
			t.Errorf("the page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

// TestTheChartPageWithoutACodeOffersTheWayOut checks that the empty
// state is not a dead end: the user goes to the watchlist and picks a
// stock there.
func TestTheChartPageWithoutACodeOffersTheWayOut(t *testing.T) {
	useTempUIState(t)
	var routes []string
	navigate := func(path string) { routes = append(routes, path) }

	tt := ui.NewTester(chartView(ChartPage(sampleStock(), &fakeOpener{}, navigate), ""), 1280, 800)
	settle(tt)

	if err := tt.Click("去自选股"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if len(routes) != 1 || routes[0] != shell.RouteWatchlist {
		t.Fatalf("the page went to %v, want [%s]", routes, shell.RouteWatchlist)
	}
}

// TestTheSummaryOfTheBars reads the newest bar of a series and the
// window of bars the chart holds: a dash where there is no bar, the
// close and the move where there is one.
func TestTheSummaryOfTheBars(t *testing.T) {
	t.Run("no bars", func(t *testing.T) {
		got := chartSummaryOf(KlineSeries{}, newChartZoom())
		if got.price != "—" || got.change != "—" || got.volume != "—" || got.span != "显示 —" {
			t.Fatalf("the summary of an empty series = %+v, want a dash everywhere", got)
		}
		if got.dir != 0 {
			t.Errorf("the summary of an empty series has the direction %d, want none", got.dir)
		}
	})

	t.Run("the newest bar", func(t *testing.T) {
		got := chartSummaryOf(sampleStock().bars, newChartZoom())
		if got.price != "1452.00" {
			t.Errorf("the price = %q, want 1452.00", got.price)
		}
		if got.change != "+0.97%" {
			t.Errorf("the change = %q, want +0.97%%", got.change)
		}
		if got.volume != "2.84 万手" {
			t.Errorf("the volume = %q, want 2.84 万手", got.volume)
		}
		if got.span != "显示 3/3 根" {
			t.Errorf("the window = %q, want 显示 3/3 根", got.span)
		}
		if got.dir != 1 {
			t.Errorf("the direction = %d, want 1 (the bar rose)", got.dir)
		}
	})

	t.Run("a falling bar", func(t *testing.T) {
		series := KlineSeries{Points: []KlinePoint{{Close: 100}, {Close: 98}}}
		got := chartSummaryOf(series, newChartZoom())
		if got.change != "-2.00%" {
			t.Errorf("the change = %q, want -2.00%%", got.change)
		}
		if got.dir != -1 {
			t.Errorf("the direction = %d, want -1 (the bar fell)", got.dir)
		}
	})

	t.Run("a window of its own", func(t *testing.T) {
		points := make([]KlinePoint, 0, 30)
		for i := 0; i < 30; i++ {
			points = append(points, KlinePoint{Close: 10})
		}
		zoom := newChartZoom()
		zoom.span.Set(20)
		got := chartSummaryOf(KlineSeries{Points: points}, zoom)
		if got.span != "显示 20/30 根" {
			t.Errorf("the window = %q, want 显示 20/30 根", got.span)
		}
	})
}
