package desktop

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// chartHintText tells the user what the chart does with the mouse and
// the keys. Without it the chart looks like a picture, and the ways of
// reading it are nowhere to be seen.
const chartHintText = "滚轮缩放 · 拖动平移 · 悬停查看十字光标 · ←/→ 移动 · Esc 取消 · 按钮回到最新"

// chartHelpIcon is a question mark in a circle: the tip of the mouse and
// the keys shows as its tooltip, which takes no line of the toolbar.
var chartHelpIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="#ffffff" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M9.6 9.4a2.4 2.4 0 1 1 3.4 2.2c-.7.4-1 1-1 1.8"/><circle cx="12" cy="17" r="0.9" fill="#ffffff" stroke="none"/></svg>`))

// chartArrowIcon is the arrow of a card of a stock viewed lately: it says
// the card opens.
var chartArrowIcon = ui.MustParseSVG([]byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="#ffffff" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14"/><path d="m13 6 6 6-6 6"/></svg>`))

// ChartService is what the K-line page reads.
type ChartService interface {
	Klines(ctx context.Context, code, period string) (KlineSeries, error)
}

// The state the K-line page and the window it opens share, in memory:
// the period and the sub chart they show, and where the page last was,
// which the menu bar's window asks for when it opens without a code.
var (
	chartPeriodSignal = ui.NewSignal("day")
	chartSubSignal    = ui.NewSignal(chartSubVolume)
	lastChartCode     string
)

// chartZooms is the window of bars each code and period shows. It is
// keyed by both, so that coming back to a period finds the window it
// had, and so that the window of a code opens where the page left it.
var chartZooms = struct {
	sync.Mutex
	m map[string]*chartZoom
}{m: map[string]*chartZoom{}}

// chartZoomFor is the window of bars of a code and period, made the
// first time it is asked for.
func chartZoomFor(code, period string) *chartZoom {
	key := code + "|" + period
	chartZooms.Lock()
	defer chartZooms.Unlock()
	z := chartZooms.m[key]
	if z == nil {
		z = newChartZoom()
		chartZooms.m[key] = z
	}
	return z
}

// resetChartState forgets what the K-line page and its window showed.
// The tests share one process, and this state is in memory by design.
func resetChartState() {
	chartPeriodSignal.Set("day")
	chartSubSignal.Set(chartSubVolume)
	lastChartCode = ""
	chartZooms.Lock()
	chartZooms.m = map[string]*chartZoom{}
	chartZooms.Unlock()
}

// ChartPage mounts the K-line page of a stock in the shell: the search
// box, the chart with its sub chart, and the button that opens the chart
// in a window of its own (desktop-shell spec §3), with the stocks viewed
// lately under it.
//
// The search takes a code or a name: the local securities master and the
// watchlist name the stock, as they do for the sidebar's box. The page of
// a route without a code asks for one: the K-line page is reached through
// the sidebar and through the detail page of a stock.
func ChartPage(svc ChartService, opener ChartWindowOpener, navigate func(string)) shell.Page {
	return func(code string) {
		code = strings.TrimSpace(code)
		if code != "" {
			lastChartCode = code
		}
		input := ui.NewSignal("")
		hint := ui.NewSignal("")
		// candidates are the stocks a name answers with, when there are
		// several: a slice, so no plain signal compares it.
		candidates := ui.NewSignalFunc([]StockSuggestion(nil), func(a, b []StockSuggestion) bool {
			return slices.Equal(a, b)
		})
		period := chartPeriodSignal
		// zoom reads the window of bars of the period in a binding, so
		// that a change of period moves what it reads; zoomNow reads it
		// as the period is then, for what paints, which the bars' key
		// draws anew when the period changes.
		zoom := func() *chartZoom { return chartZoomFor(code, period.Get()) }
		zoomNow := func() *chartZoom { return chartZoomFor(code, period.Peek()) }
		bars := ui.NewAsync(func() string { return code + "|" + period.Get() }, func(ctx context.Context, key string) (KlineSeries, error) {
			parts := strings.SplitN(key, "|", 2)
			return klineSeriesFor(ctx, svc, parts[0], parts[1])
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
				navigate(shell.ChartPath(target))
			}
		}
		// goRoute goes to another page of the shell: the way out of the
		// empty state, which has no code of its own to show.
		goRoute := func(path string) {
			if navigate != nil {
				navigate(path)
			}
		}
		// recent are the stocks the user viewed lately, newest first:
		// what the page without a code offers before anything else.
		recent := chartRecentStocks()
		// cards add the quote of each of them: the name, the price and
		// how far it moved, read off the main thread, so that the page
		// shows what it has meanwhile.
		recentKeys := make([]string, 0, len(recent))
		for _, stock := range recent {
			recentKeys = append(recentKeys, stock.Code)
		}
		cards := ui.NewAsync(func() string { return strings.Join(recentKeys, ",") },
			func(ctx context.Context, _ string) (chartRecentCards, error) {
				return chartRecentCardsOf(ctx, svc, recent)
			})

		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			PageHeader("K 线与指标", func() string {
				if code == "" {
					return "查看个股走势与指标"
				}
				return "代码 " + code
			})
			OfflineBanner(svc)
			// The search is the first thing the page offers: the user
			// comes here to type a stock, so its box takes the width of
			// the row and stands above everything else.
			ui.Row().Style(style.Of(
				style.Width(style.Fill),
				style.Gap(shell.Space8),
				style.Align(style.Center),
			)).Children(func() {
				ui.TextInput(input).Placeholder("代码或简称，如 600519 / 贵州茅台").
					OnSubmit(func() { goTo(input.Peek()) }).Label("K线代码").
					Style(style.Width(style.Fill))
				ui.PrimaryButton("查看 K 线").OnClick(func() { goTo(input.Peek()) })
			})
			ui.Show(func() bool { return hint.Get() != "" }, func() {
				ui.Text(func() string { return hint.Get() }).Style(shellMutedText)
			})
			// A name that several stocks answer is a choice of the page:
			// a card each, which opens its K-line page.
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
								navigate(shell.ChartPath(suggestion.Code))
							}
						})
					}
				})
			})
			if code == "" {
				// The page of a route without a code is the stocks viewed
				// lately when there are some: they are what the user is
				// most likely to want back. Without one, it is a short
				// note that says what the page is for and where else to
				// pick a stock, not a dead end.
				if len(recent) > 0 {
					chartRecentRow(navigate, cards)
				} else {
					ui.Column().Style(style.Of(
						style.Grow(1),
						style.MinHeight(0),
						style.Justify(style.Center),
					)).Children(func() {
						EmptyState("还没有查看过个股 K 线", "在上面的搜索框输入代码或简称；也可以从自选股挑一只。", func() {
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
				}
			} else {
				// The card and the chart in it share what the page has left:
				// the chart is as tall as the window leaves it, so that the
				// sub chart under it stays in view rather than below the edge.
				ui.Column().Style(style.Of(shellCardStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
					// What belongs to the chart stands in its toolbar: the
					// window of its own, beside the settings of the bars.
					klineToolbar(zoom, func() {
						if opener != nil {
							ui.Button("在独立窗口打开").OnClick(func() { opener.OpenChart(code) })
						}
					})
					ui.Errored(func(err error, reset func()) {
						ErrorState(err, reset)
						// The bars the last read gave stay drawn: only the
						// read failed, so the chart draws them with Peek.
						klineSummaryRow(bars.Peek, zoom)
						klineChart(func() KlineSeries { return bars.Peek() }, zoomNow, 0, true)
					}, func() {
						ui.Loading(func() {
							LoadingRows(3)
						}, func() {
							klineSummaryRow(bars.Get, zoom)
							klineSeriesChart(bars, zoomNow, 0, true)
						})
					})
				})
				chartRecentRow(navigate, cards)
			}
		})
	}
}

// chartRecent is a stock the user viewed on a K-line page lately, and
// when: the card of the page says both.
type chartRecent struct {
	Code string
	At   time.Time
}

// chartRecentMax is how many of the stocks viewed lately the K-line page
// offers: enough to go back to a few, few enough to stay a row.
const chartRecentMax = 8

// chartRecentStocks returns the stocks the user viewed on a K-line page
// lately, newest first, each once.
func chartRecentStocks() []chartRecent {
	seen := map[string]bool{}
	stocks := make([]chartRecent, 0, chartRecentMax)
	for _, visit := range recentVisits() {
		if visit.Route != shell.RouteChartOf {
			continue
		}
		code := strings.TrimSpace(visit.Code)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		stocks = append(stocks, chartRecent{Code: code, At: visit.At})
		if len(stocks) == chartRecentMax {
			break
		}
	}
	return stocks
}

// chartRecentCard is what a card of a stock viewed lately shows: the name
// the quote gives it, its code, and how it stands now.
type chartRecentCard struct {
	Code      string
	Name      string
	Price     float64
	ChangePct float64
	Quoted    bool
	At        time.Time
}

// chartRecentCards is what the row of the stocks viewed lately reads: the
// cards in a value of their own, as an async holds one value and builds
// what reads it once that value lands.
type chartRecentCards struct {
	Cards []chartRecentCard
}

// chartRecentCardsOf reads the cards of the stocks viewed lately: the
// quote of each when the service gives one, and the visit alone when it
// does not. A stock whose quote fails still gets a card: the page says
// what it knows, not what it could not read. The quote does not always
// carry the name of the stock — the read of a beat has it, the securities
// master is the other place it is written —, so the name comes from
// there whenever the quote leaves it out.
func chartRecentCardsOf(ctx context.Context, svc ChartService, stocks []chartRecent) (chartRecentCards, error) {
	quote, _ := svc.(stockQuoteService)
	master, _ := svc.(stockMasterSearcher)
	out := chartRecentCards{Cards: make([]chartRecentCard, 0, len(stocks))}
	for _, stock := range stocks {
		card := chartRecentCard{Code: stock.Code, At: stock.At}
		if quote != nil {
			if detail, err := quote.StockQuote(ctx, stock.Code); err == nil {
				card.Name = strings.TrimSpace(detail.Name)
				card.Price = detail.Price
				card.ChangePct = detail.ChangePct
				card.Quoted = detail.Price > 0
			}
		}
		if card.Name == "" && master != nil {
			card.Name = chartStockName(ctx, master, stock.Code)
		}
		out.Cards = append(out.Cards, card)
	}
	return out, nil
}

// chartStockName is the name the securities master writes for a code: the
// search answers by code with the few stocks it names, and the card takes
// the one whose code is exactly the one it shows.
func chartStockName(ctx context.Context, master stockMasterSearcher, code string) string {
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

// chartRecentRow is the row of the stocks viewed lately: a card each, with
// the name of the stock, its price and its move, which opens its K-line
// page on a click. It is given the cards as the page reads them, so that
// the quotes land off the main thread.
func chartRecentRow(navigate func(string), cards *ui.Async[chartRecentCards]) {
	ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(shell.Space8),
	)).Children(func() {
		ui.Text("最近查看").Style(style.Of(
			style.FontSize(shell.FontSizeSection),
			style.FontWeight(style.Bold),
			style.TextColor(shell.Text),
		))
		ui.Loading(func() {
			LoadingRows(2)
		}, func() {
			ui.Row().Style(style.Of(
				style.Width(style.Fill),
				style.Gap(shell.Space8),
				style.Align(style.Center),
				style.Wrap(true),
			)).Children(func() {
				// The cards are read in a For, so that what waits for the
				// quotes is the list and not the page: the row is built
				// again when they land.
				ui.For(func() []chartRecentCard { return cards.Get().Cards },
					func(card chartRecentCard) string { return card.Code },
					func(card chartRecentCard) { chartRecentCardView(navigate, card) })
			})
		})
	})
}

// chartRecentCardView draws one card of a stock viewed lately: its name,
// its code, its price and its move, over the paper of a card, which opens
// the K-line page of the stock on a click.
func chartRecentCardView(navigate func(string), card chartRecentCard) {
	ui.Column().Style(style.Of(
		style.Width(190),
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
	)).Label("最近查看 " + card.Code).OnClick(func() {
		if navigate != nil {
			navigate(shell.ChartPath(card.Code))
		}
	}).Children(func() {
		// The name over the code: the name is what the user knows the
		// stock by, the code what tells it apart.
		title := card.Name
		if title == "" {
			title = card.Code
		}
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
			if card.Quoted {
				ui.Text(chartRecentChange(card)).Style(style.Of(
					style.FontSize(shell.FontSizeMuted),
					style.TextColor(chartSummaryColor(chartRecentDir(card))),
					style.Font(monoFont),
				))
			} else {
				ui.Icon(chartArrowIcon).Style(style.Of(
					style.FontSize(14),
					style.TextColor(shell.TextMuted),
				))
			}
		})
		ui.Row().Style(style.Of(
			style.Width(style.Fill),
			style.Gap(shell.Space8),
			style.Align(style.Center),
		)).Children(func() {
			if card.Quoted {
				ui.Text(chartRecentPrice(card)).Style(style.Of(
					style.FontSize(16),
					style.FontWeight(style.Bold),
					style.TextColor(chartSummaryColor(chartRecentDir(card))),
					style.Font(monoFont),
				))
				ui.Spacer()
				ui.Text(card.Code).Style(style.Of(
					style.FontSize(shell.FontSizeMuted),
					style.TextColor(shell.TextMuted),
					style.Font(monoFont),
				))
			} else {
				ui.Text(chartRecentTime(card.At)).Style(style.Of(
					style.FontSize(shell.FontSizeMuted),
					style.TextColor(shell.TextMuted),
				))
				ui.Spacer()
				ui.Icon(chartArrowIcon).Style(style.Of(
					style.FontSize(14),
					style.TextColor(shell.TextMuted),
				))
			}
		})
	})
}

// chartRecentDir is the direction of the move of a stock: up, down, or
// flat, as the colors of the page read it.
func chartRecentDir(card chartRecentCard) int {
	switch {
	case card.ChangePct > 0:
		return 1
	case card.ChangePct < 0:
		return -1
	}
	return 0
}

// chartRecentPrice is the price of a stock in the card, two decimals as
// the market quotes it.
func chartRecentPrice(card chartRecentCard) string {
	return strconv.FormatFloat(card.Price, 'f', 2, 64)
}

// chartRecentChange is the move of a stock in the card, signed as the
// summary row of the chart writes it.
func chartRecentChange(card chartRecentCard) string {
	return fmt.Sprintf("%+.2f%%", card.ChangePct)
}

// chartRecentTime is when a stock was viewed: the day and the minute, or
// what the card is for when the visit was never stamped.
func chartRecentTime(at time.Time) string {
	if at.IsZero() {
		return "查看 K 线"
	}
	return at.Format("01-02 15:04")
}

// chartPeriod is one chip of the period row.
type chartPeriod struct {
	value string
	label string
}

// chartPeriods are the periods the K-line page offers, the same set the old
// web toolbar had.
var chartPeriods = []chartPeriod{
	{"day", "日K"}, {"week", "周K"}, {"month", "月K"},
	{"60m", "60分"}, {"30m", "30分"}, {"15m", "15分"}, {"5m", "5分"}, {"1m", "1分"},
}

// The sub charts under the candles: the volume of the bars, the MACD
// and the KDJ, each with the lines of its own.
const (
	chartSubVolume = "volume"
	chartSubMACD   = "macd"
	chartSubKDJ    = "kdj"
)

// chartSubs are the sub charts the K-line page offers.
var chartSubs = []chartPeriod{
	{chartSubVolume, "成交量"}, {chartSubMACD, "MACD"}, {chartSubKDJ, "KDJ"},
}

// chartSubKind is the sub chart shown, read in a binding.
func chartSubKind() string { return chartSubSignal.Get() }

// chartSubKindNow is the sub chart shown, read while painting: what
// paints repaints from the effect of its pane rather than from this.
func chartSubKindNow() string { return chartSubSignal.Peek() }

// chartSubHint says which lines the sub chart draws, as its colors are
// not named on it.
func chartSubHint(kind string) string {
	switch kind {
	case chartSubMACD:
		return "柱 MACD · 线 DIF / DEA"
	case chartSubKDJ:
		return "线 K / D / J"
	default:
		return "柱 成交量 · 线 5日 / 10日 均量"
	}
}

// defaultSpan is how many of the newest bars the chart shows first. All of the
// history in one frame squeezes 6,000 candles into a few pixels, which is what
// the 日K page used to do.
const defaultSpan = 120

// spanChoices are the window sizes of the chart; 0 means the whole series.
var spanChoices = []struct {
	value int
	label string
}{
	{60, "60根"}, {120, "120根"}, {250, "250根"}, {0, "全部"},
}

func periodLabel(period string) string {
	for _, item := range chartPeriods {
		if item.value == period {
			return item.label
		}
	}
	return period
}

// chartSubLabel is the name of the sub chart of a kind.
func chartSubLabel(kind string) string {
	for _, item := range chartSubs {
		if item.value == kind {
			return item.label
		}
	}
	return kind
}

// klineToolbar is the row above the chart: one button opening the
// settings — the period, the sub chart and the window of bars —, the
// settings it now holds, the button that goes back to the newest bars,
// and the tip for the mouse and the keys, which shows as its tooltip so
// that it takes no line of its own. The page and the window of a code
// share it, and with it the period, the sub chart and the bars they
// show. Actions, when given, stand at its end: what belongs to the chart
// rather than to the page around it.
func klineToolbar(zoom func() *chartZoom, actions ...func()) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(8),
		style.Align(style.Center),
		style.Wrap(true),
	)).Children(func() {
		ui.PopoverMenuButton("图表设置", func(m *ui.Menu) {
			// Each group names itself, then its choices with a mark on
			// the one in use: choosing one sets it and closes the menu.
			m.Item("周期").Disabled(true)
			for _, item := range chartPeriods {
				period := item
				m.Item(period.label).
					Radio(chartPeriodSignal.Get() == period.value).
					OnClick(func() { chartPeriodSignal.Set(period.value) })
			}
			m.Separator()
			m.Item("副图").Disabled(true)
			for _, item := range chartSubs {
				sub := item
				m.Item(sub.label).
					Radio(chartSubSignal.Get() == sub.value).
					OnClick(func() { chartSubSignal.Set(sub.value) })
			}
			m.Separator()
			m.Item("显示").Disabled(true)
			for _, item := range spanChoices {
				choice := item
				m.Item(choice.label).
					Radio(zoom().span.Get() == choice.value).
					OnClick(func() {
						// A window of bars is the newest of them.
						zoom().span.Set(choice.value)
						zoom().offset.Set(0)
					})
			}
		})
		// What the settings now are, to be read without opening them.
		// The window of bars is not in it: the summary above the chart
		// says how many of the bars it holds, and that is the number the
		// user reads.
		ui.Text(func() string {
			return periodLabel(chartPeriodSignal.Get()) + " · " + chartSubLabel(chartSubSignal.Get())
		}).Style(shellMutedText).
			Tooltip(func() string { return chartSubHint(chartSubKind()) })
		ui.Button("回到最新").OnClick(func() { resetChartZoom(zoom()) })
		// The tip takes no line of its own: the icon says there is one,
		// and the tooltip says what the mouse and the keys do.
		ui.Icon(chartHelpIcon).Style(style.Of(
			style.FontSize(16),
			style.TextColor(shell.TextMuted),
			style.Cursor(style.CursorPointer),
		)).Label("操作提示").Tooltip(chartHintText)
		ui.Spacer()
		for _, action := range actions {
			if action != nil {
				action()
			}
		}
	})
}

// klineInfoBar is what the chart of the window says above it: how many of
// the bars its window holds, which the toolbar does not say. It reads the
// bars it is given, so that it says them even when the last read failed.
func klineInfoBar(read func() KlineSeries, zoom func() *chartZoom) {
	ui.Text(func() string {
		s := read()
		z := zoom()
		start, end := zoomRange(len(s.Points), z.span.Get(), z.offset.Get())
		return "显示 " + strconv.Itoa(end-start) + "/" + strconv.Itoa(len(s.Points)) + " 根"
	}).Style(shellMutedText)
}

// chartSummary is what the summary row above the chart says: the close
// of the newest bar, how far it moved from the bar before it, how much
// was traded in it, and how many of the bars the window holds.
type chartSummary struct {
	price  string
	change string
	volume string
	span   string
	dir    int
}

// chartSummaryOf reads the newest bar of a series and the window of bars
// the chart holds. A series with no bar says a dash wherever a number
// would be.
func chartSummaryOf(s KlineSeries, z *chartZoom) chartSummary {
	out := chartSummary{price: "—", change: "—", volume: "—", span: "显示 —"}
	if len(s.Points) == 0 {
		return out
	}
	p := s.Points[len(s.Points)-1]
	out.price = chartPrice(p.Close)
	out.volume = formatVolume(p.Volume)
	if len(s.Points) > 1 {
		prev := s.Points[len(s.Points)-2].Close
		if prev != 0 {
			move := (p.Close - prev) / prev * 100
			// The sign is written by the format: FormatFloat has no
			// verb for it, so a change would read as a bare number.
			out.change = fmt.Sprintf("%+.2f%%", move)
			switch {
			case move > 0:
				out.dir = 1
			case move < 0:
				out.dir = -1
			}
		}
	}
	if z != nil {
		start, end := zoomRange(len(s.Points), z.span.Get(), z.offset.Get())
		out.span = "显示 " + strconv.Itoa(end-start) + "/" + strconv.Itoa(len(s.Points)) + " 根"
	}
	return out
}

// chartSummaryColor is the colour a number of the summary row is
// written in: red when the bar rose, green when it fell, as the Chinese
// market reads it.
func chartSummaryColor(dir int) style.Color {
	switch {
	case dir > 0:
		return shell.PriceUp
	case dir < 0:
		return shell.PriceDown
	default:
		return shell.TextMuted
	}
}

// klineSummaryRow is the row above the chart: the close of the newest
// bar, how far it moved, how much was traded, and how many of the bars
// the window holds.
func klineSummaryRow(read func() KlineSeries, zoom func() *chartZoom) {
	summary := func() chartSummary { return chartSummaryOf(read(), zoom()) }
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(6),
		style.Align(style.Center),
		style.Wrap(true),
	)).Children(func() {
		ui.Text(func() string { return "最新收盘 " + summary().price }).
			Style(style.Of(shellMutedText, style.TextColor(func() style.Color {
				return chartSummaryColor(summary().dir)
			})))
		ui.Text(func() string { return " · 涨跌幅 " + summary().change }).
			Style(style.Of(shellMutedText, style.TextColor(func() style.Color {
				return chartSummaryColor(summary().dir)
			})))
		ui.Text(func() string { return " · 成交量 " + summary().volume }).Style(shellMutedText)
		ui.Text(func() string { return " · " + summary().span }).Style(shellMutedText)
	})
}
