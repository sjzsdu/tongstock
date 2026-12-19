package desktop

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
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
	if !tt.HasText("个股详情 · 000001") {
		t.Fatalf("the top bar does not show the stock; texts %q", tt.Texts())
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
	if got := sh.Router().Path(); got != shell.RouteToday {
		t.Fatalf("the router shows %q, want %q", got, shell.RouteToday)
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

	if !tt.HasText("K 线 · 600519") {
		t.Fatalf("the page does not show the chart; texts %q", tt.Texts())
	}
	if tt.HasText("页面内容尚未接入。") {
		t.Fatalf("the placeholder is still there; texts %q", tt.Texts())
	}
}
