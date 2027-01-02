package desktop

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// projectionBars are the bars of a stock whose closes walk up in a
// straight line: the trend line fitted to them is known, so that the
// numbers of the projection can be checked against it.
func projectionBars() KlineSeries {
	points := make([]KlinePoint, 0, 120)
	for i := 0; i < 120; i++ {
		close := 100 + float64(i)
		points = append(points, KlinePoint{
			Time: "2026-01-01", Open: close, High: close, Low: close, Close: close, Volume: 1000,
		})
	}
	return KlineSeries{
		Code: "600519", Period: "day", DataDate: "2026-12-18", Freshness: "fresh",
		Points: points,
	}
}

// wavyBars are the bars of a stock whose closes wander: the windows of a
// family do not agree on where the price is going, which is the point of
// the range drawn around a projection.
func wavyBars() KlineSeries {
	points := make([]KlinePoint, 0, 120)
	for i := 0; i < 120; i++ {
		close := 100 + 0.3*float64(i) + 3*math.Sin(float64(i)/3)
		points = append(points, KlinePoint{
			Time: "2026-01-01", Open: close, High: close, Low: close, Close: close, Volume: 1000,
		})
	}
	return KlineSeries{
		Code: "600519", Period: "day", DataDate: "2026-12-18", Freshness: "fresh",
		Points: points,
	}
}

// TestFitProjectionFindsAKnownLine is the promise of the fit: a line
// through bars that walk in a straight line is that line, fitted exactly.
func TestFitProjectionFindsAKnownLine(t *testing.T) {
	fit, ok := fitProjection(projectionBars().Points, 20)
	if !ok {
		t.Fatal("the fit of twenty bars must succeed")
	}
	if math.Abs(fit.Slope-1) > 1e-9 {
		t.Errorf("slope = %v, want 1", fit.Slope)
	}
	if math.Abs(fit.Intercept-200) > 1e-9 {
		t.Errorf("intercept = %v, want 200", fit.Intercept)
	}
	if math.Abs(fit.R2-1) > 1e-9 {
		t.Errorf("R2 = %v, want 1", fit.R2)
	}
	// The bar the window ends at is where the fit says, and the
	// projection is that line carried on.
	if got := fit.projectAt(0); math.Abs(got-219) > 1e-9 {
		t.Errorf("the fit at the last bar = %v, want 219", got)
	}
	if got := fit.projectAt(20); math.Abs(got-239) > 1e-9 {
		t.Errorf("the projection twenty days on = %v, want 239", got)
	}
}

// TestFitProjectionSaysNoWhenThereIsNothingToFit is the honesty of the
// fit: too few bars, and it says so instead of drawing a line.
func TestFitProjectionSaysNoWhenThereIsNothingToFit(t *testing.T) {
	if _, ok := fitProjection(projectionBars().Points, 0); ok {
		t.Error("a fit of no bars must not succeed")
	}
	if _, ok := fitProjection(projectionBars().Points[:3], 20); ok {
		t.Error("a fit of too few bars must not succeed")
	}
}

// TestProjectionFamilyKeepsTheWindowAndItsNeighbours is the family the
// range of the projection is drawn over: the window itself and the ones
// around it, never more than the bars there are.
func TestProjectionFamilyKeepsTheWindowAndItsNeighbours(t *testing.T) {
	family := projectionFamily(20, 200)
	if len(family) != 3 {
		t.Fatalf("family = %v, want three windows", family)
	}
	for _, want := range []int{10, 20, 40} {
		found := false
		for _, w := range family {
			if w == want {
				found = true
			}
		}
		if !found {
			t.Errorf("family %v does not hold %d", family, want)
		}
	}
	short := projectionFamily(20, 12)
	for _, w := range short {
		if w > 12 {
			t.Errorf("family %v holds a window of more bars than there are", short)
		}
	}
}

// TestProjectionEnvelopeCoversEveryWindow is the promise of the range: it
// holds what each window of the family says, so that the line drawn
// inside it is not wider than the answer.
func TestProjectionEnvelopeCoversEveryWindow(t *testing.T) {
	points := wavyBars().Points
	family := projectionFamily(20, len(points))
	lows, highs := projectionEnvelope(points, family, 20)
	if len(lows) != 21 || len(highs) != 21 {
		t.Fatalf("envelope has %d lows and %d highs, want 21 of each", len(lows), len(highs))
	}
	for _, w := range family {
		fit, ok := fitProjection(points, w)
		if !ok {
			t.Fatalf("the fit of %d bars must succeed", w)
		}
		for step := 0; step <= 20; step++ {
			v := fit.projectAt(step)
			if v < lows[step]-1e-9 || v > highs[step]+1e-9 {
				t.Errorf("the projection of %d bars at step %d is %v, outside %v – %v",
					w, step, v, lows[step], highs[step])
			}
		}
	}
}

// TestTheProjectionReadingsComeFromTheLine is what the tab shows: the
// price the line says, the range the family gives, and how well the line
// fits.
func TestTheProjectionReadingsComeFromTheLine(t *testing.T) {
	readings := projectionReadingsOf(projectionBars(), 20, 20)
	if !readings.Ok {
		t.Fatal("the readings of a series with bars must be there")
	}
	if math.Abs(readings.End-239) > 1e-9 {
		t.Errorf("end = %v, want 239", readings.End)
	}
	if math.Abs(readings.Low-239) > 1e-9 || math.Abs(readings.High-239) > 1e-9 {
		t.Errorf("range = %v – %v, want 239 – 239", readings.Low, readings.High)
	}
	if math.Abs(readings.R2-1) > 1e-9 {
		t.Errorf("R2 = %v, want 1", readings.R2)
	}
	empty := projectionReadingsOf(KlineSeries{}, 20, 20)
	if empty.Ok {
		t.Error("the readings of a series without bars must not be there")
	}
}

// TestTheFutureRowsCarryTheChangeAgainstTheLastClose is the table under
// the chart: the price the line says for the next five days, and the
// change that price is against the close of the last bar — signed, and
// written in the colour of its direction (涨红跌绿).
func TestTheFutureRowsCarryTheChangeAgainstTheLastClose(t *testing.T) {
	points := projectionBars().Points
	base := lastCloseOf(points)
	if base != 219 {
		t.Fatalf("the last close is %v, want 219", base)
	}

	rows := projectionFutureRows(points, 20)
	if len(rows) != 5 {
		t.Fatalf("the table holds %d rows, want 5", len(rows))
	}
	if rows[0].day != "T+1" || rows[4].day != "T+5" {
		t.Errorf("the rows run from %q to %q, want T+1 to T+5", rows[0].day, rows[4].day)
	}
	if rows[0].price != "220.00" {
		t.Errorf("the price of T+1 is %q, want 220.00", rows[0].price)
	}
	want := fmt.Sprintf("%+.2f%%", 100*(220.0-219)/219)
	if rows[0].change != want {
		t.Errorf("the change of T+1 is %q, want %q", rows[0].change, want)
	}
	if priceColorOf(rows[0].pct) != shell.PriceUp {
		t.Errorf("a rise is not written in the colour of a rise")
	}
}

// TestTheFutureRowsOfAFallingLineAreGreen is the same table on a stock
// whose trend falls: the change is negative, and the colour of it is the
// colour of a fall.
func TestTheFutureRowsOfAFallingLineAreGreen(t *testing.T) {
	points := make([]KlinePoint, 0, 120)
	for i := 0; i < 120; i++ {
		close := 200 - float64(i)
		points = append(points, KlinePoint{
			Time: "2026-01-01", Open: close, High: close, Low: close, Close: close, Volume: 1000,
		})
	}

	rows := projectionFutureRows(points, 20)
	if len(rows) != 5 {
		t.Fatalf("the table holds %d rows, want 5", len(rows))
	}
	if rows[0].price != "80.00" {
		t.Errorf("the price of T+1 is %q, want 80.00", rows[0].price)
	}
	if rows[0].change != "-1.23%" {
		t.Errorf("the change of T+1 is %q, want -1.23%%", rows[0].change)
	}
	if priceColorOf(rows[0].pct) != shell.PriceDown {
		t.Errorf("a fall is not written in the colour of a fall")
	}
}

// TestTheFutureRowsInventNoChangeWithoutAClose is the honesty of the
// table: with no close to compare a price to, the change is a dash, not
// a zero.
func TestTheFutureRowsInventNoChangeWithoutAClose(t *testing.T) {
	points := make([]KlinePoint, 0, 120)
	for i := 0; i < 120; i++ {
		points = append(points, KlinePoint{Time: "2026-01-01", Open: 10, High: 10, Low: 10, Close: 0})
	}

	rows := projectionFutureRows(points, 20)
	if len(rows) != 5 {
		t.Fatalf("the table holds %d rows, want 5", len(rows))
	}
	for _, row := range rows {
		if row.change != "—" {
			t.Errorf("the change of %s is %q, want —", row.day, row.change)
		}
	}
	if _, ok := projectionChangePct(10, 0); ok {
		t.Error("a change against no close must not be made up")
	}
}

// projectionStock is a stock with enough bars for a projection to be
// fitted over.
type projectionStock struct {
	*countingStockExtra
}

func (p *projectionStock) DailyKlines(context.Context, string) (KlineSeries, error) {
	return projectionBars(), nil
}

// TestTheProjectionTabShowsTheProjection is the tab: it offers the window
// and the horizon, shows what the line says and the range around it, and
// says what it is.
func TestTheProjectionTabShowsTheProjection(t *testing.T) {
	stock := &projectionStock{countingStockExtra: newCountingStockExtra(false)}
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)

	if err := tt.Click("趋势外推"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	for _, want := range []string{
		"趋势外推", "回看窗口", "外推长度", "外推终点", "各窗口终点区间",
		"拟合 R²（样本内）", "239.00",
		// The key of the chart: what every line of it says.
		"拟合趋势线（窗口内）", "外推段（无真实数据）", "其他窗口的区间上下沿",
		"价格不变基准",
		// What the walk-forward check says about this stock.
		"外推准确性（该股历史回测）", "方向命中率", "平均相对误差", "落在区间内",
		// The steps of the future are the days that were chosen, not the
		// place of the choice among them.
		"T+20",
	} {
		if !tt.HasText(want) {
			t.Errorf("the projection tab does not show %q; texts %q", want, tt.Texts())
		}
	}
}

// TestTheProjectionTabShowsTheChangeOfTheNextDays is the table under
// the chart: beside the price the line says for the next five days, the
// change that price is against the last close.
func TestTheProjectionTabShowsTheChangeOfTheNextDays(t *testing.T) {
	stock := &projectionStock{countingStockExtra: newCountingStockExtra(false)}
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)

	if err := tt.Click("趋势外推"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	for _, want := range []string{"涨跌幅", "+0.46%", "+2.28%"} {
		if !tt.HasText(want) {
			t.Errorf("the projection tab does not show %q; texts %q", want, tt.Texts())
		}
	}
}

// TestTheProjectionTabKeepsItsExplanationsInTooltips is what the tab
// says about itself: the words are on hover, so the page keeps no line
// of its own for them, and the date of the data is not written above
// the chart at all.
func TestTheProjectionTabKeepsItsExplanationsInTooltips(t *testing.T) {
	stock := &projectionStock{countingStockExtra: newCountingStockExtra(false)}
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 1400)
	settle(tt)

	if err := tt.Click("趋势外推"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if tt.HasText("趋势外推 · 数据日期") {
		t.Errorf("the tab still writes the date of the data above the chart; texts %q", tt.Texts())
	}
	if tt.HasText("新鲜度") {
		t.Errorf("the tab still writes the freshness above the chart; texts %q", tt.Texts())
	}
	if tt.HasText("趋势线由最近窗口的收盘价最小二乘拟合而来") {
		t.Errorf("the tab still writes the explanation on the page; texts %q", tt.Texts())
	}
	if err := tt.Hover("外推说明"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	settle(tt)
	if !tt.HasText("这条线是外推，不是预测") {
		t.Errorf("the tip does not say what the line is; texts %q", tt.Texts())
	}
}

// TestTheProjectionReadsTheDaysThatWereChosen is the choice of the
// tab: 20 日 must reach twenty days into the future, not the second of
// the choices.
func TestTheProjectionReadsTheDaysThatWereChosen(t *testing.T) {
	stock := &projectionStock{countingStockExtra: newCountingStockExtra(false)}
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)
	if err := tt.Click("趋势外推"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("T+20") {
		t.Errorf("the future of the chart does not reach T+20; texts %q", tt.Texts())
	}
	if err := tt.Click("40 日"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("T+40") {
		t.Errorf("the future of the chart does not follow the choice; texts %q", tt.Texts())
	}
	if tt.HasText("T+20") {
		t.Errorf("the future of the chart keeps the old horizon; texts %q", tt.Texts())
	}
}

// TestTheFourierTabScrollsToItsComponents is the tab in a short window: the
// chart and the components under it are taller than the window, so the tab
// scrolls instead of cutting the components off.
func TestTheFourierTabScrollsToItsComponents(t *testing.T) {
	stock := &fourierStock{countingStockExtra: newCountingStockExtra(false)}
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 640)
	settle(tt)
	if err := tt.Click("周期分析"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	for _, want := range []string{
		"保留分量", "主周期", "重构曲线 · 原价与保留分量之和", "主导周期分量",
	} {
		if !tt.HasText(want) {
			t.Errorf("the fourier tab does not show %q; texts %q", want, tt.Texts())
		}
	}
	before, ok := tt.Find("主导周期分量")
	if !ok {
		t.Fatalf("the components card is not in the page; texts %q", tt.Texts())
	}
	tt.Scroll(ui.Point{X: 700, Y: 400}, 0, 400)
	settle(tt)
	after, ok := tt.Find("主导周期分量")
	if !ok {
		t.Fatalf("the components card is gone after the scroll; texts %q", tt.Texts())
	}
	if after.Y >= before.Y {
		t.Fatalf("the tab did not scroll: %v -> %v", before.Y, after.Y)
	}
}

// TestTheKLineViewIsLeftAsItIs is the promise of the new tab: the
// overview keeps its own chart, and the tabs before it keep their names.
func TestTheKLineViewIsLeftAsItIs(t *testing.T) {
	stock := &projectionStock{countingStockExtra: newCountingStockExtra(false)}
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)

	for _, want := range []string{"迷你日 K", "贵州茅台"} {
		if !tt.HasText(want) {
			t.Errorf("the overview does not show %q; texts %q", want, tt.Texts())
		}
	}
	for _, tab := range []string{"概览", "财务", "除权除息", "F10 公司", "资讯", "技术指标", "集合竞价", "板块归属", "趋势外推", "周期分析"} {
		if !tt.HasText(tab) {
			t.Errorf("the tab strip does not show %q; texts %q", tab, tt.Texts())
		}
	}
}
