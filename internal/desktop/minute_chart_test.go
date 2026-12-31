package desktop

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/pkg/tdx/protocol"
)

// minuteTestView is the minute line of one day: it starts below the last
// close and climbs over it, so that both sides of the line are there.
func minuteTestView() MinuteView {
	return MinuteView{
		Code: "600519", Date: "2026-12-18", Realtime: true,
		Points: []MinutePoint{
			{Time: "09:31", Price: 1424.00, Volume: 1200},
			{Time: "09:32", Price: 1426.50, Volume: 900},
			{Time: "10:00", Price: 1430.00, Volume: 2400},
			{Time: "11:30", Price: 1428.00, Volume: 800},
			{Time: "13:01", Price: 1427.50, Volume: 700},
			{Time: "14:00", Price: 1435.00, Volume: 1800},
			{Time: "15:00", Price: 1432.00, Volume: 1500},
		},
		AvgPrice: []float64{1424.00, 1425.07, 1427.70, 1427.75, 1427.72, 1429.48, 1430.08},
	}
}

// TestTheMinuteLineStandsOnTheClockOfTheTradingMinutes is the axis of
// the 分时 chart: the morning session over the first half, the afternoon
// one over the second, the lunch break between them taking no room, and
// a minute outside the sessions having no place at all.
func TestTheMinuteLineStandsOnTheClockOfTheTradingMinutes(t *testing.T) {
	cases := []struct {
		clock string
		want  float32
		ok    bool
	}{
		{"09:30", minuteXAt(0), true},
		{"11:30", minuteXAt(0.5), true},
		{"13:00", minuteXAt(0.5), true},
		{"15:00", minuteXAt(1), true},
		{"09:31", minuteXAt(1.0 / 240), true},
		{"12:00", 0, false},
		{"08:00", 0, false},
		{"15:01", 0, false},
	}
	for _, c := range cases {
		sec, ok := auctionSecond(c.clock)
		if !ok {
			t.Fatalf("auctionSecond(%q) 读不出钟点", c.clock)
		}
		got, ok := minuteX(sec)
		if ok != c.ok {
			t.Errorf("minuteX(%q) 有位置 = %v，want %v", c.clock, ok, c.ok)
			continue
		}
		if ok && math.Abs(float64(got-c.want)) > 1e-6 {
			t.Errorf("minuteX(%q) = %.4f，want %.4f", c.clock, got, c.want)
		}
	}
	// The day keeps a margin at its ends, so that the first minute and
	// the last one are read whole.
	if x, _ := minuteX(9*3600 + 30*60); x <= 0 {
		t.Errorf("开盘应留出边距，实际 %.4f", x)
	}
	if x, _ := minuteX(15 * 3600); x >= 1 {
		t.Errorf("收盘应留出边距，实际 %.4f", x)
	}
	// The lunch break is compressed: 11:30 and 13:00 stand together.
	morning, _ := minuteX(11*3600 + 30*60)
	afternoon, _ := minuteX(13 * 3600)
	if math.Abs(float64(morning-afternoon)) > 1e-6 {
		t.Errorf("午休不该占位置：11:30 在 %.4f，13:00 在 %.4f", morning, afternoon)
	}
}

// TestTheMinuteTicksAreTheClocksOfTheDay is the row of times along the
// bottom: every half hour, and the two sessions at the middle.
func TestTheMinuteTicksAreTheClocksOfTheDay(t *testing.T) {
	ticks := minuteTicks()
	want := []string{"09:30", "10:30", "11:30/13:00", "14:00", "15:00"}
	if len(ticks) != len(want) {
		t.Fatalf("底部应有 %d 个时刻，实际 %d", len(want), len(ticks))
	}
	last := float32(-1)
	for i, tick := range ticks {
		if tick.Label != want[i] {
			t.Errorf("第 %d 个时刻是 %q，want %q", i, tick.Label, want[i])
		}
		if tick.At <= last {
			t.Errorf("时刻没有从左到右排开：第 %d 个在 %.4f，前一个在 %.4f", i, tick.At, last)
		}
		last = tick.At
	}
}

// TestThePriceLineIsSplitWhereItCrossesTheLastClose is the reading of
// the line: red above the last close, green below it, and the crossing
// interpolated so that the two parts meet at the last close.
func TestThePriceLineIsSplitWhereItCrossesTheLastClose(t *testing.T) {
	points := minuteLayout(minuteTestView())
	if len(points) != 7 {
		t.Fatalf("七个分钟应当都在图上，实际 %d", len(points))
	}
	const lastClose = 1425.50
	segments := buildMinuteSegments(points, lastClose)
	if len(segments) != 2 {
		t.Fatalf("穿越一次应当分成两段，实际 %d 段", len(segments))
	}
	below, above := segments[0], segments[1]
	if below.up {
		t.Errorf("第一段在昨收之下，应当是绿的")
	}
	if !above.up {
		t.Errorf("第二段在昨收之上，应当是红的")
	}
	// The first minute and the crossing below it, then the crossing and
	// the six minutes above it.
	if len(below.prices) != 2 || len(above.prices) != 7 {
		t.Fatalf("两段应当分别是 2 点和 7 点，实际 %d 和 %d", len(below.prices), len(above.prices))
	}
	// The crossing is at the last close itself, and the two parts meet
	// at the same place.
	if below.prices[len(below.prices)-1] != lastClose {
		t.Errorf("穿越点的价格应当是昨收 %.2f，实际 %.2f", lastClose, below.prices[len(below.prices)-1])
	}
	if above.prices[0] != lastClose {
		t.Errorf("穿越点的价格应当是昨收 %.2f，实际 %.2f", lastClose, above.prices[0])
	}
	if math.Abs(float64(below.xs[len(below.xs)-1]-above.xs[0])) > 1e-6 {
		t.Errorf("两段应当在同一个点上接上：%.4f 与 %.4f",
			below.xs[len(below.xs)-1], above.xs[0])
	}
	// Without a last close there is nothing to read the line against.
	if got := buildMinuteSegments(points, 0); got != nil {
		t.Errorf("没有昨收时不该分段，实际 %d 段", len(got))
	}
}

// TestTheAveragePriceIsTheMoneyOverTheShares is the 均价线: the money
// traded over the shares traded since the open.
func TestTheAveragePriceIsTheMoneyOverTheShares(t *testing.T) {
	list := []protocol.PriceNumber{
		{Time: "09:31", Price: 10, Number: 100},
		{Time: "09:32", Price: 20, Number: 100},
	}
	view := minuteViewOf("600519", "2026-12-18", list, true, "")
	if len(view.AvgPrice) != 2 {
		t.Fatalf("两个分钟应当有两个均价，实际 %d", len(view.AvgPrice))
	}
	if math.Abs(view.AvgPrice[0]-10) > 1e-9 {
		t.Errorf("第一个均价应当是 10，实际 %.4f", view.AvgPrice[0])
	}
	if math.Abs(view.AvgPrice[1]-15) > 1e-9 {
		t.Errorf("第二个均价应当是 15，实际 %.4f", view.AvgPrice[1])
	}
	// A minute without a trade still stands on the line.
	if view.Points[0].Volume != 100 {
		t.Errorf("成交量应当是 100，实际 %d", view.Points[0].Volume)
	}
}

// TestTheVolumeBarsAreColoredByTheMinuteDirection is the rule the
// volume bars follow: red when the minute closed above the minute
// before it, green when it closed below it, the neutral gray when it
// stood still. The bars are not read against 昨收 — the price line above
// already says where the price stands against it, and a day traded above
// its last close would otherwise be one long row of red bars.
func TestTheVolumeBarsAreColoredByTheMinuteDirection(t *testing.T) {
	const lastClose = 1425.50
	up := minuteVolumeColor(1426.00, 1425.00)
	down := minuteVolumeColor(1424.00, 1425.00)
	flat := minuteVolumeColor(1425.00, 1425.00)
	if up.R != shell.PriceUp.R || up.G != shell.PriceUp.G || up.B != shell.PriceUp.B {
		t.Errorf("涨的一分钟应当是红的，实际 %+v", up)
	}
	if down.R != shell.PriceDown.R || down.G != shell.PriceDown.G || down.B != shell.PriceDown.B {
		t.Errorf("跌的一分钟应当是绿的，实际 %+v", down)
	}
	if flat != minuteFlatColor {
		t.Errorf("持平的一分钟应当是中性灰，实际 %+v", flat)
	}
	// The first minute has no minute before it: it is read against
	// 昨收, and without one it has no direction to report.
	if first := minuteVolumeColor(1430.00, lastClose); first.R != shell.PriceUp.R {
		t.Errorf("第一分钟应按昨收读，比昨收高为红，实际 %+v", first)
	}
	if none := minuteVolumeColor(1430.00, 0); none != minuteFlatColor {
		t.Errorf("没有昨收时第一分钟应是中性色，实际 %+v", none)
	}
}

// TestTheVolumeOfADayIsNotAllOneColor is the symptom the rule was
// changed for: a day traded above its last close must not be one long
// row of red bars.
func TestTheVolumeOfADayIsNotAllOneColor(t *testing.T) {
	points := minuteLayout(minuteTestView())
	prev := 1425.50
	up, down := 0, 0
	for _, point := range points {
		switch color := minuteVolumeColor(point.price, prev); {
		case color.R == shell.PriceUp.R:
			up++
		case color.R == shell.PriceDown.R:
			down++
		}
		prev = point.price
	}
	if up == 0 || down == 0 {
		t.Errorf("量柱应当红绿都有，实际 红 %d 绿 %d", up, down)
	}
}

// TestTheMinuteReadLooksBackOverTheWeekdays is the fallback of the read:
// the weekdays back, today first, the weekends left out.
func TestTheMinuteReadLooksBackOverTheWeekdays(t *testing.T) {
	// 2026-12-31 is a Thursday.
	days := minuteCandidateDays(time.Date(2026, 12, 31, 10, 0, 0, 0, time.Local))
	if len(days) != minuteLookbackDays {
		t.Fatalf("应当回看 %d 天，实际 %d", minuteLookbackDays, len(days))
	}
	want := []string{"2026-12-31", "2026-12-30", "2026-12-29", "2026-12-28", "2026-12-25"}
	for i, day := range days[:len(want)] {
		if got := day.Format(dateLayout); got != want[i] {
			t.Errorf("第 %d 天是 %s，want %s", i, got, want[i])
		}
	}
	for _, day := range days {
		if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
			t.Errorf("周末不该是候选日：%s", day.Format(dateLayout))
		}
	}
}

// TestTheMinutePanelShowsTheLineAndItsFigures is the tab: the date of
// the line, the key of the chart, the figures of the day and the reading
// the AI gives of it.
func TestTheMinutePanelShowsTheLineAndItsFigures(t *testing.T) {
	stock := newCountingStockExtra(false)
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)
	if err := tt.Click("分时"); err != nil {
		t.Fatalf("click 分时: %v", err)
	}
	settle(tt)

	for _, want := range []string{
		"分时走势", "分时线", "均价", "昨收", "成交量",
		"09:30", "11:30/13:00", "15:00",
		"最新价", "涨跌幅", "最高", "最低", "实时",
	} {
		if !tt.HasText(want) {
			t.Errorf("分时页没有 %q；texts %q", want, tt.Texts())
		}
	}
	// The line of the day is read once: the tab does not ask again.
	if got := stock.count("minute"); got != 1 {
		t.Errorf("分时应当只读一次，实际 %d 次", got)
	}
}

// TestTheMinuteTabSaysWhyAnOfflineReadFailed is the offline case: the
// panel says why the line is not there, and the page keeps its other
// tabs.
func TestTheMinuteTabSaysWhyAnOfflineReadFailed(t *testing.T) {
	stock := newCountingStockExtra(true)
	stock.setErr("minute", errors.New("无网络"))
	tt := ui.NewTester(stockView(StockDetailPage(stock, nil), "600519"), 1280, 800)
	settle(tt)
	if err := tt.Click("分时"); err != nil {
		t.Fatalf("click 分时: %v", err)
	}
	settle(tt)

	for _, want := range []string{"离线模式", "仅显示本地缓存", "无网络"} {
		if !tt.HasText(want) {
			t.Errorf("离线时分时页没有 %q；texts %q", want, tt.Texts())
		}
	}
}
