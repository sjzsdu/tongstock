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
}

// setSimPrefill stores the code a stock detail page wants to buy in the sim page.
func setSimPrefill(code string) {
	simPrefill.mu.Lock()
	simPrefill.code = strings.TrimSpace(code)
	simPrefill.mu.Unlock()
}

func takeSimPrefill() string {
	simPrefill.mu.Lock()
	defer simPrefill.mu.Unlock()
	code := simPrefill.code
	simPrefill.code = ""
	return code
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

		accounts := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) ([]simtrading.Account, error) {
			if svc == nil {
				return nil, fmt.Errorf("内核不可用")
			}
			return svc.SimListAccounts(ctx)
		})

		accountID := ui.NewSignal("")
		// default select first account when loaded
		// positions
		positions := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) ([]simtrading.Position, error) {
			if svc == nil {
				return nil, fmt.Errorf("内核不可用")
			}
			id := accountID.Peek()
			if id == "" {
				return nil, nil
			}
			return svc.SimPositions(ctx, id)
		})
		orders := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) ([]simtrading.Order, error) {
			if svc == nil {
				return nil, fmt.Errorf("内核不可用")
			}
			id := accountID.Peek()
			if id == "" {
				return nil, nil
			}
			return svc.SimOrders(ctx, id)
		})
		perf := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (*simtrading.Performance, error) {
			if svc == nil {
				return nil, fmt.Errorf("内核不可用")
			}
			id := accountID.Peek()
			if id == "" {
				return nil, nil
			}
			return svc.SimPerformance(ctx, id)
		})

		// form state
		nameSig := ui.NewSignal("")
		cashSig := ui.NewSignal("1000000")
		prefill := takeSimPrefill()
		codeSig := ui.NewSignal(prefill)
		sideSig := ui.NewSignal(string(trading.OrderBuy))
		typeSig := ui.NewSignal(string(trading.OrderMarket))
		priceSig := ui.NewSignal("")
		qtySig := ui.NewSignal("")
		reasonSig := ui.NewSignal("")
		message := ui.NewSignal("")
		errText := ui.NewSignal("")
		running := ui.NewSignal(false)
		tradeOpen := ui.NewSignal(prefill != "")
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

		// keep account selection in sync with loaded accounts
		// (simple: set first if empty)
		go func() {
			// best-effort initial selection after first load
		}()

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
			price, _ := strconv.ParseFloat(strings.TrimSpace(priceSig.Peek()), 64)
			qty, _ := strconv.Atoi(strings.TrimSpace(qtySig.Peek()))
			orderType := trading.OrderType(strings.TrimSpace(typeSig.Peek()))
			inCode := strings.TrimSpace(codeSig.Peek())
			side := trading.OrderSide(strings.TrimSpace(sideSig.Peek()))
			errText.Set("")
			running.Set(true)
			message.Set("正在下单…")
			go func() {
				_, fill, err := svc.SimPlaceOrder(context.Background(), id, inCode, "", side, orderType, qty, price, strings.TrimSpace(reasonSig.Peek()))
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
						message.Set("已挂单")
						toast("已挂单", false)
					}
					codeSig.Set("")
					priceSig.Set("")
					qtySig.Set("")
					reasonSig.Set("")
					refresh()
				})
			}()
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
			PageHeader("模拟炒股", nil, func() {
				ui.PrimaryButton("模拟下单").OnClick(func() { tradeOpen.Set(true) })
				ui.PrimaryButton("新建账户").OnClick(func() { createOpen.Set(true) })
			})
			ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0), style.Gap(16))).Children(func() {
				OfflineBanner(svc)

				// account selector
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Align(style.Center))).Children(func() {
					// simple: show accounts as buttons? Use select via first account id; for now text input id
					// We'll render account list and set selection on click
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
							ui.Button(label).OnClick(func() { accountID.Set(aid); refresh() })
						}
					}
				})

				id := accountID.Get()
				if id != "" {
					// performance
					ui.Errored(func(err error, reset func()) { ErrorState(err, reset) }, func() {
						ui.Loading(func() { LoadingRows(2) }, func() {
							p := perf.Get()
							if p != nil {
								ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Wrap(true))).Children(func() {
									ui.Text(fmt.Sprintf("现金 %.2f", p.CurrentCash))
									ui.Text(fmt.Sprintf("持仓 %.2f", p.PositionValue))
									ui.Text(fmt.Sprintf("总权益 %.2f", p.TotalEquity))
									ui.Text(fmt.Sprintf("收益率 %+.2f%%", p.TotalReturnPct))
									ui.Text(fmt.Sprintf("最大回撤 %.2f%%", p.MaxDrawdownPct))
									ui.Text(fmt.Sprintf("成交 %d", p.FillCount))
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
										{"cost", "成本"}, {"price", "现价"}, {"pnl", "浮动盈亏"},
									},
									Rows: func() []PageRow {
										rows := []PageRow{}
										for _, h := range positions.Get() {
											price := "—"
											pnl := "—"
											if h.LastPrice > 0 {
												price = fmt.Sprintf("%.2f", h.LastPrice)
												pnl = fmt.Sprintf("%.2f", (h.LastPrice-h.AverageCost)*float64(h.Quantity))
											}
											rows = append(rows, pageRow(map[string]string{
												"code": h.Code, "name": h.Name, "qty": strconv.Itoa(h.Quantity),
												"cost": fmt.Sprintf("%.2f", h.AverageCost), "price": price, "pnl": pnl,
											}))
										}
										return rows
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
						ui.Button("刷新挂单").OnClick(func() {
							go func() {
								n, _, err := svc.SimRefreshPending(context.Background(), id)
								post(func() {
									if err != nil {
										toast(err.Error(), true)
										return
									}
									toast(fmt.Sprintf("已触发 %d 笔", n), false)
									refresh()
								})
							}()
						})
						ui.Button("重置账户").OnClick(func() { deleteOpen.Set(true) })
					})
					ui.Errored(func(err error, reset func()) { ErrorState(err, reset) }, func() {
						ui.Loading(func() { LoadingRows(3) }, func() {
							ui.Column().Style(style.Of(style.Width(style.Fill), style.MinHeight(200))).Children(func() {
								DeskTable(DeskTableOptions{
									Columns: []PageColumn{
										{"time", "时间"}, {"side", "方向"}, {"code", "代码"},
										{"type", "类型"}, {"qty", "数量"}, {"price", "价格"},
										{"status", "状态"}, {"reason", "原因"},
									},
									Rows: func() []PageRow {
										rows := []PageRow{}
										for _, o := range orders.Get() {
											price := "—"
											if o.LimitPrice > 0 {
												price = fmt.Sprintf("%.2f", o.LimitPrice)
											}
											rows = append(rows, pageRow(map[string]string{
												"time":   o.CreatedAt.Format("01-02 15:04"),
												"side":   string(o.Side),
												"code":   o.Code,
												"type":   string(o.Type),
												"qty":    strconv.Itoa(o.Quantity),
												"price":  price,
												"status": o.Status,
												"reason": o.RejectReason,
											}))
										}
										return rows
									},
									FillHeight: true,
									EmptyTitle: "暂无订单",
								})
							})
						})
					})
				}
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
		FormDialog(tradeOpen, "模拟下单", "按真实 A 股规则执行，T+1、涨跌停、手续费自动计算。", func() {
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Wrap(true))).Children(func() {
				ui.TextInput(codeSig).Placeholder("600519").Label("代码")
				ui.SelectNamed(sideSig, []string{string(trading.OrderBuy), string(trading.OrderSell)}, func(v string) string {
					if v == string(trading.OrderBuy) {
						return "买入"
					}
					return "卖出"
				}).Label("方向")
				ui.SelectNamed(typeSig, []string{string(trading.OrderMarket), string(trading.OrderLimit)}, func(v string) string {
					if v == string(trading.OrderMarket) {
						return "市价"
					}
					return "限价"
				}).Label("类型")
			})
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Wrap(true))).Children(func() {
				ui.TextInput(priceSig).Placeholder("价格（限价单）").Label("价格")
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
