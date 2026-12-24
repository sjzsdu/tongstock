package dashboard

import (
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/internal/marketsnapshot"
)

// intradayDates 是一个盘中库：最新一根日线是今天的，比它更早的是上一个
// 完整交易日。
type intradayDates struct {
	latest   string
	previous string
}

func (d intradayDates) LatestKlineDate() (string, error) { return d.latest, nil }
func (d intradayDates) PreviousKlineDate(string) (string, error) {
	return d.previous, nil
}

type frozenSnapshotReader struct {
	snap *marketsnapshot.MarketSnapshot
}

func (r frozenSnapshotReader) ListMarketSnapshots(string, string, string) ([]*marketsnapshot.MarketSnapshot, error) {
	return []*marketsnapshot.MarketSnapshot{r.snap}, nil
}

// TestIntradayDataIsFreshWithTheLastCloseSnapshot checks the day of a trading
// session: the newest bar is today's intraday print, and the decision chain
// runs on the last close snapshot. That is a trading session, not a data lag,
// so the day is fresh and its detail says why.
func TestIntradayDataIsFreshWithTheLastCloseSnapshot(t *testing.T) {
	session := time.Date(2026, 12, 24, 12, 25, 0, 0, chinaLoc)
	snapshot := &marketsnapshot.MarketSnapshot{
		ID: "snap-23", SnapshotDate: "2026-12-23", Status: marketsnapshot.StatusReady,
		Frozen: true, CoveragePct: 0.98,
	}
	svc := &Service{
		deps: Deps{
			DataDates: intradayDates{latest: "2026-12-24", previous: "2026-12-23"},
			Snapshots: frozenSnapshotReader{snap: snapshot},
		},
		now: func() time.Time { return session },
	}

	st, err := svc.dataStatus()
	if err != nil {
		t.Fatal(err)
	}
	if !st.Intraday {
		t.Fatalf("the day of a session is not marked intraday: %+v", st)
	}
	if !st.Fresh {
		t.Fatalf("the day of a session is not fresh with the last close snapshot: %+v", st)
	}
	if want := "盘中数据：2026-12-24 尚未收盘，选股仍基于 2026-12-23 收盘快照"; st.Detail != want {
		t.Fatalf("detail = %q, want %q", st.Detail, want)
	}

	// After the close the bar is the close: the old snapshot no longer covers
	// the newest day, so the data waits for the snapshot of the close.
	svc.now = func() time.Time { return time.Date(2026, 12, 24, 16, 0, 0, 0, chinaLoc) }
	st, err = svc.dataStatus()
	if err != nil {
		t.Fatal(err)
	}
	if st.Intraday || st.Fresh {
		t.Fatalf("data after the close still reads as intraday or fresh: %+v", st)
	}
}
