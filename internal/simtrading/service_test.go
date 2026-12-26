package simtrading

import (
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/internal/trading"
	"github.com/sjzsdu/tongstock/pkg/storage"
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

func TestAccountAndMarketBuy(t *testing.T) {
	svc, store := newTestService(t)
	base := time.Date(2026, 3, 2, 10, 0, 0, 0, time.Local)
	svc.now = func() time.Time { return base }
	seedSimPrice(t, store, "600519", 10, 10)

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

	o, fill, err := svc.PlaceOrder(acc.ID, "600519", "", trading.OrderBuy, trading.OrderMarket, 100, 0, "test")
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
	if _, _, err := svc.PlaceOrder(acc.ID, "600519", "", trading.OrderBuy, trading.OrderMarket, 100, 0, ""); err != nil {
		t.Fatalf("buy: %v", err)
	}
	if _, _, err := svc.PlaceOrder(acc.ID, "600519", "", trading.OrderSell, trading.OrderMarket, 100, 0, ""); err == nil || !strings.Contains(err.Error(), "T+1") {
		t.Fatalf("same-day sell error = %v, want T+1", err)
	}

	seedSimPrice(t, store, "600519", 11, 11)
	svc.now = func() time.Time { return base.Add(24 * time.Hour) }
	_, fill, err := svc.PlaceOrder(acc.ID, "600519", "", trading.OrderSell, trading.OrderMarket, 100, 0, "")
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

	o, fill, err := svc.PlaceOrder(acc.ID, "600519", "", trading.OrderBuy, trading.OrderMarket, 10000, 0, "")
	if err == nil || fill != nil {
		t.Fatalf("oversized buy = %v / %v, want error", fill, err)
	}
	if o == nil || o.Status != "rejected" || o.RejectReason == "" {
		t.Fatalf("rejected order = %+v", o)
	}

	if _, _, err := svc.PlaceOrder(acc.ID, "000001", "", trading.OrderBuy, trading.OrderMarket, 100, 0, ""); err == nil || !strings.Contains(err.Error(), "缺少行情") {
		t.Fatalf("missing price error = %v", err)
	}
}

func TestLimitOrderTriggersOnRefresh(t *testing.T) {
	svc, store := newTestService(t)
	seedSimPrice(t, store, "600519", 10.5, 10.5)
	acc, _ := svc.CreateAccount("limit", 100000)

	o, fill, err := svc.PlaceOrder(acc.ID, "600519", "", trading.OrderBuy, trading.OrderLimit, 100, 10.0, "wait")
	if err != nil || fill != nil || o == nil || o.Status != "pending" {
		t.Fatalf("limit order = %+v / %v / %v, want pending", o, fill, err)
	}
	executed, _, err := svc.RefreshPending(acc.ID)
	if err != nil || executed != 0 {
		t.Fatalf("refresh at 10.5 = %d / %v, want 0", executed, err)
	}

	seedSimPrice(t, store, "600519", 9.9, 9.9)
	executed, rejected, err := svc.RefreshPending(acc.ID)
	if err != nil || executed != 1 || rejected != 0 {
		t.Fatalf("refresh at 9.9 = %d/%d/%v, want 1/0", executed, rejected, err)
	}
	positions, _ := svc.Positions(acc.ID)
	if len(positions) != 1 || positions[0].Quantity != 100 {
		t.Fatalf("positions after limit trigger = %+v", positions)
	}
	saved, _ := svc.Orders(acc.ID)
	cancelled := false
	for _, ord := range saved {
		if ord.ID == o.ID && ord.Status == "cancelled" {
			cancelled = true
		}
	}
	if !cancelled {
		t.Fatalf("original limit order not cancelled: %+v", saved)
	}
}

func TestResetAccountClearsEverything(t *testing.T) {
	svc, store := newTestService(t)
	seedSimPrice(t, store, "600519", 10, 10)
	acc, _ := svc.CreateAccount("reset", 50000)
	if _, _, err := svc.PlaceOrder(acc.ID, "600519", "", trading.OrderBuy, trading.OrderMarket, 100, 0, ""); err != nil {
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
