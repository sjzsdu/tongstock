package desktop

import (
	"context"
	"strconv"

	"github.com/egoist/mygo/style"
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

// ListPage renders one migrated list page in the shell: a head with the
// title and the refresh, the line of the data date and the status, then
// the table of the read model (desktop-shell spec §3). Empty, error and
// loading are explicit, as states.md asks.
func ListPage(svc ListPageService, pageID string, navigate func(string)) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		data := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (PageData, error) {
			return svc.Page(ctx, pageID)
		})
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		ui.Column().Style(shellPageStyle).Children(func() {
			// 页头：标题 + 刷新。
			ui.Row().Style(style.Of(
				style.Width(style.Fill),
				style.Gap(12),
				style.Align(style.Center),
			)).Children(func() {
				ui.Text(pageTitle(pageID)).Style(shellSectionTitle)
				ui.Spacer()
				ui.Button("刷新").OnClick(refresh)
			})
			ui.Errored(func(err error, reset func()) {
				// The read model words the failure itself (读取方法列表失败：…),
				// which is what states.md shows.
				ui.Text(err.Error()).Style(shellErrorText)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在加载…").Style(shellMutedText)
				}, func() {
					listMetaRow(data)
					listEmptyNote(data)
					listTable(data, pageID, navigate)
				})
			})
		})
	}
}

// listMetaRow is the line of the data date and the status of the data,
// under the head of the page.
func listMetaRow(data *ui.Async[PageData]) {
	ui.Show(func() bool {
		d := data.Get()
		return d.DataDate != "" || d.Status != ""
	}, func() {
		ui.Text(func() string {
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
		}).Style(shellMutedText)
	})
}

// listEmptyNote is what the page says when the list has no rows: the
// words of the read model, which carry the next step (states.md).
func listEmptyNote(data *ui.Async[PageData]) {
	ui.Show(func() bool {
		d := data.Get()
		return len(d.Rows) == 0 && d.Note != ""
	}, func() {
		ui.Column().Style(shellCardStyle).Children(func() {
			ui.Text(func() string { return data.Get().Note }).Style(shellBodyText)
		})
	})
}

// listTable is the table of the page: a header row with one label per
// column, then the rows of the read model. In a narrow window the column
// states.md names is hidden; a row that drills down goes to the detail
// page of its stock.
func listTable(data *ui.Async[PageData], pageID string, navigate func(string)) {
	ui.Show(func() bool { return len(data.Get().Rows) > 0 }, func() {
		ui.Column().Style(shellCardStyle).Children(func() {
			// Header row: one label per visible column, in the read
			// model's order. Its inset matches the padding of the data
			// rows, so the two line up.
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Padding(0, 8))).Children(func() {
				ui.For(func() []PageColumn { return listVisibleColumns(pageID, data.Get().Columns) },
					func(c PageColumn) string { return c.Key },
					func(c PageColumn) {
						ui.Text(c.Label).Style(listHeaderStyle(c.Key))
					})
			})

			// Data rows: keyed by index so duplicate field values stay
			// distinct.
			type keyedRow struct {
				idx int
				row PageRow
			}
			ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.Gap(4))).Children(func() {
				ui.For(func() []keyedRow {
					rows := data.Get().Rows
					out := make([]keyedRow, len(rows))
					for i, r := range rows {
						out[i] = keyedRow{idx: i, row: r}
					}
					return out
				}, func(kr keyedRow) string { return strconv.Itoa(kr.idx) }, func(kr keyedRow) {
					listRow(data, pageID, kr.idx, kr.row, navigate)
				})
			})
		})
	})
}

// listRow is one row of the table: one cell per visible column. A row
// that drills down is clickable and goes to the detail page of the stock
// its key cell names.
func listRow(data *ui.Async[PageData], pageID string, idx int, row PageRow, navigate func(string)) {
	r := ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(12),
		style.Padding(4, 8),
	))
	if key := drillCellKey(pageID); key != "" && navigate != nil {
		if code := row.Cells[key]; code != "" {
			r = r.OnClick(func() { navigate(shell.StockPath(code)) })
		}
	}
	r.Children(func() {
		ui.For(func() []PageColumn { return listVisibleColumns(pageID, data.Get().Columns) },
			func(c PageColumn) string { return c.Key },
			func(c PageColumn) {
				listCell(row, c.Key)
			})
	})
}
