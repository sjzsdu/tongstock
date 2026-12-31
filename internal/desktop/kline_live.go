package desktop

import (
	"context"
	"math"
	"time"

	"github.com/sjzsdu/tongstock/internal/app/stockdata"
	"github.com/sjzsdu/tongstock/pkg/tdx"
	"github.com/sjzsdu/tongstock/pkg/tdx/protocol"
)

// priceTolerance is how far two prices of one number may differ. The close of
// a bar and the previous close of a quote are one price, written down by two
// different decodings, and their last bits are not alike. A tick is the
// smallest difference a price has, so a price within a tick of another is the
// same price.
const priceTolerance = 0.01

// samePrice says whether two prices are one price.
func samePrice(a, b float64) bool {
	return math.Abs(a-b) <= priceTolerance
}

// The bar of today.
//
// The read model closes a day only after the close: while the market is open
// the daily series stops at yesterday, and the chart of a stock stops with
// it. The quote of today is the bar of today — its open, its extremes and
// the last price — still growing until the close. It is put on the series
// where the bars are read, so every chart that draws the daily series (the
// small one of the overview, the K-line page, the trend projection) shows the
// day as the market has it.

// liveBar reads the bar of today as the market has it now. It says no when
// there is no bar of today: the market has not opened yet, it did not trade
// today, or the quote does not continue the series.
func (f *Facade) liveBar(ctx context.Context, code string, series *KlineSeries) (KlinePoint, bool) {
	if series == nil || series.Period != "day" || len(series.Points) == 0 {
		return KlinePoint{}, false
	}
	quote, ok := f.quoteOfToday(ctx, code)
	if !ok {
		return KlinePoint{}, false
	}
	last := series.Points[len(series.Points)-1]
	today := tdx.MarketDate(time.Now())
	if last.Time != today && !samePrice(last.Close, quote.LastClose) {
		// The quote does not continue the series: it is the bar of another
		// day than the one after the last bar, so it is no bar of today.
		return KlinePoint{}, false
	}
	open := quote.Open
	if open <= 0 {
		open = quote.Price
	}
	high := quote.High
	if high <= 0 {
		high = quote.Price
	}
	low := quote.Low
	if low <= 0 {
		low = quote.Price
	}
	// The extremes of the day hold the open and the last price, whatever the
	// market reported for them.
	high = max(high, open, quote.Price)
	low = min(low, open, quote.Price)
	return KlinePoint{
		Time: today, Open: open, High: high, Low: low,
		Close: quote.Price, Volume: quote.Volume,
	}, true
}

// quoteOfToday reads the quote of a stock and says whether it is the bar of
// today: the market answered today, after the open. Before the open the
// market still says the close of the previous session, and that is no bar of
// today.
func (f *Facade) quoteOfToday(ctx context.Context, code string) (*protocol.QuoteItem, bool) {
	if f.engine == nil || f.engine.StockData == nil {
		return nil, false
	}
	// The same read the page's quote comes from: the market's figures while
	// it trades, the snapshot's figures when it does not.
	result, err := f.engine.StockData.Query(ctx, stockdata.DataRequest{
		Spec: stockdata.QuoteSpec(code), Mode: f.mode,
	})
	if err != nil || result.Quote == nil || result.Quote.Price <= 0 {
		return nil, false
	}
	asOf := result.Metadata.AsOf
	if asOf.IsZero() || tdx.MarketDate(asOf) != tdx.MarketDate(time.Now()) {
		return nil, false
	}
	if tdx.MarketMinutes(asOf) < tdx.MarketOpenMinutes {
		return nil, false
	}
	return result.Quote, true
}

// putLiveBar puts the bar of today on the series: the last bar of the day as
// the market has it now. A bar of today already in the series is replaced by
// the live one, which is the fresher of the two.
func (f *Facade) putLiveBar(ctx context.Context, code string, series *KlineSeries) {
	bar, ok := f.liveBar(ctx, code, series)
	if !ok {
		return
	}
	last := len(series.Points) - 1
	if series.Points[last].Time == bar.Time {
		series.Points[last] = bar
	} else {
		series.Points = append(series.Points, bar)
	}
	series.DataDate = bar.Time
}
