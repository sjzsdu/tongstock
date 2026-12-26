package desktop

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/dailyreview"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// StockDetailService is what the detail page of a stock reads: its quote
// and the daily bars of its chart.
type StockDetailService interface {
	StockDetail(ctx context.Context, code string) (StockDetail, error)
	DailyKlines(ctx context.Context, code string) (KlineSeries, error)
}

// stockQuoteService is the finance-free quote read the detail page prefers.
// A Facade implements it; older fakes keep working through StockDetail.
type stockQuoteService interface {
	StockQuote(ctx context.Context, code string) (StockDetail, error)
}

type stockWatchlistAdder interface {
	AddWatchlist(code, name, group, note string) (watchlist.WatchlistStock, error)
}

// stockWatchlistGroups is the group list the add dialog offers, the same
// groups the 自选股 page manages.
type stockWatchlistGroups interface {
	WatchlistGroups(context.Context) ([]string, error)
}

// stockWatchlistAddHint says what the add dialog of the detail page takes:
// the code is the one of the page, so only the group and the note are
// chosen.
const stockWatchlistAddHint = "选择分组后加入自选股；分组与备注也可以在自选股页面修改。"

// stockReviewAdder is the write the detail page uses to add the stock to
// today's review record. A Facade implements it through AddReviewStock;
// the stock's current price is taken on the spot, so no price is typed, and
// the note is the source or reason the user fills in the dialog.
type stockReviewAdder interface {
	AddReviewStock(ctx context.Context, date, code string, price float64, note string) (dailyreview.Stock, error)
}

// stockReviewAdderCtx is a variant without the record date: the default
// trading day is used.
type stockReviewAdderCtx interface {
	AddReviewStock(ctx context.Context, code string, price float64, note string) (dailyreview.Stock, error)
}

// stockReviewAdderPlain is a variant without context or date.
type stockReviewAdderPlain interface {
	AddReviewStock(code string, price float64, note string) (dailyreview.Stock, error)
}

// StockDetailPage mounts the detail page of one stock in the shell. Every
// data source is created once for the page: the tabs share them, a tab that
// was never opened has not asked the service for anything, and the refresh
// button only reloads the source of the tab that is showing.
func StockDetailPage(svc StockDetailService, navigate func(string), openers ...ChartWindowOpener) shell.Page {
	return func(code string) {
		code = strings.TrimSpace(code)
		detailFetch := svc.StockDetail
		if quote, ok := svc.(stockQuoteService); ok {
			detailFetch = quote.StockQuote
		}
		detail := ui.NewAsync(func() string { return code }, func(ctx context.Context, c string) (StockDetail, error) {
			return detailFetch(ctx, c)
		})
		bars := ui.NewAsync(func() string { return code }, func(ctx context.Context, c string) (KlineSeries, error) {
			return svc.DailyKlines(ctx, c)
		})
		sources := newStockTabSources(code)
		extra, _ := svc.(StockExtraService)
		beautifier, _ := svc.(F10BeautifyService)
		data := newStockTabData(extra, beautifier, sources, detail, bars)
		actions := newStockHeaderActions(svc, code, navigate, detail, openers...)

		// The page takes the window: the tabs below share what is
		// left of it, and what does not fit in a tab scrolls there.
		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			// A fullscreen F10 column takes the page title away as well.
			ui.Show(func() bool { return !sources.companyFullscreen.Get() }, func() {
				PageHeader("个股详情", func() string {
					d := detail.Peek()
					if d.Code == "" {
						return ""
					}
					return d.Code + " " + d.Name
				})
			})
			OfflineBanner(svc)
			ui.Errored(func(err error, reset func()) {
				ErrorState(err, reset)
			}, func() {
				ui.Loading(func() {
					LoadingRows(3)
				}, func() {
					stockDetailTabs(data, actions)
				})
			})
		})
		actions.dialogs()
	}
}

// stockHeaderActions are the four things the quote header can do. They are
// built once with the page so that a narrow window moves the same buttons
// under the quote instead of making a second set.
type stockHeaderActions struct {
	svc       StockDetailService
	code      string
	navigate  func(string)
	detail    *ui.Async[StockDetail]
	opener    ChartWindowOpener
	watchlist stockWatchlistAdder
	groups    func(context.Context) ([]string, error)
	review    func(string, float64, string) (dailyreview.Stock, error)
	// holdings records a buy trade of the stock; nil when the service
	// cannot record trades, and then the header offers no buy.
	holdings   HoldingsService
	added      *ui.Signal[string]
	adding     *ui.Signal[bool]
	watchOpen  *ui.Signal[bool]
	group      *ui.Signal[string]
	note       *ui.Signal[string]
	reviewOpen *ui.Signal[bool]
	reviewNote *ui.Signal[string]
	groupList  *ui.Signal[[]string]
	buyOpen    *ui.Signal[bool]
	buying     *ui.Signal[bool]
	buyPrice   *ui.Signal[string]
	buyQty     *ui.Signal[string]
	buyReason  *ui.Signal[string]
	buyMsg     *ui.Signal[string]
	buyErr     *ui.Signal[string]
}

func newStockHeaderActions(svc StockDetailService, code string, navigate func(string), detail *ui.Async[StockDetail], openers ...ChartWindowOpener) stockHeaderActions {
	var opener ChartWindowOpener
	if len(openers) > 0 {
		opener = openers[0]
	}
	adder, _ := svc.(stockWatchlistAdder)
	var groups func(context.Context) ([]string, error)
	if lister, ok := svc.(stockWatchlistGroups); ok {
		groups = lister.WatchlistGroups
	}
	var review func(string, float64, string) (dailyreview.Stock, error)
	if r, ok := svc.(stockReviewAdder); ok {
		review = func(code string, price float64, note string) (dailyreview.Stock, error) {
			return r.AddReviewStock(context.Background(), "", code, price, note)
		}
	} else if r, ok := svc.(stockReviewAdderCtx); ok {
		review = func(code string, price float64, note string) (dailyreview.Stock, error) {
			return r.AddReviewStock(context.Background(), code, price, note)
		}
	} else if r, ok := svc.(stockReviewAdderPlain); ok {
		review = func(code string, price float64, note string) (dailyreview.Stock, error) {
			return r.AddReviewStock(code, price, note)
		}
	}
	hs, _ := svc.(HoldingsService)
	return stockHeaderActions{
		svc: svc, code: code, navigate: navigate, detail: detail,
		opener: opener, watchlist: adder, groups: groups, review: review,
		holdings: hs,
		added:    ui.NewSignal(""), adding: ui.NewSignal(false),
		watchOpen:  ui.NewSignal(false),
		group:      ui.NewSignal("default"),
		note:       ui.NewSignal(""),
		reviewOpen: ui.NewSignal(false),
		reviewNote: ui.NewSignal(""),
		groupList:  ui.NewSignalFunc([]string(nil), slices.Equal),
		buyOpen:    ui.NewSignal(false), buying: ui.NewSignal(false),
		buyPrice: ui.NewSignal(""), buyQty: ui.NewSignal(""), buyReason: ui.NewSignal(""),
		buyMsg: ui.NewSignal(""), buyErr: ui.NewSignal(""),
	}
}

func (a stockHeaderActions) render() {
	// The row takes the width of its buttons: a filled row inside the
	// quote header would squeeze the stock name into a wrapped line.
	ui.Row().Style(style.Of(
		style.Gap(6), style.Wrap(true), style.Align(style.Center),
	)).Children(func() {
		if a.navigate != nil {
			ui.Button("查看 K 线").OnClick(func() { a.navigate(shell.ChartPath(a.code)) })
			ui.Button("模拟买入").OnClick(func() {
				setSimPrefill(a.code)
				a.navigate(shell.RouteSim)
			})
		}
		if a.opener != nil {
			ui.Button("独立窗口").OnClick(func() { a.opener.OpenChart(a.code) })
		}
		if a.watchlist != nil {
			ui.Button("加自选").Disabled(func() bool { return a.adding.Get() }).OnClick(func() {
				if a.adding.Peek() {
					return
				}
				// The add chooses its group here rather than writing
				// default at once: the dialog is where the group and the
				// note are picked.
				a.added.Set("")
				a.group.Set("default")
				a.note.Set("")
				a.watchOpen.Set(true)
				a.loadGroups()
			})
		}
		if a.review != nil {
			ui.Button("加复盘").Disabled(func() bool { return a.adding.Get() }).OnClick(func() {
				if a.adding.Peek() {
					return
				}
				// The dialog is where the source or note of the review is
				// filled: nothing else about the stock is typed.
				a.added.Set("")
				a.reviewNote.Set("")
				a.reviewOpen.Set(true)
			})
		}
		if a.holdings != nil {
			ui.Button("买入").Disabled(func() bool { return a.buying.Get() }).OnClick(func() {
				a.buyQty.Set("100")
				a.buyReason.Set("")
				a.buyMsg.Set("")
				a.buyErr.Set("")
				if price := a.detail.Peek().Price; price > 0 {
					a.buyPrice.Set(fmt.Sprintf("%.2f", price))
				} else {
					a.buyPrice.Set("")
				}
				a.buyOpen.Set(true)
			})
		}
		ui.Button("复制代码").OnClick(func() { ui.Current().Clipboard().SetText(a.code) })
	})
	ui.Show(func() bool { return a.added.Get() != "" }, func() {
		ui.Text(func() string { return a.added.Get() }).Style(shellMutedText)
	})
}

// loadGroups reads the groups of the watchlist for the add dialog. The read
// goes to the window thread with the write below: the dialog opens with
// default alone and the groups join it as the read lands.
func (a stockHeaderActions) loadGroups() {
	if a.groups == nil {
		return
	}
	lister := a.groups
	c := ui.Current()
	go func() {
		list, err := lister(context.Background())
		if err != nil || len(list) == 0 {
			return
		}
		c.Post(func() { a.groupList.Set(list) })
	}()
}

// groupChoices are the options of the dialog's group select: the groups the
// watchlist lists, with default first and the chosen value kept even when
// the list does not carry it yet.
func (a stockHeaderActions) groupChoices() func() []string {
	return func() []string {
		list := append([]string{"default"}, a.groupList.Peek()...)
		out := make([]string, 0, len(list))
		for _, g := range list {
			g = strings.TrimSpace(g)
			if g != "" && !slices.Contains(out, g) {
				out = append(out, g)
			}
		}
		if value := strings.TrimSpace(a.group.Get()); value != "" && !slices.Contains(out, value) {
			out = append(out, value)
		}
		return out
	}
}

// addWatchlist writes the stock into the watchlist in the group the dialog
// chose. The write holds a file lock, so it runs on a worker and closes the
// dialog only when it landed.
func (a stockHeaderActions) addWatchlist() {
	if a.adding.Peek() || a.watchlist == nil {
		return
	}
	code := a.code
	name := a.detail.Peek().Name
	group := strings.TrimSpace(a.group.Peek())
	if group == "" {
		group = "default"
	}
	note := strings.TrimSpace(a.note.Peek())
	adder := a.watchlist
	a.adding.Set(true)
	a.added.Set("正在加入自选…")
	c := ui.Current()
	go func() {
		_, err := adder.AddWatchlist(code, name, group, note)
		c.Post(func() {
			a.adding.Set(false)
			if err != nil {
				a.added.Set("加自选失败：" + err.Error())
				return
			}
			a.watchOpen.Set(false)
			a.added.Set("已加入自选")
		})
	}()
}

// addReview writes the stock into today's review record with the note the
// dialog chose. The write runs on a worker and closes the dialog only when
// it landed.
func (a stockHeaderActions) addReview() {
	if a.adding.Peek() || a.review == nil {
		return
	}
	code := a.code
	price := a.detail.Peek().Price
	note := strings.TrimSpace(a.reviewNote.Peek())
	adder := a.review
	a.adding.Set(true)
	a.added.Set("正在加入复盘…")
	c := ui.Current()
	go func() {
		_, err := adder(code, price, note)
		c.Post(func() {
			a.adding.Set(false)
			if err != nil {
				a.added.Set("加复盘失败：" + err.Error())
				return
			}
			a.reviewOpen.Set(false)
			a.added.Set("已加入复盘")
		})
	}()
}

// recordBuy writes the buy of the stock in the background: the dialog
// closes only when the write landed, and an error stays in the dialog.
func (a stockHeaderActions) recordBuy() {
	if a.buying.Peek() || a.holdings == nil {
		return
	}
	qty, err := strconv.Atoi(strings.TrimSpace(a.buyQty.Peek()))
	if err != nil || qty <= 0 {
		a.buyErr.Set("数量必须是正整数")
		return
	}
	price, err := strconv.ParseFloat(strings.TrimSpace(a.buyPrice.Peek()), 64)
	if err != nil || price <= 0 {
		a.buyErr.Set("价格必须是正数")
		return
	}
	in := TradeInput{
		Code: a.code, Name: strings.TrimSpace(a.detail.Peek().Name), Action: "buy",
		Price: price, Quantity: qty, Reason: strings.TrimSpace(a.buyReason.Peek()),
	}
	holdings := a.holdings
	a.buying.Set(true)
	a.buyMsg.Set("正在写入成交…")
	a.buyErr.Set("")
	c := ui.Current()
	go func() {
		writeErr := holdings.RecordTrade(context.Background(), in)
		c.Post(func() {
			a.buying.Set(false)
			a.buyMsg.Set("")
			if writeErr != nil {
				a.buyErr.Set("记录买入成交失败：" + writeErr.Error())
				return
			}
			a.buyErr.Set("")
			a.buyOpen.Set(false)
			a.added.Set("已记录买入成交")
		})
	}()
}

// dialogs are the dialogs the header owns: the add of the stock to the
// watchlist, where its group and note are chosen, and the buy of the stock.
func (a stockHeaderActions) dialogs() {
	if a.review != nil {
		FormDialog(a.reviewOpen, "加入每日复盘", "用当前价格加入今日复盘；来源或备注可空，写下来方便以后回看为什么关注它。", func() {
			ui.Text(func() string {
				name := strings.TrimSpace(a.detail.Peek().Name)
				if name == "" {
					return a.code
				}
				return a.code + " " + name
			}).Style(style.Of(style.FontWeight(style.Bold), style.TextColor(shell.Text)))
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space4))).Children(func() {
				ui.Text("来源 / 备注").Style(shellMutedText)
				ui.TextInput(a.reviewNote).Placeholder("如：金叉突破 / 朋友推荐（可空）").
					OnSubmit(func() { a.addReview() }).
					Style(style.Width(style.Fill)).Label("复盘来源备注")
			})
			ui.Show(func() bool { return a.added.Get() != "" }, func() {
				ui.Text(func() string { return a.added.Get() }).Style(shellMutedText)
			})
		}, func() {
			FormDialogFoot(func() {
				ui.Button("取消").Disabled(func() bool { return a.adding.Get() }).OnClick(func() {
					a.reviewOpen.Set(false)
				})
				ui.PrimaryButton("添加").
					Disabled(func() bool { return a.adding.Get() }).
					OnClick(func() { a.addReview() })
			})
		})
	}
	if a.holdings != nil {
		FormDialog(a.buyOpen, "记录买入成交", "买入的一笔成交；写入本地交易流水后，持仓随之汇总。", func() {
			ui.Text(func() string {
				name := strings.TrimSpace(a.detail.Peek().Name)
				if name == "" {
					return a.code
				}
				return a.code + " " + name
			}).Style(style.Of(style.FontWeight(style.Bold), style.TextColor(shell.Text)))
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Wrap(true), style.Align(style.Center))).Children(func() {
				ui.TextInput(a.buyPrice).Placeholder("价格").Label("价格")
				ui.TextInput(a.buyQty).Placeholder("数量").Label("数量")
				ui.TextInput(a.buyReason).Placeholder("原因（可选）").Label("原因")
			})
			feedbackLine(a.buyMsg, a.buyErr)
		}, func() {
			FormDialogFoot(func() {
				ui.Button("取消").Disabled(func() bool { return a.buying.Get() }).OnClick(func() {
					a.buyMsg.Set("")
					a.buyErr.Set("")
					a.buyOpen.Set(false)
				})
				ui.PrimaryButton(func() string {
					if a.buying.Get() {
						return "记录中…"
					}
					return "记录"
				}).Disabled(func() bool { return a.buying.Get() }).OnClick(func() { a.recordBuy() })
			})
		})
	}
	if a.watchlist == nil {
		return
	}
	FormDialog(a.watchOpen, "添加自选股", stockWatchlistAddHint, func() {
		ui.Text(func() string {
			name := strings.TrimSpace(a.detail.Peek().Name)
			if name == "" {
				return a.code
			}
			return a.code + " " + name
		}).Style(style.Of(style.FontWeight(style.Bold), style.TextColor(shell.Text)))
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12))).Children(func() {
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space4))).Children(func() {
				ui.Text("分组").Style(shellMutedText)
				ui.Select(a.group, a.groupChoices()).Label("分组选择").Style(style.Width(style.Fill))
			})
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space4))).Children(func() {
				ui.Text("来源 / 备注").Style(shellMutedText)
				ui.TextInput(a.note).Placeholder("如：长线观察 / 金叉突破（可空）").
					OnSubmit(func() { a.addWatchlist() }).
					Style(style.Width(style.Fill)).Label("备注输入")
			})
		})
		ui.Show(func() bool { return a.added.Get() != "" }, func() {
			ui.Text(func() string { return a.added.Get() }).Style(shellMutedText)
		})
	}, func() {
		FormDialogFoot(func() {
			ui.Button("取消").Disabled(func() bool { return a.adding.Get() }).OnClick(func() {
				a.watchOpen.Set(false)
			})
			ui.PrimaryButton("添加").
				Disabled(func() bool { return a.adding.Get() }).
				OnClick(func() { a.addWatchlist() })
		})
	})
}

// stockBasicInfo is the block of the basic information of the stock: its
// quote and the six figures of it. It stands under the title of the page,
// above the tabs, so the reader keeps it in view whichever tab is open.
func stockBasicInfo(data *stockTabData, actions stockHeaderActions) {
	ui.Column().Style(style.Of(shellCardStyle, style.Gap(12))).Children(func() {
		stockQuoteHeader(data.detail, data.sources.code, actions)
		stockProfileRow(data.detail)
		stockSubDataError(data.detail)
		stockQuoteGrid(data.detail)
	})
}

// stockProfileTag is one fact of the stock the local master holds.
type stockProfileTag struct {
	label string
	value string
}

// stockProfileTags are the easy facts of the stock from the securities
// master: its market, 地域, 行业, 上市日期, 总市值 and ST mark. A fact the
// master does not have stays out.
func stockProfileTags(d StockDetail) []stockProfileTag {
	var tags []stockProfileTag
	add := func(label, value string) {
		if strings.TrimSpace(value) != "" {
			tags = append(tags, stockProfileTag{label: label, value: value})
		}
	}
	add("市场", d.Board)
	add("地域", d.Region)
	add("行业", d.Industry)
	add("上市", d.IPODate)
	if d.TotalMarketCap > 0 {
		add("总市值", fmt.Sprintf("%.2f 亿元", d.TotalMarketCap))
	}
	if d.ST {
		add("标记", "ST")
	}
	return tags
}

// stockProfileRow shows the tags of the stock under the quote, so the
// reader sees what the stock is beside how it trades.
func stockProfileRow(detail *ui.Async[StockDetail]) {
	ui.Show(func() bool { return len(stockProfileTags(detail.Get())) > 0 }, func() {
		ui.Row().Style(style.Of(
			style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center),
		)).Children(func() {
			ui.For(func() []stockProfileTag { return stockProfileTags(detail.Get()) },
				func(tag stockProfileTag) string { return tag.label },
				func(tag stockProfileTag) {
					ui.Row().Style(style.Of(
						style.Padding(2, 8),
						style.Radius(6),
						style.BorderColor(shell.Border),
						style.BorderWidth(1),
						style.Gap(4),
						style.Align(style.Center),
					)).Children(func() {
						ui.Text(tag.label).Style(style.Of(
							style.FontSize(shell.FontLabel),
							style.TextColor(shell.TextMuted),
						))
						ui.Text(tag.value).Style(style.Of(
							style.FontSize(shell.FontLabel),
							style.TextColor(shell.Text),
						))
					})
				})
		})
	})
}

// stockQuoteHeader is the head of the detail page: the name and the code
// of the stock, its price in large type and the change with its sign, in
// the color of the market (涨红跌绿, the rule of ADR-0001).
func stockQuoteHeader(detail *ui.Async[StockDetail], code string, actions stockHeaderActions) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(14),
		style.Align(style.Center),
	)).Children(func() {
		ui.Text(func() string { return detail.Get().Name }).Style(style.Of(
			style.FontSize(18),
			style.FontWeight(style.Bold),
			style.TextColor(shell.Text),
			style.NoWrap(true),
			style.NoShrink(true),
		))
		ui.Text(func() string { return detail.Get().Code }).Style(style.Of(
			style.FontSize(shell.FontMuted),
			style.TextColor(shell.TextMuted),
			style.Font(monoFont),
			style.NoShrink(true),
		))
		ui.Text(func() string { d := detail.Get(); return fmt.Sprintf("%.2f", d.Price) }).Style(style.Of(
			style.FontSize(30),
			style.FontWeight(style.Bold),
			style.TextColor(func() style.Color { return quoteColor(detail.Get()) }),
			style.Font(monoFont),
			style.NoShrink(true),
		))
		ui.Text(func() string { d := detail.Get(); return fmt.Sprintf("%+.2f%%", d.ChangePct) }).Style(style.Of(
			style.FontSize(shell.FontBody),
			style.FontWeight(style.Bold),
			style.TextColor(func() style.Color { return quoteColor(detail.Get()) }),
			style.Font(monoFont),
			style.NoShrink(true),
		))
		ui.Text(func() string { d := detail.Get(); return fmt.Sprintf("%+.2f", d.Price-d.LastClose) }).Style(style.Of(
			style.FontSize(shell.FontBody),
			style.TextColor(func() style.Color { return quoteColor(detail.Get()) }),
			style.Font(monoFont),
			style.NoShrink(true),
		))
		ui.Spacer()
		ui.Show(func() bool { return windowWidth() >= shell.NarrowWidth }, func() {
			actions.render()
		})
	})
	// In a narrow window the head has no room for the actions: they go
	// under the quote, above the six cells.
	ui.Show(func() bool { return windowWidth() < shell.NarrowWidth }, func() {
		actions.render()
	})
}

// quoteColor is the color of a price: red when it rose, green when it
// fell, the neutral color when it did not move (desktop-shell spec §4).
func quoteColor(d StockDetail) style.Color {
	switch {
	case d.ChangePct > 0:
		return shell.PriceUp
	case d.ChangePct < 0:
		return shell.PriceDown
	default:
		return shell.PriceFlat
	}
}

// stockSubDataError says which sub-read of the quote failed, in its own
// line: the page around it still shows (desktop-shell states.md).
func stockSubDataError(detail *ui.Async[StockDetail]) {
	ui.Show(func() bool {
		d := detail.Get()
		return d.KlineError != "" || d.FinanceError != ""
	}, func() {
		ui.Text(func() string {
			d := detail.Get()
			return fmt.Sprintf("子数据读取失败：日K[%s] 财务[%s]", orDash(d.KlineError), orDash(d.FinanceError))
		}).Style(shellErrorText)
	})
}

// stockQuoteGrid is the grid of the quote: 今开 / 最高 / 最低 / 昨收 /
// 成交量 / 数据日期.
func stockQuoteGrid(detail *ui.Async[StockDetail]) {
	ui.For(func() [][]quoteCell {
		return chunkQuoteCells(quoteCells(detail.Get()), quoteGridColumns(windowWidth()))
	}, func(row []quoteCell) string { return row[0].label },
		func(row []quoteCell) {
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(10))).Children(func() {
				for _, cell := range row {
					ui.Column().Style(style.Of(
						style.Grow(1),
						style.Background(shell.Surface),
						style.BorderColor(shell.Border),
						style.BorderWidth(1),
						style.Radius(8),
						style.Padding(10, 12),
						style.Gap(4),
					)).Children(func() {
						ui.Text(cell.label).Style(style.Of(
							style.FontSize(shell.FontLabel),
							style.TextColor(shell.TextMuted),
						))
						ui.Text(cell.value).Style(style.Of(shellMonoText, style.TextColor(cell.color)))
					})
				}
			})
		})
}

// quoteCell is one field of the quote grid. Its color is the tone of the
// value: red above 昨收, green below it, neutral otherwise (ADR-0001).
type quoteCell struct {
	label string
	value string
	color style.Color
}

// quoteCells are the fields of the quote grid, in the order the design
// shows them. 今开 / 最高 / 最低 take their color from the comparison with
// 昨收; the volume and the date carry no direction and stay neutral.
func quoteCells(d StockDetail) []quoteCell {
	return []quoteCell{
		{"今开", fmt.Sprintf("%.2f", d.Open), priceTone(d.Open, d.LastClose)},
		{"最高", fmt.Sprintf("%.2f", d.High), priceTone(d.High, d.LastClose)},
		{"最低", fmt.Sprintf("%.2f", d.Low), priceTone(d.Low, d.LastClose)},
		{"昨收", fmt.Sprintf("%.2f", d.LastClose), shell.Text},
		{"成交量", formatVolume(d.Volume), shell.Text},
		{"数据日期", orDash(d.DataDate), shell.Text},
	}
}

// priceTone is the color of a price against 昨收: red when it is above,
// green when it is below, neutral when it is equal or either is missing.
func priceTone(price, lastClose float64) style.Color {
	switch {
	case price <= 0 || lastClose <= 0:
		return shell.Text
	case price > lastClose:
		return shell.PriceUp
	case price < lastClose:
		return shell.PriceDown
	default:
		return shell.PriceFlat
	}
}

// chunkQuoteCells splits the fields of the grid into the rows of the
// columns the window has room for.
func chunkQuoteCells(cells []quoteCell, columns int) [][]quoteCell {
	if columns < 1 {
		columns = 1
	}
	var rows [][]quoteCell
	for i := 0; i < len(cells); i += columns {
		rows = append(rows, cells[i:min(i+columns, len(cells))])
	}
	return rows
}

// quoteGridColumns is the number of columns the quote grid shows: six in a
// window wide enough for them, three in a middle one and two in a narrow
// one (desktop-shell states.md).
func quoteGridColumns(windowWidth float32) int {
	switch {
	case windowWidth >= 1280:
		return 6
	case windowWidth >= shell.NarrowWidth:
		return 3
	default:
		return 2
	}
}

// formatVolume writes the volume of a stock in 手, in 万手 when there are
// many of them.
func formatVolume(volume float64) string {
	if volume >= 10000 {
		return fmt.Sprintf("%.2f 万手", volume/10000)
	}
	return fmt.Sprintf("%.0f 手", volume)
}

// stockDailyChart is the small daily chart of the overview, with the date
// of the data and how fresh it is above it.
func stockDailyChart(detail *ui.Async[StockDetail], bars *ui.Async[KlineSeries]) {
	span := ui.NewSignal(defaultSpan)
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Text(func() string {
			d := detail.Get()
			return "迷你日 K · 数据日期 " + orDash(d.DataDate) + " · 新鲜度 " + freshnessText(d.Freshness)
		}).Style(shellMutedText)
		ui.Errored(func(err error, reset func()) {
			ErrorState(err, reset)
		}, func() {
			ui.Loading(func() {
				LoadingRows(2)
			}, func() {
				klinePlot(bars, span, 180, false)
			})
		})
	})
}

// freshnessText is the state of the data in the words of the design.
func freshnessText(freshness string) string {
	switch freshness {
	case "fresh":
		return "新鲜"
	case "stale":
		return "注意"
	default:
		return orDash(freshness)
	}
}

// orDash is the text of a value that is not there.
func orDash(text string) string {
	if text == "" {
		return "—"
	}
	return text
}

// windowWidth is the width of the window the page shows in.
func windowWidth() float32 {
	return ui.Current().Size().Get().Width
}
