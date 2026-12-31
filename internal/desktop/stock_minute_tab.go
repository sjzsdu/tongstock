package desktop

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// The 分时 tab of the stock detail page: the minute line of the day on
// the clock of the trading minutes, the figures of the day under it and
// the reading the AI gives of it.

// minuteSummary is what the day of the line adds up to: where the price
// stands against the last close, where the average price stands, the
// high and the low of the day and the volume traded in it.
type minuteSummary struct {
	price     float64
	changePct float64
	avg       float64
	high      float64
	low       float64
	volume    int64
	last      string
}

// summarizeMinute adds the minute line of a day up: the price it ends
// at, the change against the last close, the average price of the day,
// the high and the low it reached and the volume traded.
func summarizeMinute(view MinuteView, lastClose float64) minuteSummary {
	out := minuteSummary{last: "—"}
	if len(view.Points) == 0 {
		return out
	}
	out.high, out.low = math.Inf(-1), math.Inf(1)
	for _, point := range view.Points {
		if point.Price > out.high {
			out.high = point.Price
		}
		if point.Price < out.low {
			out.low = point.Price
		}
		out.volume += point.Volume
	}
	last := view.Points[len(view.Points)-1]
	out.price = last.Price
	out.last = last.Time
	if n := len(view.AvgPrice); n > 0 {
		out.avg = view.AvgPrice[n-1]
	} else {
		out.avg = last.Price
	}
	if lastClose > 0 {
		out.changePct = (out.price - lastClose) / lastClose * 100
	}
	return out
}

// stockMinutePanel is 分时: the minute line of the day, the day it
// belongs to, the figures of the day and the reading of it.
func stockMinutePanel(data *stockTabData) {
	tabColumn(func() {
		ui.Errored(func(err error, reset func()) {
			ErrorState(err, reset)
		}, func() {
			ui.Loading(func() { LoadingRows(3) }, func() {
				ui.Dynamic(func() {
					view := data.minute.Get()
					if len(view.Points) == 0 {
						noteCard("没有分时数据：今日与最近的交易日都没有这一只股票的分时。")
						return
					}
					lastClose := data.detail.Get().LastClose
					ui.ScrollView().Style(style.Of(
						style.Width(style.Fill), style.Grow(1), style.MinHeight(0),
					)).Children(func() {
						ui.Column().Style(style.Of(
							style.Width(style.Fill), style.Gap(shell.Space12),
						)).Children(func() {
							minuteHeader(view)
							aiInterpretButton(data.interpreter, aiReadRequest{
								Tab:      "分时",
								Label:    "解读这条分时",
								Title:    func() string { return aiReadSessionTitle(data.sources.code, "分时") },
								Navigate: data.navigate,
								Subject:  func() string { return minuteSubject(view, lastClose) },
								Instruction: func() string {
									return "这条分时说明什么？价格与均价的关系、成交量的分布，" +
										"用户最该注意什么？"
								},
							}, &data.aiReads)
							minuteChartCard(view, lastClose)
							minuteFigures(view, lastClose)
						})
					})
				})
			})
		})
	})
}

// minuteHeader says which day the line belongs to: today's live one, or
// the last trading day that has one.
func minuteHeader(view MinuteView) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill), style.Gap(shell.Space12),
		style.Align(style.Center), style.Wrap(true),
	)).Children(func() {
		ui.Text("分时").Style(style.Of(
			style.FontSize(shell.FontSection), style.FontWeight(style.Bold),
			style.TextColor(shell.Text),
		))
		ui.Text(func() string { return orDash(view.Date) }).Style(shellMutedText)
		ui.Show(func() bool { return view.Realtime }, func() {
			ui.Badge("实时").Style(style.Of(
				style.FontSize(shell.FontLabel), style.TextColor(shell.PriceUp),
			))
		})
		ui.Spacer()
		ui.Text(func() string {
			return fmt.Sprintf("共 %d 分钟", len(view.Points))
		}).Style(shellMutedText)
	})
	ui.Show(func() bool { return view.Note != "" }, func() {
		ui.Text(view.Note).Style(shellMutedText)
	})
}

// minuteChartNote is what the two color rules of the chart are: the
// price line is read against 昨收, the volume bars against the minute
// before them. They are different rules on purpose, and the reader is
// told which is which.
const minuteChartNote = "价格线按相对昨收的红绿分段；量柱按这一分钟比上一分钟的涨跌着色（高为红、低为绿、持平为灰）。"

// minuteChartCard is the chart of the tab: the key of the lines over it
// and the line of the day under the key.
func minuteChartCard(view MinuteView, lastClose float64) {
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Row().Style(style.Of(
			style.Width(style.Fill), style.Gap(shell.Space8),
			style.Align(style.Center), style.Wrap(true),
		)).Children(func() {
			ui.Text("分时走势").Style(shellSectionTitle)
			ui.Spacer()
			minuteLegend()
		})
		minutePlot(view, lastClose, minutePlotHeight)
		ui.Text(minuteChartNote).Style(shellMutedText)
	})
}

// minuteFigures are the figures of the day: the price the line ends at,
// the change against the last close, the average price, the high and the
// low of the day and the volume traded.
func minuteFigures(view MinuteView, lastClose float64) {
	sum := summarizeMinute(view, lastClose)
	ui.Row().Style(style.Of(
		style.Width(style.Fill), style.Gap(shell.Space12), style.Wrap(true),
	)).Children(func() {
		miniStatColored("最新价", func() string {
			return fmt.Sprintf("%.2f", sum.price)
		}, priceColorOf(sum.changePct))
		miniStatColored("涨跌幅", func() string {
			return fmt.Sprintf("%+.2f%%", sum.changePct)
		}, priceColorOf(sum.changePct))
		miniStat("均价", fmt.Sprintf("%.2f", sum.avg))
		miniStat("最高", fmt.Sprintf("%.2f", sum.high))
		miniStat("最低", fmt.Sprintf("%.2f", sum.low))
		miniStat("成交量", formatVolume(float64(sum.volume)))
	})
	ui.Text(func() string {
		return fmt.Sprintf("最新分钟 %s · 昨收 %s", sum.last, orDash(priceText(lastClose)))
	}).Style(shellMutedText)
}

// priceText is a price the way the pages write it.
func priceText(price float64) string {
	if price <= 0 {
		return ""
	}
	return fmt.Sprintf("%.2f", price)
}
