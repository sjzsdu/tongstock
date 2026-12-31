package desktop

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/pkg/storage"
	"github.com/sjzsdu/tongstock/pkg/tdx"
)

// todayAfterOpen is a moment of today, after the market opened, on the China
// clock: the quote of such a moment is the bar of today. Before the open the
// moment is 10:00 of today, which is still to come — the read does not mind,
// what it asks of a quote is its day and its clock.
func todayAfterOpen() time.Time {
	now := time.Now().In(chinaTime)
	if tdx.MarketMinutes(now) >= tdx.MarketOpenMinutes {
		return now
	}
	return time.Date(now.Year(), now.Month(), now.Day(), 10, 0, 0, 0, chinaTime)
}

// seedQuoteAt writes the quote of a stock into the local snapshot, as the
// market answered it at the given moment.
func seedQuoteAt(t *testing.T, s *storage.Storage, code string, at time.Time, quote map[string]any) {
	t.Helper()
	payload, err := json.Marshal(quote)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.DB().Exec(`INSERT INTO quote_snapshot(code,payload,source_updated_at,updated_at)
		VALUES(?,?,?,?) ON CONFLICT(code) DO UPDATE SET payload=excluded.payload,
		source_updated_at=excluded.source_updated_at, updated_at=excluded.updated_at`,
		code, string(payload), at.Unix(), at.Unix())
	if err != nil {
		t.Fatal(err)
	}
}

// TestFacadeDailyKlinesCarriesTheBarOfToday checks that the daily series of
// a stock carries the bar of today as the market has it now: the read model
// closes a day only after the close, so without it the chart of a stock
// stops at yesterday while the market is open.
func TestFacadeDailyKlinesCarriesTheBarOfToday(t *testing.T) {
	facade := newCacheOnlyFacade(t, func(s *storage.Storage) {
		// The close of the last bar and the previous close of the quote are
		// one price written down twice: the read model and the market
		// decode it differently, and their last bits are not alike.
		_, _ = s.DB().Exec(`INSERT INTO kline(code,ktype,date,open,high,low,close,volume,amount)
			VALUES('000001',9,'20261216',11.5,13,11,12.300000000000004,1200,14000)`)
		seedQuoteAt(t, s, "000001", todayAfterOpen(), map[string]any{
			"Code": "000001", "Name": "平安银行", "Price": 12.9, "LastClose": 12.3,
			"Open": 12.4, "High": 13.0, "Low": 12.2, "Volume": 1500,
		})
	})
	series, err := facade.DailyKlines(context.Background(), "000001")
	if err != nil {
		t.Fatal(err)
	}
	today := tdx.MarketDate(time.Now())
	if len(series.Points) != 2 {
		t.Fatalf("points = %d, want 2: the bar of today is missing", len(series.Points))
	}
	last := series.Points[1]
	if last.Time != today {
		t.Fatalf("the last bar = %q, want today %q", last.Time, today)
	}
	if last.Open != 12.4 || last.High != 13.0 || last.Low != 12.2 || last.Close != 12.9 {
		t.Fatalf("the bar of today = %+v, want the figures of the quote", last)
	}
	if last.Volume != 1500 {
		t.Fatalf("the volume of the bar of today = %v, want the quote's 1500", last.Volume)
	}
	if series.DataDate != today {
		t.Fatalf("DataDate = %q, want %q", series.DataDate, today)
	}
}

// TestFacadeDailyKlinesKeepsTheQuoteOfAnOlderDayOffTheSeries checks that a
// quote of an earlier day is no bar of today: the closed bar of that day is
// in the series already, and a bar of a day the market did not trade is a
// fiction.
func TestFacadeDailyKlinesKeepsTheQuoteOfAnOlderDayOffTheSeries(t *testing.T) {
	facade := newCacheOnlyFacade(t, func(s *storage.Storage) {
		seedOneStock(s)
		seedQuoteAt(t, s, "000001", todayAfterOpen().AddDate(0, 0, -1), map[string]any{
			"Code": "000001", "Name": "平安银行", "Price": 12.9, "LastClose": 12.3,
			"Open": 12.4, "High": 13.0, "Low": 12.2, "Volume": 1500,
		})
	})
	series, err := facade.DailyKlines(context.Background(), "000001")
	if err != nil {
		t.Fatal(err)
	}
	if len(series.Points) != 2 {
		t.Fatalf("points = %d, want 2: a quote of an older day is no bar of today", len(series.Points))
	}
	if series.DataDate != "2026-12-16" {
		t.Fatalf("DataDate = %q, want 2026-12-16", series.DataDate)
	}
}

// TestFacadeDailyKlinesKeepsAQuoteThatDoesNotContinueTheSeriesOff checks
// that a quote which does not continue the series is no bar of today: the
// series is behind, and a bar built on the price of another day is a fiction.
func TestFacadeDailyKlinesKeepsAQuoteThatDoesNotContinueTheSeriesOff(t *testing.T) {
	facade := newCacheOnlyFacade(t, func(s *storage.Storage) {
		seedOneStock(s)
		seedQuoteAt(t, s, "000001", todayAfterOpen(), map[string]any{
			"Code": "000001", "Name": "平安银行", "Price": 12.9, "LastClose": 11.5,
			"Open": 12.4, "High": 13.0, "Low": 12.2, "Volume": 1500,
		})
	})
	series, err := facade.DailyKlines(context.Background(), "000001")
	if err != nil {
		t.Fatal(err)
	}
	if len(series.Points) != 2 {
		t.Fatalf("points = %d, want 2: a quote that does not continue the series is no bar of today",
			len(series.Points))
	}
}
