package desktop

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/pkg/stockpool"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// The pages of the functions the CLI still owns: the watchlist and the pools
// the user edits in place, the securities master, the market snapshots, the
// blocks, the news topics and the quality / acceptance gates. Every one reads
// and writes through the facade; the page only renders.

// pageHead is the head of a page: its title and the refresh button.
func pageHead(title string, refresh func()) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(12),
		style.Align(style.Center),
	)).Children(func() {
		ui.Text(title).Style(shellSectionTitle)
		ui.Spacer()
		if refresh != nil {
			ui.Button("刷新").OnClick(refresh)
		}
	})
}

// feedbackLine is the line under a form: what the last action said.
func feedbackLine(message *ui.Signal[string], errText *ui.Signal[string]) {
	ui.Show(func() bool { return errText.Get() != "" }, func() {
		ui.Text(func() string { return errText.Get() }).Style(shellErrorText)
	})
	ui.Show(func() bool { return message.Get() != "" }, func() {
		ui.Text(func() string { return message.Get() }).Style(shellMutedText)
	})
}

// pageTable renders a table from a read model the page already holds. It is
// the same layout as the list pages, so a page that adds a tool above its
// table still lines up.
func pageTable(columns []PageColumn, rows func() []PageRow, pageID string, navigate func(string)) {
	pageTableWith(false, columns, rows, pageID, navigate)
}

// pageTableFill is pageTable in a card that takes the rest of the column, so
// that a long table scrolls inside the window instead of pushing the page
// past it. The tab panels use it.
func pageTableFill(columns []PageColumn, rows func() []PageRow, pageID string, navigate func(string)) {
	pageTableWith(true, columns, rows, pageID, navigate)
}

func pageTableWith(fill bool, columns []PageColumn, rows func() []PageRow, pageID string, navigate func(string)) {
	ui.Show(func() bool { return len(rows()) > 0 }, func() {
		card := ui.Column().Style(shellCardStyle)
		if fill {
			card = card.Style(style.Grow(1), style.MinHeight(0))
		}
		card.Children(func() {
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Padding(0, 8))).Children(func() {
				ui.For(func() []PageColumn { return listVisibleColumns(pageID, columns) },
					func(c PageColumn) string { return c.Key },
					func(c PageColumn) {
						ui.Text(c.Label).Style(listHeaderStyle(c.Key))
					})
			})
			ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.Gap(4))).Children(func() {
				ui.For(rows, func(r PageRow) string {
					return rowKey(r)
				}, func(r PageRow) {
					row := ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Padding(4, 8)))
					if key := drillCellKey(pageID); key != "" && navigate != nil {
						if code := r.Cells[key]; code != "" {
							row = row.OnClick(func() { navigate(shell.StockPath(code)) })
						}
					}
					row.Children(func() {
						ui.For(func() []PageColumn { return listVisibleColumns(pageID, columns) },
							func(c PageColumn) string { return c.Key },
							func(c PageColumn) {
								listCell(r, c.Key)
							})
					})
				})
			})
		})
	})
}

// rowKey keys a row by the cell that names it: the block of a membership
// row, then the ID, the code or the date the page shows.
func rowKey(row PageRow) string {
	if block := row.Cells["block"]; block != "" {
		return "block:" + block + "/" + row.Cells["code"]
	}
	for _, key := range []string{"id", "code", "name", "check", "rank", "date"} {
		if value := row.Cells[key]; value != "" {
			return key + ":" + value
		}
	}
	return fmt.Sprintf("%v", row.Cells)
}

// noteCard is the card that says why a table is empty or what a page means.
func noteCard(note string) {
	if strings.TrimSpace(note) == "" {
		return
	}
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Text(note).Style(shellBodyText)
	})
}

// formRow starts a row of a form: the fields the page submits.
func formCard(title, hint string, fields func()) {
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Text(title).Style(shellSectionTitle)
		if hint != "" {
			ui.Text(hint).Style(shellMutedText)
		}
		fields()
	})
}

// WatchlistFormService is what the writable watchlist page calls.
type WatchlistFormService interface {
	ListPageService
	AddWatchlist(code, name, group, note string) (watchlist.WatchlistStock, error)
	RemoveWatchlist(code string) error
	UpdateWatchlistNote(code, note string) error
	UpdateWatchlistGroup(code, group string) error
}

// WatchlistPage is 自选股 with its write paths: add, remove, note and group.
func WatchlistPage(svc WatchlistFormService) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		data := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (PageData, error) {
			return svc.Page(ctx, PageWatchlist)
		})
		code := ui.NewSignal("")
		name := ui.NewSignal("")
		group := ui.NewSignal("default")
		note := ui.NewSignal("")
		message := ui.NewSignal("")
		errText := ui.NewSignal("")
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		add := func() {
			stock, err := svc.AddWatchlist(code.Peek(), name.Peek(), group.Peek(), note.Peek())
			if err != nil {
				errText.Set(err.Error())
				return
			}
			errText.Set("")
			message.Set(fmt.Sprintf("已添加 %s %s（分组 %s）", stock.Code, stock.Name, group.Peek()))
			code.Set("")
			name.Set("")
			note.Set("")
			refresh()
		}
		remove := func() {
			if err := svc.RemoveWatchlist(code.Peek()); err != nil {
				errText.Set(err.Error())
				return
			}
			errText.Set("")
			message.Set("已移除 " + code.Peek())
			refresh()
		}
		saveNote := func() {
			if err := svc.UpdateWatchlistNote(code.Peek(), note.Peek()); err != nil {
				errText.Set(err.Error())
				return
			}
			errText.Set("")
			message.Set("备注已更新")
			refresh()
		}
		saveGroup := func() {
			if err := svc.UpdateWatchlistGroup(code.Peek(), group.Peek()); err != nil {
				errText.Set(err.Error())
				return
			}
			errText.Set("")
			message.Set("分组已更新")
			refresh()
		}

		ui.Column().Style(shellPageStyle).Children(func() {
			pageHead("自选股", refresh)
			formCard("添加 / 维护自选股", "代码支持 600519 / sh600519 / 600519.SH；名称留空时从本地证券主数据补全。", func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
					ui.TextInput(code).Placeholder("600519").Label("代码")
					ui.TextInput(name).Placeholder("名称（可空）").Label("名称")
					ui.TextInput(group).Placeholder("default").Label("分组")
					ui.TextInput(note).Placeholder("备注").Label("备注")
				})
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
					ui.PrimaryButton("添加").OnClick(add)
					ui.Button("保存备注").OnClick(saveNote)
					ui.Button("保存分组").OnClick(saveGroup)
					ui.Button("移除").OnClick(remove)
				})
				feedbackLine(message, errText)
			})
			ui.Errored(func(err error, reset func()) {
				ui.Text(err.Error()).Style(shellErrorText)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在加载…").Style(shellMutedText)
				}, func() {
					listMetaRow(data)
					listEmptyNote(data)
					listTable(data, PageWatchlist, nil)
				})
			})
		})
	}
}

// PoolFormService is what the writable stock pool page calls.
type PoolFormService interface {
	ListPageService
	SavePool(in PoolInput) (stockpool.StockPool, error)
	DeletePool(id string) error
}

// PoolPage is 股票池 with its write paths: create, edit and delete.
func PoolPage(svc PoolFormService) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		data := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (PageData, error) {
			return svc.Page(ctx, PageBlocks)
		})
		id := ui.NewSignal("")
		name := ui.NewSignal("")
		desc := ui.NewSignal("")
		filters := ui.NewSignal("")
		message := ui.NewSignal("")
		errText := ui.NewSignal("")
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		save := func() {
			pool, err := svc.SavePool(PoolInput{
				ID: id.Peek(), Name: name.Peek(), Description: desc.Peek(), Filters: filters.Peek(),
			})
			if err != nil {
				errText.Set(err.Error())
				return
			}
			errText.Set("")
			message.Set(fmt.Sprintf("已保存股票池 %s（%s）", pool.ID, pool.Name))
			id.Set(pool.ID)
			refresh()
		}
		remove := func() {
			if err := svc.DeletePool(id.Peek()); err != nil {
				errText.Set(err.Error())
				return
			}
			errText.Set("")
			message.Set("已删除股票池 " + id.Peek())
			id.Set("")
			refresh()
		}

		ui.Column().Style(shellPageStyle).Children(func() {
			pageHead("股票池", refresh)
			formCard("新建 / 编辑股票池", "ID 留空时新建；筛选条件是 JSON 数组，留空表示无条件股票池。", func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
					ui.TextInput(id).Placeholder("pool-…（编辑时填）").Label("ID")
					ui.TextInput(name).Placeholder("核心持仓").Label("名称")
					ui.TextInput(desc).Placeholder("说明").Label("描述")
				})
				ui.TextInput(filters).Placeholder(`[{"field":"market_cap","operator":"gt","value":100}]`).Label("筛选条件 JSON")
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8))).Children(func() {
					ui.PrimaryButton("保存").OnClick(save)
					ui.Button("删除").OnClick(remove)
				})
				feedbackLine(message, errText)
			})
			ui.Errored(func(err error, reset func()) {
				ui.Text(err.Error()).Style(shellErrorText)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在加载…").Style(shellMutedText)
				}, func() {
					listMetaRow(data)
					listEmptyNote(data)
					listTable(data, PageBlocks, nil)
				})
			})
		})
	}
}

// MarketService is what the market snapshot page calls.
type MarketService interface {
	MarketSnapshots(ctx context.Context, status string) ([]MarketSnapshotRow, error)
	BuildSnapshot(ctx context.Context, date string) (SnapshotResult, error)
	FreezeSnapshot(ctx context.Context, id string) (SnapshotResult, error)
	BuildFeatures(ctx context.Context, id string) (ActionResult, error)
}

// PageMarket is the read model id of the market snapshot page.
const PageMarket = "market"

// marketPageData turns the snapshots into the page's table.
func marketPageData(rows []MarketSnapshotRow) PageData {
	p := PageData{
		Title: "市场快照",
		Columns: []PageColumn{
			{"date", "日期"}, {"id", "快照 ID"}, {"universe", "股票池"}, {"status", "状态"},
			{"frozen", "冻结"}, {"coverage", "覆盖率"}, {"ready", "就绪/应有"}, {"scan", "可扫描"},
		},
	}
	for _, row := range rows {
		frozen := "否"
		if row.Frozen {
			frozen = "是"
		}
		scan := "否"
		if row.Scannable {
			scan = "是"
		}
		p.Rows = append(p.Rows, pageRow(map[string]string{
			"date": row.Date, "id": row.ID, "universe": row.Universe, "status": row.Status,
			"frozen": frozen, "coverage": fmt.Sprintf("%.2f%%", row.Coverage),
			"ready": fmt.Sprintf("%d/%d", row.Ready, row.Expected), "scan": scan,
		}))
	}
	if len(rows) == 0 {
		p.Note = "还没有市场快照。填日期（留空用最新日线）后点「构建并冻结」。"
	}
	return p
}

// MarketPage is 市场快照: build, freeze, features, list.
func MarketPage(svc MarketService) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		status := ui.NewSignal("")
		rows := ui.NewAsync(func() string { return strconv.Itoa(revision.Get()) + "|" + status.Peek() }, func(ctx context.Context, key string) ([]MarketSnapshotRow, error) {
			_, st, _ := strings.Cut(key, "|")
			return svc.MarketSnapshots(ctx, st)
		})
		date := ui.NewSignal("")
		snapID := ui.NewSignal("")
		message := ui.NewSignal("")
		errText := ui.NewSignal("")
		running := ui.NewSignal(false)
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		follow := func(result SnapshotResult, err error) {
			running.Set(false)
			if err != nil {
				errText.Set(err.Error())
				return
			}
			errText.Set("")
			message.Set(fmt.Sprintf("快照 %s（%s）%s %s", result.ID, result.Date, result.Status, result.Note))
			refresh()
		}
		build := func() {
			running.Set(true)
			errText.Set("")
			message.Set("正在构建快照…")
			c := ui.Current()
			go func() {
				result, err := svc.BuildSnapshot(context.Background(), date.Peek())
				c.Post(func() { follow(result, err) })
			}()
		}
		freeze := func() {
			running.Set(true)
			c := ui.Current()
			go func() {
				result, err := svc.FreezeSnapshot(context.Background(), snapID.Peek())
				c.Post(func() { follow(result, err) })
			}()
		}
		features := func() {
			running.Set(true)
			c := ui.Current()
			go func() {
				result, err := svc.BuildFeatures(context.Background(), snapID.Peek())
				c.Post(func() {
					running.Set(false)
					if err != nil {
						errText.Set(err.Error())
						return
					}
					errText.Set("")
					message.Set(result.Summary)
					refresh()
				})
			}()
		}

		ui.Column().Style(shellPageStyle).Children(func() {
			pageHead("市场快照", refresh)
			formCard("构建 / 冻结 / 特征", "留空日期时用库内最新日线；只有 ready 的快照会被冻结。", func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
					ui.TextInput(date).Placeholder("2026-12-18").Label("日期")
					ui.TextInput(snapID).Placeholder("快照 ID").Label("快照 ID")
					ui.PrimaryButton("构建并冻结").Disabled(func() bool { return running.Get() }).OnClick(build)
					ui.Button("冻结").Disabled(func() bool { return running.Get() }).OnClick(freeze)
					ui.Button("构建特征").Disabled(func() bool { return running.Get() }).OnClick(features)
				})
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
					ui.Text("状态过滤").Style(shellMutedText)
					ui.TextInput(status).Placeholder("ready / blocked（可空）").Label("状态过滤")
				})
				feedbackLine(message, errText)
			})
			ui.Errored(func(err error, reset func()) {
				ui.Text(err.Error()).Style(shellErrorText)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在读取市场快照…").Style(shellMutedText)
				}, func() {
					pageTable(marketPageData(nil).Columns, func() []PageRow {
						return marketPageData(rows.Get()).Rows
					}, PageMarket, nil)
					ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
						noteCard(marketPageData(nil).Note)
					})
				})
			})
		})
	}
}
