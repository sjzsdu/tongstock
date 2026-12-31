package desktop

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// sineBars are bars whose closes follow one cosine of a known period, so
// that the component the decomposition finds is known, and so is the place
// in its cycle at the last bar.
func sineBars(n, period int) KlineSeries {
	points := make([]KlinePoint, 0, n)
	for i := 0; i < n; i++ {
		close := 100 + 5*math.Cos(2*math.Pi*float64(i)/float64(period))
		points = append(points, KlinePoint{
			Time: "2026-01-01", Open: close, High: close, Low: close, Close: close, Volume: 1000,
		})
	}
	return KlineSeries{
		Code: "600519", Period: "day", DataDate: "2026-12-18", Freshness: "fresh",
		Points: points,
	}
}

// TestTheDecompositionFindsTheStageOfAKnownCycle is the figure the reader
// acts on: the last bar of a cosine of 40 bars sits just before its peak,
// so the stage is 峰顶 with about one trading day to the peak and half a
// cycle to the trough.
func TestTheDecompositionFindsTheStageOfAKnownCycle(t *testing.T) {
	view := computeFourier(sineBars(240, 40).Points, 3)
	if !view.Ok || len(view.Top) == 0 {
		t.Fatalf("no decomposition: ok=%v top=%d", view.Ok, len(view.Top))
	}
	main := view.Top[0]
	if math.Abs(main.Period-40) > 0.5 {
		t.Fatalf("the dominant period is %.1f, want 40", main.Period)
	}
	if main.Share < 0.9 {
		t.Errorf("the single cycle carries %.0f%% of the energy, want most of it", 100*main.Share)
	}
	if main.Stage.Label != "峰顶" {
		t.Errorf("the stage is %q at 97.5%% of the cycle, want 峰顶", main.Stage.Label)
	}
	if math.Abs(main.Stage.DaysToPeak-1) > 0.6 {
		t.Errorf("days to the peak = %.2f, want about 1", main.Stage.DaysToPeak)
	}
	if math.Abs(main.Stage.DaysToTrough-21) > 0.6 {
		t.Errorf("days to the trough = %.2f, want about 21", main.Stage.DaysToTrough)
	}
	if main.Stage.Progress < 0.45 || main.Stage.Progress > 0.5 {
		t.Errorf("progress = %.3f, want just before the peak", main.Stage.Progress)
	}
}

// TestEveryKeptComponentCarriesItsStage is what the table writes: no row is
// left without a stage, and every figure of the stage stays inside one
// cycle.
func TestEveryKeptComponentCarriesItsStage(t *testing.T) {
	view := computeFourier(wavyBars().Points, 5)
	if !view.Ok {
		t.Fatal("the decomposition did not run")
	}
	for i, c := range view.Top {
		if c.Stage.Label == "" || c.Stage.Word == "" {
			t.Errorf("component %d has no stage: %+v", i+1, c.Stage)
		}
		if c.Stage.Progress < 0 || c.Stage.Progress >= 1 {
			t.Errorf("component %d progress = %.3f, want [0,1)", i+1, c.Stage.Progress)
		}
		if c.Stage.DaysToPeak < 0 || c.Stage.DaysToPeak > c.Period+0.5 {
			t.Errorf("component %d days to peak = %.2f, beyond its period %.2f", i+1, c.Stage.DaysToPeak, c.Period)
		}
		if c.Stage.DaysToTrough < 0 || c.Stage.DaysToTrough > c.Period+0.5 {
			t.Errorf("component %d days to trough = %.2f, beyond its period %.2f", i+1, c.Stage.DaysToTrough, c.Period)
		}
	}
	if view.TrendEnd <= 0 {
		t.Errorf("the trend at the last bar = %.2f, want a price", view.TrendEnd)
	}
}

// The tab says where the price stands in its cycle, not only how strong
// the components are: the stage, the days to the next turning points and
// the side of the trend are on the page.
func TestTheFourierTabShowsTheStageOfTheCycle(t *testing.T) {
	stock := &fourierStock{countingStockExtra: newCountingStockExtra(false)}
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1440, 1600)
	settle(tt)
	if err := tt.Click("周期分析"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	for _, want := range []string{
		"当前周期阶段", "距下一高点", "距下一低点", "周期分量 vs 趋势",
		"谷底", "上行", "峰顶", "下行",
		"主导周期分量", "强度", "当前阶段", "距高点(日)", "距低点(日)",
		"未来 5 个交易日（周期外推）", "T+1", "较现价",
	} {
		if !tt.HasText(want) {
			t.Errorf("the tab does not show %q; texts %q", want, tt.Texts())
		}
	}
	if err := tt.Hover("阶段说明"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	settle(tt)
	if !tt.HasText("当前阶段怎么读") {
		t.Errorf("the stage card has no explanation on hover; texts %q", tt.Texts())
	}
	if err := tt.Hover("分解说明"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	settle(tt)
	if !tt.HasText("傅里叶分解怎么做") {
		t.Errorf("the tab has no explanation of the method on hover; texts %q", tt.Texts())
	}
}

// TestTheWindowCutsTheDecompositionToTheLastYear is the window control:
// the tab reads the last year by default, and the whole history on
// request, so that a reader can compare a short window with a long one.
func TestTheWindowCutsTheDecompositionToTheLastYear(t *testing.T) {
	stock := &longFourierStock{countingStockExtra: newCountingStockExtra(false)}
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1440, 1100)
	settle(tt)
	if err := tt.Click("周期分析"); err != nil {
		t.Fatal(err)
	}
	settleUntil(tt, func() bool { return tt.HasText("242 根 K 线") })

	if !tt.HasText("242 根 K 线") {
		t.Errorf("the default window is not the last year; texts %q", tt.Texts())
	}
	if !tt.HasText("周期 40 日") {
		t.Errorf("the component curves have no period in the legend; texts %q", tt.Texts())
	}
	if err := tt.Click("全部"); err != nil {
		t.Fatal(err)
	}
	settleUntil(tt, func() bool { return tt.HasText("700 根 K 线") })
	if !tt.HasText("700 根 K 线") {
		t.Errorf("the whole history is not read after choosing 全部; texts %q", tt.Texts())
	}
	if !tt.HasText("全部 · 700 根K线") {
		t.Errorf("the chart does not name its window; texts %q", tt.Texts())
	}
}

// TestARecurringCycleIsMarkedConsistent is the reassurance the column
// gives: the same 40-day cycle in one year and in three years is marked
// 一致, so the stage beside it is worth reading.
func TestARecurringCycleIsMarkedConsistent(t *testing.T) {
	stock := &longFourierStock{countingStockExtra: newCountingStockExtra(false)}
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1440, 1100)
	settle(tt)
	if err := tt.Click("周期分析"); err != nil {
		t.Fatal(err)
	}
	settleUntil(tt, func() bool { return tt.HasText("一致") })
	if !tt.HasText("一致") {
		t.Fatalf("the recurring cycle is not marked consistent; texts %q", tt.Texts())
	}
	if !tt.HasText("周期可信度") {
		t.Errorf("the phase card shows no reliability; texts %q", tt.Texts())
	}
}

// TestConsistencyMarksACycleWhoseStageDisagrees is the other side: a cycle
// that exists in both windows but stands at another stage is not one whose
// stage can be trusted.
func TestConsistencyMarksACycleWhoseStageDisagrees(t *testing.T) {
	short := computeFourier(phaseBars(242, 40, 0).Points, 3)
	ref := computeFourier(phaseBars(726, 40, math.Pi/2).Points, 3)
	short.MarkConsistency(ref, "3年")
	if len(short.Top) == 0 {
		t.Fatal("no components to check")
	}
	if got := short.Top[0].Consistency; got != fourierPhaseOff {
		t.Fatalf("the stage mismatch is marked %q, want %q", got, fourierPhaseOff)
	}
}

// phaseBars are bars whose closes follow one cosine of a known period and
// phase, so that two windows can be given cycles that disagree on stage.
func phaseBars(n, period int, phase float64) KlineSeries {
	points := make([]KlinePoint, 0, n)
	for i := 0; i < n; i++ {
		close := 100 + 5*math.Cos(2*math.Pi*float64(i)/float64(period)+phase)
		points = append(points, KlinePoint{
			Time: "2026-01-01", Open: close, High: close, Low: close, Close: close, Volume: 1000,
		})
	}
	return KlineSeries{
		Code: "600519", Period: "day", DataDate: "2026-12-18", Freshness: "fresh",
		Points: points,
	}
}

// longFourierStock is a stock with longer history than a year of trading,
// so that the window control has something to cut.
type longFourierStock struct {
	*countingStockExtra
}

func (f *longFourierStock) DailyKlines(context.Context, string) (KlineSeries, error) {
	return sineBars(700, 40), nil
}

// TestTheDecompositionCarriesItsCycleIntoTheNextFiveBars is the forecast:
// a cosine of 40 bars whose last bar sits just before the peak puts the
// next bar on the peak, and the path keeps following the sine.
func TestTheDecompositionCarriesItsCycleIntoTheNextFiveBars(t *testing.T) {
	view := computeFourier(sineBars(240, 40).Points, 3)
	if !view.Ok {
		t.Fatal("the decomposition did not run")
	}
	if len(view.Forecast) != 5 {
		t.Fatalf("the forecast has %d bars, want 5", len(view.Forecast))
	}
	for i, f := range view.Forecast {
		if f.Offset != i+1 {
			t.Errorf("forecast %d has offset %d", i, f.Offset)
		}
	}
	// The 240th bar is the peak of the cosine: 100 + 5.
	if math.Abs(view.Forecast[0].Price-105) > 1 {
		t.Errorf("T+1 = %.2f, want about 105", view.Forecast[0].Price)
	}
	if view.ResidualStd > 0.5 {
		t.Errorf("the fit residual is %.2f on a pure cosine, want near zero", view.ResidualStd)
	}
	if math.Abs(view.Forecast[0].ChangePct) < 0.001 {
		t.Errorf("T+1 says no change against a close 0.06 below the peak")
	}
}

// TestTheForecastStartsFromTheLastCloseNotFromTheFittedCurve is the guard
// against a phantom gap: the fitted curve at the last bar sits below a
// one-bar spike, and the path must open near the close, not near the curve.
func TestTheForecastStartsFromTheLastCloseNotFromTheFittedCurve(t *testing.T) {
	bars := sineBars(240, 40)
	last := bars.Points[len(bars.Points)-1]
	last.Close += 8
	last.High = last.Close
	bars.Points[len(bars.Points)-1] = last

	view := computeFourier(bars.Points, 3)
	if !view.Ok || len(view.Forecast) == 0 {
		t.Fatal("the decomposition did not run")
	}
	gap := math.Abs(view.Forecast[0].Price - last.Close)
	if gap > 1.5 {
		t.Fatalf("T+1 = %.2f but the last close is %.2f: the path carries the fitted level instead of the close",
			view.Forecast[0].Price, last.Close)
	}
}

// fourierStock is a stock whose closes wander, so that the decomposition
// has components to keep.
type fourierStock struct {
	*countingStockExtra
}

func (f *fourierStock) DailyKlines(context.Context, string) (KlineSeries, error) {
	return wavyBars(), nil
}
