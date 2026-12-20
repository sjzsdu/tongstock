package desktop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// UniverseService is what the securities master page reads.
type UniverseService interface {
	// Universe lists the securities of the local master: those of one
	// exchange, and those whose code or name match the query.
	Universe(query, exchange string) (UniverseView, error)
}

// PageUniverse is the read model id of the securities master page.
const PageUniverse = "universe"

// universeExchanges are the choices of the exchange filter: all of them,
// and then the exchanges the master holds.
var universeExchanges = []string{"", "sh", "sz", "bj"}

// universeExchangeNames are the names the page shows for the exchanges
// of the filter.
var universeExchangeNames = map[string]string{
	"sh": "上海", "sz": "深圳", "bj": "北交所",
}

// universeExchangeName is the name of an exchange, and its code itself
// when the page does not name it.
func universeExchangeName(code string) string {
	if name, ok := universeExchangeNames[code]; ok {
		return name
	}
	return code
}

// universeColumns are the columns of the 证券主数据 table. The unit of a
// figure lives in the header of its column, so that a cell holds the
// number alone and never wraps.
var universeColumns = []PageColumn{
	{"code", "代码"}, {"name", "名称"}, {"exchange", "交易所"},
	{"price", "现价"}, {"change", "涨跌幅"},
	{"cap", "流通市值（亿元）"}, {"updated", "更新"},
}

// universeQueryTip is what the card of the filter says on hover: what
// the filter does, and where the data comes from.
const universeQueryTip = "按代码或名称过滤本地证券主数据：输入即搜，回车或「查询」立即生效。" +
	"交易所在读库时筛选，每个市场都按自己的代码列出。" +
	"数据只来自本地库，刷新只重读本地库，不联网抓取。"

// universeSearchDebounce is how long the input waits before it reads the
// master again: typing fast reads the master once, not once per key.
const universeSearchDebounce = 150 * time.Millisecond

// universeKey is what the page reads the master by: the revision of the
// data, the query in force and the exchange of the filter.
type universeKey struct {
	revision int
	query    string
	exchange int
}

// universeData is one read of the master: what the page shows and the
// rows it shows it in. The rows are built once, when the master is
// read: a table of thousands of rows must not build them again on every
// frame.
type universeData struct {
	view UniverseView
	rows []PageRow
}

// universeExchangeOf is the exchange of the filter at an index, and no
// exchange at all when the index is out of the list.
func universeExchangeOf(index int) string {
	if index < 0 || index >= len(universeExchanges) {
		return ""
	}
	return universeExchanges[index]
}

// UniversePage is 证券主数据: the local master, searchable and sortable,
// filtered by exchange. A row opens the stock it names.
//
// The filter runs when the master is read, so every market shows its own
// securities. The table takes the room the window has and scrolls inside
// it, so that a long list is reachable in a short window. What the page
// has to say about itself is a tooltip: the page itself stays quiet.
func UniversePage(svc UniverseService, navigate func(string)) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		typed := ui.NewSignal("")
		query := ui.NewSignal("")
		exchange := ui.NewSignal(0)
		meta := ui.NewSignal("")
		data := ui.NewAsync(func() universeKey {
			return universeKey{
				revision: revision.Get(),
				query:    query.Get(),
				exchange: exchange.Get(),
			}
		}, func(ctx context.Context, key universeKey) (universeData, error) {
			view, err := svc.Universe(key.query, universeExchangeOf(key.exchange))
			if err != nil {
				return universeData{}, err
			}
			return universeData{view: view, rows: universePageRows(view)}, nil
		})
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		// The window the page belongs to. MyGo's signals may only be
		// written on its thread, so what the debounce writes from its
		// own goroutine is posted to it.
		ctx := currentContext()
		var timer *time.Timer
		// applyNow filters at once: the button and the return key do
		// not wait for the moment the debounce waits for.
		applyNow := func() {
			if timer != nil {
				timer.Stop()
				timer = nil
			}
			query.Set(strings.TrimSpace(typed.Peek()))
		}
		// schedule filters a moment after the last key, so that typing
		// does not read the master on every key.
		schedule := func(value string) {
			if timer != nil {
				timer.Stop()
			}
			value = strings.TrimSpace(value)
			if value == "" {
				if query.Peek() != "" {
					query.Set("")
				}
				return
			}
			timer = time.AfterFunc(universeSearchDebounce, func() {
				if ctx == nil {
					query.Set(value)
					return
				}
				ctx.Post(func() { query.Set(value) })
			})
		}
		// current is the exchange the filter holds, "" for all of them.
		current := func() string { return universeExchangeOf(exchange.Get()) }
		// rows are the rows the table shows: the securities the filter
		// matched.
		rows := func() []PageRow { return data.Get().rows }

		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			PageHeader("证券主数据", func() string { return meta.Get() }, func() {
				ui.Button("刷新").
					Tooltip("重新读取本地证券主数据；只读本地库，不联网抓取。").
					OnClick(refresh)
			})
			// The body takes the room the window has, and the table
			// inside it scrolls: a long list is reachable in a short
			// window, and the page never grows past the window.
			ui.Column().Style(style.Of(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(0),
				style.Gap(16),
			)).Children(func() {
				SectionCardTip("查询与筛选", universeQueryTip, func() {
					ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
						ui.SearchField(typed).
							Placeholder("代码或名称，如 600519 或 贵州茅台").
							OnSubmit(applyNow).
							Label("搜索证券主数据").
							Style(style.Grow(1), style.MinWidth(220))
						ui.PrimaryButton("查询").
							Tooltip("按代码或名称过滤本地证券主数据；输入即搜，回车立即查询。").
							OnClick(applyNow)
					})
					ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
						ui.Text("交易所").Style(shellMutedText)
						ui.Segmented(exchange, "全部", "上海", "深圳", "北交所").
							Tooltip("交易所在读库时筛选：每个市场都按自己的代码列出，不会只显示第一个市场的证券。")
					})
				})
				// The input filters as the user types: the watcher waits
				// for the last key before the master is read.
				ui.Watch(func() string { return typed.Get() }, func(value, _ string) {
					schedule(value)
				})
				ui.Errored(func(err error, reset func()) {
					ErrorState(err, reset)
				}, func() {
					// The count of the head is read inside the error
					// boundary, so that a failed read shows the error
					// and not a panic.
					ui.Watch(func() string {
						return universeMetaText(data.Get().view, current(), len(rows()))
					}, func(v, _ string) { meta.Set(v) })
					ui.Loading(func() {
						LoadingRows(3)
					}, func() {
						ui.Column().Style(style.Of(
							style.Width(style.Fill),
							style.Grow(1),
							style.MinHeight(260),
						)).Children(func() {
							DeskTable(DeskTableOptions{
								PageID:     PageUniverse,
								Columns:    universeColumns,
								Rows:       rows,
								OnActivate: func(row PageRow) { openStock(navigate, row.Cells["code"]) },
								FillHeight: true,
								EmptyTitle: "没有证券",
								EmptyHint:  func() string { return data.Get().view.Note },
							})
						})
					})
				})
			})
		})
	}
}

// universePageRows are the rows of the 证券主数据 table: the securities
// the filter matched, with the figures the master holds of them. A
// figure the master does not have is written as a dash, never as a zero.
func universePageRows(v UniverseView) []PageRow {
	out := make([]PageRow, 0, len(v.Rows))
	for _, row := range v.Rows {
		price, change := "—", "—"
		if row.Price > 0 {
			price = fmt.Sprintf("%.2f", row.Price)
			change = fmt.Sprintf("%+.2f%%", row.ChangePct)
		}
		cap := "—"
		if row.MarketCap > 0 {
			cap = fmt.Sprintf("%.2f", row.MarketCap)
		}
		updated := row.Updated
		if updated == "" {
			updated = "—"
		}
		out = append(out, pageRow(map[string]string{
			"code": row.Code, "name": row.Name,
			"exchange": universeExchangeName(row.Exchange),
			"price":    price,
			"change":   change,
			"cap":      cap,
			"updated":  updated,
		}))
	}
	return out
}

// universeMetaText is what the head of the page says: how many
// securities the master holds, how many of them each exchange has, and
// how many the filter shows.
func universeMetaText(v UniverseView, exchange string, shown int) string {
	parts := []string{fmt.Sprintf("共 %d 只", v.Total)}
	for _, code := range []string{"sh", "sz", "bj"} {
		parts = append(parts, fmt.Sprintf("%s %d", universeExchangeName(code), v.Exchanges[code]))
	}
	if exchange != "" {
		parts = append(parts, fmt.Sprintf("筛选 %s", universeExchangeName(exchange)))
	}
	parts = append(parts, fmt.Sprintf("显示 %d 行", shown))
	return strings.Join(parts, " · ")
}
