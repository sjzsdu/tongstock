package desktop

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

func newPaletteSignals(query string) *commandPalette {
	return &commandPalette{
		open:     ui.NewSignal(false),
		query:    ui.NewSignal(query),
		deferred: ui.NewSignal(query),
		selected: ui.NewSignal(0),
	}
}

func TestPaletteFiltersRowsByTitleCodeAndRoute(t *testing.T) {
	items := []PaletteItem{
		{Title: "平安银行 · 000001", Code: "000001", Kind: "stock"},
		{Title: "自选股", Detail: "/watchlist", Route: "/watchlist", Kind: "route"},
		{Title: "贵州茅台 · 600519", Code: "600519", Kind: "stock"},
	}
	got := filterPaletteItems(items, "平安")
	if len(got) != 1 || got[0].Code != "000001" {
		t.Fatalf("the 平安 filter got %+v", got)
	}
	got = filterPaletteItems(items, "watchlist")
	if len(got) != 1 || got[0].Route != "/watchlist" {
		t.Fatalf("the route filter got %+v", got)
	}
	got = filterPaletteItems(items, "600519")
	if len(got) != 1 || got[0].Code != "600519" {
		t.Fatalf("the code filter got %+v", got)
	}
}

func TestPaletteEmptyInputShowsRecentVisitsAndCommonRoutes(t *testing.T) {
	useTempUIState(t)
	at := time.Date(2026, 12, 19, 9, 30, 0, 0, time.UTC)
	if err := writeUIState(UIState{Version: uiStateVersion, Visits: []RecentVisit{
		{Route: "/stock/600519", Code: "600519", At: at},
	}}); err != nil {
		t.Fatal(err)
	}

	p := newPaletteSignals("")
	groups := p.groups()
	if len(groups) != 2 {
		t.Fatalf("got %d groups, want 2: %+v", len(groups), groups)
	}
	if groups[0].Title != "最近访问" || len(groups[0].Items) != 1 {
		t.Fatalf("the recent group is wrong: %+v", groups[0])
	}
	if groups[0].Items[0].Title != "个股详情 · 600519" {
		t.Fatalf("the recent title is %q", groups[0].Items[0].Title)
	}
	if groups[1].Title != "前往" || len(groups[1].Items) != len(commonRoutes(shell.NavItems())) {
		t.Fatalf("the common routes are wrong: %+v", groups[1])
	}
}

func TestPaletteTypedInputSearchesAllRoutesAndRecentVisits(t *testing.T) {
	useTempUIState(t)
	if err := writeUIState(UIState{Version: uiStateVersion, Visits: []RecentVisit{
		{Route: "/stock/600519", Code: "600519", At: time.Date(2026, 12, 19, 9, 30, 0, 0, time.UTC)},
	}}); err != nil {
		t.Fatal(err)
	}
	p := newPaletteSignals("个股详情")
	groups := p.groups()
	if len(groups) != 2 || groups[0].Title != "前往" || groups[1].Title != "最近访问" {
		t.Fatalf("typed groups are wrong: %+v", groups)
	}
	if len(groups[0].Items) != 0 {
		t.Fatalf("the route group has unrelated rows: %+v", groups[0].Items)
	}
	if len(groups[1].Items) != 1 || groups[1].Items[0].Code != "600519" {
		t.Fatalf("the recent group did not filter: %+v", groups[1].Items)
	}
}

func TestPaletteStockRowsCarryTheCode(t *testing.T) {
	p := newPaletteSignals("平安")
	got := p.stockItems([]shell.StockResult{
		{Code: "000001", Name: "平安银行", Meta: "sz"},
		{Code: "600519", Name: "贵州茅台", Meta: "sh"},
	})
	if len(got) != 1 || got[0].Code != "000001" || got[0].Kind != "stock" {
		t.Fatalf("the stock rows are wrong: %+v", got)
	}
}

func TestCommandPaletteOpensWithShortcut(t *testing.T) {
	useTempUIState(t)
	s := shell.New(shell.Options{})
	tt := ui.NewTester(s.View(), 1280, 800)
	settle(tt)

	tt.KeyPress(ui.Cmd, ui.KeyK)
	settle(tt)

	if !tt.HasText("搜索命令、股票或页面") {
		t.Fatalf("the command palette did not open; texts %q", tt.Texts())
	}
	if !tt.HasText("最近访问") || !tt.HasText("前往") {
		t.Fatalf("the palette did not show its empty-input groups; texts %q", tt.Texts())
	}
}
