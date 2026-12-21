package desktop

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/pkg/trading"
)

// MountHoldingsPages mounts the holdings and trading page.
func MountHoldingsPages(sh *shell.Shell, svc any) {
	if hs, ok := svc.(HoldingsService); ok {
		sh.Register(shell.RouteHoldings, HoldingsPage(hs))
		return
	}
	sh.Register(shell.RouteHoldings, HoldingsPage(nil))
}

// tradeActionName is the Chinese name of a trade direction. The signal keeps
// the value the kernel writes ("buy" or "sell"); only the select shows a name.
func tradeActionName(value string) string {
	switch value {
	case string(trading.TradeBuy):
		return "买入"
	case string(trading.TradeSell):
		return "卖出"
	default:
		return value
	}
}

// tradeRowKey keys a trade by its ID, so a row keeps its own delete button
// when the table is sorted by price, time or any other column.
func tradeRowKey(row PageRow) string {
	return "trade:" + row.Cells["id"]
}

// tradeCell renders the cells of the trade table. The operation cell owns
// its button, so the delete button stays with the row as the table sorts.
func tradeCell(deleteID *ui.Signal[int64], deleteOpen, deleting *ui.Signal[bool]) func(PageRow, PageColumn) {
	return func(row PageRow, col PageColumn) {
		if col.Key != "op" {
			deskCell(deskRow{row: row}, col, "", nil)
			return
		}
		idText := row.Cells["id"]
		id, _ := strconv.ParseInt(idText, 10, 64)
		ui.Button("删除").
			Label("删除 " + idText).
			Disabled(func() bool { return deleting.Get() }).
			OnClick(func() {
				deleteID.Set(id)
				deleteOpen.Set(true)
			})
	}
}

// HoldingsPage renders the holdings and trading page.
func HoldingsPage(svc HoldingsService) shell.Page {
	return func(code string) {
		revision := ui.NewSignal(0)
		holdings := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) ([]Holding, error) {
			if svc == nil {
				return nil, fmt.Errorf("内核不可用")
			}
			return svc.Holdings(ctx)
		})
		trades := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) ([]trading.Trade, error) {
			if svc == nil {
				return nil, fmt.Errorf("内核不可用")
			}
			return svc.Trades(ctx)
		})
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		// form state
		codeSig := ui.NewSignal("")
		nameSig := ui.NewSignal("")
		actionSig := ui.NewSignal(string(trading.TradeBuy))
		priceSig := ui.NewSignal("")
		qtySig := ui.NewSignal("")
		reasonSig := ui.NewSignal("")
		message := ui.NewSignal("")
		errText := ui.NewSignal("")
		running := ui.NewSignal(false)
		deleting := ui.NewSignal(false)
		deleteID := ui.NewSignal[int64](0)
		deleteOpen := ui.NewSignal(false)
		tradeOpen := ui.NewSignal(false)

		// The writes hold the data file lock, so they run on a worker
		// and everything they have to say comes back to the window
		// through Post: the window never waits on the lock. The
		// signals belong to the window thread, so the form is read
		// before the worker starts.
		c := currentContext()
		post := func(fn func()) {
			if c == nil {
				fn()
				return
			}
			c.Post(fn)
		}
		toast := func(text string, isErr bool) {
			if c == nil {
				return
			}
			Toast(c, text, isErr)
		}

		submit := func() {
			if svc == nil {
				errText.Set("内核不可用，无法记录交易")
				return
			}
			// Snapshot the form while still on the window thread: the
			// user may type again while the write holds the lock.
			price, _ := strconv.ParseFloat(strings.TrimSpace(priceSig.Peek()), 64)
			qty, _ := strconv.Atoi(strings.TrimSpace(qtySig.Peek()))
			in := TradeInput{
				Code:     strings.TrimSpace(codeSig.Peek()),
				Name:     strings.TrimSpace(nameSig.Peek()),
				Action:   strings.TrimSpace(actionSig.Peek()),
				Price:    price,
				Quantity: qty,
				Reason:   strings.TrimSpace(reasonSig.Peek()),
			}
			errText.Set("")
			running.Set(true)
			message.Set("正在记录交易…")
			go func() {
				err := svc.RecordTrade(context.Background(), in)
				post(func() {
					running.Set(false)
					if err != nil {
						message.Set("")
						errText.Set("记录失败：" + err.Error())
						toast(err.Error(), true)
						return
					}
					errText.Set("")
					message.Set("记录成功")
					toast("交易已记录", false)
					codeSig.Set("")
					nameSig.Set("")
					priceSig.Set("")
					qtySig.Set("")
					reasonSig.Set("")
					refresh()
				})
			}()
		}

		remove := func(id int64) {
			if svc == nil {
				errText.Set("内核不可用，无法删除交易记录")
				return
			}
			errText.Set("")
			deleting.Set(true)
			go func() {
				err := svc.DeleteTrade(context.Background(), id)
				post(func() {
					deleting.Set(false)
					if err != nil {
						message.Set("")
						errText.Set("删除失败：" + err.Error())
						toast(err.Error(), true)
						return
					}
					errText.Set("")
					message.Set("已删除交易记录")
					toast("已删除交易记录", false)
					refresh()
				})
			}()
		}

		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			// The header stays put while the body scrolls.
			PageHeader("持仓与交易", nil, func() {
				ui.Button("刷新").OnClick(refresh)
				ui.PrimaryButton("记录成交").
					Disabled(func() bool { return running.Get() || deleting.Get() }).
					OnClick(func() { tradeOpen.Set(true) })
			})
			ui.ScrollView().Style(style.Of(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(0),
				style.Gap(16),
			)).Children(func() {
				OfflineBanner(svc)

				// holdings table
				ui.Text("当前持仓").Style(shellSectionTitle)
				ui.Errored(func(err error, reset func()) {
					ErrorState(err, reset)
				}, func() {
					ui.Loading(func() { LoadingRows(3) }, func() {
						ui.Column().Style(style.Of(style.Width(style.Fill), style.MinHeight(260))).Children(func() {
							DeskTable(DeskTableOptions{
								Columns: []PageColumn{
									{"code", "代码"}, {"name", "名称"}, {"qty", "数量"},
									{"cost", "成本"}, {"price", "现价"}, {"pnl", "浮动盈亏"}, {"pct", "盈亏%"},
								},
								Rows: func() []PageRow {
									rows := []PageRow{}
									for _, h := range holdings.Get() {
										price := "—"
										pnl := "—"
										pct := "—"
										if h.PriceKnown {
											price = fmt.Sprintf("%.2f", h.CurrentPrice)
										}
										if h.PriceKnown && h.QuantityKnown {
											pnl = fmt.Sprintf("%.2f", h.UnrealizedPnL)
											pct = fmt.Sprintf("%+.2f%%", h.PnLPct)
										}
										qty := "未知"
										if h.QuantityKnown {
											qty = strconv.Itoa(h.Quantity)
										}
										cost := "—"
										if h.AverageCost > 0 {
											cost = fmt.Sprintf("%.2f", h.AverageCost)
										}
										rows = append(rows, pageRow(map[string]string{
											"code": h.Code, "name": h.Name, "qty": qty,
											"cost": cost, "price": price, "pnl": pnl, "pct": pct,
										}))
									}
									return rows
								},
								FillHeight: true,
								EmptyTitle: "暂无持仓",
								EmptyHint:  func() string { return "买入成交记录会在这里汇总成持仓。" },
							})
						})
					})
				})

				// trades table
				ui.Text("交易流水").Style(shellSectionTitle)
				ui.Errored(func(err error, reset func()) {
					ErrorState(err, reset)
				}, func() {
					ui.Loading(func() { LoadingRows(3) }, func() {
						ui.Column().Style(style.Of(style.Width(style.Fill), style.MinHeight(260))).Children(func() {
							DeskTable(DeskTableOptions{
								Columns: []PageColumn{
									{"id", "单号"}, {"time", "时间"}, {"action", "方向"}, {"code", "代码"},
									{"name", "名称"}, {"price", "价格"}, {"qty", "数量"},
									{"reason", "原因"}, {"op", "操作"},
								},
								Rows: func() []PageRow {
									rows := []PageRow{}
									for _, t := range trades.Get() {
										rows = append(rows, pageRow(map[string]string{
											"id":     strconv.FormatInt(t.ID, 10),
											"time":   t.CreatedAt.Format("2006-01-02 15:04"),
											"action": tradeActionName(string(t.Action)),
											"code":   t.Code,
											"name":   t.Name,
											"price":  fmt.Sprintf("%.2f", t.Price),
											"qty":    strconv.Itoa(t.Quantity),
											"reason": t.Reason,
										}))
									}
									return rows
								},
								RowKey:     tradeRowKey,
								Cell:       tradeCell(deleteID, deleteOpen, deleting),
								FillHeight: true,
								EmptyTitle: "暂无交易记录",
								EmptyHint:  func() string { return "记录买入或卖出成交后在这里展示。" },
							})
						})
					})
				})
			})
		})

		// Recording a trade happens in a dialog over the list, so the
		// tables keep the room they have.
		FormDialog(tradeOpen, "记录成交", "买入或卖出的一笔成交；写入本地交易流水后，持仓随之汇总。", func() {
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Wrap(true), style.Align(style.Center))).Children(func() {
				ui.TextInput(codeSig).Placeholder("600519").Label("代码")
				ui.TextInput(nameSig).Placeholder("名称（可选）").Label("名称")
				ui.SelectNamed(actionSig,
					[]string{string(trading.TradeBuy), string(trading.TradeSell)},
					tradeActionName,
				).Label("方向")
			})
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Wrap(true), style.Align(style.Center))).Children(func() {
				ui.TextInput(priceSig).Placeholder("价格").Label("价格")
				ui.TextInput(qtySig).Placeholder("数量").Label("数量")
				ui.TextInput(reasonSig).Placeholder("原因").Label("原因")
			})
			feedbackLine(message, errText)
		}, func() {
			FormDialogFoot(func() {
				ui.Button("取消").Disabled(func() bool { return running.Get() }).OnClick(func() {
					message.Set("")
					errText.Set("")
					tradeOpen.Set(false)
				})
				ui.PrimaryButton(func() string {
					if running.Get() {
						return "记录中…"
					}
					return "记录"
				}).Disabled(func() bool { return running.Get() }).OnClick(submit)
			})
		})

		ConfirmDialog(deleteOpen, "删除交易记录", "确认删除选中的交易记录？", func() {
			remove(deleteID.Peek())
		})
	}
}
