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

// narrowHiddenColumns is the column each list page drops in a narrow
// window, where the sidebar folds (desktop-shell states.md).
var narrowHiddenColumns = map[string]string{
	PageMethods:   "updated",
	PageParadigms: "updated",
	PageSelection: "date",
	PageWatchlist: "added",
	PageBlocks:    "desc",
}

// narrowHiddenColumn is the key of the column the page hides in a narrow
// window, "" when it hides none.
func narrowHiddenColumn(pageID string) string {
	return narrowHiddenColumns[pageID]
}

// drillCellKey is the cell of a row that names the stock its click drills
// into: the signal and watchlist rows carry the stock code
// (desktop-shell spec §3). The rows of 我的方法 / 范式库 / 股票池 have no
// stock behind them and do not drill down: a method is not a stock, and
// pushing its ID into /stock/{code} would land on the failure of a
// lookup that cannot succeed.
func drillCellKey(pageID string) string {
	switch pageID {
	case PageSelection, PageWatchlist:
		return "code"
	default:
		return ""
	}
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
					listSkeleton()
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
			// model's order.
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12))).Children(func() {
				ui.For(func() []PageColumn { return listVisibleColumns(pageID, data.Get().Columns) },
					func(c PageColumn) string { return c.Key },
					func(c PageColumn) {
						ui.Text(c.Label).Style(style.Of(
							style.FontSize(shell.FontLabel),
							style.FontWeight(style.Bold),
							style.TextColor(shell.TextMuted),
						))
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
				ui.Text(row.Cells[c.Key]).Style(listCellStyle(c.Key))
			})
	})
}

// listCellStyle is the style of one cell: the keying columns (ID, code)
// keep their place in a mono face, as states.md asks.
func listCellStyle(key string) style.Attr {
	s := style.Of(
		style.FontSize(shell.FontBody),
		style.TextColor(shell.Text),
	)
	if key == "id" || key == "code" {
		s = style.Of(
			style.FontSize(shell.FontBody),
			style.TextColor(shell.Text),
			style.Font(monoFont),
		)
	}
	return s
}

// listVisibleColumns drops the column the page hides in a narrow window
// (desktop-shell states.md) and keeps the rest in order.
func listVisibleColumns(pageID string, cols []PageColumn) []PageColumn {
	hidden := narrowHiddenColumn(pageID)
	if hidden == "" || windowWidth() >= shell.NarrowWidth {
		return cols
	}
	out := make([]PageColumn, 0, len(cols))
	for _, c := range cols {
		if c.Key != hidden {
			out = append(out, c)
		}
	}
	return out
}

// listSkeleton is the loading state of a list page (desktop-shell
// states.md): the table before its rows arrive, as gray blocks on the
// shell's tokens, a header row above them. The loading text stays in the
// card, in the color of the card it sits on: invisible to the eye, and
// still there for assistive technology and the tests.
func listSkeleton() {
	ui.Column().Role(ui.RoleTable).Style(style.Of(
		style.Width(style.Fill),
		style.Background(shell.Surface),
		style.BorderColor(shell.Border),
		style.BorderWidth(1),
		style.Radius(10),
		style.Padding(12),
		style.Gap(8),
	)).Children(func() {
		ui.Text("正在加载…").Style(style.Of(
			style.FontSize(shell.FontBody),
			style.TextColor(shell.Surface),
		))
		skeletonRow([]float32{48, 120, 72, 56, 64, 96}, ui.RoleColumnHeader)
		for i := 0; i < 4; i++ {
			skeletonRow([]float32{64, 160, 96, 72, 88, 120}, ui.RoleCell)
		}
	})
}

// skeletonRow is one row of the skeleton: gray blocks in the widths the
// columns will have, named by role for assistive technology.
func skeletonRow(widths []float32, role ui.AccessRole) {
	ui.Row().Role(ui.RoleRow).Style(style.Of(
		style.Width(style.Fill),
		style.Gap(12),
	)).Children(func() {
		for _, w := range widths {
			ui.Box().Role(role).Style(style.Of(
				style.Width(w),
				style.Height(14),
				style.Background(shell.Border),
				style.Radius(4),
			))
		}
	})
}
