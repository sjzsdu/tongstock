package paradigmalert

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/sjzsdu/tongstock/internal/paradigms"
	"github.com/sjzsdu/tongstock/pkg/tdx/protocol"
)

// 这些用例从 WAN-418 删除的 pkg/server/paradigm_improvements_test.go 与
// paradigm_lifecycle_test.go 迁出：求值逻辑搬到 internal/paradigmalert 后，
// 同一组行为断言必须继续成立。

func TestEvaluateStructuredCondition(t *testing.T) {
	indicator := map[string]float64{
		"close": 11, "ma20": 10, "rsi14": 72, "volume": 200, "avg_volume_20": 100,
	}
	cases := []struct {
		name string
		cond paradigms.Condition
		want string
	}{
		{"gt-indicator", paradigms.Condition{Indicator: "close", Operator: "gt", Value: "MA20"}, "met"},
		{"lt-number", paradigms.Condition{Indicator: "rsi14", Operator: "lt", Value: "70"}, "not_met"},
		{"between", paradigms.Condition{Indicator: "rsi14", Operator: "between", Value: "70-80"}, "met"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ec := EvaluatedCondition{Condition: formatConditionText(tc.cond), Type: "buy"}
			evaluateSingleCondition(&ec, tc.cond, indicator)
			if ec.Status != tc.want {
				t.Fatalf("status=%s want=%s value=%s", ec.Status, tc.want, ec.Value)
			}
		})
	}
}

func TestEvaluateSingleConditionTextPatterns(t *testing.T) {
	indicator := map[string]float64{
		"close": 10.2, "ma20": 10.5, "ma10": 10.1,
		"rsi14": 72, "macd_dif": 0.35, "volume": 200, "avg_volume_20": 100,
	}
	cases := []struct {
		name      string
		condition string
		want      string
	}{
		{"rsi-overbought", "RSI14 > 70", "met"},
		{"rsi-oversold", "RSI14 < 30", "not_met"},
		{"macd-golden", "MACD 金叉", "met"},
		{"price-break", "跌破 10.5", "met"},
		{"volume-ratio", "放量", "met"},
		{"ma-pair", "MA20 > MA10", "met"},
		{"unmatched", "某未知描述", "unknown"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ec := EvaluatedCondition{Condition: tc.condition, Type: "buy"}
			evaluateSingleCondition(&ec, paradigms.Condition{Indicator: tc.condition, Operator: "describe"}, indicator)
			if ec.Status != tc.want {
				t.Fatalf("condition=%q status=%s want=%s value=%s", tc.condition, ec.Status, tc.want, ec.Value)
			}
		})
	}
}

func TestFormatConditionText(t *testing.T) {
	if got := formatConditionText(paradigms.Condition{Indicator: "close", Operator: "describe"}); got != "close" {
		t.Fatalf("describe text = %q, want close", got)
	}
	if got := formatConditionText(paradigms.Condition{Indicator: "close", Operator: "gt", Value: "MA20"}); got != "close gt MA20" {
		t.Fatalf("structured text = %q, want 'close gt MA20'", got)
	}
}

type fakeKlineFetcher struct {
	bars []*protocol.Kline
	err  error
}

func (f fakeKlineFetcher) FetchKlineAll(string, uint8) ([]*protocol.Kline, error) {
	return f.bars, f.err
}

func risingKlines(n int) []*protocol.Kline {
	bars := make([]*protocol.Kline, n)
	for i := range bars {
		bars[i] = &protocol.Kline{Close: 10 + float64(i)*0.05, Volume: 1000}
	}
	return bars
}

func TestScannerScanAndAlerts(t *testing.T) {
	store, err := paradigms.NewStore()
	if err != nil {
		t.Fatal(err)
	}
	p := &paradigms.Paradigm{
		ID: "p1", StockCode: "000001", StockName: "平安银行", Side: "buy",
		BuyConds: []paradigms.Condition{{Indicator: "close", Operator: "gt", Value: "10"}},
	}
	if err := store.Save(p); err != nil {
		t.Fatal(err)
	}

	scanner := New(fakeKlineFetcher{bars: risingKlines(30)}, store)
	scanner.Scan(context.Background())
	alerts, last := scanner.Alerts()
	if last.IsZero() {
		t.Fatal("last scan time must be set")
	}
	if len(alerts) != 1 {
		t.Fatalf("alerts = %d, want 1: %+v", len(alerts), alerts)
	}
	if alerts[0].ParadigmID != "p1" || alerts[0].Type != "buy" || alerts[0].Status != "met" {
		t.Fatalf("unexpected alert: %+v", alerts[0])
	}

	// 返回的切片必须是副本：调用方改动不能污染缓存。
	alerts[0].Status = "tampered"
	again, _ := scanner.Alerts()
	if again[0].Status != "met" {
		t.Fatal("Alerts must return a defensive copy")
	}
}

func TestScannerAlertsConcurrentWithScan(t *testing.T) {
	store, err := paradigms.NewStore()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(&paradigms.Paradigm{
		ID: "p1", StockCode: "000001", Side: "buy",
		BuyConds: []paradigms.Condition{{Indicator: "close", Operator: "gt", Value: "10"}},
	}); err != nil {
		t.Fatal(err)
	}
	scanner := New(fakeKlineFetcher{bars: risingKlines(30)}, store)

	var wg sync.WaitGroup
	wg.Add(3)
	go func() {
		defer wg.Done()
		for i := 0; i < 200; i++ {
			scanner.Scan(context.Background())
		}
	}()
	for g := 0; g < 2; g++ {
		go func(id int) {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				alerts, _ := scanner.Alerts()
				if len(alerts) > 2 {
					t.Errorf("reader %d: unexpected alert count %d", id, len(alerts))
					return
				}
			}
		}(g)
	}
	wg.Wait()
}

func TestScannerWithFailingFetcherKeepsEmptyCache(t *testing.T) {
	store, err := paradigms.NewStore()
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(&paradigms.Paradigm{
		ID: "p1", StockCode: "000001", Side: "buy",
		BuyConds: []paradigms.Condition{{Indicator: "close", Operator: "gt", Value: "10"}},
	}); err != nil {
		t.Fatal(err)
	}
	scanner := New(fakeKlineFetcher{err: fmt.Errorf("offline")}, store)
	scanner.Scan(context.Background())
	alerts, _ := scanner.Alerts()
	if len(alerts) != 0 {
		t.Fatalf("alerts = %+v, want empty when klines cannot be fetched", alerts)
	}
}
