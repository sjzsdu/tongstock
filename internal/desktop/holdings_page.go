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
		actionSig := ui.NewSignal("buy")
		priceSig := ui.NewSignal("")
		qtySig := ui.NewSignal("")
		reasonSig := ui.NewSignal("")
		message := ui.NewSignal("")
		running := ui.NewSignal(false)
		deleteID := ui.NewSignal[int64](0)
		deleteOpen := ui.NewSignal(false)

		submit := func() {
			price, _ := strconv.ParseFloat(strings.TrimSpace(priceSig.Peek()), 64)
			qty, _ := strconv.Atoi(strings.TrimSpace(qtySig.Peek()))
			running.Set(true)
			message.Set("正在记录交易…")
			c := ui.Current()
			go func() {
				err := svc.RecordTrade(context.Background(), TradeInput{
					Code: codeSig.Peek(), Name: nameSig.Peek(),
					Action: actionSig.Peek(), Price: price, Quantity: qty,
					Reason: reasonSig.Peek(),
				})
				c.Post(func() {
					running.Set(false)
					if err != nil {
						message.Set("记录失败：" + err.Error())
						return
					}
					message.Set("记录成功")
					ui.Current().Toast("交易已记录")
					codeSig.Set("")
					nameSig.Set("")
					priceSig.Set("")
					qtySig.Set("")
					reasonSig.Set("")
					refresh()
				})
			}()
		}

		ui.Column().Style(shellPageStyle).Children(func() {
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Align(style.Center))).Children(func() {
				ui.Text("持仓与交易").Style(shellSectionTitle)
				ui.Spacer()
				ui.Button("刷新").OnClick(refresh)
			})

			// holdings table
			ui.Text("当前持仓").Style(shellSectionTitle)
			ui.Errored(func(err error, reset func()) {
				ui.Text("读取持仓失败：" + err.Error()).Style(shellErrorText)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() { ui.Text("正在读取持仓…").Style(shellMutedText) }, func() {
					pageTable([]PageColumn{
						{"code", "代码"}, {"name", "名称"}, {"qty", "数量"},
						{"cost", "成本"}, {"price", "现价"}, {"pnl", "浮动盈亏"}, {"pct", "盈亏%"},
					}, func() []PageRow {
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
					}, "", nil)
					if len(holdings.Get()) == 0 {
						EmptyState("暂无持仓", "买入成交记录会在这里汇总成持仓。", nil)
					}
				})
			})

			// trade form
			ui.Column().Style(shellCardStyle).Children(func() {
				ui.Text("记录成交").Style(shellSectionTitle)
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
					ui.TextInput(codeSig).Placeholder("600519").Label("代码")
					ui.TextInput(nameSig).Placeholder("名称（可选）").Label("名称")
					ui.Select(actionSig, []string{"buy", "sell"})
					ui.TextInput(priceSig).Placeholder("价格").Label("价格")
					ui.TextInput(qtySig).Placeholder("数量").Label("数量")
					ui.TextInput(reasonSig).Placeholder("原因").Label("原因")
					ui.PrimaryButton(func() string {
						if running.Get() {
							return "记录中…"
						}
						return "记录"
					}).Disabled(func() bool { return running.Get() }).OnClick(submit)
				})
				ui.Show(func() bool { return message.Get() != "" }, func() {
					ui.Text(func() string { return message.Get() }).Style(shellMutedText)
				})
			})

			// trades table
			ui.Text("交易流水").Style(shellSectionTitle)
			ui.Errored(func(err error, reset func()) {
				ui.Text("读取交易流水失败：" + err.Error()).Style(shellErrorText)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() { ui.Text("正在读取交易流水…").Style(shellMutedText) }, func() {
					pageTable([]PageColumn{
						{"time", "时间"}, {"action", "方向"}, {"code", "代码"}, {"name", "名称"},
						{"price", "价格"}, {"qty", "数量"}, {"reason", "原因"},
					}, func() []PageRow {
						rows := []PageRow{}
						for _, t := range trades.Get() {
							dir := "买入"
							if t.Action == trading.TradeSell {
								dir = "卖出"
							}
							rows = append(rows, pageRow(map[string]string{
								"time":   t.CreatedAt.Format("2006-01-02 15:04"),
								"action": dir,
								"code":   t.Code,
								"name":   t.Name,
								"price":  fmt.Sprintf("%.2f", t.Price),
								"qty":    strconv.Itoa(t.Quantity),
								"reason": t.Reason,
							}))
						}
						return rows
					}, "", nil)
					// delete buttons per trade
					ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Gap(4))).Children(func() {
						ui.For(func() []trading.Trade { return trades.Get() }, func(t trading.Trade) string { return strconv.FormatInt(t.ID, 10) }, func(t trading.Trade) {
							ui.Button("删除 " + strconv.FormatInt(t.ID, 10)).OnClick(func() {
								deleteID.Set(t.ID)
								deleteOpen.Set(true)
							})
						})
					})
					if len(trades.Get()) == 0 {
						EmptyState("暂无交易记录", "记录买入或卖出成交后在这里展示。", nil)
					}
				})
			})
		})

		ConfirmDialog(deleteOpen, "删除交易记录", "确认删除选中的交易记录？", func() {
			id := deleteID.Peek()
			err := svc.DeleteTrade(context.Background(), id)
			if err != nil {
				ui.Current().Toast(err.Error())
				return
			}
			ui.Current().Toast("已删除交易记录")
			refresh()
		})
	}
}