package desktop

import (
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// The heights of the small charts of 个股详情: the price lines of the
// indicators above the oscillator under them, and the path of the call
// auction.
const (
	indicatorPlotHeight    = 190
	indicatorSubPaneHeight = 96
	auctionPlotHeight      = 150
	// auctionPrintsHeight is the room the table of the prints takes: the
	// table scrolls in it, so that a long day does not lengthen the page.
	auctionPrintsHeight = 220
	// auctionPrintRowHeight is the room one print takes in the table,
	// and auctionPrintHeaderHeight the room its header takes.
	auctionPrintRowHeight    = 24
	auctionPrintHeaderHeight = 16
)

// ma60Color is the moving average the K-line chart does not draw.
var ma60Color = style.Hex("#f97316")

// indicatorSeries is one line of an indicator chart: its name, its color
// and the value of a bar it draws.
type indicatorSeries struct {
	name  string
	color style.Color
	value func(IndicatorRow) float64
}

// indicatorPriceSeries are the lines over the closes: the close itself
// and the moving averages the indicators are read from.
var indicatorPriceSeries = []indicatorSeries{
	{"收盘", shell.Text, func(r IndicatorRow) float64 { return r.Close }},
	{"MA5", ma5Color, func(r IndicatorRow) float64 { return r.MA5 }},
	{"MA10", ma10Color, func(r IndicatorRow) float64 { return r.MA10 }},
	{"MA20", ma20Color, func(r IndicatorRow) float64 { return r.MA20 }},
	{"MA60", ma60Color, func(r IndicatorRow) float64 { return r.MA60 }},
}

// The oscillators of the sub chart, the one the segmented switch picks.
const (
	indicatorSubMACD = iota
	indicatorSubKDJ
	indicatorSubRSI
)

var indicatorSubLabels = []string{"MACD", "KDJ", "RSI"}

// indicatorSubSeries are the lines of each oscillator.
var indicatorSubSeries = [][]indicatorSeries{
	{
		{"DIF", subLineColor[0], func(r IndicatorRow) float64 { return r.DIF }},
		{"DEA", subLineColor[1], func(r IndicatorRow) float64 { return r.DEA }},
	},
	{
		{"K", subLineColor[0], func(r IndicatorRow) float64 { return r.K }},
		{"D", subLineColor[1], func(r IndicatorRow) float64 { return r.D }},
		{"J", subLineColor[2], func(r IndicatorRow) float64 { return r.J }},
	},
	{
		{"RSI6", subLineColor[0], func(r IndicatorRow) float64 { return r.RSI6 }},
		{"RSI12", subLineColor[1], func(r IndicatorRow) float64 { return r.RSI12 }},
	},
}

// indicatorX is where bar i of n stands along a plot: the middle of its
// stretch, the place the K-line chart draws it too.
func indicatorX(i, n int) float32 {
	if n <= 0 {
		return 0
	}
	return (float32(i) + 0.5) / float32(n)
}

// finite says a value can be drawn: not the zero a missing read leaves,
// and not NaN or an infinity.
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// indicatorLegend is the key of a chart: a dot in the color of each line
// and its name.
func indicatorLegend(series []indicatorSeries) {
	ui.Row().Style(style.Of(style.Gap(shell.Space12), style.Wrap(true), style.Align(style.Center))).Children(func() {
		for _, s := range series {
			ui.Row().Style(style.Of(style.Gap(4), style.Align(style.Center))).Children(func() {
				ui.Box().Style(style.Of(style.Width(8), style.Height(8), style.Radius(4), style.Background(s.color)))
				ui.Text(s.name).Style(style.Of(
					style.FontSize(shell.FontLabel), style.TextColor(shell.TextMuted),
				))
			})
		}
	})
}

// indicatorDateTicks are the dates along the bottom of the chart: at most
// chartTickMax of them, each at the middle of the stretch it labels.
func indicatorDateTicks(rows []IndicatorRow) []chart.Tick {
	n := len(rows)
	if n == 0 {
		return nil
	}
	k := min(chartTickMax, n)
	ticks := make([]chart.Tick, 0, k)
	for j := 0; j < k; j++ {
		i := (2*j + 1) * n / (2 * k)
		if i >= n {
			i = n - 1
		}
		ticks = append(ticks, chart.Tick{
			At:    indicatorX(i, n),
			Value: float64(i),
			Label: indicatorDateLabel(rows[i].Date),
		})
	}
	return ticks
}

// indicatorDateLabel is what a date tick says: the month and the day, the
// year being the same along the chart.
func indicatorDateLabel(date string) string {
	if len(date) >= 10 {
		return date[5:10]
	}
	return date
}

// indicatorGrid draws the lines of a plot's ticks under its data.
func indicatorGrid(p *ui.Painter, r ui.Rect, y chart.Linear, bottom []chart.Tick) {
	for _, tick := range y.Ticks(chartTickCount) {
		py := chart.Y(r, tick.At)
		p.Line(r.X, py, r.X+r.W, py, 1, shell.Border)
	}
	for _, tick := range bottom {
		px := chart.X(r, tick.At)
		p.Line(px, r.Y, px, r.Y+r.H, 1, shell.Border)
	}
}

// indicatorPlot draws the closes and the moving averages over them, a
// line each, broken where a bar has none.
func indicatorPlot(rows []IndicatorRow, height int) {
	if len(rows) == 0 {
		return
	}
	y := linearOf(indicatorValues(rows, indicatorPriceSeries, func(v float64) bool { return v > 0 }))
	chart.Plot(chart.Axes{
		Label: chartAxisLabel,
		Right: y.Ticks(chartTickCount),
	}, func(area ui.Element) {
		area.Style(style.Height(height)).Label("收盘与均线")
		area.Draw(func(p *ui.Painter, r ui.Rect) {
			indicatorGrid(p, r, y, nil)
			for _, s := range indicatorPriceSeries {
				drawIndicatorLine(p, r, rows, y, s, func(v float64) bool { return v > 0 })
			}
		})
	}).Style(style.MinWidth(chartMinWidth))
}

// indicatorSubPlot is the oscillator under the price: the MACD bars with
// its two lines, the KDJ, or the RSI, with a scale of its own and the
// time along its bottom, shared with the price above it.
func indicatorSubPlot(rows []IndicatorRow, kind, height int) {
	if len(rows) == 0 {
		return
	}
	series := indicatorSubSeries[kind]
	y := indicatorSubScale(rows, kind)
	bottom := indicatorDateTicks(rows)
	chart.Plot(chart.Axes{
		Label:  chartAxisLabel,
		Right:  y.Ticks(chartTickCount),
		Bottom: bottom,
	}, func(area ui.Element) {
		area.Style(style.Height(height)).Label(indicatorSubLabels[kind])
		area.Draw(func(p *ui.Painter, r ui.Rect) {
			indicatorGrid(p, r, y, bottom)
			switch kind {
			case indicatorSubMACD:
				drawMacdBars(p, r, rows, y)
			case indicatorSubKDJ, indicatorSubRSI:
				for _, level := range []float64{20, 50, 80} {
					py := chart.Y(r, y.At(level))
					p.Line(r.X, py, r.X+r.W, py, 1, shell.Border)
				}
			}
			for _, s := range series {
				drawIndicatorLine(p, r, rows, y, s, func(v float64) bool { return finite(v) && v != 0 })
			}
		})
	}).Style(style.MinWidth(chartMinWidth))
}

// indicatorValues collects the values of the series drawn, so that the
// scale of a plot covers them all.
func indicatorValues(rows []IndicatorRow, series []indicatorSeries, ok func(float64) bool) []float64 {
	out := make([]float64, 0, len(rows)*len(series))
	for _, s := range series {
		for _, row := range rows {
			if v := s.value(row); ok(v) {
				out = append(out, v)
			}
		}
	}
	return out
}

// indicatorSubScale is the scale of an oscillator: zero is in range where
// the MACD bars run through it, and the KDJ and the RSI keep the room of
// their 0 to 100 band.
func indicatorSubScale(rows []IndicatorRow, kind int) chart.Linear {
	series := indicatorSubSeries[kind]
	values := indicatorValues(rows, series, func(v float64) bool { return finite(v) && v != 0 })
	switch kind {
	case indicatorSubMACD:
		values = append(values, 0)
	case indicatorSubKDJ, indicatorSubRSI:
		values = append(values, 0, 100)
	}
	return linearOf(values)
}

// drawIndicatorLine draws one line of a chart, broken where a bar has no
// value for it: the first bars of a moving average, for one.
func drawIndicatorLine(p *ui.Painter, r ui.Rect, rows []IndicatorRow, y chart.Linear, s indicatorSeries, ok func(float64) bool) {
	n := len(rows)
	xs := make([]float32, n)
	ys := make([]float32, n)
	for i, row := range rows {
		xs[i] = indicatorX(i, n)
		if v := s.value(row); ok(v) {
			ys[i] = y.At(v)
		} else {
			ys[i] = float32(math.NaN())
		}
	}
	p.StrokePath(chart.Line(r, xs, ys, chart.CurveLinear), 1.6, s.color)
}

// drawMacdBars draws the MACD itself under its two lines: 涨红跌绿.
func drawMacdBars(p *ui.Painter, r ui.Rect, rows []IndicatorRow, y chart.Linear) {
	n := len(rows)
	band := r.W / float32(n)
	bodyW := max(band*0.6, 1)
	for i, row := range rows {
		if row.MACD == 0 {
			continue
		}
		cx := chart.X(r, indicatorX(i, n))
		top := chart.Y(r, y.At(max(row.MACD, 0)))
		bottom := chart.Y(r, y.At(min(row.MACD, 0)))
		color := shell.PriceUp
		if row.MACD < 0 {
			color = shell.PriceDown
		}
		p.Fill(ui.Rect{X: cx - bodyW/2, Y: top, W: bodyW, H: max(bottom-top, 1)}, color, 1)
	}
}

// auctionPlot draws the path of the call auction: the price line over
// the prints on their own clock, the last close as a level, and the matched
// volume under the line as an underlay.
func auctionPlot(rows []AuctionRow, lastClose float64, height int) {
	if len(rows) == 0 {
		return
	}
	prices := make([]float64, 0, len(rows)+1)
	var maxMatch int64
	for _, row := range rows {
		if row.Price > 0 {
			prices = append(prices, row.Price)
		}
		maxMatch = max(maxMatch, row.Match)
	}
	if lastClose > 0 {
		prices = append(prices, lastClose)
	}
	if len(prices) == 0 {
		return
	}
	y := linearOf(prices)
	axis := newAuctionAxis(rows)
	bottom := axis.ticks()
	n := len(rows)
	color := priceColorOf(rows[n-1].Price - lastClose)
	ui.Column().Style(style.Of(
		style.Width(style.Fill), style.MinWidth(chartMinWidth), style.Gap(shell.Space8),
	)).Children(func() {
		chart.Plot(chart.Axes{
			Label:  chartAxisLabel,
			Right:  y.Ticks(chartTickCount),
			Bottom: bottom,
		}, func(area ui.Element) {
			area.Style(style.Height(height)).Label("集合竞价走势")
			area.Draw(func(p *ui.Painter, r ui.Rect) {
				indicatorGrid(p, r, y, bottom)
				if lastClose > 0 {
					ly := chart.Y(r, y.At(lastClose))
					p.Line(r.X, ly, r.X+r.W, ly, 1, shell.PriceFlat)
				}
				drawAuctionBreaks(p, r, axis)
				if maxMatch > 0 {
					for i, row := range rows {
						if row.Match <= 0 {
							continue
						}
						cx := chart.X(r, axis.xs[i])
						if math.IsNaN(float64(cx)) {
							continue
						}
						h := float32(row.Match) / float32(maxMatch) * r.H * 0.22
						bodyW := axis.barWidth(i, r.W)
						p.Fill(ui.Rect{X: cx - bodyW/2, Y: r.Y + r.H - h, W: bodyW, H: h},
							style.Palette.SurfaceHover, 1)
					}
				}
				xs, ys := axis.line(rows, y)
				p.StrokePath(chart.Line(r, xs, ys, chart.CurveLinear), 2, color)
				// The last print is the one the price settles on.
				last := lastPrint(xs, ys)
				if last >= 0 {
					px, py := chart.X(r, xs[last]), chart.Y(r, ys[last])
					p.Fill(ui.Rect{X: px - 3, Y: py - 3, W: 6, H: 6}, color, 3)
				}
			})
		}).Style(style.MinWidth(chartMinWidth))
		auctionSessionCaption(axis)
	})
}

// drawAuctionBreaks marks the breaks between the sessions with the two
// slashes of a broken axis, so that the pause between the auctions reads
// as a pause and not as a stretch of time.
func drawAuctionBreaks(p *ui.Painter, r ui.Rect, axis auctionAxis) {
	for _, bx := range axis.breaks {
		x := chart.X(r, bx)
		y0, y1 := r.Y+r.H*0.40, r.Y+r.H*0.60
		for _, off := range []float32{-8, 6} {
			p.Line(x+off, y1, x+off+6, y0, 2, shell.TextMuted)
		}
	}
}

// lastPrint is where the line ends: the last print that stands on the plot.
func lastPrint(xs, ys []float32) int {
	for i := min(len(xs), len(ys)) - 1; i >= 0; i-- {
		if !math.IsNaN(float64(xs[i])) && !math.IsNaN(float64(ys[i])) {
			return i
		}
	}
	return -1
}

// priceColorOf is the color of a move: 涨红跌绿, and neither for one
// that did not move.
func priceColorOf(delta float64) style.Color {
	switch {
	case delta > 0:
		return shell.PriceUp
	case delta < 0:
		return shell.PriceDown
	}
	return shell.PriceFlat
}
