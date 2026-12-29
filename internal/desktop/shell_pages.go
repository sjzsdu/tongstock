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
	Klines(ctx context.Context, code, period string) (KlineSeries, error)
	Page(ctx context.Context, id string) (PageData, error)
}

// MountShellPages mounts the pages of the shell that this issue delivers
// and wires the search box of its sidebar to the detail page of a stock:
// what the search cannot find is said beside the box, never in a dialog.
func MountShellPages(sh *shell.Shell, svc ShellService, opener ChartWindowOpener) {
	sh.Register(shell.RouteStock, StockDetailPage(svc, sh.Navigate))
	sh.Register(shell.RouteChart, ChartPage(svc, opener, sh.Navigate))
	sh.Register(shell.RouteChartOf, ChartPage(svc, opener, sh.Navigate))
	// resolve is the search of the sidebar: the same master and watchlist
	// the chart page reads, so a stock in the master is found here too.
	resolve := searchOf(svc)
	sh.OnSearch(func(query string) {
		// The error of the previous search goes before the new one runs:
		// what the box says always belongs to the last query.
		sh.SetSearchError("")
		code, err := resolve.SearchStock(context.Background(), query)
		if err != nil {
			sh.SetSearchError(err.Error())
			return
		}
		// No code and no error is a choice: the search opened the command
		// palette with the stocks the query names, and the row the user
		// picks there is what goes to the stock's page.
		if code == "" {
			return
		}
		sh.Navigate(shell.StockPath(code))
	})
}

// ExtraService is everything the pages of the remaining functions need: the
// writable watchlist and pools, the market snapshots, the blocks, the news
// topics and the quality gates. *Facade implements it.
type ExtraService interface {
	WatchlistFormService
	PoolFormService
	MarketService
	BlockService
	UniverseService
	TopicService
	OpsService
}

// MountExtraPages mounts the pages the CLI still owned: 自选股 and 股票池
// with their write paths, 市场快照, 板块, 证券主数据, 新闻热点 and 质量与验收.
// The two list pages mounted before this call are replaced by the writable
// versions.
func MountExtraPages(sh *shell.Shell, svc ExtraService) {
	sh.Register(shell.RouteWatchlist, WatchlistPageWithNavigate(svc, sh.Navigate))
	sh.Register(shell.RoutePools, PoolPage(svc, sh.Navigate))
	sh.Register(shell.RouteMarket, MarketPage(svc))
	sh.Register(shell.RouteBlocks, BlocksPage(svc, sh.Navigate))
	sh.Register(shell.RouteUniverse, UniversePage(svc, sh.Navigate))
	sh.Register(shell.RouteTopics, TopicsPage(svc, sh.Navigate))
	sh.Register(shell.RouteOps, OpsPage(svc, sh.Navigate))
}
