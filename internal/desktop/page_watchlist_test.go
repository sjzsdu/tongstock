package desktop

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/pkg/stockinfo"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// TestTheWatchlistPageAddsTheFiguresOfTheMaster checks that the 自选股 read
// model fills the price, the change, the amount, the market cap and the
// industry of a stock from the local securities master — without the
// network.
func TestTheWatchlistPageAddsTheFiguresOfTheMaster(t *testing.T) {
	facade := newCacheOnlyFacade(t, nil)
	seedStockMaster(t, facade)
	seedWatchlistRow(t, facade, "600519")

	page, err := facade.Page(context.Background(), PageWatchlist)
	if err != nil {
		t.Fatal(err)
	}
	row := watchlistRowOf(t, page, "600519")
	want := map[string]string{
		"price": "1688.50", "change": "+1.25%", "amount": "12345.60",
		"cap": "21000.50",
	}
	for key, value := range want {
		if row.Cells[key] != value {
			t.Errorf("the %s cell is %q, want %q", key, row.Cells[key], value)
		}
	}
	if page.DataDate != time.Now().Format(dateLayout) {
		t.Errorf("the data date is %q, want the newest update of the master", page.DataDate)
	}
}

// TestTheWatchlistPageShowsADashForWhatTheMasterDoesNotHave checks that a
// code the master does not have shows a dash, and that the page says so
// instead of inventing a figure.
func TestTheWatchlistPageShowsADashForWhatTheMasterDoesNotHave(t *testing.T) {
	facade := newCacheOnlyFacade(t, nil)
	seedStockMaster(t, facade)
	seedWatchlistRow(t, facade, "000001")

	page, err := facade.Page(context.Background(), PageWatchlist)
	if err != nil {
		t.Fatal(err)
	}
	row := watchlistRowOf(t, page, "000001")
	for _, key := range []string{"price", "change", "amount", "cap"} {
		if row.Cells[key] != "—" {
			t.Errorf("the %s cell is %q, want a dash", key, row.Cells[key])
		}
	}
	if !strings.Contains(page.Note, "1 只自选股不在本地证券主数据中") {
		t.Errorf("the page does not say what is missing; note %q", page.Note)
	}
}

// TestTheWatchlistPageShowsADashForAZeroPrice checks that a security the
// master has, but has no quote for, is not shown as 0.00 / +0.00%.
func TestTheWatchlistPageShowsADashForAZeroPrice(t *testing.T) {
	facade := newCacheOnlyFacade(t, nil)
	if err := facade.stockinfo.Upsert(stockinfo.StockInfo{
		Code: "000001", Name: "平安银行", Exchange: "sz",
		Price: 0, ChangePct: 2.5, Amount: 100, MarketCap: 200, Industry: 33,
	}); err != nil {
		t.Fatal(err)
	}
	seedWatchlistRow(t, facade, "000001")

	page, err := facade.Page(context.Background(), PageWatchlist)
	if err != nil {
		t.Fatal(err)
	}
	row := watchlistRowOf(t, page, "000001")
	if row.Cells["price"] != "—" || row.Cells["change"] != "—" {
		t.Errorf("a zero quote shows %q / %q, want — / —", row.Cells["price"], row.Cells["change"])
	}
	if row.Cells["amount"] != "100.00" {
		t.Errorf("the other figures of the master were lost: amount %q", row.Cells["amount"])
	}
	if !strings.Contains(page.Note, "1 只缺少行情") {
		t.Errorf("the page does not count the missing quote; note %q", page.Note)
	}
}

// TestTheWatchlistPageSaysWhenThereIsNoMaster checks that a master that is
// not there leaves the figures empty and the page says so.
func TestTheWatchlistPageSaysWhenThereIsNoMaster(t *testing.T) {
	facade := newCacheOnlyFacade(t, nil)
	seedWatchlistRow(t, facade, "600519")

	page, err := facade.Page(context.Background(), PageWatchlist)
	if err != nil {
		t.Fatal(err)
	}
	row := watchlistRowOf(t, page, "600519")
	if row.Cells["price"] != "—" {
		t.Errorf("the price is %q, want a dash without a master", row.Cells["price"])
	}
	if !strings.Contains(page.Note, "1 只自选股不在本地证券主数据中") {
		t.Errorf("the page does not say what is missing; note %q", page.Note)
	}
}

// TestTheWatchlistTableKeepsTheUnitsInItsHeaders checks that the unit of
// a figure lives in the header of its column, so the cell holds the
// number alone and has no reason to wrap, and that the table has no
// industry column: the master keeps the industry of a stock as a bare
// code, which tells a reader nothing.
func TestTheWatchlistTableKeepsTheUnitsInItsHeaders(t *testing.T) {
	facade := newCacheOnlyFacade(t, nil)
	seedStockMaster(t, facade)
	seedWatchlistRow(t, facade, "600519")

	page, err := facade.Page(context.Background(), PageWatchlist)
	if err != nil {
		t.Fatal(err)
	}
	labels := map[string]string{}
	for _, col := range page.Columns {
		labels[col.Key] = col.Label
	}
	for key, want := range map[string]string{
		"amount": "成交额（万元）",
		"cap":    "流通市值（亿元）",
	} {
		if labels[key] != want {
			t.Errorf("the %s header is %q, want %q", key, labels[key], want)
		}
	}
	if _, ok := labels["industry"]; ok {
		t.Errorf("the table shows the industry column %q, which no reader can make sense of", labels["industry"])
	}
}

// TestTheWatchlistNoteIsTheLastDataColumn checks that 备注 sits behind the
// figures and the date, right before what the user does with the row, while
// the price and its change stay together near the front.
func TestTheWatchlistNoteIsTheLastDataColumn(t *testing.T) {
	keys := make([]string, 0, len(watchlistColumns))
	for _, col := range watchlistColumns {
		keys = append(keys, col.Key)
	}
	want := []string{"code", "name", "group", "price", "change", "amount", "cap", "added", "note", "op"}
	if !slices.Equal(keys, want) {
		t.Fatalf("the watchlist columns are %v, want %v", keys, want)
	}
}

// TestTheWatchlistPriceTakesTheColourOfItsChange checks that 现价 is written
// in the colour of the row's 涨跌幅 — 涨红跌绿 — and that a missing price
// keeps the neutral text colour rather than being read as a move.
func TestTheWatchlistPriceTakesTheColourOfItsChange(t *testing.T) {
	cases := []struct {
		price, change string
		want          style.Color
	}{
		{"1688.50", "+1.25%", shell.PriceUp},
		{"1688.50", "-1.25%", shell.PriceDown},
		{"1688.50", "+0.00%", shell.PriceFlat},
		{"—", "—", shell.Text},
	}
	for _, tc := range cases {
		row := PageRow{Cells: map[string]string{"price": tc.price, "change": tc.change}}
		got := style.Resolve(deskPriceStyle(row)).TextColor()
		if got != tc.want {
			t.Errorf("price %q with change %q is %v, want %v", tc.price, tc.change, got, tc.want)
		}
	}
}

// seedStockMaster puts one security into the local master.
func seedStockMaster(t *testing.T, facade *Facade) {
	t.Helper()
	if err := facade.stockinfo.Upsert(stockinfo.StockInfo{
		Code: "600519", Name: "贵州茅台", Exchange: "sh",
		Price: 1688.5, ChangePct: 1.25, Amount: 12345.6, MarketCap: 21000.5,
		Industry: 33,
	}); err != nil {
		t.Fatal(err)
	}
}

// seedWatchlistRow puts one stock into the watchlist of the user.
func seedWatchlistRow(t *testing.T, facade *Facade, code string) {
	t.Helper()
	if err := facade.watchlist.Upsert(watchlist.WatchlistStock{
		Code: code, Name: "贵州茅台", Group: "核心",
	}); err != nil {
		t.Fatal(err)
	}
}

// watchlistRowOf is the row of the code, or a failure.
func watchlistRowOf(t *testing.T, page PageData, code string) PageRow {
	t.Helper()
	for _, row := range page.Rows {
		if row.Cells["code"] == code {
			return row
		}
	}
	t.Fatalf("the page has no row of %q; rows %+v", code, page.Rows)
	return PageRow{}
}
