package desktop

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// historyView is the view of 个股浏览历史: the page of the shell, which has
// no code of its own.
func historyView(page shell.Page) func() {
	return func() { page("") }
}

// historyService is what 个股浏览历史 reads: the local search the page opens
// a stock with, and the quote of each stock it lists. suggestions is what
// any name answers with, when the test has a search of its own; otherwise
// the master names the codes of names.
type historyService struct {
	suggestions []StockSuggestion
	names       map[string]string
	quotes      map[string]StockDetail
}

func (s *historyService) SearchStocks(_ context.Context, query string) ([]StockSuggestion, error) {
	query = strings.TrimSpace(query)
	if s.suggestions != nil {
		return s.suggestions, nil
	}
	if name, ok := s.names[query]; ok {
		return []StockSuggestion{{Code: query, Name: name}}, nil
	}
	return nil, nil
}

func (s *historyService) StockQuote(_ context.Context, code string) (StockDetail, error) {
	if detail, ok := s.quotes[code]; ok {
		return detail, nil
	}
	return StockDetail{}, errors.New("没有这只股票的行情")
}

// saveHistoryVisits writes the visits the page lists, with the temp state
// the tests share.
func saveHistoryVisits(t *testing.T, visits ...RecentVisit) {
	t.Helper()
	useTempUIState(t)
	saveUIState(UIState{Version: uiStateVersion, Visits: visits})
}

// visitAt is a minute of the day the visits of a test were made.
func visitAt(day, hour, minute int) time.Time {
	return time.Date(2026, 12, day, hour, minute, 0, 0, time.Local)
}

// TestTheHistoryPageListsTheStocksViewedLately checks the table of the
// page: the stocks the user opened, newest first, and none that is not a
// stock behind it.
func TestTheHistoryPageListsTheStocksViewedLately(t *testing.T) {
	historyViewSignal.Set(historyViewTable)
	saveHistoryVisits(t,
		RecentVisit{Route: shell.RouteChartOf, Code: "600519", At: visitAt(20, 15, 4)},
		RecentVisit{Route: shell.RouteStock, Code: "600036", At: visitAt(19, 9, 32)},
		RecentVisit{Route: shell.RouteToday, At: visitAt(19, 9, 0)},
	)

	var routes []string
	navigate := func(path string) { routes = append(routes, path) }
	tt := ui.NewTester(historyView(HistoryPage(&historyService{}, navigate)), 1280, 800)
	settle(tt)
	settleUntil(tt, func() bool { return tt.HasText("2026-12-20 15:04") })

	for _, want := range []string{"600519", "600036", "2026-12-20 15:04", "2026-12-19 09:32", "共 2 只"} {
		if !tt.HasText(want) {
			t.Errorf("the page does not show %q; texts %q", want, tt.Texts())
		}
	}
	newest, okNewest := tt.Find("600519")
	older, okOlder := tt.Find("600036")
	if !okNewest || !okOlder {
		t.Fatalf("the table does not show both stocks; texts %q", tt.Texts())
	}
	if newest.Y > older.Y {
		t.Errorf("the stocks are not newest first: 600519 at %v, 600036 at %v", newest, older)
	}

	if err := tt.Click("600036"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(routes) != 1 || routes[0] != shell.StockPath("600036") {
		t.Fatalf("the row went to %v, want [%s]", routes, shell.StockPath("600036"))
	}
}

// TestTheHistoryPageShowsTheCardsView checks the other view: the switch
// draws the same stocks as cards, with the name, the price and the move
// the page reads for them.
func TestTheHistoryPageShowsTheCardsView(t *testing.T) {
	historyViewSignal.Set(historyViewTable)
	t.Cleanup(func() { historyViewSignal.Set(historyViewTable) })
	saveHistoryVisits(t,
		RecentVisit{Route: shell.RouteStock, Code: "600519", At: visitAt(20, 15, 4)},
		RecentVisit{Route: shell.RouteStock, Code: "600036", At: visitAt(19, 9, 32)},
	)
	svc := &historyService{
		names: map[string]string{"600519": "贵州茅台"},
		quotes: map[string]StockDetail{
			"600519": {Code: "600519", Price: 1452, ChangePct: 0.97},
		},
	}

	var routes []string
	navigate := func(path string) { routes = append(routes, path) }
	tt := ui.NewTester(historyView(HistoryPage(svc, navigate)), 1280, 800)
	settle(tt)
	settleUntil(tt, func() bool { return tt.HasText("贵州茅台") })

	if err := tt.Click("卡片"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	for _, want := range []string{"贵州茅台", "1452.00", "+0.97%", "12-20 15:04", "600036", "12-19 09:32"} {
		if !tt.HasText(want) {
			t.Errorf("the cards do not show %q; texts %q", want, tt.Texts())
		}
	}

	if err := tt.Click("浏览记录 600519"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(routes) != 1 || routes[0] != shell.StockPath("600519") {
		t.Fatalf("the card went to %v, want [%s]", routes, shell.StockPath("600519"))
	}
}

// TestTheHistoryPageOpensTheStockOfItsSearch checks the search box of the
// page: a code and a name both open the detail page of the stock, not its
// chart and not a page of the search.
func TestTheHistoryPageOpensTheStockOfItsSearch(t *testing.T) {
	cases := []struct {
		query string
		want  string
	}{
		{"000001", shell.StockPath("000001")},
		{"茅台", shell.StockPath("600519")},
	}
	for _, c := range cases {
		t.Run(c.query, func(t *testing.T) {
			useTempUIState(t)
			svc := &historyService{suggestions: []StockSuggestion{{Code: "600519", Name: "贵州茅台"}}}
			var routes []string
			navigate := func(path string) { routes = append(routes, path) }

			tt := ui.NewTester(historyView(HistoryPage(svc, navigate)), 1280, 800)
			settle(tt)
			if err := tt.Focus("搜索个股"); err != nil {
				t.Fatal(err)
			}
			tt.Type(c.query)
			tt.KeyPress(0, ui.KeyEnter)
			settle(tt)

			if len(routes) != 1 || routes[0] != c.want {
				t.Fatalf("the search of %q went to %v, want [%s]", c.query, routes, c.want)
			}
		})
	}
}

// TestTheHistoryPageOffersTheStocksANameNames checks a name several stocks
// answer: the page offers them, and the one the user picks opens its
// detail page.
func TestTheHistoryPageOffersTheStocksANameNames(t *testing.T) {
	useTempUIState(t)
	svc := &historyService{suggestions: []StockSuggestion{
		{Code: "600036", Name: "招商银行"},
		{Code: "601398", Name: "工商银行"},
	}}
	var routes []string
	navigate := func(path string) { routes = append(routes, path) }

	tt := ui.NewTester(historyView(HistoryPage(svc, navigate)), 1280, 800)
	settle(tt)
	if err := tt.Focus("搜索个股"); err != nil {
		t.Fatal(err)
	}
	tt.Type("银行")
	tt.KeyPress(0, ui.KeyEnter)
	settle(tt)

	for _, want := range []string{"选择个股", "600036 招商银行", "601398 工商银行"} {
		if !tt.HasText(want) {
			t.Errorf("the page does not offer %q; texts %q", want, tt.Texts())
		}
	}
	if err := tt.Click("601398 工商银行"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(routes) != 1 || routes[0] != shell.StockPath("601398") {
		t.Fatalf("the page went to %v, want [%s]", routes, shell.StockPath("601398"))
	}
}

// TestTheHistoryPageSaysWhenANameNamesNoStock checks that a name the master
// does not know says so beside the search box.
func TestTheHistoryPageSaysWhenANameNamesNoStock(t *testing.T) {
	useTempUIState(t)
	var routes []string
	navigate := func(path string) { routes = append(routes, path) }

	tt := ui.NewTester(historyView(HistoryPage(&historyService{}, navigate)), 1280, 800)
	settle(tt)
	if err := tt.Focus("搜索个股"); err != nil {
		t.Fatal(err)
	}
	tt.Type("不存在")
	tt.KeyPress(0, ui.KeyEnter)
	settle(tt)

	if !tt.HasText("未找到匹配的股票：不存在") {
		t.Fatalf("the page does not say the search failed; texts %q", tt.Texts())
	}
	if len(routes) != 0 {
		t.Fatalf("the page went to %v, want nowhere", routes)
	}
}

// TestTheHistoryPageWithoutAVisitOffersTheWayOut checks the empty state: it
// says what the page is for and where a stock is picked, rather than
// showing an empty table.
func TestTheHistoryPageWithoutAVisitOffersTheWayOut(t *testing.T) {
	historyViewSignal.Set(historyViewTable)
	useTempUIState(t)
	var routes []string
	navigate := func(path string) { routes = append(routes, path) }

	tt := ui.NewTester(historyView(HistoryPage(&historyService{}, navigate)), 1280, 800)
	settle(tt)

	if !tt.HasText("还没有浏览记录") {
		t.Fatalf("the page does not say it is empty; texts %q", tt.Texts())
	}
	if err := tt.Click("去自选股"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(routes) != 1 || routes[0] != shell.RouteWatchlist {
		t.Fatalf("the page went to %v, want [%s]", routes, shell.RouteWatchlist)
	}
}

// TestHistoryStocksKeepsTheNewestVisitOfEachStock checks what the page
// takes from the visits: the stocks behind a stock route, each once, at the
// newest visit, newest first.
func TestHistoryStocksKeepsTheNewestVisitOfEachStock(t *testing.T) {
	saveHistoryVisits(t,
		RecentVisit{Route: shell.RouteStock, Code: "600519", At: visitAt(19, 10, 0)},
		RecentVisit{Route: shell.RouteChartOf, Code: "600519", At: visitAt(20, 15, 4)},
		RecentVisit{Route: shell.RouteStock, Code: "600036", At: visitAt(19, 9, 32)},
		RecentVisit{Route: shell.RouteToday, At: visitAt(21, 9, 0)},
		RecentVisit{Route: shell.RouteStock, Code: "  ", At: visitAt(21, 9, 30)},
	)

	got := historyStocks()
	if len(got) != 2 {
		t.Fatalf("got %d stocks, want 2: %+v", len(got), got)
	}
	if got[0].Code != "600519" || !got[0].At.Equal(visitAt(20, 15, 4)) {
		t.Errorf("the first stock is %+v, want 600519 at its newest visit", got[0])
	}
	if got[1].Code != "600036" {
		t.Errorf("the second stock is %+v, want 600036", got[1])
	}
}
