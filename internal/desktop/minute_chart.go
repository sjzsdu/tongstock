package desktop

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// The 分时 chart: the price line of one day on the clock of the trading
// minutes, with the last close as the level the line is read against,
// the average price of the day over it and the volume of the day under
// it.

const (
	// minutePlotHeight is the room the price line of the day takes.
	minutePlotHeight = 190
	// minuteVolumeRatio is how much of the plot the volume under the
	// line takes: enough to read the day's shape, not enough to hide the
	// line with it.
	minuteVolumeRatio = 0.22
	// minuteCount is how many minutes a trading day has: two sessions of
	// two hours. The lunch break between them takes no room on the
	// chart, as on the 分时 chart of the market.
	minuteCount = 240
)

// The colors of the chart. The price line keeps the colors of the market
// (涨红跌绿); the average price and the last close have a color of
// their own, so that neither of them reads as a price line.
var (
	minuteAvgColor   = style.Hex("#fbbf24")
	minuteCloseColor = style.Hex("#64748b")
	// minuteFlatColor is the volume bar of a minute that stood still: the
	// neutral gray of the shell, as the market's charts draw a flat one.
	minuteFlatColor = minuteAlpha(shell.PriceFlat, 0.35)
)

// minuteAlpha is a color at a fraction of its strength: the volume bars
// under the line stay behind it.
func minuteAlpha(color style.Color, alpha float32) style.Color {
	return style.RGBA(color.R, color.G, color.B, alpha)
}

// minuteMargin is the room the day keeps at the ends of the chart, so
// that the first minute of the morning and the last one of the
// afternoon are read whole and the times along the bottom are not cut.
const minuteMargin = 0.02

// minuteX is where a minute of the day stands along the chart: the
// morning session from 09:30 to 11:30 over the first half of it, the
// afternoon one from 13:00 to 15:00 over the second. The lunch break
// between them takes no room, so that the two sessions stand next to
// one another as they do on the 分时 chart of the market.
//
// A minute outside the sessions has no place on the chart.
func minuteX(sec int) (float32, bool) {
	switch {
	case sec >= 9*3600+30*60 && sec <= 11*3600+30*60:
		return minuteXAt(float32(sec-9*3600-30*60) / float32(minuteCount*60)), true
	case sec >= 13*3600 && sec <= 15*3600:
		return minuteXAt(0.5 + float32(sec-13*3600)/float32(minuteCount*60)), true
	}
	return 0, false
}

// minuteXAt is where a share of the day stands along the chart, the
// margins of the day kept at its ends.
func minuteXAt(share float32) float32 {
	return minuteMargin + share*(1-2*minuteMargin)
}

// minuteTicks are the times along the bottom of the chart: the clock of
// the day every half hour, and the two sessions at the middle, where the
// lunch break is.
func minuteTicks() []chart.Tick {
	return []chart.Tick{
		{At: minuteXAt(0), Value: 9*3600 + 30*60, Label: "09:30"},
		{At: minuteXAt(0.25), Value: 10*3600 + 30*60, Label: "10:30"},
		{At: minuteXAt(0.5), Value: 11*3600 + 30*60, Label: "11:30/13:00"},
		{At: minuteXAt(0.75), Value: 14 * 3600, Label: "14:00"},
		{At: minuteXAt(1), Value: 15 * 3600, Label: "15:00"},
	}
}

// minutePoint is one minute of the day as the chart draws it: where it
// stands, the price it closed at, the average price of the day at that
// minute and the volume traded in it.
type minutePoint struct {
	x      float32
	price  float64
	avg    float64
	volume int64
}

// minuteLayout lays the minutes of the day along the chart: the trading
// minutes only, in the order they came.
func minuteLayout(view MinuteView) []minutePoint {
	out := make([]minutePoint, 0, len(view.Points))
	for i, point := range view.Points {
		sec, ok := auctionSecond(point.Time)
		if !ok {
			continue
		}
		x, ok := minuteX(sec)
		if !ok {
			continue
		}
		item := minutePoint{x: x, price: point.Price, volume: point.Volume}
		if i < len(view.AvgPrice) {
			item.avg = view.AvgPrice[i]
		} else {
			item.avg = point.Price
		}
		out = append(out, item)
	}
	return out
}

// minuteSegment is a stretch of the price line that stands on one side
// of the last close: red above it, green below it.
type minuteSegment struct {
	up     bool
	xs     []float32
	prices []float64
}

// buildMinuteSegments splits the price line where it crosses the last
// close: the part above it is red, the part below it is green, as the
// 分时 chart of the market reads.
//
// A crossing between two minutes is interpolated at the last close, so
// that the two parts meet at it and the line does not jump across.
func buildMinuteSegments(points []minutePoint, lastClose float64) []minuteSegment {
	if lastClose <= 0 || len(points) < 2 {
		return nil
	}
	var out []minuteSegment
	seg := minuteSegment{up: points[0].price >= lastClose}
	seg.xs = append(seg.xs, points[0].x)
	seg.prices = append(seg.prices, points[0].price)
	for i := 1; i < len(points); i++ {
		prev, cur := points[i-1], points[i]
		up := cur.price >= lastClose
		if up == seg.up {
			seg.xs = append(seg.xs, cur.x)
			seg.prices = append(seg.prices, cur.price)
			continue
		}
		crossX := minuteCrossing(prev, cur, lastClose)
		seg.xs = append(seg.xs, crossX)
		seg.prices = append(seg.prices, lastClose)
		out = append(out, seg)
		seg = minuteSegment{up: up}
		seg.xs = append(seg.xs, crossX, cur.x)
		seg.prices = append(seg.prices, lastClose, cur.price)
	}
	return append(out, seg)
}

// minuteCrossing is where the line from one minute to the next crosses
// the last close: between the two minutes, at the last close itself.
func minuteCrossing(prev, cur minutePoint, lastClose float64) float32 {
	ratio := 0.5
	if dv := cur.price - prev.price; dv != 0 {
		ratio = (lastClose - prev.price) / dv
	}
	ratio = min(max(ratio, 0), 1)
	return prev.x + (cur.x-prev.x)*float32(ratio)
}

// minutePlot draws the minute line of the day: the price line in the
// colors of the market, the last close as the level it is read against,
// the average price of the day over it and the volume of the day under
// it.
func minutePlot(view MinuteView, lastClose float64, height int) {
	points := minuteLayout(view)
	if len(points) == 0 {
		return
	}
	prices := make([]float64, 0, len(points)*2+1)
	for _, point := range points {
		prices = append(prices, point.price, point.avg)
	}
	if lastClose > 0 {
		prices = append(prices, lastClose)
	}
	y := linearOf(prices)
	bottom := minuteTicks()
	chart.Plot(chart.Axes{
		Label:  chartAxisLabel,
		Right:  y.Ticks(chartTickCount),
		Bottom: bottom,
	}, func(area ui.Element) {
		area.Style(style.Height(height)).Label("分时走势")
		area.Draw(func(p *ui.Painter, r ui.Rect) {
			indicatorGrid(p, r, y, bottom)
			drawMinuteVolume(p, r, points, lastClose)
			if lastClose > 0 {
				drawMinuteLevel(p, r, chart.Y(r, y.At(lastClose)), minuteCloseColor)
			}
			drawMinuteAverage(p, r, points, y)
			for _, seg := range buildMinuteSegments(points, lastClose) {
				color := shell.PriceDown
				if seg.up {
					color = shell.PriceUp
				}
				ys := make([]float32, len(seg.prices))
				for i, price := range seg.prices {
					ys[i] = y.At(price)
				}
				p.StrokePath(chart.Line(r, seg.xs, ys, chart.CurveLinear), 2, color)
			}
			// The last price of the day: where the line settles.
			last := points[len(points)-1]
			px, py := chart.X(r, last.x), chart.Y(r, y.At(last.price))
			p.Fill(ui.Rect{X: px - 3, Y: py - 3, W: 6, H: 6},
				priceColorOf(last.price-lastClose), 3)
		})
	}).Style(style.MinWidth(chartMinWidth))
}

// drawMinuteVolume draws the volume of the day under the price line: a
// bar for every minute, in the color of the minute's own direction —
// red when the minute closed above the minute before it, green when it
// closed below it, the neutral gray when it stood still.
//
// This is the rule the 分时 charts of the market follow (通达信 / 同花顺 /
// 东方财富): the bar says which way the minute went, not where the price
// stands against 昨收 — the price line above already says that. A day
// traded above its last close would otherwise be one long row of red
// bars, which says nothing about where the pressure was.
//
// The first minute has no minute before it: it is read against 昨收,
// the price the day opened at.
func drawMinuteVolume(p *ui.Painter, r ui.Rect, points []minutePoint, lastClose float64) {
	var maxVolume int64
	for _, point := range points {
		maxVolume = max(maxVolume, point.volume)
	}
	if maxVolume <= 0 {
		return
	}
	band := r.W * (1 - 2*minuteMargin) / float32(minuteCount)
	bodyW := max(band*0.6, 1)
	prev := lastClose
	for _, point := range points {
		color := minuteVolumeColor(point.price, prev)
		prev = point.price
		if point.volume <= 0 {
			continue
		}
		h := float32(point.volume) / float32(maxVolume) * r.H * minuteVolumeRatio
		cx := chart.X(r, point.x)
		p.Fill(ui.Rect{X: cx - bodyW/2, Y: r.Y + r.H - h, W: bodyW, H: h}, color, 1)
	}
}

// minuteVolumeColor is the color of the volume bar of one minute: red
// when the minute closed above the one before it, green when it closed
// below it, the neutral gray when the price stood still.
//
// A minute without a price before it (the first one, with no 昨收 to
// read it against) keeps the neutral color: it has no direction to
// report.
func minuteVolumeColor(price, prev float64) style.Color {
	switch {
	case prev <= 0:
		return minuteFlatColor
	case price > prev:
		return minuteAlpha(shell.PriceUp, 0.35)
	case price < prev:
		return minuteAlpha(shell.PriceDown, 0.35)
	}
	return minuteFlatColor
}

// drawMinuteAverage draws the average price of the day: the money traded
// over the shares traded since the open, at every minute of it.
func drawMinuteAverage(p *ui.Painter, r ui.Rect, points []minutePoint, y chart.Linear) {
	xs := make([]float32, len(points))
	ys := make([]float32, len(points))
	for i, point := range points {
		xs[i] = point.x
		ys[i] = y.At(point.avg)
	}
	p.StrokePath(chart.Line(r, xs, ys, chart.CurveLinear), 1.2, minuteAvgColor)
}

// drawMinuteLevel draws the level of the last close as a dashed line:
// the line the price is read against must not look like a price line.
func drawMinuteLevel(p *ui.Painter, r ui.Rect, y float32, color style.Color) {
	const dash, gap = 6, 4
	for x := r.X; x < r.X+r.W; x += dash + gap {
		p.Line(x, y, min(x+dash, r.X+r.W), y, 1, color)
	}
}

// minuteLegend is the key of the chart: a dot in the color of every line
// it draws, and the name of the line.
func minuteLegend() {
	ui.Row().Style(style.Of(
		style.Gap(shell.Space12), style.Wrap(true), style.Align(style.Center),
	)).Children(func() {
		for _, item := range []struct {
			name  string
			color style.Color
		}{
			{"分时线", shell.PriceUp},
			{"均价", minuteAvgColor},
			{"昨收", minuteCloseColor},
			{"分钟量", minuteAlpha(shell.PriceUp, 0.35)},
		} {
			ui.Row().Style(style.Of(style.Gap(4), style.Align(style.Center))).Children(func() {
				ui.Box().Style(style.Of(
					style.Width(8), style.Height(8), style.Radius(4),
					style.Background(item.color),
				))
				ui.Text(item.name).Style(style.Of(
					style.FontSize(shell.FontLabel), style.TextColor(shell.TextMuted),
				))
			})
		}
	})
}
