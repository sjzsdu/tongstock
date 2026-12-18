package desktop

import (
	"context"
	"errors"
	"testing"
)

func watchlistPage() PageData {
	return PageData{
		Title:   "自选股",
		Columns: []PageColumn{{"code", "代码"}, {"name", "名称"}},
		Rows: []PageRow{
			{Cells: map[string]string{"code": "600519", "name": "贵州茅台"}},
			{Cells: map[string]string{"code": "000001", "name": "平安银行"}},
		},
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
