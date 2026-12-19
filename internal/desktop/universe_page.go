package desktop

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// UniverseService is what the securities master page reads.
type UniverseService interface {
	Universe(query string) (UniverseView, error)
}

// PageUniverse is the read model id of the securities master page.
const PageUniverse = "universe"

// universeExchanges are the choices of the exchange filter: all of them,
// and then the exchanges the master holds.
var universeExchanges = []string{"", "sh", "sz", "bj"}

// universeColumns are the columns of the 证券主数据 table.
var universeColumns = []PageColumn{
	{"code", "代码"}, {"name", "名称"}, {"exchange", "交易所"},
	{"price", "现价"}, {"change", "涨跌幅"}, {"cap", "流通市值"}, {"updated", "更新"},
}

// UniversePage is 证券主数据: the local master, searchable and sortable,
// filtered by exchange. A row opens the stock it names.
func UniversePage(svc UniverseService, navigate func(string)) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		query := ui.NewSignal("")
		exchange := ui.NewSignal(0)
		meta := ui.NewSignal("")
		view := ui.NewAsync(func() string {
			return fmt.Sprintf("%d|%s", revision.Get(), query.Peek())
		}, func(ctx context.Context, key string) (UniverseView, error) {
			_, q, _ := strings.Cut(key, "|")
			return svc.Universe(q)
		})
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		// current is the exchange the filter holds, "" for all of them.
		current := func() string {
			i := exchange.Get()
			if i < 0 || i >= len(universeExchanges) {
				return ""
			}
			return universeExchanges[i]
		}
		// rows are the rows the table shows: the ones of the exchange
		// the filter holds.
		rows := func() []PageRow {
			return universePageRows(view.Get(), current())
		}

		ui.Column().Style(shellPageStyle).Children(func() {
			PageHeader("证券主数据", func() string { return meta.Get() }, func() {
				ui.Button("刷新").OnClick(refresh)
			})
			SectionCard("查询", "按代码或名称过滤；留空显示全部（最多 500 行）。", func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
					ui.TextInput(query).Placeholder("600519 / 茅台").Label("查询")
					ui.PrimaryButton("查询").OnClick(refresh)
				})
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
					ui.Text("交易所").Style(shellMutedText)
					ui.Segmented(exchange, "全部", "sh", "sz", "bj")
				})
			})
			ui.Errored(func(err error, reset func()) {
				ErrorState(err, reset)
			}, func() {
				// The count of the head is read inside the error
				// boundary, so that a failed read shows the error
				// and not a panic.
				ui.Watch(func() string {
					return universeMetaText(view.Get(), current(), len(rows()))
				}, func(v, _ string) { meta.Set(v) })
				ui.Loading(func() {
					LoadingRows(3)
				}, func() {
					DeskTable(DeskTableOptions{
						PageID:     PageUniverse,
						Columns:    universeColumns,
						Rows:       rows,
						OnActivate: func(row PageRow) { openStock(navigate, row.Cells["code"]) },
						EmptyTitle: "没有证券",
						EmptyHint:  func() string { return view.Get().Note },
					})
				})
			})
		})
	}
}

// universePageRows are the rows of the 证券主数据 table: the securities of
// the master, leaving out the ones of another exchange when the filter
// holds one.
func universePageRows(v UniverseView, exchange string) []PageRow {
	out := make([]PageRow, 0, len(v.Rows))
	for _, row := range v.Rows {
		if exchange != "" && row.Exchange != exchange {
			continue
		}
		price, change := "—", "—"
		if row.Price > 0 {
			price = fmt.Sprintf("%.2f", row.Price)
			change = fmt.Sprintf("%+.2f%%", row.ChangePct)
		}
		out = append(out, pageRow(map[string]string{
			"code": row.Code, "name": row.Name, "exchange": row.Exchange,
			"price":   price,
			"change":  change,
			"cap":     fmt.Sprintf("%.2f", row.MarketCap),
			"updated": row.Updated,
		}))
	}
	return out
}

// universeMetaText is what the head of the page says: how many securities
// the master holds, and how many of them show.
func universeMetaText(v UniverseView, exchange string, shown int) string {
	parts := []string{fmt.Sprintf("共 %d 只", v.Total)}
	if exchange != "" {
		parts = append(parts, exchange)
	}
	if shown >= universeRows {
		parts = append(parts, fmt.Sprintf("当前显示前 %d 行", universeRows))
	} else {
		parts = append(parts, fmt.Sprintf("当前显示 %d 行", shown))
	}
	return strings.Join(parts, "，")
}
