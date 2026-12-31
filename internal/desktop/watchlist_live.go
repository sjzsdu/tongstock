package desktop

import (
	"context"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/app/stockdata"
	"github.com/sjzsdu/tongstock/pkg/tdx"
)

// quotesPollInterval is how often 自选股 asks the market for the figures of its
// rows while the page stays open and the market trades. It is the clock a
// reader expects of a watchlist: the price of now, not the price of the last
// full sync.
const quotesPollInterval = 5 * time.Second

// QuoteRefreshService is the half of the watchlist page's service that keeps its
// figures live. The page asks for it with a type assertion, so a service without
// it — a test's fake, a kernel that cannot reach the market — still renders the
// page, with the figures the local store has.
type QuoteRefreshService interface {
	RefreshWatchlistQuotes(ctx context.Context) (QuotesRefresh, error)
}

// startLiveQuotes keeps 自选股 live through its own quote service.
func startLiveQuotes(svc QuoteRefreshService, note *ui.Signal[string], reload func()) {
	startQuotePolling(svc.RefreshWatchlistQuotes, note, reload)
}

// startQuotePolling makes a page's figures live: one refresh as the page opens,
// then one on each tick while it stays open and the market trades. A refresh
// that changed the snapshot reads the rows again, so the table shows what the
// market just said; one that failed leaves the rows as they are and says why
// beside the title, because a price on screen must never be silently stale. The
// asking ends with the page, and picks up again where it left off when the page
// is opened on the next trading day.
func startQuotePolling(refreshQuotes func(context.Context) (QuotesRefresh, error), note *ui.Signal[string], reload func()) {
	c := currentContext()
	post := func(fn func()) {
		if c == nil {
			fn()
			return
		}
		c.Post(fn)
	}
	// The page going away ends the asking: a window that no longer shows the
	// page has no figures to keep.
	stop := make(chan struct{})
	ui.OnCleanup(func() { close(stop) })
	// ask refreshes the quotes once and reports whether the page is still
	// there to hear it.
	ask := func() bool {
		select {
		case <-stop:
			return false
		default:
		}
		ctx, cancel := context.WithTimeout(context.Background(), quoteTimeout)
		defer cancel()
		result, err := refreshQuotes(ctx)
		select {
		case <-stop:
			return false
		default:
		}
		post(func() {
			applyQuoteRefresh(note, result, err, reload)
		})
		return true
	}
	go func() {
		open := true
		for {
			// Opening the page asks once whatever the clock says — after the
			// close the last figures are still the ones to show. Afterwards
			// only a trading market has new ones to give.
			if open || tdx.IsDuringTradingWindow(time.Now()) {
				open = false
				if !ask() {
					return
				}
			}
			select {
			case <-stop:
				return
			case <-time.After(quotesPollInterval):
			}
		}
	}()
}

// applyQuoteRefresh writes what a refresh did onto the page: the clock of the
// market's answer, or why there is none, and a read of the rows again when the
// figures moved. A price on screen is never silently stale: a refresh that
// failed leaves the rows as they are and says so beside the title.
func applyQuoteRefresh(note *ui.Signal[string], result QuotesRefresh, err error, reload func()) {
	if note == nil {
		return
	}
	if err != nil {
		note.Set("行情刷新失败：" + err.Error() + "，显示上次的行情")
		return
	}
	note.Set(quotesNoteOf(result, time.Now()))
	if result.Changed && reload != nil {
		reload()
	}
}

// quotesNoteOf is the line under the title of 自选股: when the market gave the
// figures, how many rows it answered for, and what is missing when something is.
// The cadence is said only while the market trades, since after the close there
// is nothing newer to ask for.
func quotesNoteOf(result QuotesRefresh, now time.Time) string {
	if result.Offline {
		return "离线 · 行情取自本地快照"
	}
	if result.AsOf.IsZero() {
		return ""
	}
	note := "行情 " + stockdata.QuoteTimeOf(result.AsOf, now)
	if result.Refreshed > 0 {
		note += fmt.Sprintf(" · 已更新 %d 只", result.Refreshed)
	}
	if result.Failed > 0 {
		note += fmt.Sprintf(" · %d 只未取到", result.Failed)
	}
	if tdx.IsDuringTradingWindow(now) {
		note += fmt.Sprintf("（每 %d 秒刷新）", int(quotesPollInterval/time.Second))
	}
	return note
}
