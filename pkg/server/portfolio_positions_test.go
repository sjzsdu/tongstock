package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/sjzsdu/tongstock/internal/ledger"
	internaltrading "github.com/sjzsdu/tongstock/internal/trading"
	"github.com/sjzsdu/tongstock/pkg/storage"
	"github.com/sjzsdu/tongstock/pkg/trading"
)

func TestLatestPositionQuantitiesPrefersNewestKnown(t *testing.T) {
	newer := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	older := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	runs := []*ledger.ForwardRun{
		{ID: "new", CreatedAt: newer, Positions: map[string]ledger.PositionState{
			"600000": {StockCode: "600000", Quantity: 1200},
			"000002": {StockCode: "000002", Quantity: 200},
		}},
		{ID: "old", CreatedAt: older, Positions: map[string]ledger.PositionState{
			"600000": {StockCode: "600000", Quantity: 100},
			"000001": {StockCode: "000001", Quantity: 0},
		}},
	}

	got := latestPositionQuantities(runs)
	want := map[string]int{"600000": 1200, "000002": 200}
	if len(got) != len(want) {
		t.Fatalf("latestPositionQuantities() = %v, want %v", got, want)
	}
	for code, quantity := range want {
		if got[code] != quantity {
			t.Errorf("quantity[%s] = %d, want %d", code, got[code], quantity)
		}
	}
}

func TestHandleTradePositionsExposesQuantity(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store, err := storage.New(storage.Config{
		Driver: "sqlite3",
		DSN:    filepath.Join(t.TempDir(), "positions.db"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	tradingStore, err := trading.New(store)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tradingStore.Create(trading.Trade{
		Code: "600000", Name: "浦发银行", Action: trading.TradeBuy, Price: 32.10,
	}); err != nil {
		t.Fatal(err)
	}

	led := ledger.NewSignalLedger()
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	run, err := led.NewForwardRun("pv-qty", start, 1_000_000,
		internaltrading.DefaultTradingConstraints(), internaltrading.DefaultCostModel())
	if err != nil {
		t.Fatal(err)
	}
	entry := ledger.SignalEntry{
		ID:                "sig-qty-1",
		RunID:             run.ID,
		ParadigmVersionID: "pv-qty",
		StockCode:         "600000",
		Direction:         "buy",
		SignalDate:        start,
		Price:             32.10,
		DataSnapshot: ledger.DataSnapshot{
			DataHash:   "test-hash",
			CapturedAt: start,
		},
	}
	if err := led.AppendSignal(entry); err != nil {
		t.Fatal(err)
	}
	positions := map[string]ledger.PositionState{
		"600000": {StockCode: "600000", Quantity: 1200, AveragePrice: 32.10},
	}
	if err := led.RecordExecutionState("sig-qty-1",
		ledger.ExecutionRecord{Status: "filled", ExecQty: 1200, ExecPrice: 32.10},
		1_000_000-1200*32.10, positions,
		ledger.EquityPoint{Date: start, Cash: 1_000_000 - 1200*32.10, Value: 1200 * 32.10, Total: 1_000_000}); err != nil {
		t.Fatal(err)
	}

	s := &Server{tradingDB: tradingStore, ledger: led}
	router := gin.New()
	router.GET("/api/trades/positions", s.handleTradePositions)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/api/trades/positions", nil)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", w.Code, w.Body.String())
	}

	var body struct {
		Positions []struct {
			Code     string `json:"code"`
			Quantity int    `json:"quantity"`
		} `json:"positions"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if len(body.Positions) != 1 {
		t.Fatalf("positions count = %d, want 1; body: %s", len(body.Positions), w.Body.String())
	}
	if body.Positions[0].Code != "600000" || body.Positions[0].Quantity != 1200 {
		t.Fatalf("position = %+v, want code 600000 quantity 1200", body.Positions[0])
	}
}
