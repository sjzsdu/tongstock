package desktop

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// chartView is the view of the K-line page of a code: the page of the
// shell is built around the code of its route.
func chartView(page shell.Page, code string) func() {
	return func() { page(code) }
}

// fakeOpener is the auxiliary window of the K-line page: it remembers the
// codes it was asked for.
type fakeOpener struct {
	codes []string
}

func (f *fakeOpener) OpenChart(code string) { f.codes = append(f.codes, code) }

func TestTheChartPageShowsTheChartAndOpensItsWindow(t *testing.T) {
	stock := sampleStock()
	opener := &fakeOpener{}

	tt := ui.NewTester(chartView(ChartPage(stock, opener), "600519"), 1280, 800)
	settle(tt)

	for _, want := range []string{"600519", "图表设置", "日K · 成交量", "在独立窗口打开"} {
		if !tt.HasText(want) {
			t.Errorf("the page does not show %q; texts %q", want, tt.Texts())
		}
	}

	// The period, the sub chart and the window of bars are the menu of
	// the settings button rather than rows of chips of their own.
	openChartSettings(t, tt)
	for _, want := range []string{"周期", "周K", "副图", "MACD", "显示", "60根", "全部"} {
		if !tt.HasText(want) {
			t.Errorf("the settings menu does not show %q; texts %q", want, tt.Texts())
		}
	}

	if err := tt.Click("在独立窗口打开"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if len(opener.codes) != 1 || opener.codes[0] != "600519" {
		t.Fatalf("the window was opened for %v, want [600519]", opener.codes)
	}
}

// TestTheChartPageWithoutACodeSaysWhereTheCodeComesFrom checks the page of
// a route without a code: the chart is reached from the detail page of a
// stock, so the page says so rather than asking for a code of its own.
func TestTheChartPageWithoutACodeSaysWhereTheCodeComesFrom(t *testing.T) {
	tt := ui.NewTester(chartView(ChartPage(sampleStock(), &fakeOpener{}), ""), 1280, 800)
	settle(tt)

	if !tt.HasText("还没有选择个股") {
		t.Fatalf("the page does not say that no stock was picked; texts %q", tt.Texts())
	}
	if !tt.HasText("K 线与指标") {
		t.Fatalf("the page does not say what it is; texts %q", tt.Texts())
	}
}

func TestTheChartPageShowsTheErrorStateWhenTheBarsCannotBeRead(t *testing.T) {
	stock := sampleStock()
	stock.barsErr = errors.New("无网络")

	tt := ui.NewTester(chartView(ChartPage(stock, &fakeOpener{}), "600519"), 1280, 800)
	settle(tt)

	if !tt.HasText("无网络") {
		t.Fatalf("the page shows no error; texts %q", tt.Texts())
	}
	if !tt.HasText("重试") {
		t.Fatalf("the page offers no retry; texts %q", tt.Texts())
	}
}

func TestTheAuxiliaryWindowIsOpenedOnlyOnce(t *testing.T) {
	windows := &fakeWindowFactory{}
	aux := newAuxChartWindow(sampleStock(), windows.open)

	aux.OpenChart("600519")
	aux.OpenChart("000001")

	if windows.made != 1 {
		t.Fatalf("the page made %d windows, want 1", windows.made)
	}
	if windows.shown != 2 {
		t.Fatalf("the window was shown %d times, want 2", windows.shown)
	}
	if aux.code.Peek() != "000001" {
		t.Fatalf("the window shows %q, want %q", aux.code.Peek(), "000001")
	}
}

// TestTheChartPageTellsHowToUseIt checks that the page says what the
// mouse and the keys do, as the tooltip of the tip above the chart: a
// chart that says nothing leaves the user guessing what it is, and the
// tip takes no line of its own.
func TestTheChartPageTellsHowToUseIt(t *testing.T) {
	tt := ui.NewTester(chartView(ChartPage(sampleStock(), &fakeOpener{}), "600519"), 1280, 800)
	settle(tt)

	if !tt.HasText("操作提示") {
		t.Fatalf("the page does not offer the tip; texts %q", tt.Texts())
	}
	if err := tt.Hover("操作提示"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	settle(tt)
	for _, want := range []string{"滚轮缩放", "拖动平移", "悬停查看十字光标", "←/→ 移动", "Esc 取消", "按钮回到最新"} {
		if !tt.HasText(want) {
			t.Errorf("the tip does not say %q; texts %q", want, tt.Texts())
		}
	}
}

// TestTheChartPageShowsEveryPeriodAtTheWidthOfASmallWindow checks that
// every period is inside a window of 960: the settings menu opens over
// the page with room to spare instead of sliding out of sight.
func TestTheChartPageShowsEveryPeriodAtTheWidthOfASmallWindow(t *testing.T) {
	const width = 960
	tt := ui.NewTester(chartView(ChartPage(sampleStock(), &fakeOpener{}), "600519"), width, 800)
	settle(tt)
	openChartSettings(t, tt)

	for _, item := range chartPeriods {
		label := item.label
		rect, ok := tt.Find(label)
		if !ok {
			t.Fatalf("the page does not show the period %q; texts %q", label, tt.Texts())
		}
		if rect.X < 0 || rect.X+rect.W > width {
			t.Errorf("the period %q is at %v, outside the window of %d", label, rect, width)
		}
		t.Logf("the period %q is at x=%v..%v", label, rect.X, rect.X+rect.W)
	}
}

// TestTheChartPageKeepsEveryPeriodInReachInANarrowWindow checks the menu
// itself: in a window too narrow for the chips of old, the settings
// still open and the last of the periods is still to be chosen.
func TestTheChartPageKeepsEveryPeriodInReachInANarrowWindow(t *testing.T) {
	const width = 420
	tt := ui.NewTester(chartView(ChartPage(sampleStock(), &fakeOpener{}), "600519"), width, 800)
	settle(tt)
	openChartSettings(t, tt)

	for _, item := range chartPeriods {
		label := item.label
		rect, ok := tt.Find(label)
		if !ok {
			t.Fatalf("the page does not show the period %q; texts %q", label, tt.Texts())
		}
		if rect.X < 0 || rect.X+rect.W > width {
			t.Errorf("the period %q is at %v, outside the window of %d", label, rect, width)
		}
	}
}

// TestTheChartPageSaysWhatTheSubChartDrawsInATip checks that the note of
// the sub chart is the tooltip of the settings it holds, where it says
// what the lines drawn are without squeezing the row.
func TestTheChartPageSaysWhatTheSubChartDrawsInATip(t *testing.T) {
	tt := ui.NewTester(chartView(ChartPage(sampleStock(), &fakeOpener{}), "600519"), 1280, 800)
	settle(tt)

	const settings = "日K · 成交量"
	if !tt.HasText(settings) {
		t.Fatalf("the page does not say its settings; texts %q", tt.Texts())
	}
	if err := tt.Hover(settings); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	settle(tt)

	const note = "柱 成交量 · 线 5日 / 10日 均量"
	if !tt.HasText(note) {
		t.Fatalf("the page does not say what the sub chart draws; texts %q", tt.Texts())
	}
}

// TestTheChartPageShowsTheSummaryAboveTheChart checks the row above the
// chart: the close of the newest bar, how far it moved, what was traded
// in it, and how many of the bars the window holds.
func TestTheChartPageShowsTheSummaryAboveTheChart(t *testing.T) {
	tt := ui.NewTester(chartView(ChartPage(sampleStock(), &fakeOpener{}), "600519"), 1280, 800)
	settle(tt)

	for _, want := range []string{"最新收盘 1452.00", "涨跌幅 +0.97%", "成交量 2.84 万手", "显示 3/3 根"} {
		if !tt.HasText(want) {
			t.Errorf("the page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

// TestTheSummaryOfTheBars reads the newest bar of a series and the
// window of bars the chart holds: a dash where there is no bar, the
// close and the move where there is one.
func TestTheSummaryOfTheBars(t *testing.T) {
	t.Run("no bars", func(t *testing.T) {
		got := chartSummaryOf(KlineSeries{}, newChartZoom())
		if got.price != "—" || got.change != "—" || got.volume != "—" || got.span != "显示 —" {
			t.Fatalf("the summary of an empty series = %+v, want a dash everywhere", got)
		}
		if got.dir != 0 {
			t.Errorf("the summary of an empty series has the direction %d, want none", got.dir)
		}
	})

	t.Run("the newest bar", func(t *testing.T) {
		got := chartSummaryOf(sampleStock().bars, newChartZoom())
		if got.price != "1452.00" {
			t.Errorf("the price = %q, want 1452.00", got.price)
		}
		if got.change != "+0.97%" {
			t.Errorf("the change = %q, want +0.97%%", got.change)
		}
		if got.volume != "2.84 万手" {
			t.Errorf("the volume = %q, want 2.84 万手", got.volume)
		}
		if got.span != "显示 3/3 根" {
			t.Errorf("the window = %q, want 显示 3/3 根", got.span)
		}
		if got.dir != 1 {
			t.Errorf("the direction = %d, want 1 (the bar rose)", got.dir)
		}
	})

	t.Run("a falling bar", func(t *testing.T) {
		series := KlineSeries{Points: []KlinePoint{{Close: 100}, {Close: 98}}}
		got := chartSummaryOf(series, newChartZoom())
		if got.change != "-2.00%" {
			t.Errorf("the change = %q, want -2.00%%", got.change)
		}
		if got.dir != -1 {
			t.Errorf("the direction = %d, want -1 (the bar fell)", got.dir)
		}
	})

	t.Run("a window of its own", func(t *testing.T) {
		points := make([]KlinePoint, 0, 30)
		for i := 0; i < 30; i++ {
			points = append(points, KlinePoint{Close: 10})
		}
		zoom := newChartZoom()
		zoom.span.Set(20)
		got := chartSummaryOf(KlineSeries{Points: points}, zoom)
		if got.span != "显示 20/30 根" {
			t.Errorf("the window = %q, want 显示 20/30 根", got.span)
		}
	})
}
