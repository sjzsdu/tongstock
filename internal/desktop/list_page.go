package desktop

import (
	"context"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// ListPageService is what a list page of the shell reads: the read model
// of one migrated page. *Facade implements it; headless tests use an
// in-memory fake.
type ListPageService interface {
	Page(ctx context.Context, id string) (PageData, error)
}

// MountListPages mounts the five research/market list pages of this issue
// in the shell: 我的选股方法 / 范式库 / 信号筛选 / 自选股 / 股票池
// (desktop-shell spec §3). The rows that drill down go to the detail page
// of a stock.
func MountListPages(sh *shell.Shell, svc ListPageService) {
	sh.Register(shell.RouteMethods, ListPage(svc, PageMethods, sh.Navigate))
	sh.Register(shell.RouteParadigms, ListPage(svc, PageParadigms, sh.Navigate))
	sh.Register(shell.RouteSelection, ListPage(svc, PageSelection, sh.Navigate))
	sh.Register(shell.RouteWatchlist, ListPage(svc, PageWatchlist, sh.Navigate))
	sh.Register(shell.RoutePools, ListPage(svc, PageBlocks, sh.Navigate))
}

// ListPage renders one migrated list page in the shell: the head with the
// title, the data date and the refresh, then the table of the read model
// (desktop-shell spec §3). Empty, error and loading are explicit, as
// states.md asks.
func ListPage(svc ListPageService, pageID string, navigate func(string)) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		data := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (PageData, error) {
			return svc.Page(ctx, pageID)
		})
		meta := ui.NewSignal("")
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		ui.Column().Style(shellPageStyle).Children(func() {
			PageHeader(pageTitle(pageID), func() string { return meta.Get() }, func() {
				ui.Button("刷新").OnClick(refresh)
			})
			OfflineBanner(svc)
			ui.Errored(func(err error, reset func()) {
				ErrorState(err, reset)
			}, func() {
				// The line of the data date and the status is read inside
				// the error boundary, so that a failed read shows the
				// error and not a panic.
				ui.Watch(func() string { return listMetaText(data) }, func(v, _ string) { meta.Set(v) })
				ui.Loading(func() {
					LoadingRows(3)
				}, func() {
					listTable(data, pageID, navigate)
				})
			})
		})
	}
}

// listMetaText is the line of the data date and the status of the data,
// which the head of the page shows under its title.
func listMetaText(data *ui.Async[PageData]) string {
	d := data.Get()
	out := ""
	if d.DataDate != "" {
		out += "数据日期 " + d.DataDate
	}
	if d.Status != "" {
		if out != "" {
			out += " · "
		}
		out += "状态 " + d.Status
	}
	return out
}

// listMetaRow is the line of the data date and the status of the data,
// under the head of the page.
func listMetaRow(data *ui.Async[PageData]) {
	ui.Show(func() bool {
		d := data.Get()
		return d.DataDate != "" || d.Status != ""
	}, func() {
		ui.Text(listMetaText(data)).Style(shellMutedText)
	})
}

// listEmptyNote is what the page says when the list has no rows: the
// words of the read model, which carry the next step (states.md).
func listEmptyNote(data *ui.Async[PageData]) {
	ui.Show(func() bool {
		d := data.Get()
		return len(d.Rows) == 0 && d.Note != ""
	}, func() {
		EmptyState("没有数据", data.Get().Note, nil)
	})
}

// listTable is the table of the page: the columns of the read model, which
// the user sorts, resizes and pins, and its rows, which scroll inside the
// card. In a narrow window the column states.md names is hidden; a row
// that drills down goes to the detail page of its stock.
func listTable(data *ui.Async[PageData], pageID string, navigate func(string)) {
	activate := func(row PageRow) {
		if navigate == nil {
			return
		}
		key := drillCellKey(pageID)
		if key == "" {
			return
		}
		if code := row.Cells[key]; code != "" {
			navigate(shell.StockPath(code))
		}
	}
	deskTableOf(data, DeskTableOptions{
		PageID:     pageID,
		Rows:       func() []PageRow { return data.Get().Rows },
		OnActivate: activate,
		Cell:       listCell(pageID),
		EmptyTitle: "没有数据",
		EmptyHint:  func() string { return data.Get().Note },
	})
}

// listCell is how the table of a page draws its cells: 范式库 keeps the
// side, the review state and the reliability of a paradigm as the kernel
// writes them and shows them in Chinese (page_paradigms.go). The other
// pages have no cell of their own.
func listCell(pageID string) func(PageRow, PageColumn) {
	if pageID == PageParadigms {
		return paradigmCell
	}
	return nil
}
