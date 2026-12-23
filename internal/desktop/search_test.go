package desktop

import (
	"context"
	"errors"
	"testing"

	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

func watchlistPage() PageData {
	return PageData{
		Title:   "自选股",
		Columns: []PageColumn{{"code", "代码"}, {"name", "名称"}, {"op", "操作"}},
		Rows: []PageRow{
			{Cells: map[string]string{"code": "600519", "name": "贵州茅台"}},
			{Cells: map[string]string{"code": "000001", "name": "平安银行"}},
		},
	}
}

type fakeStockSearch struct {
	items []StockSuggestion
	err   error
	calls int
}

func (f *fakeStockSearch) SearchStocks(context.Context, string) ([]StockSuggestion, error) {
	f.calls++
	return f.items, f.err
}

func masterSuggestions() []StockSuggestion {
	return []StockSuggestion{
		{Code: "600519", Name: "贵州茅台", Exchange: "sh"},
		{Code: "000001", Name: "平安银行", Exchange: "sz"},
		{Code: "601318", Name: "中国平安", Exchange: "sh"},
		{Code: "600036", Name: "招商银行", Exchange: "sh"},
		{Code: "000858", Name: "五粮液", Exchange: "sz"},
	}
}

func TestTheSearchTakesACodeAsItIs(t *testing.T) {
	svc := &fakePages{page: watchlistPage()}
	code, err := searchStocks{pages: svc}.SearchStock(context.Background(), "600519")
	if err != nil {
		t.Fatal(err)
	}
	if code != "600519" {
		t.Fatalf("the search found %q, want %q", code, "600519")
	}
}

func TestTheSearchFindsANameInTheWatchlist(t *testing.T) {
	svc := &fakePages{page: watchlistPage()}
	code, err := searchStocks{pages: svc}.SearchStock(context.Background(), "平安银行")
	if err != nil {
		t.Fatal(err)
	}
	if code != "000001" {
		t.Fatalf("the search found %q, want %q", code, "000001")
	}
}

func TestTheSearchFindsANameThatOnlyOneStockStartsWith(t *testing.T) {
	svc := &fakePages{page: watchlistPage()}
	code, err := searchStocks{pages: svc}.SearchStock(context.Background(), "平安")
	if err != nil {
		t.Fatal(err)
	}
	if code != "000001" {
		t.Fatalf("the search found %q, want %q", code, "000001")
	}
}

func TestTheSearchSaysWhenItFindsNoStock(t *testing.T) {
	svc := &fakePages{page: watchlistPage()}
	_, err := searchStocks{pages: svc}.SearchStock(context.Background(), "不存在的股票")
	if err == nil {
		t.Fatal("the search found a stock that is not there")
	}
	if err.Error() != "未找到匹配的股票：不存在的股票" {
		t.Fatalf("the search says %q", err.Error())
	}
}

func TestTheSearchSaysWhenTheWatchlistCannotBeRead(t *testing.T) {
	svc := &fakePages{pageErr: errors.New("数据库不可用")}
	_, err := searchStocks{pages: svc}.SearchStock(context.Background(), "贵州茅台")
	if err == nil {
		t.Fatal("the search found a stock it could not look for")
	}
}

func TestTheLocalMasterRanksCodeExactBeforeNameMatches(t *testing.T) {
	items := append([]StockSuggestion{
		{Code: "000001", Name: "同名代码", Exchange: "sz"},
	}, masterSuggestions()...)
	got := rankSuggestions(items, "000001")
	if len(got) == 0 || got[0].Name != "同名代码" {
		t.Fatalf("the code-exact match is not first: %+v", got)
	}
}

func TestTheLocalMasterRanksNameExactThenPrefixThenContains(t *testing.T) {
	got := rankSuggestions(masterSuggestions(), "平安")
	want := []string{"平安银行", "中国平安"}
	if len(got) != len(want) {
		t.Fatalf("got %d matches, want %d: %+v", len(got), len(want), got)
	}
	for i, name := range want {
		if got[i].Name != name {
			t.Fatalf("match %d is %q, want %q", i, got[i].Name, name)
		}
	}
}

func TestTheLocalMasterReturnsAtMostEightSuggestions(t *testing.T) {
	items := make([]StockSuggestion, 0, 10)
	for i := 0; i < 10; i++ {
		items = append(items, StockSuggestion{Code: "60000" + string(rune('0'+i)), Name: "银行股"})
	}
	got := rankSuggestions(items, "银行")
	if len(got) != maxStockSuggestions {
		t.Fatalf("got %d suggestions, want %d", len(got), maxStockSuggestions)
	}
}

func TestTheSearchPrefersTheLocalMasterAndLeavesSeveralMatchesToThePalette(t *testing.T) {
	opened := ""
	shell.SetPaletteOpener(func(query string) { opened = query })
	defer shell.SetPaletteOpener(openCommandPalette)

	master := &fakeStockSearch{items: rankSuggestions(masterSuggestions(), "银行")}
	code, err := searchStocks{
		stocks: master,
		pages:  &fakePages{page: watchlistPage()},
	}.SearchStock(context.Background(), "银行")
	if err != nil {
		t.Fatalf("the search reported %v, want no error: the palette is the answer", err)
	}
	if code != "" {
		t.Fatalf("the search returned %q, want no code: the user has to choose", code)
	}
	if opened != "银行" {
		t.Fatalf("the palette opened with %q, want %q", opened, "银行")
	}
	if master.calls != 1 {
		t.Fatalf("the master was read %d times, want 1", master.calls)
	}
}

func TestMultipleMatchesOpenThePaletteWithTheSameQuery(t *testing.T) {
	opened := ""
	shell.SetPaletteOpener(func(query string) { opened = query })
	defer shell.SetPaletteOpener(openCommandPalette)

	master := &fakeStockSearch{items: rankSuggestions(masterSuggestions(), "银行")}
	_, _ = searchStocks{stocks: master}.SearchStock(context.Background(), "银行")
	if opened != "银行" {
		t.Fatalf("the palette opened with %q, want %q", opened, "银行")
	}
}

func TestTheSearchFallsBackToTheWatchlistWhenTheMasterHasNoAnswer(t *testing.T) {
	master := &fakeStockSearch{err: errors.New("主数据不可用")}
	code, err := searchStocks{
		stocks: master,
		pages:  &fakePages{page: watchlistPage()},
	}.SearchStock(context.Background(), "平安银行")
	if err != nil {
		t.Fatal(err)
	}
	if code != "000001" {
		t.Fatalf("the fallback found %q, want %q", code, "000001")
	}
}
