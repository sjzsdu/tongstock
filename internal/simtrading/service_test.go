package simtrading

import (
	"encoding/json"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/internal/trading"
	"github.com/sjzsdu/tongstock/pkg/storage"
	pkgtrading "github.com/sjzsdu/tongstock/pkg/trading"
)

func newTestService(t *testing.T) (*Service, *storage.Storage) {
	t.Helper()
	s, err := storage.New(storage.Config{Driver: "sqlite3", DSN: filepath.Join(t.TempDir(), "sim.db")})
	if err != nil {
		t.Fatalf("storage.New: %v", err)
	}
	t.Cleanup(func() { _ = s.Close() })
	st, err := NewStore(s)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	return NewService(st, s), s
}

func seedSimPrice(t *testing.T, s *storage.Storage, code string, price, lastClose float64) {
	t.Helper()
	_, err := s.DB().Exec(`INSERT INTO stockinfo(code,name,exchange,price,last_close)
		VALUES (?,?,?,?,?)
		ON CONFLICT(code) DO UPDATE SET price=excluded.price,last_close=excluded.last_close`,
		code, "测试股票", "SH", price, lastClose)
	if err != nil {
		t.Fatalf("seed price: %v", err)
	}
}

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

// seedLiveQuote puts a quote in the local snapshot: the figures the market
// gave last, which every reader of a price now shares.
func seedLiveQuote(t *testing.T, s *storage.Storage, code string, price, lastClose float64) {
	t.Helper()
	payload, err := json.Marshal(map[string]any{
		"Code": code, "Price": price, "LastClose": lastClose,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`INSERT INTO quote_snapshot(code,payload,source_updated_at,updated_at)
		VALUES(?,?,?,?)
		ON CONFLICT(code) DO UPDATE SET payload=excluded.payload`,
		code, string(payload), time.Now().Unix(), time.Now().Unix()); err != nil {
		t.Fatalf("seed live quote: %v", err)
	}
}

// TestTheHoldingsShowTheLiveQuoteOverTheStaleMaster checks that the price of a
// holding is the price the market last gave, not the price the last full sync
// left in the securities master: the holdings table shows what the market
// said, and the change is measured against the previous close that came with it.
func TestTheHoldingsShowTheLiveQuoteOverTheStaleMaster(t *testing.T) {
	svc, store := newTestService(t)
	seedSimPrice(t, store, "600580", 21.68, 22.5)
	seedLiveQuote(t, store, "600580", 22.24, 21.45)

	acc, err := svc.CreateAccount("live", 100000)
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	if _, _, err := svc.PlaceOrder(acc.ID, "600580", "", trading.OrderBuy, 100, ""); err != nil {
		t.Fatalf("PlaceOrder: %v", err)
	}

	positions, err := svc.Positions(acc.ID)
	if err != nil {
		t.Fatalf("Positions: %v", err)
	}
	if len(positions) != 1 {
		t.Fatalf("positions = %+v, want one", positions)
	}
	if !approx(positions[0].LastPrice, 22.24) {
		t.Errorf("the last price is %.4f, want the live quote's 22.24", positions[0].LastPrice)
	}
	want := (22.24 - 21.45) / 21.45 * 100
	if !approx(positions[0].ChangePct, want) {
		t.Errorf("the change is %.4f%%, want the live quote's %.4f%%", positions[0].ChangePct, want)
	}
}

// TestAnOrderFillsAtTheLivePrice checks that the simulated trade fills at the
// price the market last gave and not at the price of the last full sync: the
// master is only the fallback of a reader that has not refreshed yet.
func TestAnOrderFillsAtTheLivePrice(t *testing.T) {
	svc, store := newTestService(t)
	seedSimPrice(t, store, "600580", 21.68, 22.5)
	seedLiveQuote(t, store, "600580", 22.24, 21.45)

	acc, _ := svc.CreateAccount("live", 100000)
	_, fill, err := svc.PlaceOrder(acc.ID, "600580", "", trading.OrderBuy, 100, "")
	if err != nil {
		t.Fatalf("PlaceOrder: %v", err)
	}
	// The engine fills at the price of the market plus the buy slippage
	// (10 bps): 22.24 × 1.001 = 22.26. The master's 21.68 is nowhere near.
	if !approx(fill.Price, 22.26) {
		t.Errorf("the fill price is %.4f, want the live quote's 22.26", fill.Price)
	}
	if fill.Price < 22.24 {
		t.Errorf("the fill price is %.4f, below the live quote's 22.24", fill.Price)
	}
}

// TestTheMasterStillAnswersWhenThereIsNoLiveQuote checks that a reader that
// has not refreshed yet is not left without a price: the master is the
// fallback, and a snapshot without a usable quote does not take it away.
func TestTheMasterStillAnswersWhenThereIsNoLiveQuote(t *testing.T) {
	svc, store := newTestService(t)
	seedSimPrice(t, store, "600580", 21.68, 22.5)

	acc, _ := svc.CreateAccount("fallback", 100000)
	if _, _, err := svc.PlaceOrder(acc.ID, "600580", "", trading.OrderBuy, 100, ""); err != nil {
		t.Fatalf("PlaceOrder: %v", err)
	}
	positions, err := svc.Positions(acc.ID)
	if err != nil {
		t.Fatalf("Positions: %v", err)
	}
	if len(positions) != 1 || !approx(positions[0].LastPrice, 21.68) {
		t.Fatalf("positions = %+v, want the master's price", positions)
	}
}

// TestTheEquityFollowsTheLivePrice checks that the position value of an
// account is the market's: the equity the page shows belongs to the price on
// the same screen, not to the price of the last full sync.
func TestTheEquityFollowsTheLivePrice(t *testing.T) {
	svc, store := newTestService(t)
	seedSimPrice(t, store, "600580", 21.68, 22.5)

	acc, _ := svc.CreateAccount("equity", 100000)
	if _, _, err := svc.PlaceOrder(acc.ID, "600580", "", trading.OrderBuy, 100, ""); err != nil {
		t.Fatalf("PlaceOrder: %v", err)
	}
	before, err := svc.Performance(acc.ID)
	if err != nil {
		t.Fatalf("Performance: %v", err)
	}
	if !approx(before.PositionValue, 21.68*100) {
		t.Fatalf("the position value is %.2f, want the master's price", before.PositionValue)
	}

	seedLiveQuote(t, store, "600580", 22.24, 21.45)
	after, err := svc.Performance(acc.ID)
	if err != nil {
		t.Fatalf("Performance: %v", err)
	}
	if !approx(after.PositionValue, 22.24*100) {
		t.Fatalf("the position value is %.2f, want the live quote's price", after.PositionValue)
	}
	if !approx(after.TotalEquity, after.CurrentCash+22.24*100) {
		t.Fatalf("the total equity is %.2f, want the cash and the live price", after.TotalEquity)
	}
}

// TestPositionCodesAreTheHoldingsOfTheAccount checks what a live refresh asks
// the market about: the codes the account holds, and nothing else.
func TestPositionCodesAreTheHoldingsOfTheAccount(t *testing.T) {
	svc, store := newTestService(t)
	seedSimPrice(t, store, "600580", 21.68, 22.5)
	seedSimPrice(t, store, "600519", 1500, 1490)

	acc, _ := svc.CreateAccount("codes", 1000000)
	if _, _, err := svc.PlaceOrder(acc.ID, "600580", "", trading.OrderBuy, 100, ""); err != nil {
		t.Fatalf("buy: %v", err)
	}
	codes, err := svc.PositionCodes(acc.ID)
	if err != nil {
		t.Fatalf("PositionCodes: %v", err)
	}
	if len(codes) != 1 || codes[0] != "600580" {
		t.Fatalf("codes = %v, want [600580]", codes)
	}
	empty, err := svc.PositionCodes("no-such-account")
	if err != nil {
		t.Fatalf("PositionCodes: %v", err)
	}
	if len(empty) != 0 {
		t.Fatalf("codes = %v, want none", empty)
	}
}

func TestDefaultAccountImportsLegacyTrades(t *testing.T) {
	svc, store := newTestService(t)
	legacy, err := pkgtrading.New(store)
	if err != nil {
		t.Fatalf("trading.New: %v", err)
	}
	if _, err := legacy.Create(pkgtrading.Trade{Code: "600519", Name: "贵州茅台", Action: pkgtrading.TradeBuy, Price: 1500, Quantity: 100}); err != nil {
		t.Fatalf("create legacy trade: %v", err)
	}

	acc, err := svc.DefaultAccount()
	if err != nil {
		t.Fatalf("DefaultAccount: %v", err)
	}
	again, err := svc.DefaultAccount()
	if err != nil || again.ID != acc.ID {
		t.Fatalf("second DefaultAccount = %+v / %v, want %s", again, err, acc.ID)
	}
	positions, err := svc.GetAllPositions()
	if err != nil {
		t.Fatalf("GetAllPositions: %v", err)
	}
	if len(positions) != 1 || positions[0].Code != "600519" || positions[0].Quantity != 100 || !approx(positions[0].Price, 1500) {
		t.Fatalf("positions = %+v", positions)
	}
	fills, _ := svc.Fills(acc.ID)
	if len(fills) != 1 || fills[0].Quantity != 100 {
		t.Fatalf("fills = %+v", fills)
	}
}

func TestAccountAndMarketBuy(t *testing.T) {
	svc, store := newTestService(t)
	base := time.Date(2026, 3, 2, 10, 0, 0, 0, time.Local)
	svc.now = func() time.Time { return base }
	seedSimPrice(t, store, "600519", 10, 9.8)

	acc, err := svc.CreateAccount("", 0)
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	if acc.Cash != 1000000 || acc.InitialCash != 1000000 {
		t.Fatalf("default cash = %v/%v, want 1000000", acc.Cash, acc.InitialCash)
	}
	if acc.Name == "" {
		t.Fatal("default name is empty")
	}

	o, fill, err := svc.PlaceOrder(acc.ID, "600519", "", trading.OrderBuy, 100, "test")
	if err != nil {
		t.Fatalf("PlaceOrder: %v", err)
	}
	if o == nil || o.Status != "filled" || fill == nil {
		t.Fatalf("order/fill = %+v / %+v, want filled", o, fill)
	}
	if fill.Quantity != 100 || fill.Price <= 10 || fill.Price > 10.02 {
		t.Fatalf("fill qty/price = %d/%.4f", fill.Quantity, fill.Price)
	}
	wantFee := math.Max(5, fill.Price*100*0.00025) + fill.Price*100*0.00001
	if !approx(fill.Fee, wantFee) {
		t.Fatalf("fee = %.6f, want %.6f", fill.Fee, wantFee)
	}

	got, err := svc.GetAccount(acc.ID)
	if err != nil {
		t.Fatalf("GetAccount: %v", err)
	}
	wantCash := 1000000 - fill.Price*100 - fill.Fee
	if !approx(got.Cash, wantCash) {
		t.Fatalf("cash = %.4f, want %.4f", got.Cash, wantCash)
	}

	positions, err := svc.Positions(acc.ID)
	if err != nil {
		t.Fatalf("Positions: %v", err)
	}
	if len(positions) != 1 || positions[0].Quantity != 100 || !approx(positions[0].AverageCost, fill.Price) {
		t.Fatalf("positions = %+v", positions)
	}
	if !approx(positions[0].ChangePct, (10-9.8)/9.8*100) {
		t.Fatalf("change pct = %.4f, want %.4f", positions[0].ChangePct, (10-9.8)/9.8*100)
	}

	perf, err := svc.Performance(acc.ID)
	if err != nil {
		t.Fatalf("Performance: %v", err)
	}
	if perf.FillCount != 1 || !approx(perf.TotalEquity, got.Cash+10*100) {
		t.Fatalf("perf = %+v", perf)
	}
	curve, _ := svc.EquityCurve(acc.ID)
	if len(curve) < 2 {
		t.Fatalf("equity curve has %d points, want at least 2", len(curve))
	}
}

func TestT1RejectsSameDayAndAllowsNextDay(t *testing.T) {
	svc, store := newTestService(t)
	base := time.Date(2026, 3, 2, 10, 0, 0, 0, time.Local)
	svc.now = func() time.Time { return base }
	seedSimPrice(t, store, "600519", 10, 10)

	acc, err := svc.CreateAccount("t1", 100000)
	if err != nil {
		t.Fatalf("CreateAccount: %v", err)
	}
	if _, _, err := svc.PlaceOrder(acc.ID, "600519", "", trading.OrderBuy, 100, ""); err != nil {
		t.Fatalf("buy: %v", err)
	}
	if _, _, err := svc.PlaceOrder(acc.ID, "600519", "", trading.OrderSell, 100, ""); err == nil || !strings.Contains(err.Error(), "T+1") {
		t.Fatalf("same-day sell error = %v, want T+1", err)
	}

	seedSimPrice(t, store, "600519", 11, 11)
	svc.now = func() time.Time { return base.Add(24 * time.Hour) }
	_, fill, err := svc.PlaceOrder(acc.ID, "600519", "", trading.OrderSell, 100, "")
	if err != nil || fill == nil {
		t.Fatalf("next-day sell = %v / %v", fill, err)
	}
	positions, _ := svc.Positions(acc.ID)
	if len(positions) != 0 {
		t.Fatalf("positions after sell = %+v, want empty", positions)
	}
	perf, _ := svc.Performance(acc.ID)
	if perf.RealizedPnL <= 0 {
		t.Fatalf("realized pnl = %.2f, want positive", perf.RealizedPnL)
	}
	if perf.FillCount != 2 {
		t.Fatalf("fill count = %d, want 2", perf.FillCount)
	}
}

func TestRejectsInsufficientFundsAndMissingMarket(t *testing.T) {
	svc, store := newTestService(t)
	seedSimPrice(t, store, "600519", 10, 10)
	acc, _ := svc.CreateAccount("r", 10000)

	o, fill, err := svc.PlaceOrder(acc.ID, "600519", "", trading.OrderBuy, 10000, "")
	if err == nil || fill != nil {
		t.Fatalf("oversized buy = %v / %v, want error", fill, err)
	}
	if o == nil || o.Status != "rejected" || o.RejectReason == "" {
		t.Fatalf("rejected order = %+v", o)
	}

	if _, _, err := svc.PlaceOrder(acc.ID, "000001", "", trading.OrderBuy, 100, ""); err == nil || !strings.Contains(err.Error(), "缺少行情") {
		t.Fatalf("missing price error = %v", err)
	}
}

func TestResetAccountClearsEverything(t *testing.T) {
	svc, store := newTestService(t)
	seedSimPrice(t, store, "600519", 10, 10)
	acc, _ := svc.CreateAccount("reset", 50000)
	if _, _, err := svc.PlaceOrder(acc.ID, "600519", "", trading.OrderBuy, 100, ""); err != nil {
		t.Fatalf("buy: %v", err)
	}

	if err := svc.ResetAccount(acc.ID); err != nil {
		t.Fatalf("ResetAccount: %v", err)
	}
	got, _ := svc.GetAccount(acc.ID)
	if !approx(got.Cash, 50000) {
		t.Fatalf("cash after reset = %.2f, want 50000", got.Cash)
	}
	positions, _ := svc.Positions(acc.ID)
	orders, _ := svc.Orders(acc.ID)
	fills, _ := svc.Fills(acc.ID)
	curve, _ := svc.EquityCurve(acc.ID)
	if len(positions) != 0 || len(orders) != 0 || len(fills) != 0 || len(curve) != 1 {
		t.Fatalf("after reset positions=%d orders=%d fills=%d curve=%d", len(positions), len(orders), len(fills), len(curve))
	}
}
