package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/sjzsdu/tongstock/pkg/storage"
	"github.com/sjzsdu/tongstock/pkg/trading"
)

type positionResponse struct {
	Code          string  `json:"code"`
	Quantity      int     `json:"quantity"`
	QuantityKnown bool    `json:"quantity_known"`
	AverageCost   float64 `json:"average_cost"`
}

func newTradeRouter(t *testing.T) (*gin.Engine, *storage.Storage, *trading.Store) {
	t.Helper()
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
	s := &Server{tradingDB: tradingStore}
	router := gin.New()
	router.POST("/api/trades", s.handleTradeCreate)
	router.GET("/api/trades/positions", s.handleTradePositions)
	return router, store, tradingStore
}

func postTrade(t *testing.T, router *gin.Engine, body string) int {
	t.Helper()
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/api/trades", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	router.ServeHTTP(w, req)
	return w.Code
}

func getPositions(t *testing.T, router *gin.Engine) []positionResponse {
	t.Helper()
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/api/trades/positions", nil)
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body: %s", w.Code, w.Body.String())
	}
	var body struct {
		Positions []positionResponse `json:"positions"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Positions
}

func positionByCode(positions []positionResponse, code string) (positionResponse, bool) {
	for _, p := range positions {
		if p.Code == code {
			return p, true
		}
	}
	return positionResponse{}, false
}

func TestHandleTradePositionsUsesUserTrades(t *testing.T) {
	router, _, _ := newTradeRouter(t)
	for _, body := range []string{
		`{"code":"600000","name":"浦发银行","action":"buy","price":32.10,"quantity":1200}`,
		`{"code":"000001","name":"平安银行","action":"buy","price":148.60,"quantity":200}`,
		`{"code":"000002","name":"万科A","action":"buy","price":17.80,"quantity":800}`,
	} {
		if code := postTrade(t, router, body); code != http.StatusOK {
			t.Fatalf("create trade status = %d, want 200", code)
		}
	}

	positions := getPositions(t, router)
	if len(positions) != 3 {
		t.Fatalf("positions count = %d, want 3", len(positions))
	}
	want := map[string]positionResponse{
		"600000": {Code: "600000", Quantity: 1200, QuantityKnown: true, AverageCost: 32.10},
		"000001": {Code: "000001", Quantity: 200, QuantityKnown: true, AverageCost: 148.60},
		"000002": {Code: "000002", Quantity: 800, QuantityKnown: true, AverageCost: 17.80},
	}
	for code, expected := range want {
		got, ok := positionByCode(positions, code)
		if !ok {
			t.Fatalf("position %s missing", code)
		}
		if got != expected {
			t.Errorf("position %s = %+v, want %+v", code, got, expected)
		}
	}
}

func TestHandleTradePositionsWeightedAverageCost(t *testing.T) {
	router, _, _ := newTradeRouter(t)
	for _, body := range []string{
		`{"code":"600000","action":"buy","price":30,"quantity":1000}`,
		`{"code":"600000","action":"buy","price":40,"quantity":1000}`,
	} {
		if code := postTrade(t, router, body); code != http.StatusOK {
			t.Fatalf("create trade status = %d, want 200", code)
		}
	}

	positions := getPositions(t, router)
	if len(positions) != 1 {
		t.Fatalf("positions count = %d, want 1", len(positions))
	}
	if positions[0] != (positionResponse{Code: "600000", Quantity: 2000, QuantityKnown: true, AverageCost: 35}) {
		t.Fatalf("position = %+v, want quantity 2000 average_cost 35", positions[0])
	}
}

func TestHandleTradePositionsSellReducesAndCloses(t *testing.T) {
	router, _, _ := newTradeRouter(t)
	for _, body := range []string{
		`{"code":"600000","action":"buy","price":30,"quantity":1000}`,
		`{"code":"600000","action":"buy","price":40,"quantity":1000}`,
		`{"code":"600000","action":"sell","price":50,"quantity":400}`,
	} {
		if code := postTrade(t, router, body); code != http.StatusOK {
			t.Fatalf("create trade status = %d, want 200", code)
		}
	}

	positions := getPositions(t, router)
	if len(positions) != 1 || positions[0].Quantity != 1600 || !positions[0].QuantityKnown || positions[0].AverageCost != 35 {
		t.Fatalf("after partial sell = %+v, want quantity 1600 average_cost 35", positions)
	}

	if code := postTrade(t, router, `{"code":"600000","action":"sell","price":50,"quantity":1600}`); code != http.StatusOK {
		t.Fatalf("close trade status = %d, want 200", code)
	}
	if positions := getPositions(t, router); len(positions) != 0 {
		t.Fatalf("after full sell = %+v, want no positions", positions)
	}
}

func TestHandleTradePositionsLegacyQuantityIsUnknown(t *testing.T) {
	router, _, tradingStore := newTradeRouter(t)
	// 历史成交没有股数，不能编造数量或成本。
	if _, err := tradingStore.Create(trading.Trade{
		Code: "600000", Name: "浦发银行", Action: trading.TradeBuy, Price: 32.10,
	}); err != nil {
		t.Fatal(err)
	}

	positions := getPositions(t, router)
	if len(positions) != 1 || positions[0] != (positionResponse{Code: "600000", Quantity: 0, QuantityKnown: false, AverageCost: 0}) {
		t.Fatalf("legacy position = %+v, want quantity 0 quantity_known false average_cost 0", positions)
	}
}

func TestHandleTradePositionsUnknownPlusKnownBuyStaysUnknown(t *testing.T) {
	router, _, tradingStore := newTradeRouter(t)
	// 历史买入没有股数，随后又买入 1000 股：整只持仓必须保持未知。
	if _, err := tradingStore.Create(trading.Trade{
		Code: "600000", Action: trading.TradeBuy, Price: 20,
	}); err != nil {
		t.Fatal(err)
	}
	if code := postTrade(t, router, `{"code":"600000","action":"buy","price":30,"quantity":1000}`); code != http.StatusOK {
		t.Fatalf("create trade status = %d, want 200", code)
	}

	positions := getPositions(t, router)
	if len(positions) != 1 || positions[0] != (positionResponse{Code: "600000", Quantity: 0, QuantityKnown: false, AverageCost: 0}) {
		t.Fatalf("mixed position = %+v, want unknown (quantity 0, average_cost 0)", positions)
	}
}

func TestHandleTradePositionsUnknownPositionSellKeepsIt(t *testing.T) {
	router, _, tradingStore := newTradeRouter(t)
	if _, err := tradingStore.Create(trading.Trade{
		Code: "600000", Action: trading.TradeBuy, Price: 20,
	}); err != nil {
		t.Fatal(err)
	}
	// 数量未知时卖出不得按 0 判定为清仓。
	if code := postTrade(t, router, `{"code":"600000","action":"sell","price":25,"quantity":100}`); code != http.StatusOK {
		t.Fatalf("sell status = %d, want 200", code)
	}

	positions := getPositions(t, router)
	if len(positions) != 1 || positions[0].Code != "600000" || positions[0].QuantityKnown || positions[0].Quantity != 0 {
		t.Fatalf("after sell = %+v, want the unknown position retained", positions)
	}
}

func TestHandleTradeCreateRequiresQuantity(t *testing.T) {
	router, _, _ := newTradeRouter(t)
	if code := postTrade(t, router, `{"code":"600000","action":"buy","price":10}`); code != http.StatusBadRequest {
		t.Fatalf("missing quantity status = %d, want 400", code)
	}
	if code := postTrade(t, router, `{"code":"600000","action":"buy","price":10,"quantity":100}`); code != http.StatusOK {
		t.Fatalf("valid quantity status = %d, want 200", code)
	}
	positions := getPositions(t, router)
	if len(positions) != 1 || positions[0] != (positionResponse{Code: "600000", Quantity: 100, QuantityKnown: true, AverageCost: 10}) {
		t.Fatalf("position = %+v, want quantity 100 average_cost 10", positions)
	}
}
