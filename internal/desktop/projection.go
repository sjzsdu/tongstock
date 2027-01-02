package desktop

import (
	"fmt"
	"math"
	"slices"
)

// The projection of the trend of a stock: the least squares line through
// the closes of a window of bars, carried on into the room the future
// takes beside them. It is an extrapolation — a function of the past
// alone — and the tab that draws it says so where the reader sees it.

// The bounds of what a projection is fitted over and how far it reaches.
const (
	projectionMinWindow = 5
	projectionMaxWindow = 60
	// projectionMaxHorizon is how far a projection reaches, in trading
	// days.
	projectionMaxHorizon = 40
)

// projectionFit is a least squares line through the closes of a window of
// bars: the price it says at a step beyond the last bar of the window,
// and how well it fits the bars it went through.
type projectionFit struct {
	Slope     float64
	Intercept float64
	R2        float64
	Window    int
}

// fitProjection fits the closes of the last window bars of points. It says
// false when there are not enough bars to fit a line through.
func fitProjection(points []KlinePoint, window int) (projectionFit, bool) {
	if window < 2 || len(points) < window {
		return projectionFit{}, false
	}
	lo := len(points) - window
	var sy, sxy, syy float64
	for j := 0; j < window; j++ {
		v := points[lo+j].Close
		sy += v
		sxy += float64(j) * v
		syy += v * v
	}
	n := float64(window)
	sx := n * (n - 1) / 2
	sxx := n * (n - 1) * (2*n - 1) / 6
	den := n*sxx - sx*sx
	if den == 0 {
		return projectionFit{}, false
	}
	slope := (n*sxy - sx*sy) / den
	intercept := (sy - slope*sx) / n
	fit := projectionFit{Slope: slope, Intercept: intercept, Window: window}
	sst := syy - sy*sy/n
	sse := syy - intercept*sy - slope*sxy
	if sst > 0 {
		fit.R2 = 1 - sse/sst
	}
	return fit, true
}

// projectAt is the price the fit says steps trading days beyond the last
// bar of its window: zero is the bar itself.
func (f projectionFit) projectAt(steps int) float64 {
	return f.Intercept + f.Slope*float64(f.Window-1+steps)
}

// fittedAt is the price the fit says at the bar index of its window,
// counted from the first of them.
func (f projectionFit) fittedAt(index int) float64 {
	return f.Intercept + f.Slope*float64(index)
}

// projectionFamily are the windows the range of a projection is drawn
// over: the window itself and the ones around it, so that the reader sees
// how much of the answer the window alone decides.
func projectionFamily(window, available int) []int {
	out := make([]int, 0, 3)
	for _, w := range []int{
		max(projectionMinWindow, window/2),
		window,
		min(projectionMaxWindow, window*2),
	} {
		if w < projectionMinWindow || w > projectionMaxWindow || w > available {
			continue
		}
		if !slices.Contains(out, w) {
			out = append(out, w)
		}
	}
	return out
}

// projectionEnvelope is the range the family of windows gives at each step
// beyond the last bar: the low and the high of their projections. It is
// the honest width of the answer: the same history, other windows.
func projectionEnvelope(points []KlinePoint, family []int, steps int) (lows, highs []float64) {
	fits := make([]projectionFit, 0, len(family))
	for _, w := range family {
		if f, ok := fitProjection(points, w); ok {
			fits = append(fits, f)
		}
	}
	if len(fits) == 0 || steps < 0 {
		return nil, nil
	}
	lows = make([]float64, steps+1)
	highs = make([]float64, steps+1)
	for s := 0; s <= steps; s++ {
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, f := range fits {
			v := f.projectAt(s)
			lo = min(lo, v)
			hi = max(hi, v)
		}
		lows[s], highs[s] = lo, hi
	}
	return lows, highs
}

// lastCloseOf is the close of the last bar of a series, zero when it
// has no bars.
func lastCloseOf(points []KlinePoint) float64 {
	if len(points) == 0 {
		return 0
	}
	return points[len(points)-1].Close
}

// projectionChangePct is the change of a projected price against the
// close of the last bar, in percent: the move the table of the next five
// days shows beside the price. It says false when there is no close to
// compare it to, so that no change is invented out of a missing price.
func projectionChangePct(price, lastClose float64) (float64, bool) {
	if lastClose <= 0 {
		return 0, false
	}
	return 100 * (price - lastClose) / lastClose, true
}

// projectionFutureDays is how many days the table of the future holds.
const projectionFutureDays = 5

// projectionFutureRow is one row of the table of the next days: the day,
// the price the fitted line says for it, and the change that price is
// against the last close. The change is a number as well as a text, so
// that the colour of the row can be read from it.
type projectionFutureRow struct {
	key    string
	day    string
	price  string
	change string
	pct    float64
}

// projectionFutureRows are the rows of the table of the next days: the
// price the fitted line says for each of them, and the change that price
// is against the close of the last bar. It holds nothing when there are
// not enough bars to fit the line through.
func projectionFutureRows(points []KlinePoint, window int) []projectionFutureRow {
	fit, ok := fitProjection(points, window)
	if !ok {
		return nil
	}
	base := lastCloseOf(points)
	out := make([]projectionFutureRow, 0, projectionFutureDays)
	for step := 1; step <= projectionFutureDays; step++ {
		price := fit.projectAt(step)
		row := projectionFutureRow{
			key:    fmt.Sprintf("t%d", step),
			day:    fmt.Sprintf("T+%d", step),
			price:  fmt.Sprintf("%.2f", price),
			change: "—",
		}
		if pct, ok := projectionChangePct(price, base); ok {
			row.change = fmt.Sprintf("%+.2f%%", pct)
			row.pct = pct
		}
		out = append(out, row)
	}
	return out
}

// projectionReadings are the numbers the tab shows: where the line says
// the price will be, the range the family of windows gives there, and how
// well the line fits the window it went through.
type projectionReadings struct {
	End  float64
	Low  float64
	High float64
	R2   float64
	Ok   bool
}

// maSlopeWindow is how many of the last bars of an MA series are used to
// read its current slope. A short window keeps the slope close to the
// latest move instead of smoothing it over the whole history.
const maSlopeWindow = 5

// maTailSlope reads the last value and the slope (per bar) of an MA
// series, over its last non-zero bars. It says false when there are not
// enough values to read a slope from.
func maTailSlope(values []float64, window int) (last, slope float64, ok bool) {
	type pt struct {
		x int
		y float64
	}
	var pts []pt
	for i := 0; i < len(values); i++ {
		if values[i] != 0 {
			pts = append(pts, pt{i, values[i]})
		}
	}
	if len(pts) < 2 {
		return 0, 0, false
	}
	if len(pts) > window {
		pts = pts[len(pts)-window:]
	}
	n := float64(len(pts))
	var sx, sy, sxx, sxy float64
	for _, p := range pts {
		sx += float64(p.x)
		sy += p.y
		sxx += float64(p.x) * float64(p.x)
		sxy += float64(p.x) * p.y
	}
	den := n*sxx - sx*sx
	last = pts[len(pts)-1].y
	if den == 0 {
		return last, 0, true
	}
	slope = (n*sxy - sx*sy) / den
	return last, slope, true
}

// maExtrapAt is the value an MA series would have step bars beyond its
// last bar, if its current slope held.
func maExtrapAt(last, slope float64, step int) float64 {
	return last + slope*float64(step)
}

// maPairCrossStep is the future step at which two carried MA lines meet,
// if they meet at all. It says false when the lines are parallel or the
// meeting point is not a single step.
func maPairCrossStep(lastA, slopeA, lastB, slopeB float64) (float64, bool) {
	den := slopeA - slopeB
	if math.Abs(den) < 1e-12 {
		return 0, false
	}
	return (lastB - lastA) / den, true
}

// projectionReadingsOf reads the numbers of the projection of a series.
func projectionReadingsOf(s KlineSeries, window, horizon int) projectionReadings {
	out := projectionReadings{}
	fit, ok := fitProjection(s.Points, window)
	if !ok {
		return out
	}
	out.End = fit.projectAt(horizon)
	out.R2 = fit.R2
	out.Ok = true
	lows, highs := projectionEnvelope(s.Points, projectionFamily(window, len(s.Points)), horizon)
	if len(lows) > horizon {
		out.Low = lows[horizon]
		out.High = highs[horizon]
	}
	return out
}
