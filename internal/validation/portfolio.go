package validation

import (
	"context"
	"fmt"
	"math"
	"sort"

	"github.com/sjzsdu/tongstock/internal/methods"
	"github.com/sjzsdu/tongstock/internal/trading"
)

// ============================================================================
// 组合级回测 — 全股票池验证的正确计量单位
//
// 单股回测（RunBacktest）把每个信号当成独立账户：每只股票各自一份本金、
// 10% 仓位。把上千个这种账户的夏普取均值，量到的是「单只股票在持有期的
// 波动特征」，不是「按这个方法选股、实际同时持有若干只股票的组合表现」：
// 闲置现金把日收益压成大量 0，夏普被 sqrt(持仓天数占比) 系统性压低，
// 又和满仓等权基准不同资本、不同暴露，超额收益不可比。
//
// 组合回测把同一验证窗口内所有股票的信号放进一个账户：现金共享、每个仓位
// 按 PositionPct 分配、持仓数由现金和 MaxPositions 约束。净值曲线、夏普、
// 最大回撤都是组合口径，和同一批股票等权买入持有的基准同资本、同窗口，
// 可以直接比较。
// ============================================================================

// PortfolioSeries 是一只股票在一个验证窗口内的 K 线序列。
// Bars 必须按日期升序；TradeStart 之前的 bar 只用于指标预热。
type PortfolioSeries struct {
	Code string
	Bars []BacktestBar
}

// PortfolioConfig 组合回测配置。
type PortfolioConfig struct {
	InitialCash float64
	PositionPct float64 // 单个仓位占当前净值的比例 (0,1]
	// MaxPositions 是并发持仓上限；0 = 只受现金约束
	//（10% 仓位 + 不能透支 → 最多 10 个仓位）。
	MaxPositions int
	TradeStart   string // YYYY-MM-DD；早于它的 bar 只预热，不交易、不记净值
	CostModel    trading.CostModel
	Constraints  trading.TradingConstraints
}

// minPositionFraction 是单笔最小建仓比例：预算不足一个完整仓位的 25% 时
// 放弃买入，避免现金见底后出现 100 股的「零钱仓位」。
const minPositionFraction = 0.25

func (c PortfolioConfig) validate() error {
	if c.InitialCash <= 0 {
		return fmt.Errorf("initial cash must be positive")
	}
	if c.PositionPct <= 0 || c.PositionPct > 1 {
		return fmt.Errorf("position pct must be in (0, 1]")
	}
	if c.MaxPositions < 0 {
		return fmt.Errorf("max positions must be >= 0")
	}
	if c.TradeStart == "" {
		return fmt.Errorf("trade start is required")
	}
	return nil
}

// portfolioState 是单只股票在组合里的执行状态。
type portfolioState struct {
	code      string
	bars      []BacktestBar
	cursor    int
	hist      []methods.Bar
	lastClose float64
	lastDate  string
	position  *positionState
	pending   *pendingOrder
}

// pushBar 把一根 K 线追加进指标窗口并返回执行器用的当日 bar。
// 窗口按 260+64 根分块裁剪，摊还 O(1)，避免逐日复制全历史。
func (s *portfolioState) pushBar(bar BacktestBar) methods.Bar {
	converted := bar.ToMethodsBar()
	s.hist = append(s.hist, converted)
	if len(s.hist) > maxHistoryBars+64 {
		copy(s.hist, s.hist[len(s.hist)-maxHistoryBars:])
		s.hist = s.hist[:maxHistoryBars]
	}
	return converted
}

// RunPortfolioBacktest 在多个标的的 K 线上执行一个共享账户的组合回测。
//
// 信号逻辑与单股引擎一致：收盘后评估 Entry/Exit，次日开盘执行，涨跌停/停牌
// 拒绝成交。差别只有账户：现金共享、每笔仓位 = 当前净值 × PositionPct、
// 并发仓位受 MaxPositions 与现金约束。同一天信号多于空位时按代码升序成交，
// 保证结果可复现、不引入排序参数。
func RunPortfolioBacktest(ctx context.Context, m *methods.CompiledMethod, universe []PortfolioSeries, cfg PortfolioConfig) (*BacktestResult, error) {
	if m == nil || !m.IsExecutable() {
		return nil, fmt.Errorf("method is not executable")
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}

	states := make([]portfolioState, 0, len(universe))
	dateSet := map[string]struct{}{}
	for _, series := range universe {
		if len(series.Bars) < 2 {
			continue
		}
		st := portfolioState{code: series.Code, bars: series.Bars}
		// 预热：TradeStart 之前的 bar 只进指标窗口。
		for st.cursor < len(st.bars) && st.bars[st.cursor].Date < cfg.TradeStart {
			bar := st.bars[st.cursor]
			st.pushBar(bar)
			st.lastClose = bar.Close
			st.lastDate = bar.Date
			st.cursor++
		}
		for i := st.cursor; i < len(st.bars); i++ {
			dateSet[st.bars[i].Date] = struct{}{}
		}
		states = append(states, st)
	}
	if len(dateSet) == 0 {
		return nil, fmt.Errorf("no bars on or after trade start %s", cfg.TradeStart)
	}
	// states 按调用方传入顺序排列；这里按代码排序，让同日多信号成交顺序确定。
	sort.SliceStable(states, func(i, j int) bool { return states[i].code < states[j].code })

	dates := make([]string, 0, len(dateSet))
	for date := range dateSet {
		dates = append(dates, date)
	}
	sort.Strings(dates)

	cash := cfg.InitialCash
	equity := cfg.InitialCash
	totalCost := 0.0
	openPositions := 0
	var trades []TradeRecord
	equityCurve := make([]EquityPoint, 0, len(dates))

	buyCfg := BacktestConfig{
		InitialCash: cfg.InitialCash, PositionPct: 1,
		CostModel: cfg.CostModel, Constraints: cfg.Constraints,
	}

	type activeBar struct {
		st  *portfolioState
		bar *BacktestBar
	}

	for _, date := range dates {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		active := make([]activeBar, 0, 64)
		for i := range states {
			st := &states[i]
			if st.cursor < len(st.bars) && st.bars[st.cursor].Date == date {
				active = append(active, activeBar{st: st, bar: &st.bars[st.cursor]})
				st.cursor++
			}
		}
		if len(active) == 0 {
			continue
		}

		// 1) 开盘卖出：释放的现金当天可用于买入。
		for _, a := range active {
			st := a.st
			if st.pending == nil || st.pending.side != trading.OrderSell || st.position == nil {
				continue
			}
			if a.bar.Suspended {
				continue
			}
			fill := trySell(cfg.CostModel, st.position, *a.bar)
			if fill == nil {
				continue // 跌停无法卖出，本次信号作废
			}
			gross := (fill.Price - st.position.entryPrice) * float64(fill.Quantity)
			netPnL := gross - st.position.buyCost - fill.Cost.Total
			trades = append(trades, makeTrade(st.position, fill, *a.bar, st.pending.signalDate, netPnL))
			cash += fill.Price*float64(fill.Quantity) - fill.Cost.Total
			totalCost += fill.Cost.Total
			st.position = nil
			openPositions--
		}

		// 2) 开盘买入：预算 = 上一交易日收盘净值 × 仓位比例，且不超过可用现金。
		// 现金不够一个像样仓位时宁可不买：用零钱买 100 股（占净值 0.1%）不是
		// 这个方法原本的仓位语义，只会制造噪音交易和相对成本。
		fullBudget := equity * cfg.PositionPct
		for _, a := range active {
			st := a.st
			if st.pending == nil || st.pending.side != trading.OrderBuy || st.position != nil {
				continue
			}
			if a.bar.Suspended {
				continue
			}
			budget := fullBudget
			if budget > cash {
				budget = cash
			}
			if budget < fullBudget*minPositionFraction {
				continue
			}
			pos := tryBuyWithBudget(buyCfg, budget, *a.bar, st.pending.signalDate)
			if pos == nil {
				continue
			}
			st.position = pos
			cash -= pos.entryPrice*float64(pos.quantity) + pos.buyCost
			totalCost += pos.buyCost
			openPositions++
		}

		// 3) 收盘评估信号（只生成次日待执行订单）。
		// 订单只在下一个交易日尝试一次：没有 K 线或涨跌停不成交就作废。
		for i := range states {
			states[i].pending = nil
		}
		pendingBuys := 0
		for _, a := range active {
			st := a.st
			st.lastClose = a.bar.Close
			st.lastDate = a.bar.Date
			mBar := st.pushBar(*a.bar)
			if a.bar.Suspended {
				continue
			}
			if st.position != nil {
				exitResult, err := m.Exit(mBar, st.hist, &methods.PositionState{
					EntryPrice: st.position.entryPrice,
					EntryDate:  st.position.entryDate,
				})
				if err != nil {
					return nil, fmt.Errorf("evaluate exit %s %s: %w", st.code, date, err)
				}
				if exitResult.Matched {
					st.pending = &pendingOrder{side: trading.OrderSell, signalDate: date}
				}
				continue
			}
			if cfg.MaxPositions > 0 && openPositions+pendingBuys >= cfg.MaxPositions {
				continue
			}
			entryResult, err := m.Entry(mBar, st.hist)
			if err != nil {
				return nil, fmt.Errorf("evaluate entry %s %s: %w", st.code, date, err)
			}
			if entryResult.Matched {
				st.pending = &pendingOrder{side: trading.OrderBuy, signalDate: date}
				pendingBuys++
			}
		}

		// 4) 收盘净值。
		equity = cash
		for i := range states {
			st := &states[i]
			if st.position != nil && st.lastClose > 0 {
				equity += st.lastClose * float64(st.position.quantity)
			}
		}
		equityCurve = append(equityCurve, EquityPoint{Date: date, Equity: equity})
	}

	// 段末强制平仓：不这样做，长持有期方法在每个窗口里都没有一笔已完成交易。
	for i := range states {
		st := &states[i]
		if st.position == nil || st.lastClose <= 0 {
			continue
		}
		price := st.lastClose * (1 - cfg.CostModel.SlippageBps/10_000)
		cost := cfg.CostModel.CalculateCost(trading.OrderSell, price, st.position.quantity)
		fill := &trading.Fill{
			StockCode: st.code, Side: trading.OrderSell, Quantity: st.position.quantity,
			Price: price, SignalPrice: price, ExecutionDate: mustParseDate(st.lastDate),
			Cost: cost, Status: trading.FillFilled,
		}
		gross := (price - st.position.entryPrice) * float64(st.position.quantity)
		netPnL := gross - st.position.buyCost - cost.Total
		trades = append(trades, makeTrade(st.position, fill, BacktestBar{Date: st.lastDate}, st.lastDate, netPnL))
		cash += price*float64(st.position.quantity) - cost.Total
		totalCost += cost.Total
		st.position = nil
	}
	if len(equityCurve) > 0 {
		equityCurve[len(equityCurve)-1].Equity = cash
	}

	stats := computeStats(trades, equityCurve, cfg.InitialCash, totalCost)
	return &BacktestResult{Trades: trades, EquityCurve: equityCurve, Stats: stats}, nil
}

// benchmarkSharpeFromCrossSection 由「日期 → 横截面收益和 / 样本数」计算
// 等权基准的年化夏普，口径与组合净值一致（同一批交易日、同一窗口）。
func benchmarkSharpeFromCrossSection(sums map[string]float64, counts map[string]int) float64 {
	if len(counts) < 2 {
		return 0
	}
	rets := make([]float64, 0, len(counts))
	for date, count := range counts {
		if count > 0 {
			rets = append(rets, sums[date]/float64(count))
		}
	}
	if len(rets) < 2 {
		return 0
	}
	mean, std := meanStd(rets)
	if std == 0 {
		return 0
	}
	return mean / std * math.Sqrt(252)
}
