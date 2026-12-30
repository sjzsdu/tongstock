package desktop

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/internal/simtrading"
	"github.com/sjzsdu/tongstock/internal/trading"
)

// fakeShellService is what the pages of the shell read: the stock, and
// the pages of the research lists.
type fakeShellService struct {
	stock *fakeStock
	pages *fakePages
}

func (f *fakeShellService) StockDetail(ctx context.Context, code string) (StockDetail, error) {
	return f.stock.StockDetail(ctx, code)
}

func (f *fakeShellService) DailyKlines(ctx context.Context, code string) (KlineSeries, error) {
	return f.stock.DailyKlines(ctx, code)
}

func (f *fakeShellService) Klines(ctx context.Context, code, period string) (KlineSeries, error) {
	return f.stock.Klines(ctx, code, period)
}

func (f *fakeShellService) Page(ctx context.Context, id string) (PageData, error) {
	return f.pages.Page(ctx, id)
}

// MethodLibrary 与 MethodDetail 让这个替身也能服务方法库页面和详情页。
func (f *fakeShellService) MethodLibrary(ctx context.Context) (MethodLibraryView, error) {
	return f.pages.MethodLibrary(ctx)
}

func (f *fakeShellService) MethodDetail(ctx context.Context, id string) (*MethodDetailView, error) {
	return f.pages.MethodDetail(ctx, id)
}

// mountedShell is a shell with the pages of this issue in it.
func mountedShell(t *testing.T) (*shell.Shell, *ui.Tester) {
	t.Helper()
	svc := &fakeShellService{stock: sampleStock(), pages: &fakePages{page: watchlistPage()}}
	sh := shell.New(shell.Options{})
	MountShellPages(sh, svc, &fakeOpener{})
	tt := ui.NewTester(sh.View(), 1280, 800)
	settle(tt)
	return sh, tt
}

func TestTheSearchOfTheSidebarGoesToTheDetailPageOfTheStock(t *testing.T) {
	sh, tt := mountedShell(t)

	if err := tt.Focus("搜索股票"); err != nil {
		t.Fatal(err)
	}
	tt.Type("平安银行")
	tt.KeyPress(0, ui.KeyEnter)
	settle(tt)

	if got := sh.Router().Path(); got != "/stock/000001" {
		t.Fatalf("the router shows %q, want %q", got, "/stock/000001")
	}
	if !tt.HasText("查看 K 线") {
		t.Fatalf("the detail page does not show the stock; texts %q", tt.Texts())
	}
	if rect, ok := tt.Find("个股详情 · 000001"); ok && rect.Y < shell.TopBarHeight {
		t.Fatalf("the top bar repeats the title of the page at y=%v; texts %q", rect.Y, tt.Texts())
	}
}

// searchMasterService is a shell service that also carries the securities
// master, as the facade does in the desktop app.
type searchMasterService struct {
	*fakeShellService
	search *fakeStockSearch
}

func (s *searchMasterService) SearchStocks(ctx context.Context, query string) ([]StockSuggestion, error) {
	return s.search.SearchStocks(ctx, query)
}

func TestTheSearchOfTheSidebarFindsAStockOnlyInTheMaster(t *testing.T) {
	master := &fakeStockSearch{items: []StockSuggestion{
		{Code: "300418", Name: "昆仑万维", Exchange: "sz"},
	}}
	svc := &searchMasterService{
		fakeShellService: &fakeShellService{stock: sampleStock(), pages: &fakePages{page: watchlistPage()}},
		search:           master,
	}
	sh := shell.New(shell.Options{})
	MountShellPages(sh, svc, &fakeOpener{})
	tt := ui.NewTester(sh.View(), 1280, 800)
	settle(tt)

	if err := tt.Focus("搜索股票"); err != nil {
		t.Fatal(err)
	}
	tt.Type("昆仑万维")
	tt.KeyPress(0, ui.KeyEnter)
	settle(tt)

	if got := sh.Router().Path(); got != "/stock/300418" {
		t.Fatalf("the sidebar did not find the stock of the master: route %q; texts %q", got, tt.Texts())
	}
	if tt.HasText("未找到匹配的股票") {
		t.Fatalf("the sidebar says the stock is missing; texts %q", tt.Texts())
	}
	if master.calls != 1 {
		t.Fatalf("the master was read %d times, want 1", master.calls)
	}
}

// multiMatchPage is the watchlist the search reads when two stocks share the
// name the user types.
func multiMatchPage() PageData {
	return PageData{
		Title:   "自选股",
		Columns: []PageColumn{{"code", "代码"}, {"name", "名称"}},
		Rows: []PageRow{
			{Cells: map[string]string{"code": "000001", "name": "平安银行"}},
			{Cells: map[string]string{"code": "601318", "name": "中国平安"}},
		},
	}
}

// searchableBackend is a shell backend that also answers the stock search of
// the command palette, so a test can choose a row there.
type searchableBackend struct {
	items []shell.StockResult
}

func (b searchableBackend) IsOffline() bool { return false }
func (b searchableBackend) Status(context.Context) (shell.Status, error) {
	return shell.Status{}, nil
}
func (b searchableBackend) Syncing() ui.Reader[bool] { return ui.NewSignal(false) }
func (b searchableBackend) Refresh() (<-chan shell.Progress, error) {
	ch := make(chan shell.Progress)
	close(ch)
	return ch, nil
}
func (b searchableBackend) SearchStocks(context.Context, string) ([]shell.StockResult, error) {
	return b.items, nil
}

func TestSeveralMatchesOpenThePaletteWithoutAnError(t *testing.T) {
	svc := &fakeShellService{stock: sampleStock(), pages: &fakePages{page: multiMatchPage()}}
	sh := shell.New(shell.Options{Backend: searchableBackend{items: []shell.StockResult{
		{Code: "000001", Name: "平安银行", Meta: "sz"},
		{Code: "601318", Name: "中国平安", Meta: "sh"},
	}}})
	MountShellPages(sh, svc, &fakeOpener{})
	tt := ui.NewTester(sh.View(), 1280, 800)
	settle(tt)

	if err := tt.Focus("搜索股票"); err != nil {
		t.Fatal(err)
	}
	tt.Type("平安")
	tt.KeyPress(0, ui.KeyEnter)
	settle(tt)

	if tt.HasText("多条匹配") {
		t.Fatalf("the search box shows an error although the palette chose; texts %q", tt.Texts())
	}
	if got := sh.Router().Path(); got != shell.RouteHome {
		t.Fatalf("the router shows %q, want %q until a stock is chosen", got, shell.RouteHome)
	}
	if !tt.HasText("搜索命令、股票或页面") {
		t.Fatalf("the command palette did not open; texts %q", tt.Texts())
	}
	if !tt.HasText("平安银行 · 000001") || !tt.HasText("中国平安 · 601318") {
		t.Fatalf("the palette does not list the matches; texts %q", tt.Texts())
	}

	// The row the user picks opens the stock, and the search box stays
	// without an error.
	if err := tt.Focus("搜索命令、股票或页面"); err != nil {
		t.Fatal(err)
	}
	tt.KeyPress(0, ui.KeyEnter)
	settle(tt)

	if got := sh.Router().Path(); got != "/stock/000001" {
		t.Fatalf("the chosen stock is %q, want %q", got, "/stock/000001")
	}
	if tt.HasText("多条匹配") || tt.HasText("未找到匹配的股票") {
		t.Fatalf("the search box shows an error after the choice; texts %q", tt.Texts())
	}
}

func TestANewSearchClearsTheOldErrorOfTheBox(t *testing.T) {
	sh, tt := mountedShell(t)
	sh.SetSearchError("上一次的错误")
	settle(tt)

	if !tt.HasText("上一次的错误") {
		t.Fatalf("the search box shows no error; texts %q", tt.Texts())
	}

	if err := tt.Focus("搜索股票"); err != nil {
		t.Fatal(err)
	}
	tt.Type("平安银行")
	tt.KeyPress(0, ui.KeyEnter)
	settle(tt)

	if tt.HasText("上一次的错误") {
		t.Fatalf("the search box keeps the old error; texts %q", tt.Texts())
	}
	if got := sh.Router().Path(); got != "/stock/000001" {
		t.Fatalf("the router shows %q, want %q", got, "/stock/000001")
	}
}

func TestTheSearchOfTheSidebarSaysBesideTheBoxWhatItCannotFind(t *testing.T) {
	sh, tt := mountedShell(t)

	if err := tt.Focus("搜索股票"); err != nil {
		t.Fatal(err)
	}
	tt.Type("不存在的股票")
	tt.KeyPress(0, ui.KeyEnter)
	settle(tt)

	if !tt.HasText("未找到匹配的股票：不存在的股票") {
		t.Fatalf("the search box shows no error; texts %q", tt.Texts())
	}
	if got := sh.Router().Path(); got != shell.RouteHome {
		t.Fatalf("the router shows %q, want %q", got, shell.RouteHome)
	}
}

func TestTheStockRouteShowsTheDetailPageOfTheStock(t *testing.T) {
	sh, tt := mountedShell(t)

	sh.Navigate(shell.StockPath("600519"))
	settle(tt)

	if !tt.HasText("贵州茅台") {
		t.Fatalf("the page does not show the stock; texts %q", tt.Texts())
	}
	if tt.HasText("页面内容尚未接入。") {
		t.Fatalf("the placeholder is still there; texts %q", tt.Texts())
	}
}

func TestTheChartRouteShowsTheChartPage(t *testing.T) {
	sh, tt := mountedShell(t)

	sh.Navigate(shell.ChartPath("600519"))
	settle(tt)

	if !tt.HasText("代码 600519") {
		t.Fatalf("the page does not show the chart; texts %q", tt.Texts())
	}
	if tt.HasText("页面内容尚未接入。") {
		t.Fatalf("the placeholder is still there; texts %q", tt.Texts())
	}
}

type fakeSimPageService struct {
	SimTradingService
}

func (f *fakeSimPageService) SimListAccounts(context.Context) ([]simtrading.Account, error) {
	return []simtrading.Account{{ID: "acc-1", Name: "测试账户"}}, nil
}

func (f *fakeSimPageService) SimPositions(context.Context, string) ([]simtrading.Position, error) {
	return []simtrading.Position{{
		AccountID: "acc-1", Code: "600519", Name: "贵州茅台", Quantity: 100,
		AverageCost: 10, LastPrice: 10.5, ChangePct: 5,
	}}, nil
}

func (f *fakeSimPageService) SimOrders(context.Context, string) ([]simtrading.Order, error) {
	return []simtrading.Order{{
		ID: "order-1", AccountID: "acc-1", Code: "600519", Side: trading.OrderBuy,
		Quantity: 100, Status: "filled", CreatedAt: time.Date(2026, 12, 30, 10, 0, 0, 0, time.Local),
	}}, nil
}

func (f *fakeSimPageService) SimPerformance(context.Context, string) (*simtrading.Performance, error) {
	return &simtrading.Performance{
		CurrentCash: 900000, PositionValue: 1050, TotalEquity: 901050,
		TotalReturnPct: 1.25, MaxDrawdownPct: 2.5, FillCount: 1,
	}, nil
}

func TestTheSimPageShowsPositionChangeAndColoredDirectionLabels(t *testing.T) {
	sh := shell.New(shell.Options{})
	sh.Register(shell.RouteSim, SimPage(&fakeSimPageService{}))
	tt := ui.NewTester(sh.View(), 1280, 800)

	sh.Navigate(shell.RouteSim)
	settle(tt)

	for _, want := range []string{
		"当前持仓", "涨跌幅", "+5.00%", "+50.00", "买入",
	} {
		if !tt.HasText(want) {
			t.Fatalf("the sim page does not show %q; texts %q", want, tt.Texts())
		}
	}
	if tt.HasText("buy") {
		t.Fatalf("the order side still shows the raw enum; texts %q", tt.Texts())
	}
	if simSideColor(string(trading.OrderBuy)) != shell.PriceUp {
		t.Fatal("buy side should use the rising/red color")
	}
	if simSideColor(string(trading.OrderSell)) != shell.PriceDown {
		t.Fatal("sell side should use the falling/green color")
	}
	if simDrawdownColor(2.5) != shell.PriceDown {
		t.Fatal("a drawdown should use the falling/green color")
	}
	if deskChangeColor("+1.25%") != shell.PriceUp || deskChangeColor("-1.25%") != shell.PriceDown {
		t.Fatal("change values should use the market direction colors")
	}
}
