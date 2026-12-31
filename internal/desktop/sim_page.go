package desktop

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/internal/simtrading"
	"github.com/sjzsdu/tongstock/internal/trading"
)

var simPrefill struct {
	mu   sync.Mutex
	code string
	side string
}

// setSimPrefill stores the code and side a stock detail page wants to trade in
// the sim page.
func setSimPrefill(code, side string) {
	simPrefill.mu.Lock()
	simPrefill.code = strings.TrimSpace(code)
	if strings.TrimSpace(side) == "" {
		side = string(trading.OrderBuy)
	}
	simPrefill.side = strings.TrimSpace(side)
	simPrefill.mu.Unlock()
}

func takeSimPrefill() (code, side string) {
	simPrefill.mu.Lock()
	defer simPrefill.mu.Unlock()
	code, side = simPrefill.code, simPrefill.side
	simPrefill.code, simPrefill.side = "", ""
	if side == "" {
		side = string(trading.OrderBuy)
	}
	return code, side
}

func simMetric(label, value string, valueColor style.Color) {
	ui.Row().Style(style.Of(style.Gap(shell.Space4), style.Align(style.Center))).Children(func() {
		ui.Text(label).Style(style.Of(style.FontSize(shell.FontBody), style.TextColor(shell.TextMuted)))
		ui.Text(value).Style(style.Of(
			style.FontSize(shell.FontBody), style.Font(monoFont), style.TextColor(valueColor),
		))
	})
}

func simMarketCell(row PageRow, col PageColumn) {
	value := row.Cells[col.Key]
	switch col.Key {
	case "side":
		ui.Text(simSideLabel(value)).Style(style.Of(
			style.FontSize(shell.FontBody), style.Font(monoFont), style.TextColor(simSideColor(value)),
		))
	case "price":
		color := shell.Text
		if change := row.Cells["change"]; change != "" && change != "—" {
			color = deskChangeColor(change)
		}
		ui.Text(value).Style(style.Of(
			style.FontSize(shell.FontBody), style.Font(monoFont), style.TextColor(color),
		))
	default:
		deskCell(deskRow{row: row}, col, "code", nil)
	}
}

func simSideLabel(side string) string {
	switch trading.OrderSide(side) {
	case trading.OrderBuy:
		return "买入"
	case trading.OrderSell:
		return "卖出"
	default:
		return side
	}
}

func simSideColor(side string) style.Color {
	switch trading.OrderSide(side) {
	case trading.OrderBuy:
		return shell.PriceUp
	case trading.OrderSell:
		return shell.PriceDown
	default:
		return shell.Text
	}
}

func simTradeButtonStyle(side trading.OrderSide) style.Attr {
	return style.Of(
		style.Background(simSideColor(string(side))),
		style.TextColor(style.Hex("#ffffff")),
	)
}

func simDrawdownColor(drawdownPct float64) style.Color {
	if drawdownPct > 0 {
		return shell.PriceDown
	}
	return shell.Text
}

// MountSimPages mounts the simulated trading page.
func MountSimPages(sh *shell.Shell, svc any) {
	if ss, ok := svc.(SimTradingService); ok {
		sh.Register(shell.RouteSim, SimPage(ss))
		return
	}
	sh.Register(shell.RouteSim, SimPage(nil))
}

func SimPage(svc SimTradingService) shell.Page {
	return func(code string) {
		revision := ui.NewSignal(0)
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }
		// The line under the title says where the figures of the holdings
		// came from: the clock of the market's answer, or the local snapshot
		// when there is no market to ask.
		quoteNote := ui.NewSignal("")

		accounts := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) ([]simtrading.Account, error) {
			if svc == nil {
				return nil, fmt.Errorf("内核不可用")
			}
			return svc.SimListAccounts(ctx)
		})

		accountID := ui.NewSignal("")
		// The tables follow both the refresh count and the selected
		// account: switching account asks for that account's rows again.
		type simQuery struct {
			rev int
			id  string
		}
		query := func() simQuery { return simQuery{revision.Get(), accountID.Get()} }
		positions := ui.NewAsync(query, func(ctx context.Context, q simQuery) ([]simtrading.Position, error) {
			if svc == nil {
				return nil, fmt.Errorf("内核不可用")
			}
			if q.id == "" {
				return nil, nil
			}
			return svc.SimPositions(ctx, q.id)
		})
		orders := ui.NewAsync(query, func(ctx context.Context, q simQuery) ([]simtrading.Order, error) {
			if svc == nil {
				return nil, fmt.Errorf("内核不可用")
			}
			if q.id == "" {
				return nil, nil
			}
			return svc.SimOrders(ctx, q.id)
		})
		perf := ui.NewAsync(query, func(ctx context.Context, q simQuery) (*simtrading.Performance, error) {
			if svc == nil {
				return nil, fmt.Errorf("内核不可用")
			}
			if q.id == "" {
				return nil, nil
			}
			return svc.SimPerformance(ctx, q.id)
		})

		// form state
		nameSig := ui.NewSignal("")
		cashSig := ui.NewSignal("1000000")
		prefillCode, prefillSide := takeSimPrefill()
		codeSig := ui.NewSignal(prefillCode)
		sideSig := ui.NewSignal(prefillSide)
		qtySig := ui.NewSignal("")
		reasonSig := ui.NewSignal("")
		message := ui.NewSignal("")
		errText := ui.NewSignal("")
		running := ui.NewSignal(false)
		tradeOpen := ui.NewSignal(prefillCode != "")
		createOpen := ui.NewSignal(false)
		deleteOpen := ui.NewSignal(false)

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

		// The holdings' price is the market's while the page is open: the
		// page asks once as it opens and then on every tick while the
		// market trades. The account that is shown decides which securities
		// are asked for, so a change of account asks again right away.
		liveQuotes, hasLiveQuotes := svc.(SimQuoteRefreshService)
		askSimQuotes := func() {
			if !hasLiveQuotes {
				return
			}
			id := accountID.Peek()
			if id == "" {
				return
			}
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), quoteTimeout)
				defer cancel()
				result, err := liveQuotes.SimRefreshQuotes(ctx, id)
				post(func() { applyQuoteRefresh(quoteNote, result, err, refresh) })
			}()
		}

		createAccount := func() {
			if svc == nil {
				errText.Set("内核不可用")
				return
			}
			cash, _ := strconv.ParseFloat(strings.TrimSpace(cashSig.Peek()), 64)
			name := strings.TrimSpace(nameSig.Peek())
			running.Set(true)
			go func() {
				acc, err := svc.SimCreateAccount(context.Background(), name, cash)
				post(func() {
					running.Set(false)
					if err != nil {
						errText.Set("创建失败：" + err.Error())
						toast(err.Error(), true)
						return
					}
					errText.Set("")
					message.Set("账户已创建")
					toast("账户已创建", false)
					if acc != nil {
						accountID.Set(acc.ID)
					}
					nameSig.Set("")
					cashSig.Set("1000000")
					createOpen.Set(false)
					refresh()
				})
			}()
		}

		submitTrade := func() {
			if svc == nil {
				errText.Set("内核不可用")
				return
			}
			id := accountID.Peek()
			if id == "" {
				errText.Set("请先选择或创建账户")
				return
			}
			qty, _ := strconv.Atoi(strings.TrimSpace(qtySig.Peek()))
			inCode := strings.TrimSpace(codeSig.Peek())
			side := trading.OrderSide(strings.TrimSpace(sideSig.Peek()))
			errText.Set("")
			running.Set(true)
			message.Set("正在下单…")
			go func() {
				_, fill, err := svc.SimPlaceOrder(context.Background(), id, inCode, "", side, qty, strings.TrimSpace(reasonSig.Peek()))
				post(func() {
					running.Set(false)
					if err != nil {
						message.Set("")
						errText.Set("下单失败：" + err.Error())
						toast(err.Error(), true)
						return
					}
					errText.Set("")
					if fill != nil {
						message.Set("成交成功")
						toast("成交成功", false)
					} else {
						message.Set("下单成功")
						toast("下单成功", false)
					}
					codeSig.Set("")
					qtySig.Set("")
					reasonSig.Set("")
					refresh()
				})
			}()
		}

		openTrade := func(side string) {
			sideSig.Set(side)
			message.Set("")
			errText.Set("")
			tradeOpen.Set(true)
		}

		resetAccount := func() {
			if svc == nil {
				return
			}
			id := accountID.Peek()
			if id == "" {
				return
			}
			go func() {
				err := svc.SimResetAccount(context.Background(), id)
				post(func() {
					if err != nil {
						toast(err.Error(), true)
						return
					}
					toast("账户已重置", false)
					refresh()
				})
			}()
		}

		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			followData(refresh)
			// A service without a quote source — a test's fake, an offline
			// kernel — simply renders the figures the local store has.
			if hasLiveQuotes {
				startQuotePolling(func(ctx context.Context) (QuotesRefresh, error) {
					return liveQuotes.SimRefreshQuotes(ctx, accountID.Peek())
				}, quoteNote, refresh)
			}
			PageHeader("模拟炒股", func() string { return quoteNote.Get() }, func() {
				ui.PrimaryButton("模拟买入").Style(simTradeButtonStyle(trading.OrderBuy)).OnClick(func() { openTrade(string(trading.OrderBuy)) })
				ui.PrimaryButton("模拟卖出").Style(simTradeButtonStyle(trading.OrderSell)).OnClick(func() { openTrade(string(trading.OrderSell)) })
				ui.PrimaryButton("新建账户").OnClick(func() { createOpen.Set(true) })
			})
			ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(16))).Children(func() {
				OfflineBanner(svc)

				ui.Errored(func(err error, reset func()) { ErrorState(err, reset) }, func() {
					ui.Loading(func() { LoadingRows(1) }, func() {
						// Pick the first account when nothing is selected yet,
						// or when the selected account is gone.
						ui.WatchFunc(func() []simtrading.Account {
							return accounts.Get()
						}, func(accs, _ []simtrading.Account) {
							if len(accs) == 0 {
								return
							}
							cur := accountID.Peek()
							for _, a := range accs {
								if a.ID == cur {
									return
								}
							}
							accountID.Set(accs[0].ID)
							askSimQuotes()
						}, func(a, b []simtrading.Account) bool {
							if len(a) != len(b) {
								return false
							}
							for i := range a {
								if a[i].ID != b[i].ID || a[i].Name != b[i].Name {
									return false
								}
							}
							return true
						})
						ui.Dynamic(func() {
							// account selector
							ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Align(style.Center))).Children(func() {
								accs := accounts.Get()
								if len(accs) == 0 {
									ui.Text("暂无账户，请新建")
								} else {
									for _, a := range accs {
										aid := a.ID
										label := a.Name
										if accountID.Get() == aid {
											label = "✓ " + label
										}
										ui.Button(label).OnClick(func() {
											accountID.Set(aid)
											askSimQuotes()
										})
									}
								}
							})

							id := accountID.Get()
							if id == "" {
								return
							}
							// performance
							ui.Errored(func(err error, reset func()) { ErrorState(err, reset) }, func() {
								ui.Loading(func() { LoadingRows(2) }, func() {
									p := perf.Get()
									if p != nil {
										ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Wrap(true), style.Align(style.Center))).Children(func() {
											simMetric("现金", fmt.Sprintf("%.2f", p.CurrentCash), shell.Text)
											simMetric("持仓", fmt.Sprintf("%.2f", p.PositionValue), shell.Text)
											simMetric("总权益", fmt.Sprintf("%.2f", p.TotalEquity), shell.Text)
											simMetric("收益率", fmt.Sprintf("%+.2f%%", p.TotalReturnPct), deskChangeColor(fmt.Sprintf("%+.2f", p.TotalReturnPct)))
											simMetric("最大回撤", fmt.Sprintf("%.2f%%", p.MaxDrawdownPct), simDrawdownColor(p.MaxDrawdownPct))
											simMetric("成交", strconv.Itoa(p.FillCount), shell.Text)
										})
									}
								})
							})

							// positions table
							ui.Text("当前持仓").Style(shellSectionTitle)
							ui.Errored(func(err error, reset func()) { ErrorState(err, reset) }, func() {
								ui.Loading(func() { LoadingRows(3) }, func() {
									ui.Column().Style(style.Of(style.Width(style.Fill), style.MinHeight(200))).Children(func() {
										DeskTable(DeskTableOptions{
											Columns: []PageColumn{
												{"code", "代码"}, {"name", "名称"}, {"qty", "数量"},
												{"cost", "成本"}, {"price", "现价"}, {"change", "涨跌幅"},
												{"pnl", "浮动盈亏"}, {"op", "操作"},
											},
											Rows: func() []PageRow {
												rows := []PageRow{}
												for _, h := range positions.Get() {
													price := "—"
													change := "—"
													pnl := "—"
													if h.LastPrice > 0 {
														price = fmt.Sprintf("%.2f", h.LastPrice)
														change = fmt.Sprintf("%+.2f%%", h.ChangePct)
														pnl = fmt.Sprintf("%+.2f", (h.LastPrice-h.AverageCost)*float64(h.Quantity))
													}
													rows = append(rows, pageRow(map[string]string{
														"code": h.Code, "name": h.Name, "qty": strconv.Itoa(h.Quantity),
														"cost": fmt.Sprintf("%.2f", h.AverageCost), "price": price,
														"change": change, "pnl": pnl,
													}))
												}
												return rows
											},
											Cell: func(row PageRow, col PageColumn) {
												if col.Key == "op" {
													code, qty := row.Cells["code"], row.Cells["qty"]
													ui.Button("卖出").Style(simTradeButtonStyle(trading.OrderSell)).OnClick(func() {
														codeSig.Set(code)
														qtySig.Set(qty)
														reasonSig.Set("")
														openTrade(string(trading.OrderSell))
													})
													return
												}
												simMarketCell(row, col)
											},
											FillHeight: true,
											EmptyTitle: "暂无持仓",
											EmptyHint:  func() string { return "买入成交后持仓会在这里汇总。" },
										})
									})
								})
							})

							// orders table
							ui.Text("订单与成交").Style(shellSectionTitle)
							ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8))).Children(func() {
								ui.Button("重置账户").OnClick(func() { deleteOpen.Set(true) })
							})
							ui.Errored(func(err error, reset func()) { ErrorState(err, reset) }, func() {
								ui.Loading(func() { LoadingRows(3) }, func() {
									ui.Column().Style(style.Of(style.Width(style.Fill), style.MinHeight(200))).Children(func() {
										DeskTable(DeskTableOptions{
											Columns: []PageColumn{
												{"time", "时间"}, {"side", "方向"}, {"code", "代码"},
												{"qty", "数量"}, {"status", "状态"}, {"reason", "原因"},
											},
											Rows: func() []PageRow {
												rows := []PageRow{}
												for _, o := range orders.Get() {
													rows = append(rows, pageRow(map[string]string{
														"time":   o.CreatedAt.Format("01-02 15:04"),
														"side":   string(o.Side),
														"code":   o.Code,
														"qty":    strconv.Itoa(o.Quantity),
														"status": o.Status,
														"reason": o.RejectReason,
													}))
												}
												return rows
											},
											Cell:       simMarketCell,
											FillHeight: true,
											EmptyTitle: "暂无订单",
										})
									})
								})
							})
						}) // end Dynamic
					}) // end Loading
				}) // end Errored
			})
		})

		// create account dialog
		FormDialog(createOpen, "新建模拟账户", "创建一个虚拟账户，使用虚拟资金进行模拟交易。", func() {
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Wrap(true))).Children(func() {
				ui.TextInput(nameSig).Placeholder("默认账户").Label("名称")
				ui.TextInput(cashSig).Placeholder("1000000").Label("初始资金")
			})
			feedbackLine(message, errText)
		}, func() {
			FormDialogFoot(func() {
				ui.Button("取消").Disabled(func() bool { return running.Get() }).OnClick(func() {
					message.Set("")
					errText.Set("")
					createOpen.Set(false)
				})
				ui.PrimaryButton(func() string {
					if running.Get() {
						return "创建中…"
					}
					return "创建"
				}).Disabled(func() bool { return running.Get() }).OnClick(createAccount)
			})
		})

		// trade dialog
		FormDialog(tradeOpen, "模拟下单", "按当前价成交，按真实 A 股规则执行，T+1、涨跌停、手续费自动计算。", func() {
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Wrap(true))).Children(func() {
				ui.TextInput(codeSig).Placeholder("600519").Label("代码")
				ui.SelectNamed(sideSig, []string{string(trading.OrderBuy), string(trading.OrderSell)}, func(v string) string {
					if v == string(trading.OrderBuy) {
						return "买入"
					}
					return "卖出"
				}).Label("方向")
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
						return "下单中…"
					}
					return "下单"
				}).Disabled(func() bool { return running.Get() }).OnClick(submitTrade)
			})
		})

		ConfirmDialog(deleteOpen, "重置账户", "确认重置该模拟账户？持仓、订单、成交、权益曲线将被清空。", func() {
			resetAccount()
			deleteOpen.Set(false)
		})
	}
}
