package desktop

import (
	"context"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// ChartService is what the K-line page reads.
type ChartService interface {
	Klines(ctx context.Context, code, period string) (KlineSeries, error)
}

// ChartPage mounts the K-line page of a stock in the shell: the code, the
// periods, the chart with the volume under it, and the button that opens
// the chart in a window of its own (desktop-shell spec §3).
//
// The page of a route without a code asks for one: the K-line page is
// reached through the sidebar and through the detail page of a stock.
func ChartPage(svc ChartService, opener ChartWindowOpener, navigate func(string)) shell.Page {
	return func(code string) {
		code = strings.TrimSpace(code)
		input := ui.NewSignal("")
		hint := ui.NewSignal("")
		period := ui.NewSignal("day")
		span := ui.NewSignal(defaultSpan)
		bars := ui.NewAsync(func() string { return code + "|" + period.Get() }, func(ctx context.Context, key string) (KlineSeries, error) {
			parts := strings.SplitN(key, "|", 2)
			return svc.Klines(ctx, parts[0], parts[1])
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

		ui.Column().Style(shellPageStyle).Children(func() {
			ui.Text(func() string { return "K 线 · " + code }).Style(shellSectionTitle)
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
			})
			ui.Show(func() bool { return hint.Get() != "" }, func() {
				ui.Text(func() string { return hint.Get() }).Style(shellMutedText)
			})
			if code == "" {
				ui.Text("输入代码查看 K 线。").Style(shellMutedText)
				return
			}
			ui.Column().Style(shellCardStyle).Children(func() {
				klineToolbar(period, span)
				ui.Errored(func(err error, reset func()) {
					ui.Text("读取 K 线失败：" + err.Error()).Style(shellErrorText)
					ui.Button("重试").OnClick(reset)
				}, func() {
					ui.Loading(func() {
						ui.Text(func() string { return "正在读取" + periodLabel(period.Peek()) + "…" }).Style(shellMutedText)
					}, func() {
						klinePlot(bars, span, 360, true)
						ui.Text(func() string {
							s := bars.Get()
							shown := len(clipSeries(s, span.Get()).Points)
							return "数据日期 " + orDash(s.DataDate) +
								" · " + periodLabel(period.Get()) +
								" · 新鲜度 " + freshnessText(s.Freshness) +
								" · 显示 " + strconv.Itoa(shown) + "/" + strconv.Itoa(len(s.Points)) + " 根"
						}).Style(shellMutedText)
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
// web toolbar had (its 主图/副图 selectors are MA20 and volume here).
var chartPeriods = []chartPeriod{
	{"day", "日K"}, {"week", "周K"}, {"month", "月K"},
	{"60m", "60分"}, {"30m", "30分"}, {"15m", "15分"}, {"5m", "5分"}, {"1m", "1分"},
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

// klineToolbar is the row of the periods and the window size. The chosen
// period is read back by the page's Async key, so a click reloads the bars.
func klineToolbar(period *ui.Signal[string], span *ui.Signal[int]) {
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(8))).Children(func() {
		ui.Row().Style(style.Of(
			style.Width(style.Fill),
			style.Gap(8),
			style.Overflow(style.ScrollX),
		)).Children(func() {
			for _, item := range chartPeriods {
				chip := item
				active := func() bool { return period.Get() == chip.value }
				ui.Button(chip.label).Style(style.Of(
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
				)).OnClick(func() { period.Set(chip.value) })
			}
		})
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
			ui.Text("显示").Style(shellMutedText)
			for _, item := range spanChoices {
				choice := item
				ui.Button(choice.label).Style(style.Of(
					style.FontSize(shell.FontMuted),
					style.TextColor(func() style.Color {
						if span.Get() == choice.value {
							return shell.Primary
						}
						return shell.TextMuted
					}),
				)).OnClick(func() { span.Set(choice.value) })
			}
		})
	})
}
