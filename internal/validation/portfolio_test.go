package validation

import (
	"context"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/internal/methods"
)

// trendMethod 构造一个需要 120 根 K 线才能判定的趋势方法：
// close > ma60 且 ma60 > ma120。没有预热时，63 个交易日的验证窗口
// 里 ma120 永远算不出来，方法会被误判成「没有信号」。
func trendMethod(t *testing.T) *methods.CompiledMethod {
	t.Helper()
	pct := 0.10
	compiled, _, err := methods.Compile(&methods.Candidate{
		Name:           "预热测试: ma60 在 ma120 上方",
		SourceKind:     "structured",
		Universe:       "universe_usable",
		FeatureDeps:    []string{"close", "ma60", "ma120"},
		PositionMode:   "pct_equity",
		PositionPct:    &pct,
		HoldingMaxDays: 60,
		Entry: map[string]any{
			"type": "and",
			"children": []any{
				map[string]any{"type": "compare", "op": "gt",
					"left":  map[string]any{"type": "indicator", "indicator": "close"},
					"right": map[string]any{"type": "indicator", "indicator": "ma60"}},
				map[string]any{"type": "compare", "op": "gt",
					"left":  map[string]any{"type": "indicator", "indicator": "ma60"},
					"right": map[string]any{"type": "indicator", "indicator": "ma120"}},
			},
		},
		Exit: map[string]any{"type": "compare", "op": "lt",
			"left":  map[string]any{"type": "indicator", "indicator": "close"},
			"right": map[string]any{"type": "indicator", "indicator": "ma60"}},
	})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	return compiled
}

// syntheticBars 生成逐日上涨的确定性 K 线，日期从 2024-01-01 起按自然日递增。
func syntheticBars(t *testing.T, code string, n int) []BacktestBar {
	t.Helper()
	start, err := time.Parse("2006-01-02", "2024-01-01")
	if err != nil {
		t.Fatal(err)
	}
	bars := make([]BacktestBar, 0, n)
	price := 10.0
	for i := 0; i < n; i++ {
		date := start.AddDate(0, 0, i).Format("2006-01-02")
		bars = append(bars, BacktestBar{
			Code: code, Date: date, Open: price, High: price * 1.01,
			Low: price * 0.99, Close: price, Volume: 1_000_000,
			Amount: 1_000_000 * price, PreClose: price,
		})
		price *= 1.002
	}
	return bars
}

// TestWarmupBarsEnableLongWindowIndicators 证明预热让长周期指标在
// 63 个交易日的验证窗口内可用：同一段 sequence，不预热 0 笔交易，预热后有交易。
func TestWarmupBarsEnableLongWindowIndicators(t *testing.T) {
	method := trendMethod(t)
	all := syntheticBars(t, "600000", 200)
	// 段内 60 根，前面 140 根作为预热。
	segmentStart := 140
	tradable := all[segmentStart:]

	cfg := DefaultBacktestConfig()
	cfg.PositionPct = 0.10

	// 不预热：ma120 在 60 根窗口里不可用。
	noWarmup := cfg
	noWarmup.WarmupBars = 0
	cold, err := RunBacktest(context.Background(), method, tradable, noWarmup)
	if err != nil {
		t.Fatalf("backtest without warmup: %v", err)
	}
	if len(cold.Trades) != 0 {
		t.Fatalf("ma120 should be unavailable in a 60-bar window, got %d trades", len(cold.Trades))
	}

	// 预热：把窗口之前的历史喂给指标，第一个可交易日就能判定。
	withWarmup := cfg
	withWarmup.WarmupBars = segmentStart
	warm, err := RunBacktest(context.Background(), method, all, withWarmup)
	if err != nil {
		t.Fatalf("backtest with warmup: %v", err)
	}
	if len(warm.Trades) == 0 {
		t.Fatal("warmup should let ma120 become available inside the segment")
	}
	firstSignal := all[segmentStart].Date
	for _, trade := range warm.Trades {
		if trade.BuySignalDate < firstSignal {
			t.Fatalf("trade signal %s is before trade start %s", trade.BuySignalDate, firstSignal)
		}
	}
	for _, point := range warm.EquityCurve {
		if point.Date < firstSignal {
			t.Fatalf("equity point %s is inside warmup", point.Date)
		}
	}
}

// TestPortfolioBacktestSharesCashAcrossSignals 验证组合账户：现金共享、
// 仓位按比例分配、并发持仓受现金约束，而不是每只股票各开一个账户。
func TestPortfolioBacktestSharesCashAcrossSignals(t *testing.T) {
	pct := 0.10
	compiled, _, err := methods.Compile(&methods.Candidate{
		Name:         "组合测试: 永远是买点",
		SourceKind:   "structured",
		Universe:     "universe_usable",
		FeatureDeps:  []string{"close"},
		PositionMode: "pct_equity",
		PositionPct:  &pct,
		Entry: map[string]any{"type": "compare", "op": "gt",
			"left":  map[string]any{"type": "indicator", "indicator": "close"},
			"right": map[string]any{"type": "constant", "value": 0}},
		Exit: map[string]any{"type": "compare", "op": "lt",
			"left":  map[string]any{"type": "indicator", "indicator": "close"},
			"right": map[string]any{"type": "constant", "value": 0}},
	})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}

	series := []PortfolioSeries{
		{Code: "000001", Bars: syntheticBars(t, "000001", 30)},
		{Code: "000002", Bars: syntheticBars(t, "000002", 30)},
		{Code: "000003", Bars: syntheticBars(t, "000003", 30)},
	}
	base := PortfolioConfig{
		InitialCash: 1_000_000,
		PositionPct: 0.10,
		TradeStart:  series[0].Bars[1].Date,
		CostModel:   DefaultBacktestConfig().CostModel,
		Constraints: DefaultBacktestConfig().Constraints,
	}

	result, err := RunPortfolioBacktest(context.Background(), compiled, series, base)
	if err != nil {
		t.Fatalf("portfolio backtest: %v", err)
	}
	if len(result.Trades) != 3 {
		t.Fatalf("three codes with always-true entry should fill three 10%% positions, got %d trades", len(result.Trades))
	}
	if len(result.EquityCurve) != 29 {
		t.Fatalf("equity curve should cover 29 tradable dates, got %d", len(result.EquityCurve))
	}
	for _, point := range result.EquityCurve {
		if point.Date < base.TradeStart {
			t.Fatalf("equity point %s is before trade start", point.Date)
		}
	}

	// 单笔 60% 仓位：买入总额受同一账户现金约束，不可能超过初始资金。
	heavy := base
	heavy.PositionPct = 0.60
	result, err = RunPortfolioBacktest(context.Background(), compiled, series, heavy)
	if err != nil {
		t.Fatalf("portfolio backtest: %v", err)
	}
	notional := 0.0
	for _, trade := range result.Trades {
		buy := trade.BuyPrice * float64(trade.Quantity)
		if buy > 0.61*base.InitialCash {
			t.Fatalf("single position %.0f exceeds 60%% of initial cash", buy)
		}
		notional += buy
	}
	if notional > base.InitialCash {
		t.Fatalf("total buy notional %.0f exceeds initial cash %.0f: cash is not shared", notional, base.InitialCash)
	}

	// MaxPositions=1 时，即使仓位只有 10%，也只允许一个并发持仓。
	capped := base
	capped.MaxPositions = 1
	result, err = RunPortfolioBacktest(context.Background(), compiled, series, capped)
	if err != nil {
		t.Fatalf("portfolio backtest: %v", err)
	}
	if len(result.Trades) != 1 {
		t.Fatalf("MaxPositions=1 should cap concurrent positions, got %d trades", len(result.Trades))
	}
	if result.Stats.TotalTrades != len(result.Trades) {
		t.Fatalf("stats trades %d != trades %d", result.Stats.TotalTrades, len(result.Trades))
	}
}

// TestPortfolioMatchesSingleBacktestForOneSeries 单只股票时，组合账户
// 与单股引擎必须给出同一批交易（同一份本金、同一个 10% 仓位、同一套成本）。
func TestPortfolioMatchesSingleBacktestForOneSeries(t *testing.T) {
	method := trendMethod(t)
	bars := syntheticBars(t, "600000", 200)
	// 制造一段回撤，让止损/离场规则真的触发。
	for i := 120; i < 150; i++ {
		bars[i].Close = bars[120].Close * (1 - 0.004*float64(i-120))
		bars[i].Open = bars[i].Close
		bars[i].High = bars[i].Close * 1.01
		bars[i].Low = bars[i].Close * 0.99
	}

	cfg := DefaultBacktestConfig()
	cfg.PositionPct = 0.10
	cfg.WarmupBars = 130
	single, err := RunBacktest(context.Background(), method, bars, cfg)
	if err != nil {
		t.Fatalf("single backtest: %v", err)
	}

	portfolio, err := RunPortfolioBacktest(context.Background(), method,
		[]PortfolioSeries{{Code: "600000", Bars: bars}},
		PortfolioConfig{
			InitialCash: cfg.InitialCash,
			PositionPct: cfg.PositionPct,
			TradeStart:  bars[cfg.WarmupBars].Date,
			CostModel:   cfg.CostModel,
			Constraints: cfg.Constraints,
		})
	if err != nil {
		t.Fatalf("portfolio backtest: %v", err)
	}

	if len(single.Trades) != len(portfolio.Trades) {
		t.Fatalf("trades: single=%d portfolio=%d", len(single.Trades), len(portfolio.Trades))
	}
	for i := range single.Trades {
		a, b := single.Trades[i], portfolio.Trades[i]
		if a.BuyExecutionDate != b.BuyExecutionDate || a.SellExecutionDate != b.SellExecutionDate ||
			a.Quantity != b.Quantity {
			t.Fatalf("trade %d differs: single=%+v portfolio=%+v", i, a, b)
		}
	}
	if diff := single.Stats.TotalReturn - portfolio.Stats.TotalReturn; diff > 1e-9 || diff < -1e-9 {
		t.Fatalf("total return differs: single=%.6f portfolio=%.6f",
			single.Stats.TotalReturn, portfolio.Stats.TotalReturn)
	}
}

// TestSegmentBarsWithWarmup 验证窗口切片包含预热且不越过窗口末尾。
func TestSegmentBarsWithWarmup(t *testing.T) {
	all := syntheticBars(t, "600000", 400)
	start, end := all[300].Date, all[362].Date
	seg, warmup, err := segmentBarsWithWarmup(all, start, end)
	if err != nil {
		t.Fatal(err)
	}
	if warmup != maxWarmupBars {
		t.Fatalf("warmup = %d, want %d", warmup, maxWarmupBars)
	}
	if len(seg) != maxWarmupBars+63 {
		t.Fatalf("bars = %d, want %d", len(seg), maxWarmupBars+63)
	}
	if seg[len(seg)-1].Date != end {
		t.Fatalf("last bar = %s, want %s", seg[len(seg)-1].Date, end)
	}
	if seg[warmup].Date != start {
		t.Fatalf("first tradable bar = %s, want %s", seg[warmup].Date, start)
	}
	if _, _, err := segmentBarsWithWarmup(all, all[380].Date, all[380].Date); err == nil {
		t.Fatal("a segment with fewer than 2 bars must fail closed")
	}
}
