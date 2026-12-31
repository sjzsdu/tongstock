package desktop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/app/stockdata"
)

// quoteFloor is the shortest interval between two upstream quote calls the
// pages can ask for: a page that opens just behind another — or the same page
// asking twice as it rebuilds — shares one call instead of asking the market
// twice. It is shorter than the poll interval of 自选股, so a page that stays
// open still gets the market's answer on every tick.
const quoteFloor = 3 * time.Second

// quoteTimeout bounds one upstream call, so a page that cannot reach the market
// says so instead of waiting on a socket forever.
const quoteTimeout = 10 * time.Second

// QuotesRefresh is what one live refresh of the watchlist's quotes did. The
// page turns it into the line under its title, so the figures on screen are
// never silently stale: they say when the market gave them.
type QuotesRefresh struct {
	// Refreshed is how many codes now carry the market's figures.
	Refreshed int
	// Failed is how many the upstream had no usable quote for: their rows
	// keep the figures they showed.
	Failed int
	// AsOf is when the market answered, zero where it did not.
	AsOf time.Time
	// Changed says the figures the rows show are not the ones they showed
	// before this refresh. A tick that found the market saying the same
	// thing leaves the page alone instead of reading its rows again.
	Changed bool
	// Offline says the app runs on the local snapshot: nothing was asked,
	// and the rows show what the store has.
	Offline bool
}

// RefreshWatchlistQuotes refreshes the realtime quotes of the stocks the 自选股
// page shows: the watchlist's own codes, in one upstream call, recorded in the
// local quote snapshot the rows are read from. The next read of the page — the
// one this refresh triggers — therefore shows the market's figures rather than
// the ones the last full sync left behind.
//
// It is what makes the page live on entry: the page asks as it opens, and keeps
// asking while it stays open and the market trades.
func (f *Facade) RefreshWatchlistQuotes(ctx context.Context) (QuotesRefresh, error) {
	if f.watchlist == nil {
		return QuotesRefresh{}, fmt.Errorf("自选股不可用")
	}
	stocks, err := f.watchlist.GetAll()
	if err != nil {
		return QuotesRefresh{}, fmt.Errorf("读取自选股失败: %w", err)
	}
	codes := make([]string, 0, len(stocks))
	for _, stock := range stocks {
		// The store keeps whatever was typed; the market wants the bare code.
		if code, err := normalizeStockCode(stock.Code); err == nil {
			codes = append(codes, code)
		}
	}
	return f.refreshQuotes(ctx, codes)
}

// refreshQuotes refreshes one set of codes and records the answer in the quote
// snapshot shared by every page. Only an identical set asked again inside the
// floor reuses the previous call: another page may show different stocks.
func (f *Facade) refreshQuotes(ctx context.Context, codes []string) (QuotesRefresh, error) {
	// A kernel that was built cache-only has no market to ask, and one that
	// fell back to it at startup could not reach the market either: both say
	// the rows come from the local snapshot rather than waiting on a socket
	// that is not there.
	if f.offline || f.mode == stockdata.CacheOnly || f.engine == nil || f.engine.StockData == nil {
		return QuotesRefresh{Offline: true}, nil
	}
	if len(codes) == 0 {
		return QuotesRefresh{}, nil
	}
	f.quotesMu.Lock()
	defer f.quotesMu.Unlock()
	key := strings.Join(codes, ",")
	if key == f.quotesKey && !f.quotesAt.IsZero() && time.Since(f.quotesAt) < quoteFloor {
		// Asked again within the floor: the answer of the call just made is
		// still the market's. The asker read its rows after that call, so it
		// has nothing to read again.
		reused := f.quotesLast
		reused.Changed = false
		return reused, nil
	}
	callCtx, cancel := context.WithTimeout(ctx, quoteTimeout)
	defer cancel()
	// What the rows show now, so the answer can say whether they have to be
	// read again: a tick that found the market saying the same thing costs
	// nothing on screen.
	previous := f.engine.StockData.CachedQuotes(callCtx, codes)
	result, err := f.engine.StockData.RefreshQuotes(callCtx, codes)
	refreshed := QuotesRefresh{
		Refreshed: len(result.Refreshed),
		Failed:    result.FailedCount(),
		AsOf:      result.AsOf,
	}
	if len(result.Refreshed) > 0 {
		current := f.engine.StockData.CachedQuotes(callCtx, result.Refreshed)
		refreshed.Changed = len(current) == 0 || quotesChanged(previous, current)
	}
	f.quotesKey = key
	f.quotesAt = time.Now()
	f.quotesLast = refreshed
	if err != nil {
		return refreshed, fmt.Errorf("行情源不可用: %w", err)
	}
	return refreshed, nil
}

// quotesChanged reports whether the figures the pages show changed between two
// reads of the snapshot: the price, its day's extremes, the previous close, or
// the amount.
func quotesChanged(before, after map[string]stockdata.QuoteRecord) bool {
	for code, record := range after {
		earlier, ok := before[code]
		if !ok || earlier.Quote == nil || record.Quote == nil {
			return true
		}
		if earlier.Quote.Price != record.Quote.Price ||
			earlier.Quote.Open != record.Quote.Open ||
			earlier.Quote.High != record.Quote.High ||
			earlier.Quote.Low != record.Quote.Low ||
			earlier.Quote.LastClose != record.Quote.LastClose ||
			earlier.Quote.Amount != record.Quote.Amount {
			return true
		}
	}
	return false
}

// cachedQuotes reads the quotes the local snapshot holds for codes, with no
// network call: what the last refresh recorded, which is what the rows show.
// The snapshot is the one record every reader of a quote shares, so the pages
// and the detail page of a stock never disagree on a price.
func (f *Facade) cachedQuotes(ctx context.Context, codes []string) map[string]stockdata.QuoteRecord {
	if f.engine == nil || f.engine.StockData == nil || len(codes) == 0 {
		return nil
	}
	return f.engine.StockData.CachedQuotes(ctx, codes)
}
