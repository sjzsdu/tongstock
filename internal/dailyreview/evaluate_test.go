package dailyreview

import (
	"math"
	"testing"
)

func approx(t *testing.T, name string, got *float64, want float64) {
	t.Helper()
	if got == nil {
		t.Fatalf("%s is nil, want %.4f", name, want)
	}
	if math.Abs(*got-want) > 0.001 {
		t.Fatalf("%s = %.4f, want %.4f", name, *got, want)
	}
}

func TestEvaluateComputesForwardReturnsAndDrawdown(t *testing.T) {
	stocks := []Stock{
		{Date: "2026-12-15", Code: "000001", AddedPrice: 10},
		{Date: "2026-12-15", Code: "600519", AddedPrice: 100},
	}
	bars := map[string][]Bar{
		"000001": {
			{Date: "2026-12-15", Open: 10, High: 10, Low: 10, Close: 10}, // record day, not forward
			{Date: "2026-12-16", Open: 10, High: 12, Low: 9.5, Close: 11},
			{Date: "2026-12-17", Open: 11, High: 11, Low: 10, Close: 10.5},
			{Date: "2026-12-18", Open: 10.5, High: 12.5, Low: 10.5, Close: 12},
		},
	}
	eval := Evaluate(stocks, bars, nil, []int{1, 3, 5, 10, 20})

	if len(eval.Rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(eval.Rows))
	}
	first := eval.Rows[0]
	if first.ForwardDays != 3 {
		t.Fatalf("forward days = %d, want 3", first.ForwardDays)
	}
	approx(t, "d1", first.Returns[1], 10)
	approx(t, "d3", first.Returns[3], 20)
	if first.Returns[5] != nil || first.Returns[20] != nil {
		t.Fatalf("horizons without enough bars must stay nil: %+v", first.Returns)
	}
	approx(t, "latest", first.LatestReturn, 20)
	approx(t, "latest price", first.LatestPrice, 12)
	approx(t, "max gain", first.MaxGain, 25)
	approx(t, "max drawdown", first.MaxDrawdown, -5)

	second := eval.Rows[1]
	if second.LatestReturn != nil || second.MaxGain != nil || second.ForwardDays != 0 {
		t.Fatalf("a stock without forward bars must have no figures: %+v", second)
	}

	sum := eval.Summary
	if sum.Count != 2 || sum.WithData != 1 || sum.Up != 1 || sum.Down != 0 {
		t.Fatalf("summary = %+v", sum)
	}
	approx(t, "avg latest", sum.AvgLatest, 20)
	approx(t, "avg max gain", sum.AvgMaxGain, 25)
	approx(t, "avg max drawdown", sum.AvgMaxDrawdown, -5)
	if len(sum.Horizons) != 5 {
		t.Fatalf("horizon stats = %d, want 5", len(sum.Horizons))
	}
	approx(t, "h1 win rate", sum.Horizons[0].WinRate, 100)
	approx(t, "h1 avg", sum.Horizons[0].AvgReturn, 10)
	if sum.Horizons[2].Samples != 0 || sum.Horizons[2].AvgReturn != nil {
		t.Fatalf("d5 has no sample: %+v", sum.Horizons[2])
	}
	if sum.Quality == nil {
		t.Fatal("quality is nil, want a score when a stock has forward data")
	}
	// win rate 100% (40) + avg return 25% clamped to +10% (30) + drawdown -5% (22.5) = 92.5
	approx(t, "quality score", &sum.Quality.Score, 92.5)
	if sum.Quality.Grade != GradeExcellent {
		t.Fatalf("quality grade = %q, want %q", sum.Quality.Grade, GradeExcellent)
	}
}

func TestEvaluateHasNoQualityWithoutForwardData(t *testing.T) {
	stocks := []Stock{{Date: "2026-12-15", Code: "000001", AddedPrice: 10}}
	eval := Evaluate(stocks, map[string][]Bar{}, nil, []int{1})
	if eval.Summary.Quality != nil {
		t.Fatalf("quality = %+v, want nil without forward data", eval.Summary.Quality)
	}
}

// A record added on the newest trading day has no forward bar yet; the record
// day's own bar still gives the latest price and return, and the extremes are
// zero because the record day's intraday high/low do not count as post-entry
// movement.
func TestEvaluateShowsTheRecordDayBarWithoutForwardBars(t *testing.T) {
	stocks := []Stock{{Date: "2026-12-23", Code: "000155", AddedPrice: 8.61}}
	bars := map[string][]Bar{
		"000155": {{Date: "2026-12-23", Open: 8.6, High: 8.8, Low: 8.5, Close: 8.61}},
	}
	eval := Evaluate(stocks, bars, nil, []int{1, 3})
	row := eval.Rows[0]
	if row.ForwardDays != 0 {
		t.Fatalf("forward days = %d, want 0", row.ForwardDays)
	}
	approx(t, "latest price", row.LatestPrice, 8.61)
	approx(t, "latest return", row.LatestReturn, 0)
	approx(t, "max gain", row.MaxGain, 0)
	approx(t, "max drawdown", row.MaxDrawdown, 0)
	if row.Returns[1] != nil || row.Returns[3] != nil {
		t.Fatalf("horizons without forward bars must stay nil: %+v", row.Returns)
	}
	sum := eval.Summary
	if sum.WithData != 1 || sum.Flat != 1 || sum.Up != 0 {
		t.Fatalf("summary = %+v", sum)
	}
	approx(t, "avg latest", sum.AvgLatest, 0)
	if sum.Quality != nil {
		t.Fatalf("quality = %+v, want nil on the record day", sum.Quality)
	}
}

func TestParseHorizonsReadsAndValidates(t *testing.T) {
	hs, err := ParseHorizons("5，1 3,1,20日")
	if err != nil {
		t.Fatal(err)
	}
	want := []int{1, 3, 5, 20}
	if len(hs) != len(want) {
		t.Fatalf("horizons = %v, want %v", hs, want)
	}
	for i := range want {
		if hs[i] != want[i] {
			t.Fatalf("horizons = %v, want %v", hs, want)
		}
	}
	for _, bad := range []string{"", "0", "a,b", "1,300", "1,2,3,4,5,6,7,8,9"} {
		if _, err := ParseHorizons(bad); err == nil {
			t.Errorf("ParseHorizons(%q) must fail", bad)
		}
	}
}

func TestNormalizeDate(t *testing.T) {
	for raw, want := range map[string]string{
		"2026-12-23": "2026-12-23",
		"20261223":   "2026-12-23",
	} {
		got, err := NormalizeDate(raw)
		if err != nil || got != want {
			t.Errorf("NormalizeDate(%q) = %q, %v; want %q", raw, got, err, want)
		}
	}
	if _, err := NormalizeDate("2026/12/23"); err == nil {
		t.Error("NormalizeDate must reject an unknown format")
	}
}
