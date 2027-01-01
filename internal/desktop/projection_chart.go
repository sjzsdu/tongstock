package desktop

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// The colours of the projection chart: the line that was fitted is warm,
// the range the other windows of the family give is quiet, and the line of
// a price that does not move is grey.
var (
	projectionLineColor    = style.Hex("#f97316")
	projectionRangeColor   = style.Hex("#64748b")
	projectionFlatColor    = style.Hex("#94a3b8")
	projectionDividerColor = style.Hex("#475569")
)

// projectionFutureRatio is the room the future takes of the plot: the
// bars are drawn in the rest of it.
const projectionFutureRatio = 0.3

// projectionChart draws the bars of a stock with the future on their
// right: the line fitted to the closes of the window, carried on into the
// room the future takes, and the range the other windows of the family
// give there. The K-line view is left as it is — this chart has its own
// layout, its own scale and no crosshair, so that the original one keeps
// every pixel it had.
func projectionChart(read func() KlineSeries, windowChoice, horizonChoice *ui.Signal[int],
	showMAExtrap, showIntersections, showFuture5 *ui.Signal[bool], height int) {
	window := func() int { return projectionWindowOf(windowChoice) }
	horizon := func() int { return projectionHorizonOf(horizonChoice) }
	var scale []float64
	var line [][2]float32
	chart.Plot(chart.Axes{
		Label: chartAxisLabel,
		Ticks: func(side chart.Side) []chart.Tick {
			s := read()
			start, end := zoomRange(len(s.Points), defaultSpan, 0)
			if end <= start {
				return nil
			}
			switch side {
			case chart.Right:
				y := projectionScale(s, &scale, start, end, window(), horizon(), showMAExtrap.Get())
				return y.Ticks(chartTickCount)
			case chart.Bottom:
				return projectionTimeTicks(s.Points[start:end], s.Period, horizon())
			}
			return nil
		},
	}, func(area ui.Element) {
		area.Style(style.Height(height)).Label("趋势外推图")
		// The chart is painted rather than laid out: it is made again
		// when the window or the horizon moves.
		ui.Effect(func() {
			windowChoice.Get()
			horizonChoice.Get()
			showMAExtrap.Get()
			showIntersections.Get()
			showFuture5.Get()
			area.Repaint()
		})
		area.Draw(func(p *ui.Painter, r ui.Rect) {
			drawProjection(p, r, read(), &scale, &line, window(), horizon(),
				showMAExtrap.Get(), showIntersections.Get(), showFuture5.Get())
		})
	}).Style(style.MinWidth(chartMinWidth))
}

// projectionScale is the price scale of the projection chart: the range of
// the bars it shows and of the projections over them, so that every line
// drawn stays inside the plot.
func projectionScale(s KlineSeries, buf *[]float64, start, end, window, horizon int, showMAExtrap bool) chart.Linear {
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
	if fit, ok := fitProjection(s.Points, window); ok {
		for step := 0; step <= horizon; step++ {
			v = append(v, fit.projectAt(step))
		}
	}
	// The carried MA lines belong to the scale too, so that they stay
	// inside the plot when they are drawn.
	if showMAExtrap {
		for _, values := range [3][]float64{s.MA5, s.MA10, s.MA20} {
			last, slope, ok := maTailSlope(values, maSlopeWindow)
			if !ok {
				continue
			}
			for step := 1; step <= horizon; step++ {
				v = append(v, maExtrapAt(last, slope, step))
			}
		}
	}
	// The range the family of windows gives belongs to the scale too:
	// a range that runs off the plot says nothing.
	lows, highs := projectionEnvelope(s.Points, projectionFamily(window, len(s.Points)), horizon)
	v = append(v, lows...)
	v = append(v, highs...)
	*buf = v
	return linearOf(v)
}

// projectionTimeTicks are the labels along the bottom of the projection
// chart: the dates of the bars, in the room the bars take, and the steps
// of the future, in the room it takes.
func projectionTimeTicks(points []KlinePoint, period string, horizon int) []chart.Tick {
	n := len(points)
	if n == 0 {
		return nil
	}
	k := min(chartTickMax, n)
	ticks := make([]chart.Tick, 0, k+2)
	for j := 0; j < k; j++ {
		i := (2*j + 1) * n / (2 * k)
		if i >= n {
			i = n - 1
		}
		ticks = append(ticks, chart.Tick{
			At:    (float32(i) + 0.5) / float32(n) * (1 - projectionFutureRatio),
			Value: float64(i),
			Label: chartTickLabel(points[i], period),
		})
	}
	if horizon > 0 {
		ticks = append(ticks, chart.Tick{
			At:    1 - projectionFutureRatio + projectionFutureRatio/float32(horizon)/2,
			Label: "T+1",
		})
		ticks = append(ticks, chart.Tick{
			At:    1 - projectionFutureRatio/2,
			Label: fmt.Sprintf("T+%d", horizon),
		})
	}
	return ticks
}

// drawProjection draws the bars of the window, the line fitted to them and
// what lies beyond the last bar of them.
func drawProjection(p *ui.Painter, r ui.Rect, s KlineSeries, buf *[]float64, line *[][2]float32, window, horizon int,
	showMAExtrap, showIntersections, showFuture5 bool) {
	start, end := zoomRange(len(s.Points), defaultSpan, 0)
	if end <= start {
		return
	}
	n := end - start
	y := projectionScale(s, buf, start, end, window, horizon, showMAExtrap)
	for _, tick := range y.Ticks(chartTickCount) {
		py := chart.Y(r, tick.At)
		p.Line(r.X, py, r.X+r.W, py, 1, shell.Border)
	}
	for _, tick := range projectionTimeTicks(s.Points[start:end], s.Period, horizon) {
		px := chart.X(r, tick.At)
		p.Line(px, r.Y, px, r.Y+r.H, 1, shell.Border)
	}
	band := projectionHistory(r) / float32(n)
	bodyW := max(band*0.6, 1)
	for i := start; i < end; i++ {
		pt := s.Points[i]
		cx := projectionBarX(r, start, n, i)
		color := shell.PriceDown
		if barUp(s.Points, i) {
			color = shell.PriceUp
		}
		p.Line(cx, chart.Y(r, y.At(pt.High)), cx, chart.Y(r, y.At(pt.Low)), 1, color)
		top := chart.Y(r, y.At(max(pt.Open, pt.Close)))
		bottom := chart.Y(r, y.At(min(pt.Open, pt.Close)))
		p.Fill(ui.Rect{X: cx - bodyW/2, Y: top, W: bodyW, H: max(bottom-top, 1)}, color, 1)
	}
	drawProjectionValues(p, r, s.MA5, y, start, end, ma5Color, line)
	drawProjectionValues(p, r, s.MA10, y, start, end, ma10Color, line)
	drawProjectionValues(p, r, s.MA20, y, start, end, ma20Color, line)
	// The edge of the future, and what is written on its side.
	edgeX := r.X + projectionHistory(r)
	p.Line(edgeX, r.Y, edgeX, r.Y+r.H, 1, projectionDividerColor)
	note := p.ShapeText("未来：无真实数据", style.Of(style.FontSize(shell.FontMuted)), 0)
	p.Text(note, edgeX+6, r.Y+4, shell.TextMuted)
	drawProjectionFuture(p, r, s, y, start, end, n, window, horizon, showMAExtrap, showIntersections, showFuture5)
}

// drawProjectionValues draws one series of values over the bars: the bars
// where it has nothing yet — still zero — break the line, so that it
// begins where the indicator does.
func drawProjectionValues(p *ui.Painter, r ui.Rect, values []float64, y chart.Linear, start, end int, c style.Color, line *[][2]float32) {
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
		*line = append(*line, [2]float32{projectionBarX(r, start, n, i), chart.Y(r, y.At(v))})
	}
	p.StrokePolyline(*line, 1, c)
}

// drawProjectionFuture draws what lies beyond the last bar: the line
// fitted to the window carried on into it, the range the other windows of
// the family give there, and the line of a price that does not move.
func drawProjectionFuture(p *ui.Painter, r ui.Rect, s KlineSeries, y chart.Linear, start, end, n, window, horizon int,
	showMAExtrap, showIntersections, showFuture5 bool) {
	fit, ok := fitProjection(s.Points, window)
	if !ok {
		return
	}
	lastX := projectionBarX(r, start, n, end-1)
	fitted := make([][2]float32, 0, window)
	for i := end - window; i < end; i++ {
		fitted = append(fitted, [2]float32{
			projectionBarX(r, start, n, i),
			chart.Y(r, y.At(fit.fittedAt(i-(end-window)))),
		})
	}
	p.StrokePolyline(fitted, 2, projectionLineColor)
	prev := [2]float32{lastX, chart.Y(r, y.At(fit.projectAt(0)))}
	for step := 1; step <= horizon; step++ {
		next := [2]float32{
			projectionFutureX(r, horizon, step),
			chart.Y(r, y.At(fit.projectAt(step))),
		}
		projectionDash(p, prev, next, projectionLineColor)
		prev = next
	}
	lows, highs := projectionEnvelope(s.Points, projectionFamily(window, len(s.Points)), horizon)
	if len(lows) > 0 {
		drawProjectionEdge(p, r, y, lastX, lows, horizon, projectionRangeColor)
		drawProjectionEdge(p, r, y, lastX, highs, horizon, projectionRangeColor)
	}
	if last := s.Points[len(s.Points)-1].Close; last > 0 {
		py := chart.Y(r, y.At(last))
		flat := [2]float32{lastX, py}
		for step := 1; step <= horizon; step++ {
			next := [2]float32{projectionFutureX(r, horizon, step), py}
			projectionDash(p, flat, next, projectionFlatColor)
			flat = next
		}
	}

	// Carried MA lines: each MA series taken at its current slope and
	// drawn into the future as a dashed line of its own colour.
	type carriedMA struct {
		name   string
		color  style.Color
		last   float64
		slope  float64
		ok     bool
	}
	carried := []carriedMA{
		{"MA5", ma5Color, 0, 0, false},
		{"MA10", ma10Color, 0, 0, false},
		{"MA20", ma20Color, 0, 0, false},
	}
	maSeries := [3][]float64{s.MA5, s.MA10, s.MA20}
	for i := range carried {
		l, sl, ok := maTailSlope(maSeries[i], maSlopeWindow)
		carried[i].last = l
		carried[i].slope = sl
		carried[i].ok = ok
	}
	if showMAExtrap {
		for _, c := range carried {
			if !c.ok {
				continue
			}
			prev := [2]float32{lastX, chart.Y(r, y.At(c.last))}
			for step := 1; step <= horizon; step++ {
				next := [2]float32{
					projectionFutureX(r, horizon, step),
					chart.Y(r, y.At(maExtrapAt(c.last, c.slope, step))),
				}
				projectionDash(p, prev, next, c.color)
				prev = next
			}
		}
	}

	// Intersection markers: where two carried MA lines meet in the future.
	// The label stays conditional, because the meeting only happens if the
	// slopes hold.
	if showMAExtrap && showIntersections {
		type inter struct {
			step   float64
			value  float64
			label  string
			golden bool
		}
		var inters []inter
		pairs := [][2]int{{0, 1}, {0, 2}, {1, 2}}
		pairNames := [][2]string{{"MA5", "MA10"}, {"MA5", "MA20"}, {"MA10", "MA20"}}
		for pi, pair := range pairs {
			a, b := carried[pair[0]], carried[pair[1]]
			if !a.ok || !b.ok {
				continue
			}
			s, ok := maPairCrossStep(a.last, a.slope, b.last, b.slope)
			if !ok {
				continue
			}
			if s < 1 || s > float64(horizon) {
				continue
			}
			golden := a.slope > b.slope
			arrow := "↑"
			kind := "金叉"
			if !golden {
				arrow = "↓"
				kind = "死叉"
			}
			label := fmt.Sprintf("若斜率延续：%s%s%s 约 T+%d %s", pairNames[pi][0], arrow, pairNames[pi][1], int(math.Ceil(s)), kind)
			inters = append(inters, inter{step: s, value: a.last + a.slope*s, label: label, golden: golden})
		}
		for _, in := range inters {
			px := projectionFutureXFloat(r, horizon, in.step)
			py := chart.Y(r, y.At(in.value))
			p.Fill(ui.Rect{X: px - 3, Y: py - 3, W: 6, H: 6}, projectionLineColor, 3)
			lbl := p.ShapeText(in.label, style.Of(style.FontSize(shell.FontMuted)), 0)
			p.Text(lbl, px+4, py-12, shell.TextMuted)
		}
	}

	// Future five-day prices: small marks along the carried trend line.
	if showFuture5 {
		if fit, ok := fitProjection(s.Points, window); ok {
			for step := 1; step <= 5 && step <= horizon; step++ {
				px := projectionFutureX(r, horizon, step)
				py := chart.Y(r, y.At(fit.projectAt(step)))
				p.Fill(ui.Rect{X: px - 2, Y: py - 2, W: 4, H: 4}, projectionLineColor, 2)
			}
		}
	}
}

// drawProjectionEdge draws one edge of the range the family of windows
// gives: from the last bar into the future.
func drawProjectionEdge(p *ui.Painter, r ui.Rect, y chart.Linear, lastX float32, values []float64, horizon int, c style.Color) {
	if len(values) == 0 {
		return
	}
	prev := [2]float32{lastX, chart.Y(r, y.At(values[0]))}
	for step := 1; step <= horizon && step < len(values); step++ {
		next := [2]float32{
			projectionFutureX(r, horizon, step),
			chart.Y(r, y.At(values[step])),
		}
		projectionDash(p, prev, next, c)
		prev = next
	}
}

// projectionDash draws a line in dashes, as the last close is drawn in the
// K-line view.
func projectionDash(p *ui.Painter, a, b [2]float32, c style.Color) {
	const dash, gap = 6, 4
	dx, dy := b[0]-a[0], b[1]-a[1]
	length := float32(math.Hypot(float64(dx), float64(dy)))
	if length <= 0 {
		return
	}
	for d := float32(0); d < length; d += dash + gap {
		e := min(d+dash, length)
		p.Line(a[0]+dx*d/length, a[1]+dy*d/length, a[0]+dx*e/length, a[1]+dy*e/length, 1, c)
	}
}

// projectionHistory is the width the bars take of the plot, and where the
// future begins.
func projectionHistory(r ui.Rect) float32 {
	return r.W * (1 - projectionFutureRatio)
}

// projectionBarX is where the bar i is drawn: the middle of its band in
// the room the bars take.
func projectionBarX(r ui.Rect, start, n, i int) float32 {
	if n <= 0 {
		return r.X
	}
	return r.X + (float32(i-start)+0.5)/float32(n)*projectionHistory(r)
}

// projectionFutureX is where the step of the future is drawn: the step
// after the last bar at the edge of the bars, the last step at the right
// edge of the plot.
func projectionFutureXFloat(r ui.Rect, steps int, step float64) float32 {
	hist := projectionHistory(r)
	if steps <= 0 {
		return r.X + hist
	}
	return r.X + hist + float32(step)/float32(steps)*projectionFutureRatio*r.W
}

func projectionFutureX(r ui.Rect, steps, step int) float32 {
	hist := projectionHistory(r)
	if steps <= 0 {
		return r.X + hist
	}
	return r.X + hist + float32(step)/float32(steps)*projectionFutureRatio*r.W
}
