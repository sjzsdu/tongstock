package desktop

import (
	"math"
	"testing"
)

// risingBars are the bars of a stock that walks up in a straight line:
// what the projection says of such a history is known, so the check of
// it can be checked against it.
func risingBars(n int) []KlinePoint {
	points := make([]KlinePoint, 0, n)
	for i := 0; i < n; i++ {
		close := 100 + float64(i)
		points = append(points, KlinePoint{
			Time: "2026-01-01", Open: close, High: close, Low: close, Close: close, Volume: 1000,
		})
	}
	return points
}

// flatBars are the bars of a stock that does not move at all: every
// price it had is the same, so no projection has a direction to call.
func flatBars(n int) []KlinePoint {
	points := make([]KlinePoint, 0, n)
	for i := 0; i < n; i++ {
		points = append(points, KlinePoint{
			Time: "2026-01-01", Open: 100, High: 100, Low: 100, Close: 100, Volume: 1000,
		})
	}
	return points
}

// TestProjectionAccuracyOfAKnownLine is the check of the check: a
// history that walks in a straight line is projected exactly, so the
// direction is always right, the error is nil, and a price that did not
// move would have been further off than the line.
func TestProjectionAccuracyOfAKnownLine(t *testing.T) {
	a := projectionAccuracyOf(risingBars(120), 20, 20)
	if !a.Ok {
		t.Fatal("the check of a history long enough must say something")
	}
	if want := 120 - 20 - 20 + 1; a.Samples != want {
		t.Errorf("samples = %d, want %d", a.Samples, want)
	}
	if a.DirectionSamples != a.Samples {
		t.Errorf("directions = %d, want %d", a.DirectionSamples, a.Samples)
	}
	if math.Abs(a.DirectionHit-1) > 1e-9 {
		t.Errorf("direction hit = %v, want 1", a.DirectionHit)
	}
	if a.Error > 1e-9 {
		t.Errorf("error = %v, want 0", a.Error)
	}
	if a.Baseline <= 0 {
		t.Errorf("baseline = %v, want the price that did not move to be off", a.Baseline)
	}
	if math.Abs(a.BandHit-1) > 1e-9 {
		t.Errorf("band hit = %v, want 1", a.BandHit)
	}
}

// TestProjectionAccuracyOfAWanderingHistory is the ordinary case: the
// numbers are shares and errors of the real prices, none of them out of
// its own range.
func TestProjectionAccuracyOfAWanderingHistory(t *testing.T) {
	a := projectionAccuracyOf(wavyBars().Points, 20, 20)
	if !a.Ok {
		t.Fatal("the check of a history long enough must say something")
	}
	if a.Samples <= 0 {
		t.Fatalf("samples = %d, want some", a.Samples)
	}
	if a.DirectionHit < 0 || a.DirectionHit > 1 {
		t.Errorf("direction hit = %v, want a share", a.DirectionHit)
	}
	if a.Error <= 0 {
		t.Errorf("error = %v, want a distance", a.Error)
	}
	if a.BandHit < 0 || a.BandHit > 1 {
		t.Errorf("band hit = %v, want a share", a.BandHit)
	}
}

// TestProjectionAccuracyLeavesOutAPriceThatDidNotMove is the honesty of
// the direction: a price that ended where it started has no direction to
// call, so it is left out of the count, not counted as a miss.
func TestProjectionAccuracyLeavesOutAPriceThatDidNotMove(t *testing.T) {
	a := projectionAccuracyOf(flatBars(120), 20, 20)
	if !a.Ok {
		t.Fatal("the check of a history long enough must say something")
	}
	if a.DirectionSamples != 0 {
		t.Errorf("directions = %d, want none", a.DirectionSamples)
	}
	if a.DirectionHit != 0 {
		t.Errorf("direction hit = %v, want none", a.DirectionHit)
	}
	if a.Error > 1e-9 {
		t.Errorf("error = %v, want 0", a.Error)
	}
}

// TestProjectionAccuracySaysNoWhenTheHistoryIsTooShort is the honesty of
// the check: too short a history for the window and the horizon to fit
// together, and it says so instead of making numbers up.
func TestProjectionAccuracySaysNoWhenTheHistoryIsTooShort(t *testing.T) {
	a := projectionAccuracyOf(risingBars(30), 20, 20)
	if a.Ok {
		t.Error("the check of too short a history must not say anything")
	}
	if a.Samples != 0 {
		t.Errorf("samples = %d, want none", a.Samples)
	}
}

// TestProjectionAccuracyCacheKeepsItsAnswer is the work of the page: the
// check is not walked again while the series and the choices are the
// same.
func TestProjectionAccuracyCacheKeepsItsAnswer(t *testing.T) {
	var c projectionAccuracyCache
	points := risingBars(120)
	first := c.of(points, 20, 20)
	if !first.Ok {
		t.Fatal("the check of a history long enough must say something")
	}
	second := c.of(points, 20, 20)
	if second.Samples != first.Samples || second.DirectionHit != first.DirectionHit {
		t.Errorf("the cached answer differs: %+v and %+v", first, second)
	}
	other := c.of(points, 20, 10)
	if other.Samples == first.Samples {
		t.Error("the cache kept the answer of another choice of the tab")
	}
}
