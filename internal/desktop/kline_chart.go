package desktop

import (
	"strconv"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// monoFont is the font of the numbers of the pages: they keep their place
// as they change (desktop-shell states.md).
const monoFont = "monospace"

// maPeriod is the number of bars the moving average of the chart covers.
const maPeriod = 20

// chartMinWidth is the width the chart keeps in a narrow window: it is
// cut on the right rather than squeezed (desktop-shell states.md).
const chartMinWidth = 880

// maColor is the color of the moving average over the candles.
var maColor = style.Hex("#facc15")

// klinePlot draws the chart of a stock: the candles with the moving average
// over them, and the volume under them when the page asks for it. span is how
// many of the newest bars are shown; 0 means all of them. The series is read
// in a For, so that the chart is drawn again when the bars or the window
// change.
func klinePlot(bars *ui.Async[KlineSeries], span *ui.Signal[int], height int, volume bool) {
	ui.For(func() []KlineSeries {
		return []KlineSeries{clipSeries(bars.Get(), spanValue(span))}
	}, func(s KlineSeries) string { return s.DataDate + "|" + strconv.Itoa(len(s.Points)) },
		func(s KlineSeries) {
			ui.Column().Style(style.Of(
				style.Width(style.Fill),
				style.Overflow(style.ClipX),
				style.Gap(8),
			)).Children(func() {
				chart.Plot(chart.Axes{
					Ticks: func(side chart.Side) []chart.Tick {
						switch side {
						case chart.Left:
							if len(s.Points) == 0 {
								return nil
							}
							return klineScale(s).Ticks(5)
						case chart.Bottom:
							return dateTicks(s.Points)
						}
						return nil
					},
				}, func(area ui.Element) {
					area.Style(style.Height(height))
					area.Draw(func(p *ui.Painter, r ui.Rect) {
						drawCandles(p, r, s)
					})
				}).Style(style.MinWidth(chartMinWidth))
				if !volume {
					return
				}
				ui.Text("成交量").Style(shellMutedText)
				chart.Plot(chart.Axes{}, func(area ui.Element) {
					area.Style(style.Height(96))
					area.Draw(func(p *ui.Painter, r ui.Rect) {
						drawVolume(p, r, s)
					})
				}).Style(style.MinWidth(chartMinWidth))
			})
		})
}

// spanValue reads the window size of a chart, nil meaning "all bars".
func spanValue(span *ui.Signal[int]) int {
	if span == nil {
		return 0
	}
	return span.Get()
}

// clipSeries keeps the newest limit bars. The chart has no zoom of its own,
// so showing the whole history would squeeze thousands of candles into the
// same few pixels.
func clipSeries(s KlineSeries, limit int) KlineSeries {
	if limit <= 0 || len(s.Points) <= limit {
		return s
	}
	s.Points = s.Points[len(s.Points)-limit:]
	return s
}

// dateTicks are the dates under the chart: the date of every few bars,
// as the design shows them.
func dateTicks(points []KlinePoint) []chart.Tick {
	n := len(points)
	if n == 0 {
		return nil
	}
	step := n / 6
	if step < 1 {
		step = 1
	}
	var ticks []chart.Tick
	for i := step - 1; i < n; i += step {
		at := (float32(i) + 0.5) / float32(n)
		if at > 0.97 {
			// A label at the edge would be cut in half.
			break
		}
		label := points[i].Time
		if len(label) >= 10 {
			label = label[5:]
		}
		ticks = append(ticks, chart.Tick{At: at, Label: label})
	}
	return ticks
}

// drawCandles draws the bars of a series: the candles, in the colors of
// the market (涨红跌绿), with the moving average over them.
func drawCandles(p *ui.Painter, r ui.Rect, s KlineSeries) {
	n := len(s.Points)
	if n == 0 {
		return
	}
	y := klineScale(s)
	for _, tick := range y.Ticks(5) {
		py := chart.Y(r, tick.At)
		p.Line(r.X, py, r.X+r.W, py, 1, shell.Border)
	}
	band := r.W / float32(n)
	for i, pt := range s.Points {
		cx := r.X + float32(i)*band + band/2
		color := shell.PriceDown
		if pt.Close >= pt.Open {
			color = shell.PriceUp
		}
		p.Line(cx, chart.Y(r, y.At(pt.High)), cx, chart.Y(r, y.At(pt.Low)), 1, color)
		top := chart.Y(r, y.At(max(pt.Open, pt.Close)))
		bottom := chart.Y(r, y.At(min(pt.Open, pt.Close)))
		h := max(bottom-top, 1)
		bodyW := max(band*0.6, 1)
		p.Fill(ui.Rect{X: cx - bodyW/2, Y: top, W: bodyW, H: h}, color, 1)
	}
	drawMovingAverage(p, r, s, y)
}

// drawMovingAverage draws the moving average of the closes over the
// candles.
func drawMovingAverage(p *ui.Painter, r ui.Rect, s KlineSeries, y chart.Linear) {
	n := len(s.Points)
	if n < maPeriod {
		return
	}
	band := r.W / float32(n)
	sum := 0.0
	var prevX, prevY float32
	drawn := false
	for i, pt := range s.Points {
		sum += pt.Close
		if i >= maPeriod {
			sum -= s.Points[i-maPeriod].Close
		}
		if i < maPeriod-1 {
			continue
		}
		x := r.X + float32(i)*band + band/2
		yv := chart.Y(r, y.At(sum/float64(maPeriod)))
		if drawn {
			p.Line(prevX, prevY, x, yv, 1, maColor)
		}
		prevX, prevY, drawn = x, yv, true
	}
}

// drawVolume draws the volume of the bars under the chart: the indicator
// of the sub chart of the K-line page.
func drawVolume(p *ui.Painter, r ui.Rect, s KlineSeries) {
	n := len(s.Points)
	if n == 0 {
		return
	}
	highest := 0.0
	for _, pt := range s.Points {
		if pt.Volume > highest {
			highest = pt.Volume
		}
	}
	if highest <= 0 {
		return
	}
	band := r.W / float32(n)
	for i, pt := range s.Points {
		if pt.Volume <= 0 {
			continue
		}
		h := r.H * float32(pt.Volume/highest)
		x := r.X + float32(i)*band + band/2
		w := max(band*0.6, 1)
		color := shell.PriceDown
		if pt.Close >= pt.Open {
			color = shell.PriceUp
		}
		p.Fill(ui.Rect{X: x - w/2, Y: r.Y + r.H - h, W: w, H: h}, color, 1)
	}
}
