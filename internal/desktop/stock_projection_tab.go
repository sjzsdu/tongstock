package desktop

import (
	"fmt"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// The windows a projection is fitted over, and how far it reaches, as the
// tab offers them.
var (
	projectionWindowLabels  = []string{"10 根", "20 根", "40 根", "60 根"}
	projectionWindowValues  = []int{10, 20, 40, 60}
	projectionHorizonLabels = []string{"10 日", "20 日", "40 日"}
	projectionHorizonValues = []int{10, 20, 40}
)

// projectionNoteTip is what the mark under the chart says on hover: the
// line is an extrapolation of the past, not a price to expect.
const projectionNoteTip = "这条线是外推，不是预测。趋势线由最近窗口的收盘价最小二乘拟合而来，只由历史决定，不含任何新信息；" +
	"右侧未来区域里的线段不是对未来价格的预测。它的用处是标出趋势与区间，不是给出目标价。"

// projectionAccuracyTip is how the accuracy of the projection is measured,
// so that the figures of it are read the way they are counted.
const projectionAccuracyTip = "准确性怎么来的：在历史里逐点走一遍——每到一个时点就用同样的回看窗口拟合同样的长度，向前外推，" +
	"再与那之后的真实价格相比。方向命中率是涨跌方向说对的比例；平均相对误差是外推终点与真实价格的平均差距（按现价归一）；" +
	"价格不变基准是假设价格不动时同样的差距；落在区间内是真实价格落在其他回看窗口给出的区间里的比例。"

// projectionMarketNote is what the backtest of the whole market says, so
// that the figures of one stock are read against the ones of all of them.
const projectionMarketNote = "全市场回测（5225 只股票、46 万余个评估点）：方向命中率约 48% ~ 51%，20 日外推的平均相对误差 14.5% ~ 19.3%，" +
	"高于「假设价格不变」的 9.9%。"

// projectionChoice is which of the choices of the tab is chosen: the
// index of it, which the choice itself keeps.
func projectionChoice(choice *ui.Signal[int], values []int) int {
	i := choice.Get()
	if i < 0 || i >= len(values) {
		return 0
	}
	return values[i]
}

// projectionWindowOf is the window of bars the projection is fitted over,
// and projectionHorizonOf how far it reaches: the choice of the tab is
// an index, the numbers the chart works with are what it stands for.
func projectionWindowOf(choice *ui.Signal[int]) int {
	return projectionChoice(choice, projectionWindowValues)
}

func projectionHorizonOf(choice *ui.Signal[int]) int {
	return projectionChoice(choice, projectionHorizonValues)
}

// stockProjectionPanel is 趋势外推: the line fitted to the closes of a
// window of bars, carried on into the room the future takes beside them,
// with the range the other windows of the family give there. It says what
// it is where the reader sees it: an extrapolation of the past, not a
// price to expect.
func stockProjectionPanel(data *stockTabData) {
	tabColumn(func() {
		ui.ScrollView().Style(style.Of(
			style.Width(style.Fill), style.Grow(1), style.MinHeight(0),
		)).Children(func() {
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(12))).Children(func() {
				projectionControls(data)
				projectionReadouts(data)
				projectionChartCard(data)
				projectionAccuracyCard(data)
				projectionNote()
			})
		})
	})
}

// projectionControls are the two choices the projection is read under: the
// window it is fitted over and how far it reaches.
func projectionControls(data *stockTabData) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill), style.Gap(shell.Space12),
		style.Align(style.Center), style.Wrap(true),
	)).Children(func() {
		ui.Text("回看窗口").Style(shellMutedText)
		ui.Segmented(data.sources.projectionWindow, projectionWindowLabels...)
		ui.Text("外推长度").Style(shellMutedText)
		ui.Segmented(data.sources.projectionHorizon, projectionHorizonLabels...)
	})
	ui.Row().Style(style.Of(
		style.Width(style.Fill), style.Gap(shell.Space12),
		style.Align(style.Center), style.Wrap(true),
	)).Children(func() {
		ui.Text("显示").Style(shellMutedText)
		ui.Checkbox(data.sources.projectionShowMAExtrap, "MA 延展")
		ui.Checkbox(data.sources.projectionShowMAIntersections, "均线交点")
		ui.Checkbox(data.sources.projectionShowFuture5, "未来5日价格")
	})
}

// projectionReadouts are the numbers of the projection: where the line
// says the price will be, the range the other windows of the family give
// there, how wide that range is of the price now, and how well the line
// fits the window it went through.
func projectionReadouts(data *stockTabData) {
	window := func() int { return projectionWindowOf(data.sources.projectionWindow) }
	horizon := func() int { return projectionHorizonOf(data.sources.projectionHorizon) }
	readings := func() projectionReadings {
		return projectionReadingsOf(data.bars.Peek(), window(), horizon())
	}
	ui.Row().Style(style.Of(
		style.Width(style.Fill), style.Gap(shell.Space12),
		style.Align(style.Center), style.Wrap(true),
	)).Children(func() {
		miniStatDyn("外推终点", func() string {
			r := readings()
			if !r.Ok {
				return "—"
			}
			return fmt.Sprintf("%.2f", r.End)
		})
		miniStatDyn("各窗口终点区间", func() string {
			r := readings()
			if !r.Ok {
				return "—"
			}
			return fmt.Sprintf("%.2f – %.2f", r.Low, r.High)
		})
		miniStatDyn("区间跨度 / 现价", func() string {
			r := readings()
			last := data.bars.Peek()
			if !r.Ok || len(last.Points) == 0 || last.Points[len(last.Points)-1].Close <= 0 {
				return "—"
			}
			now := last.Points[len(last.Points)-1].Close
			return fmt.Sprintf("%.1f%%", 100*(r.High-r.Low)/now)
		})
		miniStatDyn("拟合 R²（样本内）", func() string {
			r := readings()
			if !r.Ok {
				return "—"
			}
			return fmt.Sprintf("%.2f", r.R2)
		})
	})
}

// projectionChartCard is the chart of the tab: the bars of the window with
// the future on their right, and the key of the lines it draws, so that
// the lines of the future are read as what they are.
func projectionChartCard(data *stockTabData) {
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Text("外推图 · 右侧为未来区域，其中没有真实数据").Style(shellMutedText)
		ui.Errored(func(err error, reset func()) {
			ErrorState(err, reset)
		}, func() {
			ui.Loading(func() {
				LoadingRows(2)
			}, func() {
				ui.For(func() []KlineSeries {
					return []KlineSeries{data.bars.Get()}
				}, chartSeriesKey, func(KlineSeries) {
					projectionChart(func() KlineSeries { return data.bars.Peek() },
						data.sources.projectionWindow, data.sources.projectionHorizon,
						data.sources.projectionShowMAExtrap,
						data.sources.projectionShowMAIntersections,
						data.sources.projectionShowFuture5, 320)
				})
			})
		})
		projectionLegend()
		ui.Show(func() bool { return data.sources.projectionShowFuture5.Get() }, func() {
			ui.Text(func() string {
				base := lastCloseOf(data.bars.Peek().Points)
				if base <= 0 {
					return "未来5日外推（趋势线）· 涨跌幅以最新收盘价为基准，涨红跌绿"
				}
				return fmt.Sprintf("未来5日外推（趋势线）· 涨跌幅以最新收盘价 %.2f 为基准，涨红跌绿", base)
			}).Style(shellMutedText)
			ui.Table(
				func() []projectionFutureRow {
					window := projectionWindowOf(data.sources.projectionWindow)
					return projectionFutureRows(data.bars.Peek().Points, window)
				},
				func(row projectionFutureRow) string { return row.key },
				[]ui.TableColumn{
					{Title: "日期", ID: "day"},
					{Title: "价格", ID: "price"},
					{Title: "涨跌幅", ID: "change"},
				},
				func(row projectionFutureRow, col int) {
					switch col {
					case 0:
						ui.Text(row.day).Style(style.Of(
							style.FontSize(shell.FontBody), style.TextColor(shell.Text)))
					case 1:
						// The price wears the colour of its own move, so that
						// the direction reads in the same glance as the price
						// does (涨红跌绿, ADR-0001).
						ui.Text(row.price).Style(style.Of(
							style.TextColor(priceColorOf(row.pct)), style.Font(monoFont)))
					case 2:
						ui.Text(row.change).Style(style.Of(
							style.TextColor(priceColorOf(row.pct)), style.Font(monoFont)))
					}
				},
			).RowHeight(0).Style(style.Of(style.Width(style.Fill)))
		})
	})
}

// projectionLegendItem is one line of the chart and what it says.
type projectionLegendItem struct {
	name   string
	color  style.Color
	dashed bool
}

// projectionLegendItems are the lines the chart of the projection draws:
// the line fitted to the window, the line carried on into the future, the
// range the other windows of the family give there, the line of a price
// that does not move, and the averages over the bars.
func projectionLegendItems() []projectionLegendItem {
	return []projectionLegendItem{
		{"拟合趋势线（窗口内）", projectionLineColor, false},
		{"外推段（无真实数据）", projectionLineColor, true},
		{"其他窗口的区间上下沿", projectionRangeColor, true},
		{"价格不变基准", projectionFlatColor, true},
		{"MA5", ma5Color, false},
		{"MA10", ma10Color, false},
		{"MA20", ma20Color, false},
	}
}

// projectionLegend is the key of the chart: a mark in the color of each
// line, broken in two where the line it stands for is dashed, and what
// the line says.
func projectionLegend() {
	ui.Row().Style(style.Of(
		style.Width(style.Fill), style.Gap(shell.Space12),
		style.Wrap(true), style.Align(style.Center),
	)).Children(func() {
		for _, item := range projectionLegendItems() {
			ui.Row().Style(style.Of(style.Gap(4), style.Align(style.Center))).Children(func() {
				projectionSwatch(item.color, item.dashed)
				ui.Text(item.name).Style(style.Of(
					style.FontSize(shell.FontLabel), style.TextColor(shell.TextMuted),
				))
			})
		}
	})
}

// projectionSwatch is the mark of one line: a bar of its color, broken in
// two when the line it stands for is drawn in dashes.
func projectionSwatch(color style.Color, dashed bool) {
	if !dashed {
		ui.Box().Style(style.Of(style.Width(14), style.Height(2), style.Background(color)))
		return
	}
	ui.Row().Style(style.Of(style.Gap(3), style.Align(style.Center))).Children(func() {
		ui.Box().Style(style.Of(style.Width(6), style.Height(2), style.Background(color)))
		ui.Box().Style(style.Of(style.Width(6), style.Height(2), style.Background(color)))
	})
}

// projectionAccuracyCard is what the walk-forward check says about this
// stock: how often the direction was right, how far the end price was
// from the price that came, how often the price landed inside the range,
// and how a price that did not move would have done.
func projectionAccuracyCard(data *stockTabData) {
	window := func() int { return projectionWindowOf(data.sources.projectionWindow) }
	horizon := func() int { return projectionHorizonOf(data.sources.projectionHorizon) }
	accuracy := func() projectionAccuracy {
		return data.projectionAccuracy.of(data.bars.Peek().Points, window(), horizon())
	}
	ui.Column().Style(shellCardStyle).Children(func() {
		cardTitleRow("外推准确性（该股历史回测）", projectionAccuracyTip, func() {
			ui.Text(func() string {
				return fmt.Sprintf("回看 %d 根 · 外推 %d 日", window(), horizon())
			}).Style(shellMutedText)
		})
		ui.Row().Style(style.Of(
			style.Width(style.Fill), style.Gap(shell.Space12),
			style.Align(style.Center), style.Wrap(true),
		)).Children(func() {
			miniStatDyn("方向命中率", func() string {
				a := accuracy()
				if !a.Ok || a.DirectionSamples == 0 {
					return "—"
				}
				return fmt.Sprintf("%.1f%%", 100*a.DirectionHit)
			})
			miniStatDyn("平均相对误差", func() string {
				a := accuracy()
				if !a.Ok {
					return "—"
				}
				return fmt.Sprintf("%.1f%%", 100*a.Error)
			})
			miniStatDyn("价格不变基准", func() string {
				a := accuracy()
				if !a.Ok {
					return "—"
				}
				return fmt.Sprintf("%.1f%%", 100*a.Baseline)
			})
			miniStatDyn("落在区间内", func() string {
				a := accuracy()
				if !a.Ok {
					return "—"
				}
				return fmt.Sprintf("%.1f%%", 100*a.BandHit)
			})
		})
		ui.Text(func() string {
			a := accuracy()
			if !a.Ok {
				return "历史太短：回看窗口与外推长度放不进同一段历史里，无法回测。"
			}
			return fmt.Sprintf("样本 %d 个评估点 · 其中 %d 个有涨跌方向可判。",
				a.Samples, a.DirectionSamples)
		}).Style(shellMutedText)
		ui.Text(projectionMarketNote).Style(shellMutedText)
	})
}

// projectionNote says what the tab draws is: the mark under the chart
// carries the words on hover, so the page keeps no line of its own for
// them.
func projectionNote() {
	ui.Row().Style(style.Of(
		style.Width(style.Fill), style.Gap(shell.Space8),
		style.Align(style.Center),
	)).Children(func() {
		helpMark(projectionNoteTip)
		ui.Text("外推说明").Style(shellMutedText).Tooltip(projectionNoteTip)
	})
}
