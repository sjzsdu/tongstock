package desktop

import (
	"fmt"
	"math"
)

// projectionAccuracy is what a walk-forward check of a projection says:
// how often the direction it called was the direction that came, how far
// its end price was from the price that came, how often the price landed
// inside the range the family of windows gave, and how far a price that
// did not move at all would have been from it.
type projectionAccuracy struct {
	// Samples is how many times the projection could be checked.
	Samples int
	// DirectionSamples is how many of them had a direction to call: a
	// price that ended where it started has none.
	DirectionSamples int
	// DirectionHit is the share of those the direction was right.
	DirectionHit float64
	// Error is the mean relative error of the end price.
	Error float64
	// Baseline is the mean relative error of a price that did not move.
	Baseline float64
	// BandHit is the share of the times the price landed inside the
	// range the family of windows gave.
	BandHit float64
	// Ok says the check had enough of the history to say something.
	Ok bool
}

// projectionAccuracyOf walks the history of a stock forward and checks
// the projection at every point of it: the window is fitted to the bars
// before a bar, the line is carried on the horizon beyond it, and what
// the price really did is compared with what the line said.
//
// The direction is measured from the close of the bar the fit ends at,
// which is the price the reader sees at that moment, and a price that
// ended where it started has no direction to call: it is left out of
// the direction count, not counted as a miss.
func projectionAccuracyOf(points []KlinePoint, window, horizon int) projectionAccuracy {
	out := projectionAccuracy{}
	if window < 2 || horizon < 1 || len(points) < window+horizon {
		return out
	}
	var errSum, baseSum float64
	var hits, directions, bands int
	for o := window - 1; o+horizon < len(points); o++ {
		history := points[:o+1]
		fit, ok := fitProjection(history, window)
		if !ok {
			continue
		}
		predicted := fit.projectAt(horizon)
		actual := points[o+horizon].Close
		base := points[o].Close
		if actual <= 0 {
			continue
		}
		out.Samples++
		errSum += math.Abs(predicted-actual) / actual
		baseSum += math.Abs(base-actual) / actual
		if actual != base {
			directions++
			if (predicted-base)*(actual-base) > 0 {
				hits++
			}
		}
		lows, highs := projectionEnvelope(history, projectionFamily(window, len(history)), horizon)
		if len(lows) > horizon && actual >= lows[horizon] && actual <= highs[horizon] {
			bands++
		}
	}
	if out.Samples == 0 {
		return out
	}
	out.Ok = true
	out.DirectionSamples = directions
	if directions > 0 {
		out.DirectionHit = float64(hits) / float64(directions)
	}
	out.Error = errSum / float64(out.Samples)
	out.Baseline = baseSum / float64(out.Samples)
	out.BandHit = float64(bands) / float64(out.Samples)
	return out
}

// projectionAccuracyCache keeps the answer of the walk-forward check, so
// that a page which repaints does not walk the whole history again.
type projectionAccuracyCache struct {
	key   string
	value projectionAccuracy
}

// of is the accuracy of a projection of a series: the walk-forward check
// of it, run again only when the series or the choices of the tab change.
func (c *projectionAccuracyCache) of(points []KlinePoint, window, horizon int) projectionAccuracy {
	key := fmt.Sprintf("%d|%d|%d|%s", len(points), window, horizon, projectionLastTime(points))
	if c.key == key {
		return c.value
	}
	c.key = key
	c.value = projectionAccuracyOf(points, window, horizon)
	return c.value
}

// projectionLastTime is the date of the newest bar of a series: what
// tells one series from another of the same length.
func projectionLastTime(points []KlinePoint) string {
	if len(points) == 0 {
		return ""
	}
	return points[len(points)-1].Time
}
