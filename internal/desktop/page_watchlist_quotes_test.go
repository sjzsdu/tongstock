package desktop

import (
	"context"
	"encoding/json"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/app/stockdata"
	"github.com/sjzsdu/tongstock/pkg/stockinfo"
	"github.com/sjzsdu/tongstock/pkg/tdx/protocol"
)

// seedQuote puts one quote in the local snapshot: what the page's live refresh
// writes and every reader then shares.
func seedQuote(t *testing.T, facade *Facade, code string, item map[string]any, asOf time.Time) {
	t.Helper()
	payload, err := json.Marshal(item)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := facade.engine.Storage.DB().Exec(
		`INSERT INTO quote_snapshot(code,payload,source_updated_at,updated_at) VALUES(?,?,?,?)
		 ON CONFLICT(code) DO UPDATE SET payload=excluded.payload, source_updated_at=excluded.source_updated_at`,
		code, string(payload), asOf.Unix(), asOf.Unix()); err != nil {
		t.Fatal(err)
	}
}

// TestTheWatchlistPageShowsTheLiveQuoteOverTheMaster checks that the figures the
// market last gave stand over the ones the last full sync wrote into the master:
// the price, the change and the amount are the quote's, and the market cap
// follows the live price through the shares the master keeps.
func TestTheWatchlistPageShowsTheLiveQuoteOverTheMaster(t *testing.T) {
	facade := newCacheOnlyFacade(t, nil)
	if err := facade.stockinfo.Upsert(stockinfo.StockInfo{
		Code: "600519", Name: "贵州茅台", Exchange: "sh",
		Price: 1688.5, ChangePct: 1.25, Amount: 1000, MarketCap: 21000,
		LiuTongGuBen: 125619.78,
	}); err != nil {
		t.Fatal(err)
	}
	seedWatchlistRow(t, facade, "600519")
	asOf := time.Now().Add(-2 * time.Second)
	seedQuote(t, facade, "600519", map[string]any{
		"Code": "600519", "Price": 1701.0, "LastClose": 1688.5, "Amount": 8888,
	}, asOf)

	page, err := facade.Page(context.Background(), PageWatchlist)
	if err != nil {
		t.Fatal(err)
	}
	row := watchlistRowOf(t, page, "600519")
	want := map[string]string{
		"price": "1701.00", "change": "+0.74%", "amount": "8888.00",
	}
	for key, value := range want {
		if row.Cells[key] != value {
			t.Errorf("the %s cell is %q, want the quote's %q", key, row.Cells[key], value)
		}
	}
	// 125619.78 万股 × 1701.00 元 = 21367.92 亿元: the cap moves with the price.
	if got := row.Cells["cap"]; got != "21367.92" {
		t.Errorf("the cap is %q, want the float shares at the live price", got)
	}
}

// TestTheWatchlistPageKeepsTheMasterWhenTheQuoteIsMissing checks that a row the
// snapshot has no quote for still shows the master's figures, so a page that has
// not been refreshed yet is not empty.
func TestTheWatchlistPageKeepsTheMasterWhenTheQuoteIsMissing(t *testing.T) {
	facade := newCacheOnlyFacade(t, nil)
	seedStockMaster(t, facade)
	seedWatchlistRow(t, facade, "600519")

	page, err := facade.Page(context.Background(), PageWatchlist)
	if err != nil {
		t.Fatal(err)
	}
	row := watchlistRowOf(t, page, "600519")
	if row.Cells["price"] != "1688.50" || row.Cells["change"] != "+1.25%" {
		t.Errorf("the row is %q / %q, want the master's figures", row.Cells["price"], row.Cells["change"])
	}
}

// TestTheOfflineWatchlistSaysTheQuotesComeFromTheSnapshot checks that an app
// without a market answers the page's refresh with Offline instead of waiting on
// a socket, so the page says where the figures come from rather than reporting a
// failure.
func TestTheOfflineWatchlistSaysTheQuotesComeFromTheSnapshot(t *testing.T) {
	facade := newCacheOnlyFacade(t, nil)
	seedWatchlistRow(t, facade, "600519")

	result, err := facade.RefreshWatchlistQuotes(context.Background())
	if err != nil {
		t.Fatalf("a cache-only app failed the refresh: %v", err)
	}
	if !result.Offline {
		t.Errorf("the answer is %+v, want Offline", result)
	}
}

// TestTheQuoteNoteSaysWhenTheMarketAnswered checks the line under the title of
// the page: the clock of the market's answer, how many rows it covered, the
// cadence while the market trades, and where the figures come from when there
// is no market to ask.
func TestTheQuoteNoteSaysWhenTheMarketAnswered(t *testing.T) {
	// A weekday inside the session, so the cadence is said. The clock is the
	// China one the note is judged on, whatever the machine's zone is.
	session := time.Date(2026, 12, 29, 10, 30, 0, 0, chinaTime)
	asOf := session.Add(-2 * time.Second)
	if got, want := quotesNoteOf(QuotesRefresh{Refreshed: 3, AsOf: asOf}, session),
		"行情 "+asOf.Format("15:04:05")+" · 已更新 3 只（每 5 秒刷新）"; got != want {
		t.Errorf("the note is %q, want %q", got, want)
	}
	if got, want := quotesNoteOf(QuotesRefresh{Refreshed: 2, Failed: 1, AsOf: asOf}, session),
		"行情 "+asOf.Format("15:04:05")+" · 已更新 2 只 · 1 只未取到（每 5 秒刷新）"; got != want {
		t.Errorf("the note is %q, want %q", got, want)
	}
	// After the close there is nothing newer to ask for: no cadence is said.
	closed := time.Date(2026, 12, 29, 20, 0, 0, 0, chinaTime)
	if got, want := quotesNoteOf(QuotesRefresh{Refreshed: 3, AsOf: asOf}, closed),
		"行情 "+asOf.Format("15:04:05")+" · 已更新 3 只"; got != want {
		t.Errorf("the closing note is %q, want %q", got, want)
	}
	if got := quotesNoteOf(QuotesRefresh{Offline: true}, session); got != "离线 · 行情取自本地快照" {
		t.Errorf("the offline note is %q", got)
	}
}

// fakeQuoteRefresh answers the page's live refresh without a market.
type fakeQuoteRefresh struct {
	result QuotesRefresh
	err    error
	calls  atomic.Int32
}

func (f *fakeQuoteRefresh) RefreshWatchlistQuotes(context.Context) (QuotesRefresh, error) {
	f.calls.Add(1)
	return f.result, f.err
}

// TestStartLiveQuotesAsksTheMarketAsThePageOpens checks that opening the page is
// enough to make it ask for the figures — no waiting for the first tick, no
// manual refresh — and that the rows are read again behind the note the market's
// answer produced. The page is closed at the end of the test, which is what ends
// the asking.
func TestStartLiveQuotesAsksTheMarketAsThePageOpens(t *testing.T) {
	note := ui.NewSignal("")
	asked := make(chan struct{}, 1)
	svc := &fakeQuoteRefresh{result: QuotesRefresh{Refreshed: 2, AsOf: time.Now(), Changed: true}}
	tt := ui.NewTester(func() {
		ui.Column().Children(func() {
			startLiveQuotes(svc, note, func() {
				select {
				case asked <- struct{}{}:
				default:
				}
			})
		})
	}, 800, 600)
	t.Cleanup(tt.Close)
	for {
		select {
		case <-asked:
			if svc.calls.Load() == 0 {
				t.Fatal("the page opening did not call the quote service")
			}
			// The note is written on the window's thread, behind the reload
			// that the refresh posted: one frame shows it.
			tt.Frame()
			if got := note.Get(); !strings.HasPrefix(got, "行情 ") {
				t.Errorf("the note is %q, want the clock of the market's answer", got)
			}
			return
		case <-time.After(3 * time.Second):
			t.Fatal("the page opening did not ask the market")
		default:
			tt.Frame()
			time.Sleep(10 * time.Millisecond)
		}
	}
}

// TestQuotesChangedOnlyWhenFiguresMove checks the test the page uses to decide
// whether a tick has to read its rows again: the same price, close and amount
// leave the rows alone, and any of them moving, or a code the earlier read did
// not have, asks for them again.
func TestQuotesChangedOnlyWhenFiguresMove(t *testing.T) {
	before := map[string]stockdata.QuoteRecord{
		"600519": {Quote: &protocol.QuoteItem{Code: "600519", Price: 1527, LastClose: 1500, Amount: 197455.62}},
	}
	if quotesChanged(before, before) {
		t.Fatal("the same figures were reported as changed")
	}
	moved := map[string]stockdata.QuoteRecord{
		"600519": {Quote: &protocol.QuoteItem{Code: "600519", Price: 1528, LastClose: 1500, Amount: 197455.62}},
	}
	if !quotesChanged(before, moved) {
		t.Error("a moved price was reported as unchanged")
	}
	fresh := map[string]stockdata.QuoteRecord{
		"600519": {Quote: &protocol.QuoteItem{Code: "600519", Price: 1527, LastClose: 1500, Amount: 197455.62}},
		"000001": {Quote: &protocol.QuoteItem{Code: "000001", Price: 11.99, LastClose: 12.1, Amount: 88120.4}},
	}
	if !quotesChanged(before, fresh) {
		t.Error("a code without an earlier read was reported as unchanged")
	}
}
