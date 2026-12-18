package desktop

import (
	"context"

	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// ShellService is what the pages of the shell read: the detail of a stock,
// its daily bars and the pages of the research lists.
type ShellService interface {
	StockDetail(ctx context.Context, code string) (StockDetail, error)
	DailyKlines(ctx context.Context, code string) (KlineSeries, error)
	Page(ctx context.Context, id string) (PageData, error)
}

// MountShellPages mounts the pages of the shell that this issue delivers
// and wires the search box of its sidebar to the detail page of a stock:
// what the search cannot find is said beside the box, never in a dialog.
func MountShellPages(sh *shell.Shell, svc ShellService, opener ChartWindowOpener) {
	sh.Register(shell.RouteStock, StockDetailPage(svc, sh.Navigate))
	sh.Register(shell.RouteChart, ChartPage(svc, opener, sh.Navigate))
	sh.Register(shell.RouteChartOf, ChartPage(svc, opener, sh.Navigate))
	sh.OnSearch(func(query string) {
		code, err := searchStocks{pages: svc}.SearchStock(context.Background(), query)
		if err != nil {
			sh.SetSearchError(err.Error())
			return
		}
		sh.SetSearchError("")
		sh.Navigate(shell.StockPath(code))
	})
}
