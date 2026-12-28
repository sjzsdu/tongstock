package desktop

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui/chart"
)

// auctionTestRows are the prints of two auctions of one day: the opening
// one and the closing one, with the long pause between them.
func auctionTestRows() []AuctionRow {
	return []AuctionRow{
		{Time: "09:15:02", Price: 16.70, Match: 221},
		{Time: "09:20:00", Price: 16.72, Match: 231},
		{Time: "09:24:59", Price: 16.68, Match: 403},
		{Time: "14:57:02", Price: 16.68, Match: 1},
		{Time: "14:59:00", Price: 16.68, Match: 101},
		{Time: "15:00:00", Price: 16.67, Match: 178},
	}
}

func TestAuctionSecondReadsTheClock(t *testing.T) {
	cases := []struct {
		text string
		want int
		ok   bool
	}{
		{"09:24:59", 9*3600 + 24*60 + 59, true},
		{"15:00:00", 15 * 3600, true},
		{"14:57", 14*3600 + 57*60, true},
		{"", 0, false},
		{"09", 0, false},
		{"09:60:00", 0, false},
		{"aa:bb", 0, false},
	}
	for _, c := range cases {
		got, ok := auctionSecond(c.text)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("auctionSecond(%q) = %d, %v; want %d, %v", c.text, got, ok, c.want, c.ok)
		}
	}
}

func TestAuctionAxisSplitsTheTwoAuctions(t *testing.T) {
	axis := newAuctionAxis(auctionTestRows())
	if len(axis.sessions) != 2 {
		t.Fatalf("开盘和收盘应当是两段，实际 %d 段", len(axis.sessions))
	}
	open, close := axis.sessions[0], axis.sessions[1]
	if open.first != 0 || open.last != 2 {
		t.Errorf("开盘竞价应当是第 1 到第 3 笔，实际 %d 到 %d", open.first, open.last)
	}
	if close.first != 3 || close.last != 5 {
		t.Errorf("收盘竞价应当是第 4 到第 6 笔，实际 %d 到 %d", close.first, close.last)
	}
	if open.name() != "开盘竞价" || close.name() != "收盘竞价" {
		t.Errorf("两段的名称应是开盘竞价和收盘竞价，实际 %q 和 %q", open.name(), close.name())
	}
}

func TestAuctionAxisPlacesPrintsByTheirTime(t *testing.T) {
	axis := newAuctionAxis(auctionTestRows())
	// The print of 09:20:00 stands a fifth of the opening auction along
	// it, by its own clock and not by the number of the prints.
	open := axis.sessions[0]
	want := float32(298) / float32(open.end-open.start)
	got := (axis.xs[1] - axis.xs[0]) / (axis.xs[2] - axis.xs[0])
	if math.Abs(float64(got-want)) > 0.001 {
		t.Errorf("开盘竞价里的 09:20:00 应在 %.3f 处，实际 %.3f", want, got)
	}
	// The same holds for the closing auction.
	closing := axis.sessions[1]
	want = float32(118) / float32(closing.end-closing.start)
	got = (axis.xs[4] - axis.xs[3]) / (axis.xs[5] - axis.xs[3])
	if math.Abs(float64(got-want)) > 0.001 {
		t.Errorf("收盘竞价里的 14:59:00 应在 %.3f 处，实际 %.3f", want, got)
	}
}

func TestAuctionAxisLeavesTheBreakBetweenTheSessions(t *testing.T) {
	axis := newAuctionAxis(auctionTestRows())
	gap := axis.xs[3] - axis.xs[2]
	if math.Abs(float64(gap-auctionBreakWidth)) > 0.0001 {
		t.Errorf("两段竞价之间应是 %.3f 的断口，实际 %.3f", auctionBreakWidth, gap)
	}
	if len(axis.breaks) != 1 {
		t.Fatalf("两段竞价之间应有一个断口标记，实际 %d 个", len(axis.breaks))
	}
	want := (axis.sessions[0].x1 + axis.sessions[1].x0) / 2
	if math.Abs(float64(axis.breaks[0]-want)) > 0.0001 {
		t.Errorf("断口应落在 %.4f，实际 %.4f", want, axis.breaks[0])
	}
}

func TestAuctionAxisLabelsTheRealClock(t *testing.T) {
	axis := newAuctionAxis(auctionTestRows())
	want := []string{"09:15", "09:17", "09:19", "09:21", "09:23", "09:25", "14:57", "14:58", "14:59", "15:00"}
	ticks := axis.ticks()
	if len(ticks) != len(want) {
		t.Fatalf("底部应有 %d 个时刻，实际 %d 个（%v）", len(want), len(ticks), auctionTickLabels(ticks))
	}
	for i, tick := range ticks {
		if tick.Label != want[i] {
			t.Errorf("第 %d 个时刻应是 %q，实际 %q", i, want[i], tick.Label)
		}
		if i > 0 && tick.At-ticks[i-1].At < auctionTickGap {
			t.Errorf("第 %d 个时刻离上一个太近，会和它叠在一起", i)
		}
	}
	// Every tick of a session stands within that session.
	for _, s := range axis.sessions {
		for _, tick := range s.ticks() {
			if tick.At < s.x0-0.0001 || tick.At > s.x1+0.0001 {
				t.Errorf("时刻 %q 跑出了它那一段", tick.Label)
			}
		}
	}
}

func TestAuctionLineBreaksBetweenTheSessions(t *testing.T) {
	rows := auctionTestRows()
	axis := newAuctionAxis(rows)
	xs, ys := axis.line(rows, chart.NewLinear(16, 17))
	if len(xs) != len(rows)+1 {
		t.Fatalf("线里应有一段断口，实际 %d 个点", len(xs))
	}
	if !math.IsNaN(float64(xs[3])) || !math.IsNaN(float64(ys[3])) {
		t.Errorf("两段竞价之间的线应当断开，实际 %v", xs[3])
	}
	if math.IsNaN(float64(xs[2])) || math.IsNaN(float64(xs[4])) {
		t.Errorf("断口只应在一处，实际 %v", xs)
	}
}

func TestAuctionAxisHoldsOneSession(t *testing.T) {
	rows := []AuctionRow{
		{Time: "09:20:00", Price: 1440},
		{Time: "09:25:00", Price: 1440},
	}
	axis := newAuctionAxis(rows)
	if len(axis.sessions) != 1 {
		t.Fatalf("一段竞价应当只有一段，实际 %d 段", len(axis.sessions))
	}
	if len(axis.breaks) != 0 {
		t.Errorf("没有断口时不该有断口标记，实际 %d 个", len(axis.breaks))
	}
	if axis.xs[0] < 0 || axis.xs[1] > 1 {
		t.Errorf("两笔应当在图内，实际 %v", axis.xs)
	}
}

// auctionTickLabels are the labels of ticks, for the failure messages.
func auctionTickLabels(ticks []chart.Tick) []string {
	out := make([]string, 0, len(ticks))
	for _, t := range ticks {
		out = append(out, t.Label)
	}
	return out
}
