package desktop

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// chartStock is what the K-line page reads in a test: the bars it holds
// and what its next read fails with. Both change behind a lock, as a
// read runs on a goroutine of its own.
type chartStock struct {
	mu     sync.Mutex
	series KlineSeries
	err    error
}

func (s *chartStock) Klines(context.Context, string, string) (KlineSeries, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.series, s.err
}

func (s *chartStock) fail(err error) {
	s.mu.Lock()
	s.err = err
	s.mu.Unlock()
}

// chartBars is n daily bars walking up and down as a price does, with
// the indicators the chart draws computed over them once, as the read
// that gives bars to the chart does.
func chartBars(n int) KlineSeries {
	series := KlineSeries{Code: "600519", Freshness: "fresh"}
	day := time.Date(2025, 6, 2, 0, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		last := 100 + float64(i%23) - float64(i%5)
		open := last - 0.8
		series.Points = append(series.Points, KlinePoint{
			Time:   day.AddDate(0, 0, i).Format("2006-01-02"),
			Open:   open,
			High:   last + 1.6,
			Low:    open - 1.2,
			Close:  last,
			Volume: 10000 + float64(i%7)*1000,
		})
	}
	if n > 0 {
		series.DataDate = series.Points[n-1].Time
	}
	computeChartIndicators(&series, series.Code)
	return series
}

// newChartPage is the K-line page of a code over the bars of stock,
// settled, with what it remembers of periods and windows of bars cleaned
// up when the test ends: the tests share one process and this state is
// in memory by design.
func newChartPage(t *testing.T, stock *chartStock, code string) *ui.Tester {
	t.Helper()
	resetChartState()
	tt := ui.NewTester(chartView(ChartPage(stock, &fakeOpener{}, nil), code), 1280, 900)
	settle(tt)
	t.Cleanup(resetChartState)
	return tt
}

// openChartSettings opens the settings menu of the chart toolbar, as a
// click on its button does.
func openChartSettings(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("图表设置"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
}

// plotPoint is a point of the chart away from the block the crosshair
// floats, so that what the test does there reaches the chart.
func plotPoint(t *testing.T, tt *ui.Tester) ui.Point {
	t.Helper()
	r, ok := tt.Find("K线图")
	if !ok {
		t.Fatal("K 线页没有画出 K 线图")
	}
	return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H - 30}
}

// The bars the chart draws are the bars the read gave: the chart says
// which of them the window holds and what they are, and says each of them
// once — no date or freshness line above it.
func TestTheChartPageSaysWhatItsBarsAre(t *testing.T) {
	bars := chartBars(300)
	tt := newChartPage(t, &chartStock{series: bars}, "600519")

	for _, want := range []string{
		"日K · 成交量",
		"显示 120/300 根",
		"副图",
	} {
		if !tt.HasText(want) {
			t.Errorf("K 线页没有显示 %q；texts %q", want, tt.Texts())
		}
	}
	for _, unwanted := range []string{"数据日期 " + bars.DataDate, "新鲜度 新鲜"} {
		if tt.HasText(unwanted) {
			t.Errorf("K 线页重复显示了 %q；texts %q", unwanted, tt.Texts())
		}
	}
	if tt.HasText("读取 K 线失败") {
		t.Errorf("K 线读取成功却显示了失败；texts %q", tt.Texts())
	}
}

// The wheel zooms the window of bars where the pointer is, 20 bars at
// the least, and the newest bars are the default again afterwards.
func TestTheChartZoomsWithTheWheelAndReturnsToTheNewest(t *testing.T) {
	tt := newChartPage(t, &chartStock{series: chartBars(300)}, "600519")
	at := plotPoint(t, tt)
	z := chartZoomFor("600519", "day")

	tt.Scroll(at, 0, -40) // a notch in: fewer bars
	settle(tt)
	if got := z.span.Peek(); got != 109 {
		t.Errorf("滚轮放大后应显示 109 根，实际 %d", got)
	}
	if !tt.HasText("显示 109/300 根") {
		t.Errorf("放大后的根数没有说出来；texts %q", tt.Texts())
	}

	tt.Scroll(at, 0, 40) // a notch out: more bars
	settle(tt)
	if got := z.span.Peek(); got != 120 {
		t.Errorf("滚轮缩小后应回到 120 根，实际 %d", got)
	}

	tt.Scroll(at, 400, 0) // dragged to the right: older bars
	settle(tt)
	if got := z.offset.Peek(); got <= 0 {
		t.Errorf("向右拖动应看到更早的 K 线，offset = %d", got)
	}
	if !tt.HasText("显示 120/300 根") {
		t.Errorf("拖动不该改变显示的根数；texts %q", tt.Texts())
	}

	if err := tt.Click("回到最新"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if span, offset := z.span.Peek(), z.offset.Peek(); span != defaultSpan || offset != 0 {
		t.Errorf("回到最新后应是 %d 根最新的，实际 %d 根、offset %d", defaultSpan, span, offset)
	}
}

// The chart never shows fewer than chartMinBars bars, nor more than it
// has, wherever the wheel is turned.
func TestTheChartZoomStopsAtItsMinimumAndAtAllItsBars(t *testing.T) {
	tt := newChartPage(t, &chartStock{series: chartBars(300)}, "600519")
	at := plotPoint(t, tt)
	z := chartZoomFor("600519", "day")

	for i := 0; i < 20; i++ {
		tt.Scroll(at, 0, -400) // as far in as the wheel goes
	}
	settle(tt)
	if got := z.span.Peek(); got != chartMinBars {
		t.Errorf("放大到底应停在 %d 根，实际 %d", chartMinBars, got)
	}

	for i := 0; i < 40; i++ {
		tt.Scroll(at, 0, 400) // as far out as the wheel goes
	}
	settle(tt)
	if got := z.span.Peek(); got != 300 {
		t.Errorf("缩小到底应显示全部 300 根，实际 %d", got)
	}
	if !tt.HasText("显示 300/300 根") {
		t.Errorf("全部根数没有说出来；texts %q", tt.Texts())
	}
}

// The lowest price label hangs below the candles and the highest volume
// label above the bars, so the two plots keep room between them: without
// it the labels stand over each other and the bottom of the chart is
// unreadable.
func TestTheChartKeepsRoomForTheLabelsBetweenItsPlots(t *testing.T) {
	tt := newChartPage(t, &chartStock{series: chartBars(300)}, "600519")

	price, ok := tt.Find("K线图")
	if !ok {
		t.Fatal("K 线页没有画出主图")
	}
	sub, ok := tt.Find("副图")
	if !ok {
		t.Fatal("K 线页没有画出副图")
	}
	if gap := sub.Y - (price.Y + price.H); gap < chartPlotGap {
		t.Errorf("主图与副图只隔 %v，低于 %v：两边的刻度会叠在一起", gap, chartPlotGap)
	}
}

// The ticks of the volume axis are in 万手: a busy day trades millions of
// hands, and the labels of the axis would take seven digits each.
func TestTheVolumeAxisNamesItsTicksInTenThousands(t *testing.T) {
	bars := chartBars(120)
	for i := range bars.Points {
		bars.Points[i].Volume = 1_800_000 + float64(i)*1000
	}
	tt := newChartPage(t, &chartStock{series: bars}, "600519")

	named := false
	for _, text := range tt.Texts() {
		// The axis label carries no blank; the summary row says its unit
		// with one, as 「成交量 180.00 万手」.
		if strings.HasSuffix(text, "万手") && !strings.Contains(text, " ") {
			named = true
		}
		if strings.Contains(text, "1800000") || strings.Contains(text, "1900000") {
			t.Errorf("成交量轴还在写手数全文：%q", text)
		}
	}
	if !named {
		t.Errorf("成交量轴没有用万手；texts %q", tt.Texts())
	}
}

// The block of the crosshair says the move of the bar it is on: the sign
// and the percent of the change from the bar before it, not the verb of a
// number format that has none.
func TestTheCrosshairSaysTheMoveOfItsBar(t *testing.T) {
	bars := chartBars(120)
	for i := range bars.Points {
		bars.Points[i].Close = 100 + float64(i)
	}
	tt := newChartPage(t, &chartStock{series: bars}, "600519")

	if err := tt.Focus("K线图"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyRight)
	settle(tt)

	// The newest bar closes at 219 after 218: a move of 0.46%.
	if !tt.HasText("涨跌幅 +0.46%") {
		t.Errorf("十字光标没有说出这一根的涨跌幅；texts %q", tt.Texts())
	}
	if tt.HasText("%+%") {
		t.Errorf("涨跌幅写成了格式本身；texts %q", tt.Texts())
	}
}

// The candles and the sub chart under them stand in the same columns: the
// right axis of each keeps the same width, so that a bar is right above
// its volume rather than shifted by the wider labels of the one below.
func TestTheChartAndItsSubChartShareTheirColumns(t *testing.T) {
	tt := newChartPage(t, &chartStock{series: chartBars(60)}, "600519")

	price, ok := tt.Find("K线图")
	if !ok {
		t.Fatal("K 线页没有画出主图")
	}
	sub, ok := tt.Find("副图")
	if !ok {
		t.Fatal("K 线页没有画出副图")
	}
	if math.Abs(float64(price.X-sub.X)) > 0.5 || math.Abs(float64(price.W-sub.W)) > 0.5 {
		t.Errorf("主图绘图区 %v 与副图 %v 没有对齐", price, sub)
	}
}

// The window of bars is remembered for each period of a code: the one
// the day period was left at is still there when it comes back.
func TestTheChartRemembersItsWindowOfBarsForEachPeriod(t *testing.T) {
	tt := newChartPage(t, &chartStock{series: chartBars(300)}, "600519")
	at := plotPoint(t, tt)

	tt.Scroll(at, 0, -40) // 日K down to 109 bars
	settle(tt)
	openChartSettings(t, tt)
	if err := tt.Click("周K"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	day := chartZoomFor("600519", "day")
	week := chartZoomFor("600519", "week")
	if got := day.span.Peek(); got != 109 {
		t.Errorf("切走后日 K 的窗口应留在 109 根，实际 %d", got)
	}
	if got := week.span.Peek(); got != defaultSpan {
		t.Errorf("周 K 应从自己的 %d 根开始，实际 %d", defaultSpan, got)
	}

	openChartSettings(t, tt)
	if err := tt.Click("日K"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := chartZoomFor("600519", "day").span.Peek(); got != 109 {
		t.Errorf("切回日 K 应找到 109 根的窗口，实际 %d", got)
	}
}

// The crosshair follows the pointer and the arrow keys, says what the
// bar under it is, and goes away when a key or the pointer asks.
func TestTheChartCrosshairFollowsThePointerAndTheKeys(t *testing.T) {
	bars := chartBars(300)
	tt := newChartPage(t, &chartStock{series: bars}, "600519")
	newest := bars.Points[len(bars.Points)-1].Time
	older := bars.Points[len(bars.Points)-2].Time

	if err := tt.Focus("K线图"); err != nil {
		t.Fatal(err)
	}
	tt.Key(0, ui.KeyRight)
	settle(tt)
	for _, want := range []string{"时间 " + newest, "涨跌幅", "成交量", "MA5", "MACD"} {
		if !tt.HasText(want) {
			t.Errorf("十字光标没有说出 %q；texts %q", want, tt.Texts())
		}
	}

	tt.Key(0, ui.KeyLeft)
	settle(tt)
	if !tt.HasText("时间 " + older) {
		t.Errorf("← 应移到前一根 K 线；texts %q", tt.Texts())
	}

	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if tt.HasText("时间 " + older) {
		t.Errorf("Esc 没有收起十字光标；texts %q", tt.Texts())
	}

	if err := tt.Hover("K线图"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("时间 ") {
		t.Errorf("指针移到图上应出现十字光标；texts %q", tt.Texts())
	}
	tt.MoveTo(ui.Point{X: 4, Y: 4}) // out of the chart
	settle(tt)
	if tt.HasText("时间 ") {
		t.Errorf("指针离开图后十字光标还留着；texts %q", tt.Texts())
	}
}

// The sub chart under the candles is switched without touching the
// candles, and says which lines it draws, as the tooltip of the settings
// the toolbar sums up.
func TestTheChartSwitchesItsSubChart(t *testing.T) {
	tt := newChartPage(t, &chartStock{series: chartBars(60)}, "600519")

	if !tt.HasText("日K · 成交量") {
		t.Fatalf("工具栏没有说现在的设置；texts %q", tt.Texts())
	}
	if err := tt.Hover("日K · 成交量"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	settle(tt)
	if !tt.HasText("柱 成交量 · 线 5日 / 10日 均量") {
		t.Fatalf("副图没有说它画的是什么；texts %q", tt.Texts())
	}

	openChartSettings(t, tt)
	if err := tt.Click("MACD"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("日K · MACD") {
		t.Errorf("切到 MACD 后工具栏没有说；texts %q", tt.Texts())
	}
	openChartSettings(t, tt)
	if err := tt.Click("KDJ"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("日K · KDJ") {
		t.Errorf("切到 KDJ 后工具栏没有说；texts %q", tt.Texts())
	}
}

// A period that cannot be read says so and offers a retry, and leaves
// the bars already drawn where they are.
func TestTheChartKeepsItsBarsWhenAnotherPeriodCannotBeRead(t *testing.T) {
	bars := chartBars(60)
	stock := &chartStock{series: bars}
	tt := newChartPage(t, stock, "600519")
	if !tt.HasText("显示 60/60 根") {
		t.Fatalf("图没有画出来；texts %q", tt.Texts())
	}

	stock.fail(errors.New("无网络"))
	openChartSettings(t, tt)
	if err := tt.Click("周K"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if !tt.HasText("无网络") {
		t.Errorf("失败没有说出来；texts %q", tt.Texts())
	}
	if !tt.HasText("重试") {
		t.Errorf("失败没有给出重试；texts %q", tt.Texts())
	}
	if !tt.HasText("显示 60/60 根") {
		t.Errorf("读取失败清掉了已画的 K 线；texts %q", tt.Texts())
	}
}

// The window of a code opens on the bars the page left it at, with the
// same toolbar the page has.
func TestTheChartWindowSharesThePageItsToolbarAndItsBars(t *testing.T) {
	stock := &chartStock{series: chartBars(300)}
	tt := newChartPage(t, stock, "600519")
	tt.Scroll(plotPoint(t, tt), 0, -40) // 日K down to 109 bars
	settle(tt)

	code := ui.NewSignal("600519")
	wt := ui.NewTester(func() { chartWindowContent(stock, code) }, 960, 700)
	settle(wt)

	for _, want := range []string{"图表设置", "日K · 成交量", "回到最新", "显示 109/300 根"} {
		if !wt.HasText(want) {
			t.Errorf("独立窗口没有显示 %q；texts %q", want, wt.Texts())
		}
	}
	openChartSettings(t, wt)
	for _, want := range []string{"周K", "MACD", "KDJ", "全部"} {
		if !wt.HasText(want) {
			t.Errorf("独立窗口的设置菜单没有显示 %q；texts %q", want, wt.Texts())
		}
	}
}

// The window the menu bar opens takes the code the page last showed.
func TestTheChartWindowOpensOnTheCodeThePageLastShowed(t *testing.T) {
	newChartPage(t, &chartStock{series: chartBars(30)}, "600519")

	factory := &fakeWindowFactory{}
	aux := newAuxChartWindow(&chartStock{series: chartBars(30)}, factory.open)
	aux.OpenChart("")

	if aux.code.Get() != "600519" {
		t.Errorf("菜单栏打开的窗口应带上页面最后显示的代码，实际 %q", aux.code.Get())
	}
	aux.OpenChart("") // asked again, it comes to the front with its name
	if got := aux.win.(*fakeChartWindow).title; got != "TongStock · K 线 600519" {
		t.Errorf("窗口标题应带上代码，实际 %q", got)
	}
}

// clampSpan is how many of total bars a window of span shows: all of
// them for a span of 0, at least chartMinBars where there are that many,
// and never more than the data has.
func TestClampSpanOfTheWindowOfBars(t *testing.T) {
	cases := []struct{ total, span, want int }{
		{0, 120, 0},   // no bars at all
		{0, 0, 0},     // no bars, all of them
		{1, 120, 1},   // one bar
		{1, 0, 1},     // one bar, all of them
		{5, 0, 5},     // a series shorter than the minimum
		{300, 0, 300}, // 全部
		{300, 60, 60},
		{300, 120, 120},
		{300, 10, 20},   // widened to the minimum
		{300, 999, 300}, // never more than the data
		{10, 5, 10},
	}
	for _, c := range cases {
		if got := clampSpan(c.total, c.span); got != c.want {
			t.Errorf("clampSpan(%d, %d) = %d, want %d", c.total, c.span, got, c.want)
		}
	}
}

// zoomRange is always inside the bars, wherever the window is moved.
func TestZoomRangeIsInsideTheBars(t *testing.T) {
	cases := []struct{ total, span, offset, start, end int }{
		{0, 120, 0, 0, 0},        // no bars
		{1, 120, 0, 0, 1},        // one bar
		{300, 0, 0, 0, 300},      // all of them
		{300, 120, 0, 180, 300},  // the newest
		{300, 120, 50, 130, 250}, // panned back
		{300, 120, 999, 0, 120},  // panned past the oldest
		{10, 200, 0, 0, 10},      // a window wider than the data
	}
	for _, c := range cases {
		start, end := zoomRange(c.total, c.span, c.offset)
		if start != c.start || end != c.end {
			t.Errorf("zoomRange(%d, %d, %d) = (%d, %d), want (%d, %d)",
				c.total, c.span, c.offset, start, end, c.start, c.end)
		}
		if start < 0 || end > c.total || start > end {
			t.Errorf("zoomRange(%d, %d, %d) = (%d, %d) is outside the bars",
				c.total, c.span, c.offset, start, end)
		}
	}
}

// zoomAt keeps the bar under the pointer where it was, and stops at the
// minimum and at all the bars.
func TestZoomAtKeepsTheBarUnderThePointer(t *testing.T) {
	// Zooming in at the middle of the newest 120 of 300 bars: the bar
	// under the pointer is the same one, at the same place.
	const total, span, anchor = 300, 120, float32(0.5)
	start, _ := zoomRange(total, span, 0)
	under := start + int(float64(anchor)*float64(span))

	next, offset := zoomAt(total, span, 0, 0.5, anchor)
	after, afterEnd := zoomRange(total, next, offset)
	if next != 60 {
		t.Errorf("放大一半后应显示 60 根，实际 %d", next)
	}
	if got := float64(under-after) / float64(afterEnd-after); math.Abs(got-float64(anchor)) > 0.02 {
		t.Errorf("指针下的 K 线应还在原处，实际在 %.3f 处，want %.3f", got, anchor)
	}

	// As far in as it goes: chartMinBars.
	next, _ = zoomAt(total, span, 0, 0.001, 0.5)
	if next != chartMinBars {
		t.Errorf("放大到底应停在 %d 根，实际 %d", chartMinBars, next)
	}

	// As far out as it goes: all the bars, at the newest.
	next, offset = zoomAt(total, 250, 0, 10, 0.5)
	if start, end := zoomRange(total, next, offset); start != 0 || end != total {
		t.Errorf("缩小到底应显示全部，实际 (%d, %d)", start, end)
	}

	// A series shorter than the minimum keeps every bar it has.
	if next, offset := zoomAt(10, 5, 0, 0.5, 0.5); next != 10 || offset != 0 {
		t.Errorf("10 根的序列应全部显示，实际 %d 根、offset %d", next, offset)
	}

	// No bars, and a zoom that is no zoom, leave the window as it was.
	if next, offset := zoomAt(0, 120, 7, 2, 0.5); next != 120 || offset != 7 {
		t.Errorf("没有 K 线时窗口不该变，实际 %d 根、offset %d", next, offset)
	}
	if next, offset := zoomAt(total, span, 0, 1, 0.5); next != span || offset != 0 {
		t.Errorf("不缩放时窗口不该变，实际 %d 根、offset %d", next, offset)
	}
}

// crosshairIndex is the bar under x, and -1 where the pointer is past
// the bars drawn.
func TestCrosshairIndexUnderThePointer(t *testing.T) {
	cases := []struct {
		x, width         float32
		total, span, off int
		want             int
	}{
		{0, 100, 0, 120, 0, -1},       // no bars
		{-1, 100, 300, 120, 0, -1},    // left of the chart
		{100, 100, 300, 120, 0, -1},   // the right edge is past the last bar
		{0, 0, 300, 120, 0, -1},       // no width to be in
		{0, 100, 300, 120, 0, 180},    // the first bar of the window
		{49, 100, 300, 120, 0, 238},   // the middle of it
		{99.9, 100, 300, 120, 0, 299}, // the newest bar
		{0, 100, 1, 120, 0, 0},        // one bar, all of it
		{50, 100, 300, 0, 0, 150},     // all the bars
	}
	for _, c := range cases {
		if got := crosshairIndex(c.x, c.width, c.total, c.span, c.off); got != c.want {
			t.Errorf("crosshairIndex(%v, %v, %d, %d, %d) = %d, want %d",
				c.x, c.width, c.total, c.span, c.off, got, c.want)
		}
	}
}

// chartTimeTicks labels the bars shown along the bottom: as many as
// there are bars, at most chartTickMax of them, none at the edges, the
// clock of the minute periods and the date of the others.
func TestChartTimeTicksAlongTheBottom(t *testing.T) {
	if ticks := chartTimeTicks(nil, "day"); ticks != nil {
		t.Errorf("没有 K 线时不该有刻度，实际 %v", ticks)
	}
	if got := chartTimeTicks(chartBars(1).Points, "day"); len(got) != 1 {
		t.Fatalf("一根 K 线应有一个刻度，实际 %d", len(got))
	}
	if got := chartTimeTicks(chartBars(3).Points, "day"); len(got) != 3 {
		t.Fatalf("三根 K 线应有三个刻度，实际 %d", len(got))
	}

	ticks := chartTimeTicks(chartBars(300).Points, "day")
	if len(ticks) != chartTickMax {
		t.Fatalf("底部最多 %d 个刻度，实际 %d", chartTickMax, len(ticks))
	}
	last := float32(-1)
	for i, tick := range ticks {
		if tick.At <= 0 || tick.At >= 1 {
			t.Errorf("第 %d 个刻度在 %.3f，应在图内", i, tick.At)
		}
		if tick.At <= last {
			t.Errorf("刻度没有从左到右排开：第 %d 个在 %.3f，前一个在 %.3f", i, tick.At, last)
		}
		last = tick.At
		if want := chartBars(300).Points[int(tick.Value)].Time[5:10]; tick.Label != want {
			t.Errorf("第 %d 个刻度写的是 %q，want %q", i, tick.Label, want)
		}
	}

	minutes := make([]KlinePoint, 60)
	for i := range minutes {
		minutes[i] = KlinePoint{Time: "2026-12-18 " + minuteClock(i)}
	}
	ticks = chartTimeTicks(minutes, "5m")
	if len(ticks) != chartTickMax {
		t.Fatalf("分钟周期也最多 %d 个刻度，实际 %d", chartTickMax, len(ticks))
	}
	for _, tick := range ticks {
		if len(tick.Label) != 5 || tick.Label[2] != ':' {
			t.Errorf("分钟周期的刻度应是 HH:MM，实际 %q", tick.Label)
		}
	}
}

// minuteClock is the clock of the i-th minute of a session, 09:30 on.
func minuteClock(i int) string {
	minutes := 9*60 + 30 + i
	return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
}

// chartTickLabel says the clock of the minute periods and the date of
// the others, and does not read past a bar's time when it is short.
func TestChartTickLabelOfWhatTheBarIs(t *testing.T) {
	cases := []struct{ time, period, want string }{
		{"2026-12-18", "day", "12-18"},
		{"2026-12-18", "week", "12-18"},
		{"2026-12-18", "month", "12-18"},
		{"2026-12-18 09:30", "5m", "09:30"},
		{"2026-12-18 14:59", "1m", "14:59"},
		{"12-18", "day", "12-18"},
		{"", "day", ""},
	}
	for _, c := range cases {
		if got := chartTickLabel(KlinePoint{Time: c.time}, c.period); got != c.want {
			t.Errorf("chartTickLabel(%q, %q) = %q, want %q", c.time, c.period, got, c.want)
		}
	}
}

// The block the crosshair floats says what the bar under it is, and
// nothing where there is no bar.
func TestTheCrosshairSaysWhatTheBarIs(t *testing.T) {
	bars := chartBars(60)
	cross := newChartCrosshair()

	if lines := chartInfoLines(bars, cross); lines != nil {
		t.Errorf("没有 K 线在光标下时不该说话，实际 %v", lines)
	}
	cross.index.Set(10)
	lines := strings.Join(chartInfoLines(bars, cross), "\n")
	for _, want := range []string{
		"时间 " + bars.Points[10].Time,
		"开 ", "高 ", "低 ", "收 ", "涨跌幅", "成交量",
		"MA10", "MACD",
	} {
		if !strings.Contains(lines, want) {
			t.Errorf("十字光标的说明里没有 %q：\n%s", want, lines)
		}
	}

	// The indicators have nothing to say before they have enough bars
	// behind them, and say so with a dash.
	cross.index.Set(0)
	if lines := strings.Join(chartInfoLines(bars, cross), "\n"); !strings.Contains(lines, "MA5 —") {
		t.Errorf("还没有 MA5 时应写成破折号：\n%s", lines)
	}

	cross.index.Set(len(bars.Points))
	if lines := chartInfoLines(bars, cross); lines != nil {
		t.Errorf("光标在最后一根之后时不该说话，实际 %v", lines)
	}
}

// The price scale ignores the zero moving averages of the first bars:
// the axis of a new stock starts at its lowest price, not at 0.
func TestThePriceScaleIgnoresTheZeroMovingAverages(t *testing.T) {
	bars := chartBars(5)
	for i := 0; i < 4; i++ {
		if bars.MA5[i] != 0 {
			t.Fatalf("MA5[%d] = %v, want the zero of a bar without MA5", i, bars.MA5[i])
		}
	}
	var buf []float64
	scale := klineScale(bars, &buf, 0, len(bars.Points))
	if scale.Lo <= 0 {
		t.Fatalf("价格轴从 %v 开始，应忽略未成形的零均线", scale.Lo)
	}
	wantLo := math.Inf(1)
	for _, p := range bars.Points {
		wantLo = min(wantLo, p.Low)
	}
	if scale.Lo > wantLo {
		t.Fatalf("价格轴下界 %v 高于有效最低价 %v", scale.Lo, wantLo)
	}
	for _, tick := range scale.Ticks(chartTickCount) {
		if tick.Value <= 0 {
			t.Fatalf("价格轴出现了零刻度：%+v", tick)
		}
	}
}

// With enough bars all three moving averages still widen the price range.
func TestThePriceScaleUsesAllThreeMovingAverages(t *testing.T) {
	bars := chartBars(25)
	for i := range bars.MA5 {
		bars.MA5[i] = 130
		bars.MA10[i] = 150
		bars.MA20[i] = 170
	}
	var buf []float64
	scale := klineScale(bars, &buf, 0, len(bars.Points))
	if scale.Hi < 170 {
		t.Fatalf("价格轴上界 %v 没有包含 MA20=170", scale.Hi)
	}
	if scale.Lo > 130 {
		t.Fatalf("价格轴下界 %v 没有包含 MA5=130", scale.Lo)
	}
}

// The scales are measured into the buffer they are given, so that a
// frame does not make a new one.
func TestTheChartScalesReuseTheBufferTheyAreGiven(t *testing.T) {
	bars := chartBars(120)
	var buf []float64

	klineScale(bars, &buf, 0, 120)
	if len(buf) == 0 {
		t.Fatal("量程里没有量出任何值")
	}
	first := &buf[0]
	for i := 0; i < 5; i++ {
		klineScale(bars, &buf, 0, 120)
	}
	if &buf[0] != first {
		t.Error("每次画都重新分配了量程的缓冲")
	}

	var sub []float64
	for _, kind := range []string{chartSubVolume, chartSubMACD, chartSubKDJ} {
		subScale(bars, kind, &sub, 0, 120)
	}
	if len(sub) == 0 {
		t.Fatal("副图的量程里没有量出任何值")
	}
	second := &sub[0]
	for i := 0; i < 5; i++ {
		subScale(bars, chartSubVolume, &sub, 0, 120)
	}
	if &sub[0] != second {
		t.Error("副图每次画都重新分配了量程的缓冲")
	}
}
