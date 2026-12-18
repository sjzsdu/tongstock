package shell

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestStockPathAndChartPathAreTheRoutesOfAStock(t *testing.T) {
	if got := StockPath("600519"); got != "/stock/600519" {
		t.Errorf("StockPath = %q, want %q", got, "/stock/600519")
	}
	if got := ChartPath("600519"); got != "/chart/600519" {
		t.Errorf("ChartPath = %q, want %q", got, "/chart/600519")
	}
}

func TestTheSearchErrorShowsBesideTheSearchBox(t *testing.T) {
	s := New(Options{Backend: newFakeBackend()})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	s.SetSearchError("未找到匹配的股票：平安")
	settle(tt)

	if !tt.HasText("未找到匹配的股票：平安") {
		t.Fatalf("the search box shows no error; texts %q", tt.Texts())
	}
}
