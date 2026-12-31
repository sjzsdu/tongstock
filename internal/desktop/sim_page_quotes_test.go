package desktop

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/trading"
	"github.com/sjzsdu/tongstock/pkg/storage"
)

// TestTheSimHoldingsShowTheLiveQuote checks that the holdings of a simulated
// account carry the price the market last gave, not the price the last full
// sync left in the securities master: the page reads the same quote snapshot
// every other quote in the app reads, so its prices never disagree with the
// ones on the 自选股 page.
func TestTheSimHoldingsShowTheLiveQuote(t *testing.T) {
	facade := newCacheOnlyFacade(t, func(s *storage.Storage) {
		_, _ = s.DB().Exec(`INSERT INTO stockinfo(code,name,exchange,price,last_close)
			VALUES('600580','卧龙电驱','SH',21.68,22.5)`)
	})
	seedQuote(t, facade, "600580", map[string]any{
		"Code": "600580", "Price": 22.24, "LastClose": 21.45,
	}, time.Now())

	ctx := context.Background()
	acc, err := facade.SimCreateAccount(ctx, "live", 100000)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := facade.SimPlaceOrder(ctx, acc.ID, "600580", "", trading.OrderBuy, 100, ""); err != nil {
		t.Fatal(err)
	}
	positions, err := facade.SimPositions(ctx, acc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(positions) != 1 {
		t.Fatalf("positions = %+v, want one", positions)
	}
	if positions[0].LastPrice != 22.24 {
		t.Errorf("the last price is %v, want the live quote's 22.24", positions[0].LastPrice)
	}
	want := (22.24 - 21.45) / 21.45 * 100
	if math.Abs(positions[0].ChangePct-want) > 1e-6 {
		t.Errorf("the change is %v%%, want %.4f%%", positions[0].ChangePct, want)
	}
}

// simQuoteFacade is a facade whose live refresh is answered without a market.
type simQuoteFacade struct {
	*Facade
	asked chan string
}

func (f *simQuoteFacade) SimRefreshQuotes(context.Context, string) (QuotesRefresh, error) {
	select {
	case f.asked <- "":
	default:
	}
	return QuotesRefresh{Offline: true}, nil
}

// TestTheSimPageRefreshesQuotesOnEntry checks that entering 模拟炒股 asks for
// the figures of the holdings right away, so the price on screen is the price
// of now and not the price of the last full sync — and that the page says
// where the figures came from.
func TestTheSimPageRefreshesQuotesOnEntry(t *testing.T) {
	svc := &simQuoteFacade{Facade: newCacheOnlyFacade(t, nil), asked: make(chan string, 1)}
	tt := ui.NewTester(func() { SimPage(svc)("") }, 1280, 800)
	t.Cleanup(tt.Close)

	timeout := time.NewTimer(3 * time.Second)
	defer timeout.Stop()
	for {
		select {
		case <-svc.asked:
			settle(tt)
			if !tt.HasText("离线 · 行情取自本地快照") {
				t.Fatalf("the page does not show its quote state; texts %q", tt.Texts())
			}
			return
		case <-timeout.C:
			t.Fatal("entering 模拟炒股 did not refresh its quotes")
		default:
			tt.Frame()
			time.Sleep(10 * time.Millisecond)
		}
	}
}
