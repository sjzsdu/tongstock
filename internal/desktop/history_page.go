package desktop

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// PageHistory is the read model id of 个股浏览历史: the table keeps the
// order and the widths the user gives its columns under it.
const PageHistory = "stock-history"

// historyColumns are the columns of the table of the page: what a row of a
// stock viewed lately says.
var historyColumns = []PageColumn{
	{Key: "code", Label: "代码"},
	{Key: "name", Label: "名称"},
	{Key: "price", Label: "最新价"},
	{Key: "change", Label: "涨跌幅"},
	{Key: "viewed_at", Label: "浏览时间"},
}

// The views the page offers, as the index of the segmented control.
const (
	historyViewTable = iota
	historyViewCards
)

// historyViewSignal is the view the page shows. It is in memory, as the
// period of the K-line page is: the page opens on the view the user left it
// on within a run.
var historyViewSignal = ui.NewSignal(historyViewTable)

// historyStock is a stock the user viewed lately, and when.
type historyStock struct {
	Code string
	At   time.Time
}

// historyStocks returns the stocks the user viewed lately, newest first,
// each once. The detail page and the K-line page of a stock are both a view
// of it, so the two count as one, and the newest visit is the one it keeps.
// Routes without a stock behind them — the pages of the sidebar — are not
// views of a stock and are left out.
func historyStocks() []historyStock {
	newest := map[string]time.Time{}
	for _, visit := range recentVisits() {
		if visit.Route != shell.RouteStock && visit.Route != shell.RouteChartOf {
			continue
		}
		code := strings.TrimSpace(visit.Code)
		if code == "" {
			continue
		}
		if last, ok := newest[code]; !ok || visit.At.After(last) {
			newest[code] = visit.At
		}
	}
	stocks := make([]historyStock, 0, len(newest))
	for code, when := range newest {
		stocks = append(stocks, historyStock{Code: code, At: when})
	}
	sort.SliceStable(stocks, func(i, j int) bool {
		if stocks[i].At.Equal(stocks[j].At) {
			return stocks[i].Code < stocks[j].Code
		}
		return stocks[i].At.After(stocks[j].At)
	})
	return stocks
}

// historyCard is what a row or a card of the page says of a stock viewed
// lately: the name the read gives it, its price and move when the quote
// answers, and when it was viewed.
type historyCard struct {
	Code      string
	Name      string
	Price     float64
	ChangePct float64
	Quoted    bool
	At        time.Time
}

// historyCards is what the page reads: the cards in a value of their own,
// as an async holds one value and builds what reads it once that value
// lands.
type historyCards struct {
	Cards []historyCard
}

// historyCardsOf reads the cards of the stocks viewed lately: the quote of
// each when the service gives one, and the visit alone when it does not. A
// stock whose quote fails still gets a card: the page says what it knows,
// not what it could not read. The quote does not always carry the name of
// the stock — the read of a beat has it, the securities master is the other
// place it is written —, so the name comes from there whenever the quote
// leaves it out.
func historyCardsOf(ctx context.Context, svc any, stocks []historyStock) historyCards {
	quote, _ := svc.(stockQuoteService)
	master, _ := svc.(stockMasterSearcher)
	out := historyCards{Cards: make([]historyCard, 0, len(stocks))}
	for _, stock := range stocks {
		card := historyCard{Code: stock.Code, At: stock.At}
		if quote != nil {
			if detail, err := quote.StockQuote(ctx, stock.Code); err == nil {
				card.Name = strings.TrimSpace(detail.Name)
				card.Price = detail.Price
				card.ChangePct = detail.ChangePct
				card.Quoted = detail.Price > 0
			}
		}
		if card.Name == "" && master != nil {
			card.Name = historyStockName(ctx, master, stock.Code)
		}
		out.Cards = append(out.Cards, card)
	}
	return out
}

// historyStockName is the name the securities master writes for a code: the
// search answers by code with the few stocks it names, and the card takes
// the one whose code is exactly the one it shows.
func historyStockName(ctx context.Context, master stockMasterSearcher, code string) string {
	matches, err := master.SearchStocks(ctx, code)
	if err != nil {
		return ""
	}
	for _, match := range matches {
		if strings.EqualFold(strings.TrimSpace(match.Code), code) {
			return strings.TrimSpace(match.Name)
		}
	}
	return ""
}

// HistoryPage mounts 个股浏览历史 in the shell: the search box that opens
// the detail page of a stock, and the stocks the user viewed lately, newest
// first, as a table or as cards. The K-line chart and the other tabs of a
// stock live on its detail page, so the page carries no chart of its own.
func HistoryPage(svc any, navigate func(string)) shell.Page {
	return func(string) {
		input := ui.NewSignal("")
		hint := ui.NewSignal("")
		// candidates are the stocks a name answers with, when there are
		// several: a slice, so no plain signal compares it.
		candidates := ui.NewSignalFunc([]StockSuggestion(nil), func(a, b []StockSuggestion) bool {
			return slices.Equal(a, b)
		})
		// resolve is the search of the page: the read models the sidebar's
		// box reads, so that a code and a name are both understood.
		resolve := searchOf(svc)
		goTo := func(target string) {
			target = strings.TrimSpace(target)
			hint.Set("")
			candidates.Set(nil)
			if target == "" {
				hint.Set("请输入股票代码或简称")
				return
			}
			if !isStockCode(target) {
				matches, err := resolve.stockSuggestions(context.Background(), target)
				switch {
				case err != nil || len(matches) == 0:
					hint.Set("未找到匹配的股票：" + target)
					return
				case len(matches) > 1:
					// Several stocks answer the name: the page offers
					// them rather than guessing one.
					candidates.Set(matches)
					return
				}
				target = strings.TrimSpace(matches[0].Code)
			}
			if navigate != nil {
				navigate(shell.StockPath(target))
			}
		}
		// goRoute goes to another page of the shell: the way out of the
		// empty state, which has no stock of its own to show.
		goRoute := func(path string) {
			if navigate != nil {
				navigate(path)
			}
		}
		// visits are the stocks the user viewed lately, newest first: what
		// the page lists.
		visits := historyStocks()
		// cards add the quote of each of them: the name, the price and how
		// far it moved, read off the main thread, so that the page shows
		// what it has meanwhile.
		keys := make([]string, 0, len(visits))
		for _, stock := range visits {
			keys = append(keys, stock.Code)
		}
		cards := ui.NewAsync(func() string { return strings.Join(keys, ",") },
			func(ctx context.Context, _ string) (historyCards, error) {
				return historyCardsOf(ctx, svc, visits), nil
			})

		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			PageHeader("个股浏览历史", func() string { return "看过的股票，最近在前" })
			OfflineBanner(svc)
			// The search is the first thing the page offers: it opens the
			// detail page of a stock, where the chart, the F10 and the
			// reading of the stock are.
			ui.Row().Style(style.Of(
				style.Width(style.Fill),
				style.Gap(shell.Space8),
				style.Align(style.Center),
			)).Children(func() {
				ui.TextInput(input).Placeholder("代码或简称，如 600519 / 贵州茅台").
					OnSubmit(func() { goTo(input.Peek()) }).Label("搜索个股").
					Style(style.Width(style.Fill))
				ui.PrimaryButton("打开个股").OnClick(func() { goTo(input.Peek()) })
			})
			ui.Show(func() bool { return hint.Get() != "" }, func() {
				ui.Text(func() string { return hint.Get() }).Style(shellMutedText)
			})
			// A name that several stocks answer is a choice of the page: a
			// button each, which opens its detail page.
			ui.Show(func() bool { return len(candidates.Get()) > 0 }, func() {
				ui.Row().Style(style.Of(
					style.Width(style.Fill),
					style.Gap(shell.Space8),
					style.Align(style.Center),
					style.Wrap(true),
				)).Children(func() {
					ui.Text("选择个股").Style(shellMutedText)
					for _, match := range candidates.Get() {
						suggestion := match
						label := suggestion.Code
						if suggestion.Name != "" {
							label = suggestion.Code + " " + suggestion.Name
						}
						ui.Button(label).OnClick(func() {
							if navigate != nil {
								navigate(shell.StockPath(suggestion.Code))
							}
						})
					}
				})
			})
			if len(visits) == 0 {
				// No stock was viewed yet: the page says where a view
				// comes from instead of showing an empty table.
				ui.Column().Style(style.Of(
					style.Grow(1),
					style.MinHeight(0),
					style.Justify(style.Center),
				)).Children(func() {
					EmptyState("还没有浏览记录", "从首页、自选股或上面的搜索框进入个股详情，看过的股票会按浏览时间列在这里。", func() {
						ui.Row().Style(style.Of(
							style.Width(style.Fill),
							style.Gap(shell.Space8),
							style.Align(style.Center),
							style.Justify(style.Center),
						)).Children(func() {
							ui.Button("去自选股").OnClick(func() { goRoute(shell.RouteWatchlist) })
						})
					})
				})
				return
			}
			historyBody(navigate, len(visits), cards)
		})
	}
}

// historyBody is the list of the stocks viewed lately: the switch between
// the table and the cards, and the view it holds. The quotes land off the
// main thread, so what waits for them is the list and not the page.
func historyBody(navigate func(string), count int, cards *ui.Async[historyCards]) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(shell.Space8),
		style.Align(style.Center),
	)).Children(func() {
		ui.Segmented(historyViewSignal, "表格", "卡片").Label("视图")
		ui.Spacer()
		ui.Text("共 " + strconv.Itoa(count) + " 只").Style(shellMutedText)
	})
	ui.Loading(func() {
		LoadingRows(3)
	}, func() {
		ui.Show(func() bool { return historyViewSignal.Get() == historyViewTable }, func() {
			DeskTable(DeskTableOptions{
				PageID:     PageHistory,
				Columns:    historyColumns,
				Rows:       func() []PageRow { return historyRows(cards.Get().Cards) },
				DrillKey:   "code",
				OnActivate: func(row PageRow) { openStock(navigate, row.Cells["code"]) },
				FillHeight: true,
			})
		})
		ui.Show(func() bool { return historyViewSignal.Get() == historyViewCards }, func() {
			ui.ScrollView().Style(style.Of(style.Grow(1), style.Width(style.Fill))).Children(func() {
				ui.Row().Style(style.Of(
					style.Width(style.Fill),
					style.Gap(shell.Space8),
					style.Align(style.Start),
					style.Wrap(true),
				)).Children(func() {
					ui.For(func() []historyCard { return cards.Get().Cards },
						func(card historyCard) string { return card.Code },
						func(card historyCard) { historyCardView(navigate, card) })
				})
			})
		})
	})
}

// historyRows is the table of the page: one row per stock, in the order the
// cards come, which is the visits' own, newest first. A value the page has
// no answer for is a dash, so that a stock without a quote still reads as a
// row rather than an empty one.
func historyRows(cards []historyCard) []PageRow {
	rows := make([]PageRow, 0, len(cards))
	for _, card := range cards {
		name := card.Name
		if name == "" {
			name = "—"
		}
		rows = append(rows, PageRow{Cells: map[string]string{
			"code":      card.Code,
			"name":      name,
			"price":     historyPrice(card),
			"change":    historyChange(card),
			"viewed_at": historyTimeFull(card.At),
		}})
	}
	return rows
}

// historyCardView draws one stock viewed lately: its name, its price and
// its move, its code, and when it was viewed, over the paper of a card,
// which opens the detail page of the stock on a click.
func historyCardView(navigate func(string), card historyCard) {
	// The name over the code: the name is what the user knows the stock by,
	// the code what tells it apart.
	title := card.Name
	if title == "" {
		title = card.Code
	}
	ui.Column().Style(style.Of(
		style.Width(200),
		style.Background(shell.Surface),
		style.BorderColor(shell.Border),
		style.BorderWidth(1),
		style.Radius(shell.Radius12),
		style.Padding(shell.Space12),
		style.Gap(shell.Space4),
		style.Cursor(style.CursorPointer),
		// The card says it opens on hover: its border takes the color of
		// the links of the shell.
		style.Hover(style.BorderColor(shell.Primary)),
	)).Label("浏览记录 " + card.Code).OnClick(func() {
		openStock(navigate, card.Code)
	}).Children(func() {
		ui.Row().Style(style.Of(
			style.Width(style.Fill),
			style.Gap(shell.Space8),
			style.Align(style.Center),
		)).Children(func() {
			ui.Text(title).Style(style.Of(
				style.FontSize(shell.FontSizeSection),
				style.FontWeight(style.Bold),
				style.TextColor(shell.Text),
				style.NoWrap(true),
			))
			ui.Spacer()
			ui.Text(historyChange(card)).Style(style.Of(
				style.FontSize(shell.FontSizeMuted),
				style.TextColor(chartSummaryColor(historyDir(card))),
				style.Font(monoFont),
			))
		})
		ui.Row().Style(style.Of(
			style.Width(style.Fill),
			style.Gap(shell.Space8),
			style.Align(style.Center),
		)).Children(func() {
			ui.Text(historyPrice(card)).Style(style.Of(
				style.FontSize(16),
				style.FontWeight(style.Bold),
				style.TextColor(chartSummaryColor(historyDir(card))),
				style.Font(monoFont),
			))
			ui.Spacer()
			ui.Text(card.Code).Style(style.Of(
				style.FontSize(shell.FontSizeMuted),
				style.TextColor(shell.TextMuted),
				style.Font(monoFont),
			))
		})
		ui.Text(historyTime(card.At)).Style(style.Of(
			style.FontSize(shell.FontSizeMuted),
			style.TextColor(shell.TextMuted),
		))
	})
}

// historyDir is the direction of the move of a stock: up, down, or flat, as
// the colors of the pages read it.
func historyDir(card historyCard) int {
	if !card.Quoted {
		return 0
	}
	switch {
	case card.ChangePct > 0:
		return 1
	case card.ChangePct < 0:
		return -1
	}
	return 0
}

// historyPrice is the price of a stock, two decimals as the market quotes
// it, and a dash when the page has no quote for it.
func historyPrice(card historyCard) string {
	if !card.Quoted {
		return "—"
	}
	return strconv.FormatFloat(card.Price, 'f', 2, 64)
}

// historyChange is the move of a stock, signed as the summary row of the
// chart writes it, and a dash when the page has no quote for it.
func historyChange(card historyCard) string {
	if !card.Quoted {
		return "—"
	}
	return fmt.Sprintf("%+.2f%%", card.ChangePct)
}

// historyTime is when a stock was viewed: the day and the minute, as the
// card writes it.
func historyTime(at time.Time) string {
	if at.IsZero() {
		return "查看个股"
	}
	return at.Format("01-02 15:04")
}

// historyTimeFull is when a stock was viewed as the table writes it: the
// year too, so that a visit sorts as a date and reads as one.
func historyTimeFull(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	return at.Format(dateTimeLayout)
}
