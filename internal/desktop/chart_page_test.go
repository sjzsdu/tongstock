package desktop

import (
	"errors"
	"strings"
	"testing"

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

	tt := ui.NewTester(chartView(ChartPage(stock, opener, nil), "600519"), 1280, 800)
	settle(tt)

	for _, want := range []string{"600519", "日K", "周K", "在独立窗口打开", "成交量"} {
		if !tt.HasText(want) {
			t.Errorf("the page does not show %q; texts %q", want, tt.Texts())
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

func TestTheChartPageWithoutACodeAsksForOne(t *testing.T) {
	tt := ui.NewTester(chartView(ChartPage(sampleStock(), &fakeOpener{}, nil), ""), 1280, 800)
	settle(tt)

	if !tt.HasText("输入代码查看 K 线。") {
		t.Fatalf("the page does not ask for a code; texts %q", tt.Texts())
	}
}

func TestTheChartPageGoesToTheCodeOfItsInput(t *testing.T) {
	var routes []string
	navigate := func(path string) { routes = append(routes, path) }

	tt := ui.NewTester(chartView(ChartPage(sampleStock(), &fakeOpener{}, navigate), "600519"), 1280, 800)
	settle(tt)

	if err := tt.Focus("K线代码"); err != nil {
		t.Fatal(err)
	}
	tt.Type("000001")
	tt.KeyPress(0, ui.KeyEnter)
	settle(tt)

	if len(routes) != 1 || routes[0] != "/chart/000001" {
		t.Fatalf("the page went to %v, want [/chart/000001]", routes)
	}
}

func TestTheChartPageShowsTheErrorStateWhenTheBarsCannotBeRead(t *testing.T) {
	stock := sampleStock()
	stock.barsErr = errors.New("无网络")

	tt := ui.NewTester(chartView(ChartPage(stock, &fakeOpener{}, nil), "600519"), 1280, 800)
	settle(tt)

	if !tt.HasText("读取 K 线失败：无网络") {
		t.Fatalf("the page shows no error; texts %q", tt.Texts())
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
	// A window that is reused carries the code it shows now, not the one
	// it was opened with.
	want := []string{"TongStock · K 线 600519", "TongStock · K 线 000001"}
	if strings.Join(windows.last.titles, "|") != strings.Join(want, "|") {
		t.Fatalf("the window was named %q, want %q", windows.last.titles, want)
	}
}
