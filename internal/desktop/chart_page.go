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
)

// chartHintText tells the user what the chart does with the mouse and
// the keys. Without it the chart looks like a picture, and the ways of
// reading it are nowhere to be seen.
const chartHintText = "滚轮缩放 · 拖动平移 · 悬停查看十字光标 · ←/→ 移动 · Esc 取消 · 按钮回到最新"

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

// ChartPage mounts the K-line page of a stock in the shell: the code, the
// periods, the chart with its sub chart, and the button that opens the
// chart in a window of its own (desktop-shell spec §3).
//
// The page of a route without a code asks for one: the K-line page is
// reached through the sidebar and through the detail page of a stock.
func ChartPage(svc ChartService, opener ChartWindowOpener, navigate func(string)) shell.Page {
	return func(code string) {
		code = strings.TrimSpace(code)
		if code != "" {
			lastChartCode = code
		}
		input := ui.NewSignal("")
		hint := ui.NewSignal("")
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
		goTo := func(target string) {
			target = strings.TrimSpace(target)
			if target == "" {
				hint.Set("请输入股票代码")
				return
			}
			hint.Set("")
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

		ui.Column().Style(shellPageStyle).Children(func() {
			PageHeader("K 线与指标", func() string {
				if code == "" {
					return "输入一个六位代码查看 K 线"
				}
				return "代码 " + code
			})
			OfflineBanner(svc)
			ui.Row().Style(style.Of(
				style.Width(style.Fill),
				style.Gap(8),
				style.Align(style.Center),
			)).Children(func() {
				ui.TextInput(input).Placeholder("股票代码").OnSubmit(func() { goTo(input.Peek()) }).Label("K线代码")
				ui.PrimaryButton("查询").OnClick(func() { goTo(input.Peek()) })
				ui.Spacer()
				if opener != nil && code != "" {
					ui.Button("在独立窗口打开").OnClick(func() { opener.OpenChart(code) })
				}
				if code != "" {
					ui.Button("复制代码").OnClick(func() { ui.Current().Clipboard().SetText(code) })
				}
			})
			ui.Show(func() bool { return hint.Get() != "" }, func() {
				ui.Text(func() string { return hint.Get() }).Style(shellMutedText)
			})
			if code == "" {
				// The empty state is a way out as well: the user who has
				// no code to type can go to the watchlist or to today's
				// decisions and pick one there.
				EmptyState("输入代码查看 K 线", "在上面的输入框里填一个六位代码，图表会画出它的 K 线与指标。", func() {
					ui.Row().Style(style.Of(
						style.Width(style.Fill),
						style.Gap(8),
						style.Align(style.Center),
					)).Children(func() {
						ui.Button("去自选股").OnClick(func() { goRoute(shell.RouteWatchlist) })
						ui.Button("回到今日决策").OnClick(func() { goRoute(shell.RouteToday) })
					})
				})
				return
			}
			ui.Column().Style(shellCardStyle).Children(func() {
				klineToolbar(zoom)
				ui.Errored(func(err error, reset func()) {
					ErrorState(err, reset)
					// The bars the last read gave stay drawn: only the
					// read failed, so the chart draws them with Peek.
					klineFactsBar(bars.Peek, period)
					klineSummaryRow(bars.Peek, zoom)
					klineChart(func() KlineSeries { return bars.Peek() }, zoomNow, 360, true)
				}, func() {
					ui.Loading(func() {
						LoadingRows(3)
					}, func() {
						klineFactsBar(bars.Get, period)
						klineSummaryRow(bars.Get, zoom)
						klineSeriesChart(bars, zoomNow, 360, true)
					})
				})
			})
		})
	}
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

// klineToolbar is the row of the periods, the sub chart and the window
// of bars to show, with what the lines of the sub chart are. The page
// and the window of a code share it, and with it the period, the sub
// chart and the bars they show.
func klineToolbar(zoom func() *chartZoom) {
	chip := func(label string, active func() bool, on func()) ui.Element {
		return ui.Button(label).Style(style.Of(
			style.FontSize(shell.FontMuted),
			style.TextColor(func() style.Color {
				if active() {
					return shell.Primary
				}
				return shell.TextMuted
			}),
			style.BorderColor(func() style.Color {
				if active() {
					return shell.Primary
				}
				return shell.Border
			}),
			style.BorderWidth(1),
			style.Radius(999),
			style.Padding(3, 10),
		)).OnClick(on)
	}
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(8))).Children(func() {
		// The hint says what the chart does with the mouse and the keys:
		// without it, none of it is to be guessed.
		ui.Text(chartHintText).Style(shellMutedText)
		// The three rows of chips wrap onto another line instead of
		// sliding sideways, so that the last of them is to be found in a
		// narrow window.
		ui.Row().Style(style.Of(
			style.Width(style.Fill),
			style.Gap(8),
			style.Align(style.Center),
			style.Wrap(true),
		)).Children(func() {
			for _, item := range chartPeriods {
				period := item
				chip(period.label,
					func() bool { return chartPeriodSignal.Get() == period.value },
					func() { chartPeriodSignal.Set(period.value) })
			}
		})
		ui.Row().Style(style.Of(
			style.Width(style.Fill),
			style.Gap(8),
			style.Align(style.Center),
			style.Wrap(true),
		)).Children(func() {
			ui.Text("副图").Style(shellMutedText)
			for _, item := range chartSubs {
				sub := item
				chip(sub.label,
					func() bool { return chartSubSignal.Get() == sub.value },
					func() { chartSubSignal.Set(sub.value) })
			}
		})
		// What the lines of the sub chart are stands on a line of its
		// own, so that it does not squeeze the buttons beside it; the
		// whole of it is in the tip for a window too narrow to show it.
		ui.Text(func() string { return chartSubHint(chartSubKind()) }).
			Style(style.Of(shellMutedText, style.SingleLine(true))).
			Tooltip(func() string { return chartSubHint(chartSubKind()) })
		ui.Row().Style(style.Of(
			style.Width(style.Fill),
			style.Gap(8),
			style.Align(style.Center),
			style.Wrap(true),
		)).Children(func() {
			ui.Text("显示").Style(shellMutedText)
			for _, item := range spanChoices {
				choice := item
				chip(choice.label,
					func() bool { return zoom().span.Get() == choice.value },
					func() {
						// A window of bars is the newest of them.
						zoom().span.Set(choice.value)
						zoom().offset.Set(0)
					})
			}
			ui.Button("回到最新").OnClick(func() { resetChartZoom(zoom()) })
		})
	})
}

// chartFactsText says which data the chart shows: its date, its period,
// how fresh it is, and that an offline read serves the day period only
// (「离线仅日 K」).
func chartFactsText(s KlineSeries, period string) string {
	text := "数据日期 " + orDash(s.DataDate) +
		" · " + periodLabel(period) +
		" · 新鲜度 " + freshnessText(s.Freshness)
	if s.Offline {
		text += " · 离线仅日 K"
	}
	return text
}

// klineInfoBar is what the chart says above it: which data it shows, how
// fresh it is, how much of it the window holds, and that an offline read
// serves the day period only (「离线仅日 K」). It reads the bars it is
// given, so that it says them even when the last read failed.
func klineInfoBar(read func() KlineSeries, zoom func() *chartZoom, period *ui.Signal[string]) {
	ui.Text(func() string {
		s := read()
		z := zoom()
		start, end := zoomRange(len(s.Points), z.span.Get(), z.offset.Get())
		return chartFactsText(s, period.Get()) +
			" · 显示 " + strconv.Itoa(end-start) + "/" + strconv.Itoa(len(s.Points)) + " 根"
	}).Style(shellMutedText)
}

// klineFactsBar is the part of the info bar that is about the data and
// not about the window: the page says the window in its summary row, so
// that no number of it is said twice.
func klineFactsBar(read func() KlineSeries, period *ui.Signal[string]) {
	ui.Text(func() string { return chartFactsText(read(), period.Get()) }).Style(shellMutedText)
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
