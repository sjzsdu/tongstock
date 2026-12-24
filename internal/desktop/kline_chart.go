package desktop

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// monoFont is the font of the numbers of the pages: they keep their place
// as they change (desktop-shell states.md).
const monoFont = "monospace"

// chartMinWidth is the width the chart keeps in a narrow window: it is
// cut on the right rather than squeezed (desktop-shell states.md).
const chartMinWidth = 880

// chartMinBars is how many bars a window shows at least (a narrower one
// is widened to it), the bottom labels at most chartTickMax times, the
// right axis has chartTickCount marks, the block the crosshair floats is
// chartInfoWidth DIPs wide, away from its line by chartInfoGap, and a
// chart that fills the page keeps chartMinHeight DIPs of its own.
const (
	chartMinBars   = 20
	chartTickMax   = 7
	chartTickCount = 5
	chartSubHeight = 96
	chartMinHeight = 200
	chartInfoWidth = 210
	chartInfoGap   = 12
	// chartAxisWidth is the room the right axis keeps on the candles and
	// on the sub chart alike: the two plots share it, so that a bar stands
	// in the same column in both. The volume's labels are wider than the
	// price's, and an axis as wide as its labels alone would make the sub
	// chart's plot narrower than the candles over it.
	chartAxisWidth = 84
	// chartPlotGap is the room between the candles and the sub chart: the
	// price's lowest label hangs below its plot and the volume's highest
	// above its own, so the gap holds the half of each that overlaps and
	// leaves a few DIPs between them.
	chartPlotGap = 24
)

// chartAxisLabel is what a tick of the chart says: its label on one line,
// and on the right axis in the width the two plots share, ending beside
// the plot.
func chartAxisLabel(side chart.Side, t chart.Tick) {
	label := ui.Text(t.Label).Style(style.NoWrap(true))
	if side == chart.Right {
		label.Style(style.Of(style.Width(chartAxisWidth), style.TextAlign(style.End)))
	}
}

// The colors of the chart: 涨红跌绿 for the bars, a color each for the
// moving averages, and the lines of the crosshair.
var (
	ma5Color       = style.Hex("#60a5fa")
	ma10Color      = style.Hex("#a78bfa")
	ma20Color      = style.Hex("#facc15")
	crosshairColor = style.Hex("#94a3b8")
	newestColor    = style.Hex("#38bdf8")
	// subLineColor are the lines of the sub chart: the volume's moving
	// averages, DIF and DEA, and K, D and J.
	subLineColor = [3]style.Color{
		style.Hex("#60a5fa"), style.Hex("#f472b6"), style.Hex("#facc15"),
	}
)

// chartZoom is what a chart shows: span bars, of which the newest
// offset are the last ones drawn (0 meaning the newest bars end at the
// right edge). The K-line page and its window keep one per code and
// period, so that the window opens where the page left it.
type chartZoom struct {
	span   *ui.Signal[int]
	offset *ui.Signal[int]
}

// newChartZoom makes the window of bars a chart starts with.
func newChartZoom() *chartZoom {
	return &chartZoom{span: ui.NewSignal(defaultSpan), offset: ui.NewSignal(0)}
}

// resetChartZoom shows the newest defaultSpan bars again, as a
// double-click and 「回到最新」 ask for.
func resetChartZoom(z *chartZoom) {
	z.span.Set(defaultSpan)
	z.offset.Set(0)
}

// chartCrosshair follows the pointer over the candles and the sub chart:
// the bar both panes mark, and where the pointer is in each of them,
// each pane drawing its own horizontal line.
type chartCrosshair struct {
	index  *ui.Signal[int]
	priceY *ui.Signal[float32]
	subY   *ui.Signal[float32]
}

// newChartCrosshair makes a crosshair with no bar on it.
func newChartCrosshair() *chartCrosshair {
	return &chartCrosshair{
		index:  ui.NewSignal(-1),
		priceY: ui.NewSignal(float32(-1)),
		subY:   ui.NewSignal(float32(-1)),
	}
}

// clampSpan is how many bars a window of span bars shows of total: a
// span of 0 means all of them, and a window narrower than chartMinBars
// is widened to it, as one no candle can be read in.
func clampSpan(total, span int) int {
	switch {
	case span <= 0:
		return total
	case total <= 0:
		return 0
	case span < chartMinBars:
		return min(total, chartMinBars)
	default:
		return min(span, total)
	}
}

// zoomRange is the bars a window shows: the newest clampSpan bars of
// total, moved offset bars back from the newest. It is always inside
// the data, so a window over bars that are not there shows nothing
// rather than something that is not drawn.
func zoomRange(total, span, offset int) (start, end int) {
	if total <= 0 {
		return 0, 0
	}
	n := clampSpan(total, span)
	offset = max(0, min(offset, total-n))
	start = total - n - offset
	return start, start + n
}

// zoomAt is the window after zooming f times wider (narrower below 1),
// keeping the bar under anchor — a fraction of the window's width, from
// its left edge — where it was, as a wheel zoomed at the pointer does.
// The new window is one clampSpan allows, and it returns the span and
// offset zoomRange reads.
func zoomAt(total, span, offset int, f float64, anchor float32) (int, int) {
	if total <= 0 || f <= 0 {
		return span, offset
	}
	n := clampSpan(total, span)
	want := max(int(math.Round(float64(n)*f)), chartMinBars)
	want = min(want, total)
	anchor = max(0, min(anchor, 1))
	start, _ := zoomRange(total, span, offset)
	keep := float64(start) + float64(anchor)*float64(n)
	next := int(math.Round(keep - float64(anchor)*float64(want)))
	next = max(0, min(next, total-want))
	return want, total - want - next
}

// crosshairIndex is the bar under x, or -1 where the pointer is outside
// the window of bars drawn. A bar is drawn in the stretch of the width
// from (i-start)/n to (i-start+1)/n of it, which is where this puts the
// pointer.
func crosshairIndex(x, width float32, total, span, offset int) int {
	if width <= 0 {
		return -1
	}
	f := float64(x) / float64(width)
	if f < 0 || f >= 1 {
		return -1
	}
	start, end := zoomRange(total, span, offset)
	n := end - start
	if n <= 0 {
		return -1
	}
	i := start + int(f*float64(n))
	if i < start || i >= end {
		return -1
	}
	return i
}

// klineX is where the bar i is drawn, in a plot of n bars from start
// across r: the middle of its band, which is where the crosshair's line
// goes on it.
func klineX(r ui.Rect, start, n, i int) float32 {
	if n <= 0 {
		return r.X
	}
	return r.X + (float32(i-start)+0.5)/float32(n)*r.W
}

// chartTimeTicks are the labels along the bottom of the bars shown: at
// most chartTickMax of them, none at the edges, as many as there are
// bars to put between them. Each labels the middle of the stretch it
// covers, which is where the chart draws that bar.
func chartTimeTicks(points []KlinePoint, period string) []chart.Tick {
	n := len(points)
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
			At:    (float32(i) + 0.5) / float32(n),
			Value: float64(i),
			Label: chartTickLabel(points[i], period),
		})
	}
	return ticks
}

// chartTickLabel is what a time tick says: the clock of the minute
// periods, whose bars each have one of their own, and the date of the
// day and aggregate ones.
func chartTickLabel(p KlinePoint, period string) string {
	if strings.HasSuffix(period, "m") {
		if len(p.Time) >= 16 {
			return p.Time[11:16]
		}
		return p.Time
	}
	if len(p.Time) >= 10 {
		return p.Time[5:10]
	}
	return p.Time
}

// klinePlot draws the chart of a stock: the candles with their moving
// averages, and the sub chart under them when volume says so. span is
// how many of the newest bars are shown, 0 for all of them. The series
// is read in a For, so that the chart is drawn again when the bars
// change, while the chart itself reads them with Peek.
func klinePlot(bars *ui.Async[KlineSeries], span *ui.Signal[int], height int, volume bool) {
	z := newChartZoom()
	if span != nil {
		z.span = span
	}
	klineSeriesChart(bars, func() *chartZoom { return z }, height, volume)
}

// klineSeriesChart draws what an async of bars holds, anew when it
// changes: the For reads it, and the chart reads it with Peek, so that a
// read that failed leaves the bars it had drawn.
func klineSeriesChart(bars *ui.Async[KlineSeries], zoom func() *chartZoom, height int, volume bool) {
	ui.For(func() []KlineSeries {
		return []KlineSeries{bars.Get()}
	}, chartSeriesKey, func(KlineSeries) {
		klineChart(func() KlineSeries { return bars.Peek() }, zoom, height, volume)
	})
}

// chartSeriesKey is when a chart is drawn anew: another period or code,
// or bars to draw. Which of them the window shows is not in it, so that
// zooming moves what is drawn rather than making it again.
func chartSeriesKey(s KlineSeries) string {
	return s.Period + "|" + s.Code + "|" + s.DataDate + "|" + s.Freshness + "|" +
		strconv.Itoa(len(s.Points))
}

// klineChart draws the bars of a stock: the candles and their moving
// averages over a right price axis, the time along the bottom, the sub
// chart under them when volume says so, and the crosshair the two share.
// read gives the series as it is now — the page reads the async with
// Peek, so that a read that failed leaves the bars drawn — and zoom
// gives which of its bars to show. A height over 0 pins the chart; 0
// makes the chart as tall as the page leaves it, with the sub chart
// still under it.
func klineChart(read func() KlineSeries, zoom func() *chartZoom, height int, volume bool) {
	cross := newChartCrosshair()
	col := ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.Overflow(style.ClipX),
		// The axis labels are centered on their ticks, so the lowest price
		// hangs below the candles and the highest volume above the bars:
		// the two plots keep chartPlotGap between them, room enough for a
		// label of each, so that neither covers the other.
		style.Gap(chartPlotGap),
	))
	if height <= 0 {
		col.Style(style.Of(style.Grow(1), style.MinHeight(0)))
	}
	col.Children(func() {
		klinePriceChart(read, zoom, cross, height, volume)
		if !volume {
			return
		}
		klineSubChart(read, zoom, cross)
	})
}

// klinePriceChart is the chart of the candles: the bars themselves, the
// moving averages over them, the price along the right, and the time
// along the bottom — under the sub chart when there is one.
func klinePriceChart(read func() KlineSeries, zoom func() *chartZoom, cross *chartCrosshair, height int, sub bool) {
	var scale []float64
	var line [][2]float32
	plot := chart.Plot(chart.Axes{
		Label: chartAxisLabel,
		Ticks: func(side chart.Side) []chart.Tick {
			s := read()
			start, end := zoomRange(len(s.Points), zoom().span.Get(), zoom().offset.Get())
			if end <= start {
				return nil
			}
			switch side {
			case chart.Right:
				y := klineScale(s, &scale, start, end)
				return chartTagTicks(y.Ticks(chartTickCount), y, s.Points[len(s.Points)-1].Close)
			case chart.Bottom:
				if sub {
					return nil // the time axis goes under the sub chart
				}
				return chartTimeTicks(s.Points[start:end], s.Period)
			}
			return nil
		},
	}, func(area ui.Element) {
		if height > 0 {
			area.Style(style.Height(height))
		}
		area.Label("K线图").Focusable()
		// The crosshair is drawn rather than laid out: repaint when what
		// moves it moves.
		ui.Effect(func() {
			cross.index.Get()
			cross.priceY.Get()
			zoom().span.Get()
			zoom().offset.Get()
			area.Repaint()
		})
		area.Draw(func(p *ui.Painter, r ui.Rect) {
			drawCandles(p, r, read(), zoom(), &scale, &line)
		})
		area.DrawOver(func(p *ui.Painter, r ui.Rect) {
			drawCrosshair(p, r, read(), zoom(), cross, false)
		})
		klinePointer(area, read, zoom, cross, false)
		ui.Show(func() bool { return cross.index.Get() >= 0 }, func() {
			klineInfoBlock(area, read, zoom, cross)
		})
	})
	if height > 0 {
		plot.Style(style.MinWidth(chartMinWidth))
		return
	}
	// The page gives the chart what it leaves: the plot fills that, with
	// room enough for the bars and the crosshair's block, so that the sub
	// chart under it stays in view.
	plot.Style(style.Of(
		style.MinWidth(chartMinWidth),
		style.Grow(1),
		style.MinHeight(chartMinHeight),
	))
}

// klineSubChart is what the chart shows under the candles: the volume,
// the MACD or the KDJ, with a scale of its own on the right and the
// time along the bottom.
func klineSubChart(read func() KlineSeries, zoom func() *chartZoom, cross *chartCrosshair) {
	var scale []float64
	var line [][2]float32
	chart.Plot(chart.Axes{
		Label: chartAxisLabel,
		Ticks: func(side chart.Side) []chart.Tick {
			if side != chart.Right && side != chart.Bottom {
				return nil
			}
			s := read()
			start, end := zoomRange(len(s.Points), zoom().span.Get(), zoom().offset.Get())
			if end <= start {
				return nil
			}
			if side == chart.Bottom {
				return chartTimeTicks(s.Points[start:end], s.Period)
			}
			ticks := subScale(s, chartSubKind(), &scale, start, end).Ticks(chartTickCount)
			if chartSubKind() == chartSubVolume {
				ticks = chartVolumeTicks(ticks)
			}
			return ticks
		},
	}, func(area ui.Element) {
		area.Style(style.Height(chartSubHeight)).Label("副图").Focusable()
		ui.Effect(func() {
			cross.index.Get()
			cross.subY.Get()
			zoom().span.Get()
			zoom().offset.Get()
			chartSubKind()
			area.Repaint()
		})
		area.Draw(func(p *ui.Painter, r ui.Rect) {
			drawSubChart(p, r, read(), zoom(), chartSubKindNow(), &scale, &line)
		})
		area.DrawOver(func(p *ui.Painter, r ui.Rect) {
			drawCrosshair(p, r, read(), zoom(), cross, true)
		})
		klinePointer(area, read, zoom, cross, true)
	}).Style(style.MinWidth(chartMinWidth))
}

// klinePointer is what the pointer does over one pane of the chart: it
// puts the crosshair on the bar under it, drags the window through the
// bars, zooms with the wheel and a pinch where it is, and takes the
// crosshair away when it leaves or a key asks.
func klinePointer(area ui.Element, read func() KlineSeries, zoom func() *chartZoom, cross *chartCrosshair, sub bool) {
	// The horizontal line of this pane follows the pointer here.
	line := cross.priceY
	if sub {
		line = cross.subY
	}
	pressed := false
	var lastX float32

	// Move puts the crosshair where the pointer hovers; the moves of a
	// press come through OnPointer below instead.
	area.OnPointerMove(func(x, y float32) {
		crossAt(area, read, zoom, cross, x, y, line)
	})
	area.OnPointer(func(ev ui.PointerEvent) {
		width := area.Bounds().W
		switch ev.Kind {
		case ui.PointerPress:
			if ev.Button != 0 {
				return
			}
			lastX = ev.X
			if ev.Clicks >= 2 {
				resetChartZoom(zoom())
				return
			}
			pressed = true
			crossAt(area, read, zoom, cross, ev.X, ev.Y, line)
		case ui.PointerMove:
			if pressed && ev.Button == 0 {
				panChart(read, zoom, ev.X-lastX, width)
				lastX = ev.X
			}
			crossAt(area, read, zoom, cross, ev.X, ev.Y, line)
		case ui.PointerRelease, ui.PointerCancel:
			pressed = false
		}
	})
	area.OnScroll(func(ev ui.ScrollEvent) bool {
		width := area.Bounds().W
		if width <= 0 {
			return true
		}
		panChart(read, zoom, ev.DX, width)
		if ev.DY != 0 {
			// A notch of the wheel is 40 DIPs: down zooms out.
			f := math.Pow(1.1, float64(ev.DY)/40)
			anchor := float32(0.5)
			if width > 0 {
				anchor = ev.X / width
			}
			zoomChart(read, zoom, f, anchor)
			crossAt(area, read, zoom, cross, ev.X, ev.Y, line)
		}
		return true
	})
	area.OnPinch(func(ev ui.Pinch) {
		width := area.Bounds().W
		if ev.Scale <= 0 {
			return
		}
		anchor := float32(0.5)
		if width > 0 {
			anchor = ev.X / width
		}
		zoomChart(read, zoom, 1/float64(ev.Scale), anchor)
		crossAt(area, read, zoom, cross, ev.X, ev.Y, line)
	})
	area.OnKey(func(ev ui.KeyEvent) bool {
		s := read()
		start, end := zoomRange(len(s.Points), zoom().span.Peek(), zoom().offset.Peek())
		switch ev.Key {
		case ui.KeyLeft, ui.KeyRight:
			if end <= start {
				return true
			}
			step := 1
			if ev.Key == ui.KeyLeft {
				step = -1
			}
			index := cross.index.Peek()
			if index < 0 {
				index = end - 1 // start at the newest bar
			}
			cross.index.Set(max(start, min(index+step, end-1)))
			return true
		case ui.KeyEscape:
			if cross.index.Peek() >= 0 {
				cross.index.Set(-1)
			}
			return true
		}
		return false
	})
	area.OnHover(func(in bool) {
		if !in && cross.index.Peek() >= 0 {
			cross.index.Set(-1)
		}
	})
}

// crossAt puts the crosshair on the bar under x and where the pointer
// is in the pane of area, or takes it away where there is no bar.
func crossAt(area ui.Element, read func() KlineSeries, zoom func() *chartZoom, cross *chartCrosshair, x, y float32, line *ui.Signal[float32]) {
	b := area.Bounds()
	index := crosshairIndex(x, b.W, len(read().Points), zoom().span.Peek(), zoom().offset.Peek())
	if index != cross.index.Peek() {
		cross.index.Set(index)
	}
	if b.H > 0 {
		if at := max(0, min(y/b.H, 1)); at != line.Peek() {
			line.Set(at)
		}
	}
}

// panChart moves the window through the bars by the bars under dx
// pixels: the pointer dragging the chart to the right shows older bars.
// A window showing all the bars has none to move to.
func panChart(read func() KlineSeries, zoom func() *chartZoom, dx, width float32) {
	if dx == 0 || width <= 0 {
		return
	}
	z := zoom()
	total := len(read().Points)
	n := clampSpan(total, z.span.Peek())
	if n <= 0 {
		return
	}
	bars := int(math.Round(float64(dx) * float64(n) / float64(width)))
	if bars == 0 {
		return
	}
	offset := max(0, min(z.offset.Peek()+bars, total-n))
	if offset != z.offset.Peek() {
		z.offset.Set(offset)
	}
}

// zoomChart shows f times more bars (fewer below 1), keeping the bar
// under anchor — a fraction of the window's width — where it was.
func zoomChart(read func() KlineSeries, zoom func() *chartZoom, f float64, anchor float32) {
	if f <= 0 || f == 1 {
		return
	}
	z := zoom()
	span, offset := zoomAt(len(read().Points), z.span.Peek(), z.offset.Peek(), f, anchor)
	if span != z.span.Peek() {
		z.span.Set(span)
	}
	if offset != z.offset.Peek() {
		z.offset.Set(offset)
	}
}

// klineInfoBlock is what the crosshair says of the bar it is on: its
// time and prices, how far it moved, its volume and the indicators over
// it, floating over the chart beside the pointer's line.
func klineInfoBlock(area ui.Element, read func() KlineSeries, zoom func() *chartZoom, cross *chartCrosshair) {
	ui.Column().Style(style.Of(
		style.Position(style.Absolute),
		style.Width(chartInfoWidth),
		style.ZIndex(4),
		style.Background(shell.Surface),
		style.BorderColor(shell.Border),
		style.BorderWidth(1),
		style.Radius(6),
		style.Padding(6, 8),
		style.Gap(0),
		style.Left(func() float32 { return infoLeft(area, read, zoom, cross) }),
		style.Top(8),
	)).Children(func() {
		ui.For(func() []string { return chartInfoLines(read(), cross) },
			func(line string) string { return line },
			func(line string) {
				ui.Text(line).Style(style.Of(
					style.FontSize(shell.FontMuted),
					style.TextColor(shell.Text),
					style.Font(monoFont),
					style.NoWrap(true),
				))
			})
	})
}

// infoLeft is where the block of the crosshair starts, beside its line
// and inside the chart however near the right edge the line is.
func infoLeft(area ui.Element, read func() KlineSeries, zoom func() *chartZoom, cross *chartCrosshair) float32 {
	index := cross.index.Get()
	if index < 0 {
		return 8
	}
	width := area.Bounds().W
	var x float32
	s := read()
	start, end := zoomRange(len(s.Points), zoom().span.Get(), zoom().offset.Get())
	if n := end - start; n > 0 && index >= start && index < end {
		x = (float32(index-start) + 0.5) / float32(n) * width
	}
	return max(8, min(x+chartInfoGap, width-chartInfoWidth-8))
}

// chartInfoLines is what the crosshair says of the bar it is on: its
// time and prices, how far it moved, its volume, and the indicators
// over it. A dash is a value that is not there.
func chartInfoLines(s KlineSeries, cross *chartCrosshair) []string {
	index := cross.index.Get()
	if index < 0 || index >= len(s.Points) {
		return nil
	}
	p := s.Points[index]
	change := "—"
	if index > 0 && s.Points[index-1].Close != 0 {
		move := (p.Close - s.Points[index-1].Close) / s.Points[index-1].Close * 100
		// The move carries its sign and a percent: strconv has no verb for
		// a signed number, so the line is written by sprintf as the
		// summary row writes it.
		change = fmt.Sprintf("%+.2f%%", move)
	}
	lines := []string{
		"时间 " + p.Time,
		"开 " + chartPrice(p.Open) + "   高 " + chartPrice(p.High),
		"低 " + chartPrice(p.Low) + "   收 " + chartPrice(p.Close),
		"涨跌幅 " + change,
		"成交量 " + formatVolume(p.Volume),
		"MA5 " + chartValue(s.MA5, index),
		"MA10 " + chartValue(s.MA10, index),
		"MA20 " + chartValue(s.MA20, index),
		"MACD " + chartValue(s.MACD, index),
	}
	if index < len(s.DIF) {
		lines = append(lines, "DIF "+chartValue(s.DIF, index)+"   DEA "+chartValue(s.DEA, index))
	}
	return lines
}

// chartPrice is a number of the chart: two decimals, as the axis and
// the crosshair both say prices.
func chartPrice(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}

// chartValue is an indicator at a bar: a dash where the series does not
// reach that far, and where it has nothing to say yet, as the
// indicators are zero until they have enough bars behind them.
func chartValue(values []float64, i int) string {
	if i >= len(values) || values[i] == 0 {
		return "—"
	}
	return chartPrice(values[i])
}

// barUp says whether bar i of points is a rising bar (涨红跌绿): a close
// over the open, and a bar that closed level with its open — a doji, as
// the 一字涨跌停 bars are — follows the close of the bar before it, so a
// bar stuck at the limit down is green and one at the limit up is red.
func barUp(points []KlinePoint, i int) bool {
	p := points[i]
	if p.Close != p.Open {
		return p.Close > p.Open
	}
	return i == 0 || p.Close >= points[i-1].Close
}

// drawCandles draws the bars the window shows: the candles in the
// colors of the market (涨红跌绿), the grid under them, their moving
// averages over them, and a frame around the newest bar.
func drawCandles(p *ui.Painter, r ui.Rect, s KlineSeries, z *chartZoom, scale *[]float64, line *[][2]float32) {
	start, end := zoomRange(len(s.Points), z.span.Peek(), z.offset.Peek())
	n := end - start
	if n <= 0 {
		return
	}
	y := klineScale(s, scale, start, end)
	for _, tick := range y.Ticks(chartTickCount) {
		py := chart.Y(r, tick.At)
		p.Line(r.X, py, r.X+r.W, py, 1, shell.Border)
	}
	for _, tick := range chartTimeTicks(s.Points[start:end], s.Period) {
		px := chart.X(r, tick.At)
		p.Line(px, r.Y, px, r.Y+r.H, 1, shell.Border)
	}
	band := r.W / float32(n)
	bodyW := max(band*0.6, 1)
	for i := start; i < end; i++ {
		pt := s.Points[i]
		cx := klineX(r, start, n, i)
		color := shell.PriceDown
		if barUp(s.Points, i) {
			color = shell.PriceUp
		}
		p.Line(cx, chart.Y(r, y.At(pt.High)), cx, chart.Y(r, y.At(pt.Low)), 1, color)
		top := chart.Y(r, y.At(max(pt.Open, pt.Close)))
		bottom := chart.Y(r, y.At(min(pt.Open, pt.Close)))
		p.Fill(ui.Rect{X: cx - bodyW/2, Y: top, W: bodyW, H: max(bottom-top, 1)}, color, 1)
	}
	// The newest bar, framed: the chart is about it.
	if end == len(s.Points) {
		i := end - 1
		cx := klineX(r, start, n, i)
		top := chart.Y(r, y.At(s.Points[i].High))
		bottom := chart.Y(r, y.At(s.Points[i].Low))
		const pad = 2
		p.Border(ui.Rect{
			X: cx - bodyW/2 - pad, Y: top - pad,
			W: bodyW + pad*2, H: max(bottom-top, 0) + pad*2,
		}, newestColor, 1, 2)
	}
	drawValueLine(p, r, s.MA5, y, start, end, ma5Color, line)
	drawValueLine(p, r, s.MA10, y, start, end, ma10Color, line)
	drawValueLine(p, r, s.MA20, y, start, end, ma20Color, line)
	drawLastClose(p, r, s, y)
}

// drawLastClose draws where the price ended up: the close of the newest
// bar dashed across the chart, with its price in a tag at the right end
// of it, in the color it moved in (涨红跌绿). The tag stands in the room
// the right axis keeps beside the plot, as the price labels do, so that
// it hides none of the bars the chart shows. It is drawn only where the
// price is in the range the chart shows, as a line off the chart would
// be, and its tag inside it.
func drawLastClose(p *ui.Painter, r ui.Rect, s KlineSeries, y chart.Linear) {
	if len(s.Points) == 0 {
		return
	}
	last := s.Points[len(s.Points)-1]
	color := shell.PriceDown
	if len(s.Points) < 2 || last.Close >= s.Points[len(s.Points)-2].Close {
		color = shell.PriceUp
	}
	py := chart.Y(r, y.At(last.Close))
	if py < r.Y || py > r.Y+r.H {
		return
	}
	const dash, gap = 6, 4
	for x := r.X; x < r.X+r.W; x += dash + gap {
		p.Line(x, py, min(x+dash, r.X+r.W), py, 1, color)
	}
	label := chartPrice(last.Close)
	l := p.ShapeText(label, style.Of(style.FontSize(shell.FontMuted), style.Font(monoFont)), 0)
	w := min(l.Width+8, chartAxisWidth)
	h := l.Height + 4
	x := r.X + r.W + chartAxisWidth - w
	topy := max(r.Y, min(py-h/2, r.Y+r.H-h))
	p.Fill(ui.Rect{X: x, Y: topy, W: w, H: h}, color, 2)
	p.Text(l, x+4, topy+2, shell.Text)
}

// chartTagTicks leaves out the price label the tag of the last close
// covers: the tag stands in the label's place, showing the price the
// chart ended at in the color it moved in, so that the two do not print
// one over the other.
func chartTagTicks(ticks []chart.Tick, y chart.Linear, close float64) []chart.Tick {
	at := y.At(close)
	if len(ticks) < 2 || at < 0 || at > 1 {
		// No tag beside the plot: every label stays.
		return ticks
	}
	nearest := 0
	for i, t := range ticks {
		if math.Abs(float64(t.At-at)) < math.Abs(float64(ticks[nearest].At-at)) {
			nearest = i
		}
	}
	out := make([]chart.Tick, 0, len(ticks)-1)
	out = append(out, ticks[:nearest]...)
	return append(out, ticks[nearest+1:]...)
}

// drawValueLine draws one series of values over the chart: the bars
// where it has nothing yet — still zero — break the line, so that it
// begins where the indicator does.
func drawValueLine(p *ui.Painter, r ui.Rect, values []float64, y chart.Linear, start, end int, c style.Color, line *[][2]float32) {
	n := end - start
	if n <= 0 {
		return
	}
	*line = (*line)[:0]
	for i := start; i < end; i++ {
		v := math.NaN()
		if i < len(values) && values[i] != 0 {
			v = values[i]
		}
		*line = append(*line, [2]float32{klineX(r, start, n, i), chart.Y(r, y.At(v))})
	}
	p.StrokePolyline(*line, 1, c)
}

// drawSubChart draws what the chart shows under the candles: the volume
// of the bars with the moving averages of it, the MACD as bars over its
// zero line with DIF and DEA, or K, D and J.
func drawSubChart(p *ui.Painter, r ui.Rect, s KlineSeries, z *chartZoom, kind string, scale *[]float64, line *[][2]float32) {
	start, end := zoomRange(len(s.Points), z.span.Peek(), z.offset.Peek())
	n := end - start
	if n <= 0 {
		return
	}
	y := subScale(s, kind, scale, start, end)
	for _, tick := range y.Ticks(chartTickCount) {
		py := chart.Y(r, tick.At)
		p.Line(r.X, py, r.X+r.W, py, 1, shell.Border)
	}
	for _, tick := range chartTimeTicks(s.Points[start:end], s.Period) {
		px := chart.X(r, tick.At)
		p.Line(px, r.Y, px, r.Y+r.H, 1, shell.Border)
	}
	band := r.W / float32(n)
	bodyW := max(band*0.6, 1)
	switch kind {
	case chartSubMACD:
		for i := start; i < end && i < len(s.MACD); i++ {
			if v := s.MACD[i]; v != 0 {
				cx := klineX(r, start, n, i)
				color := shell.PriceUp
				if v < 0 {
					color = shell.PriceDown
				}
				top := chart.Y(r, y.At(max(v, 0)))
				bottom := chart.Y(r, y.At(min(v, 0)))
				p.Fill(ui.Rect{X: cx - bodyW/2, Y: top, W: bodyW, H: max(bottom-top, 1)}, color, 1)
			}
		}
		drawValueLine(p, r, s.DIF, y, start, end, subLineColor[0], line)
		drawValueLine(p, r, s.DEA, y, start, end, subLineColor[1], line)
	case chartSubKDJ:
		drawValueLine(p, r, s.K, y, start, end, subLineColor[0], line)
		drawValueLine(p, r, s.D, y, start, end, subLineColor[1], line)
		drawValueLine(p, r, s.J, y, start, end, subLineColor[2], line)
	default:
		base := chart.Y(r, y.At(0))
		for i := start; i < end && i < len(s.Points); i++ {
			pt := s.Points[i]
			if pt.Volume <= 0 {
				continue
			}
			cx := klineX(r, start, n, i)
			top := chart.Y(r, y.At(pt.Volume))
			color := shell.PriceDown
			if barUp(s.Points, i) {
				color = shell.PriceUp
			}
			p.Fill(ui.Rect{X: cx - bodyW/2, Y: top, W: bodyW, H: max(base-top, 1)}, color, 1)
		}
		drawValueLine(p, r, s.VolMA5, y, start, end, subLineColor[0], line)
		drawValueLine(p, r, s.VolMA10, y, start, end, subLineColor[1], line)
	}
}

// drawCrosshair draws the lines of the crosshair over one pane: the
// vertical one on the bar both panes show it on, and the horizontal one
// where the pointer is in this pane.
func drawCrosshair(p *ui.Painter, r ui.Rect, s KlineSeries, z *chartZoom, cross *chartCrosshair, sub bool) {
	index := cross.index.Peek()
	start, end := zoomRange(len(s.Points), z.span.Peek(), z.offset.Peek())
	n := end - start
	if index < start || n <= 0 {
		return
	}
	x := klineX(r, start, n, index)
	p.Line(x, r.Y, x, r.Y+r.H, 1, crosshairColor)
	y := cross.priceY.Peek()
	if sub {
		y = cross.subY.Peek()
	}
	if y < 0 || y > 1 {
		return
	}
	py := r.Y + y*r.H
	p.Line(r.X, py, r.X+r.W, py, 1, crosshairColor)
}

// klineScale is the price scale of the bars the chart shows: the range
// of the candles from start to end and of the moving averages over
// them, so that the ticks of the right axis and the painter agree on
// it. It measures into buf, which both ask for every frame, rather than
// making one a frame.
func klineScale(s KlineSeries, buf *[]float64, start, end int) chart.Linear {
	v := (*buf)[:0]
	for i := start; i < end && i < len(s.Points); i++ {
		v = append(v, s.Points[i].Low, s.Points[i].High)
	}
	for _, ma := range [3][]float64{s.MA5, s.MA10, s.MA20} {
		for i := start; i < end && i < len(ma); i++ {
			if ma[i] > 0 {
				v = append(v, ma[i])
			}
		}
	}
	*buf = v
	return linearOf(v)
}

// chartVolumeTicks names the ticks of the volume axis in 万手: in hands a
// busy day writes seven digits on each label, which is wide on the axis
// and hard to read beside the chart; in 万手 the same tick takes a few
// characters.
func chartVolumeTicks(ticks []chart.Tick) []chart.Tick {
	named := make([]chart.Tick, 0, len(ticks))
	for _, tick := range ticks {
		tick.Label = chartVolumeLabel(tick.Value)
		named = append(named, tick)
	}
	return named
}

// chartVolumeLabel writes a number of hands in 万手, in 亿手 for a day
// that trades that much, and in hands below a 万手: 2000000 hands are
// 200万手.
func chartVolumeLabel(hands float64) string {
	switch {
	case hands >= 1e8:
		return strconv.FormatFloat(hands/1e8, 'f', 1, 64) + "亿手"
	case hands >= 1e4:
		return strconv.FormatFloat(hands/1e4, 'f', 0, 64) + "万手"
	}
	return strconv.FormatFloat(hands, 'f', 0, 64)
}

// subScale is the scale of the sub chart under the candles: the volume,
// the MACD or the KDJ, the same range the ticks of its right axis show.
// The volume and the MACD keep zero in range, as the bars of the first
// and the line of the second run through it.
func subScale(s KlineSeries, kind string, buf *[]float64, start, end int) chart.Linear {
	v := (*buf)[:0]
	switch kind {
	case chartSubMACD:
		v = append(v, 0)
		for i := start; i < end; i++ {
			for _, values := range [3][]float64{s.DIF, s.DEA, s.MACD} {
				if i < len(values) {
					v = append(v, values[i])
				}
			}
		}
	case chartSubKDJ:
		for i := start; i < end; i++ {
			for _, values := range [3][]float64{s.K, s.D, s.J} {
				if i < len(values) {
					v = append(v, values[i])
				}
			}
		}
	default:
		v = append(v, 0)
		for i := start; i < end && i < len(s.Points); i++ {
			v = append(v, s.Points[i].Volume)
		}
		for _, values := range [2][]float64{s.VolMA5, s.VolMA10} {
			for i := start; i < end && i < len(values); i++ {
				v = append(v, values[i])
			}
		}
	}
	*buf = v
	return linearOf(v)
}

// linearOf is a scale over the values measured: from their extent,
// round to ticks worth reading, and with a range of its own when every
// value is the same.
func linearOf(values []float64) chart.Linear {
	lo, hi := chart.Extent(values...)
	if lo == hi {
		lo, hi = lo-1, hi+1
	}
	return chart.NewLinear(lo, hi).Nice(5)
}
