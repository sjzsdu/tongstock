package methods

import (
	"math"
	"strconv"
	"strings"
)

// ComputeBuiltinIndicator 在升序 bars 上计算内建指标，最后一根视为执行日。
//
// 这是执行器（在线判定）与离线特征物化（选股链路）共用的唯一实现，
// 保证「研究时算出的值」与「交易时算出的值」完全一致。
// 返回 false 表示数据不足或指标名不受支持——调用方必须 fail closed，
// 禁止用零值或默认值冒充真实计算。
func ComputeBuiltinIndicator(name string, bars []Bar) (float64, bool) {
	if len(bars) == 0 {
		return 0, false
	}
	lower := strings.ToLower(strings.TrimSpace(name))
	last := bars[len(bars)-1]
	switch lower {
	case "open":
		return last.Open, true
	case "high":
		return last.High, true
	case "low":
		return last.Low, true
	case "close":
		return last.Close, true
	case "volume":
		return last.Volume, true
	case "amount":
		return last.Amount, true
	}
	switch {
	case strings.HasPrefix(lower, "volma"):
		if n, err := parseIntSuffix(lower, len("volma")); err == nil && n > 0 {
			return smaVolume(bars, n)
		}
	case strings.HasPrefix(lower, "volratio"):
		if n, err := parseIntSuffix(lower, len("volratio")); err == nil && n > 0 {
			return volumeRatio(bars, n)
		}
	case strings.HasPrefix(lower, "volatility"):
		if n, err := parseIntSuffix(lower, len("volatility")); err == nil && n > 1 {
			return rollingVolatility(bars, n)
		}
	case strings.HasPrefix(lower, "obv"):
		if n, err := parseIntSuffix(lower, len("obv")); err == nil && n > 0 {
			return onBalanceVolume(bars, n)
		}
	case strings.HasPrefix(lower, "amihud"):
		if n, err := parseIntSuffix(lower, len("amihud")); err == nil && n > 0 {
			return amihudIlliquidity(bars, n)
		}
	case strings.HasPrefix(lower, "amplitude"):
		if n, err := parseIntSuffix(lower, len("amplitude")); err == nil && n > 0 {
			return amplitude(bars, n)
		}
	case strings.HasPrefix(lower, "offhigh"):
		if n, err := parseIntSuffix(lower, len("offhigh")); err == nil && n > 0 {
			return offExtreme(bars, n, true)
		}
	case strings.HasPrefix(lower, "offlow"):
		if n, err := parseIntSuffix(lower, len("offlow")); err == nil && n > 0 {
			return offExtreme(bars, n, false)
		}
	case strings.HasPrefix(lower, "updays"):
		if n, err := parseIntSuffix(lower, len("updays")); err == nil && n > 0 {
			return upDaysRatio(bars, n)
		}
	case strings.HasPrefix(lower, "bias"):
		if n, err := parseIntSuffix(lower, len("bias")); err == nil && n > 0 {
			return biasValue(bars, n)
		}
	case strings.HasPrefix(lower, "cci"):
		if n, err := parseIntSuffix(lower, len("cci")); err == nil && n > 0 {
			return cciValue(bars, n)
		}
	case strings.HasPrefix(lower, "willr"):
		if n, err := parseIntSuffix(lower, len("willr")); err == nil && n > 0 {
			return williamsR(bars, n)
		}
	case strings.HasPrefix(lower, "ret"):
		// ret{n} = close/close[-(n+1)]-1；n=1 即 return1 的语义。
		if n, err := parseIntSuffix(lower, len("ret")); err == nil && n > 0 {
			return returnOverBars(bars, n)
		}
	case strings.HasPrefix(lower, "atrp"):
		// atrp 必须在 atr 之前：否则 atrp14 会被 atr 前缀吞掉（Atoi("p14") 失败即丢弃）。
		if n, err := parseIntSuffix(lower, len("atrp")); err == nil && n > 0 {
			return atrPercent(bars, n)
		}
	case strings.HasPrefix(lower, "atr"):
		if n, err := parseIntSuffix(lower, len("atr")); err == nil && n > 0 {
			return averageTrueRange(bars, n)
		}
	case strings.HasPrefix(lower, "prevhigh"):
		if n, err := parseIntSuffix(lower, len("prevhigh")); err == nil && n > 0 {
			return previousCloseExtreme(bars, n, true)
		}
	case strings.HasPrefix(lower, "prevlow"):
		if n, err := parseIntSuffix(lower, len("prevlow")); err == nil && n > 0 {
			return previousCloseExtreme(bars, n, false)
		}
	case strings.HasPrefix(lower, "rsi"):
		if n, err := parseIntSuffix(lower, len("rsi")); err == nil && n > 0 {
			return rsiValue(bars, n)
		}
	case strings.HasPrefix(lower, "ema"):
		if n, err := parseIntSuffix(lower, len("ema")); err == nil && n > 0 {
			return emaValue(bars, n)
		}
	case strings.HasPrefix(lower, "ma"):
		if n, err := parseIntSuffix(lower, len("ma")); err == nil && n > 0 {
			return smaClose(bars, n)
		}
	}
	switch lower {
	case "macd_dif", "dif":
		dif, _, ok := macdValues(bars)
		return dif, ok
	case "macd_dea", "dea":
		_, dea, ok := macdValues(bars)
		return dea, ok
	case "macd_hist", "macd":
		dif, dea, ok := macdValues(bars)
		if !ok {
			return 0, false
		}
		return 2 * (dif - dea), true
	case "kdj_k", "kdj_d", "kdj_j":
		k, d, ok := kdjValues(bars)
		if !ok {
			return 0, false
		}
		switch lower {
		case "kdj_k":
			return k, true
		case "kdj_d":
			return d, true
		default:
			return 3*k - 2*d, true
		}
	case "boll_mid", "boll_upper", "boll_lower":
		upper, mid, lowerBand, ok := bollBands3(bars)
		if !ok {
			return 0, false
		}
		switch lower {
		case "boll_upper":
			return upper, true
		case "boll_lower":
			return lowerBand, true
		default:
			return mid, true
		}
	case "closepos":
		return closePosition(bars)
	case "upshadow":
		return shadowRatio(bars, true)
	case "downshadow":
		return shadowRatio(bars, false)
	case "upstreak":
		return upStreak(bars)
	case "return1":
		if len(bars) >= 2 {
			previous := bars[len(bars)-2].Close
			if previous > 0 {
				return (last.Close - previous) / previous, true
			}
		}
	case "gap_pct":
		if len(bars) >= 2 {
			previous := bars[len(bars)-2].Close
			if previous > 0 {
				return (last.Open - previous) / previous, true
			}
		}
	}
	return 0, false
}

// MACD 标准参数 (12, 26, 9)。
const (
	macdFast   = 12
	macdSlow   = 26
	macdSignal = 9
)

// macdValues 返回 (DIF, DEA)。需要至少 macdSlow + macdSignal 根 K 线才能稳定。
func macdValues(bars []Bar) (float64, float64, bool) {
	if len(bars) < macdSlow+macdSignal {
		return 0, 0, false
	}
	closes := make([]float64, len(bars))
	for i, b := range bars {
		closes[i] = b.Close
	}
	fast := emaSeries(closes, macdFast)
	slow := emaSeries(closes, macdSlow)
	difSeries := make([]float64, len(closes))
	for i := range closes {
		difSeries[i] = fast[i] - slow[i]
	}
	deaSeries := emaSeries(difSeries, macdSignal)
	return difSeries[len(closes)-1], deaSeries[len(closes)-1], true
}

// emaSeries 返回与输入等长的 EMA 序列（前值用简单均值播种）。
func emaSeries(values []float64, n int) []float64 {
	out := make([]float64, len(values))
	if len(values) == 0 || n <= 0 {
		return out
	}
	k := 2.0 / float64(n+1)
	seed := values[0]
	out[0] = seed
	for i := 1; i < len(values); i++ {
		out[i] = values[i]*k + out[i-1]*(1-k)
	}
	return out
}

func emaValue(bars []Bar, n int) (float64, bool) {
	if len(bars) < n {
		return 0, false
	}
	closes := make([]float64, len(bars))
	for i, b := range bars {
		closes[i] = b.Close
	}
	series := emaSeries(closes, n)
	return series[len(series)-1], true
}

func smaClose(bars []Bar, n int) (float64, bool) {
	if n <= 0 || len(bars) < n {
		return 0, false
	}
	sum := 0.0
	for i := len(bars) - n; i < len(bars); i++ {
		sum += bars[i].Close
	}
	return sum / float64(n), true
}

func smaVolume(bars []Bar, n int) (float64, bool) {
	if n <= 0 || len(bars) < n {
		return 0, false
	}
	var sum float64
	for i := len(bars) - n; i < len(bars); i++ {
		sum += bars[i].Volume
	}
	return sum / float64(n), true
}

// previousCloseExtreme 返回当前 bar 之前 n 根的收盘极值（不含当日，避免前视）。
func previousCloseExtreme(bars []Bar, n int, maximum bool) (float64, bool) {
	if n <= 0 || len(bars) < n+1 {
		return 0, false
	}
	start, end := len(bars)-n-1, len(bars)-1
	value := bars[start].Close
	for i := start + 1; i < end; i++ {
		if maximum && bars[i].Close > value {
			value = bars[i].Close
		}
		if !maximum && bars[i].Close < value {
			value = bars[i].Close
		}
	}
	return value, true
}

func rollingVolatility(bars []Bar, n int) (float64, bool) {
	if n <= 1 || len(bars) < n+1 {
		return 0, false
	}
	returns := make([]float64, 0, n)
	for i := len(bars) - n; i < len(bars); i++ {
		previous := bars[i-1].Close
		if previous <= 0 {
			return 0, false
		}
		returns = append(returns, (bars[i].Close-previous)/previous)
	}
	var mean float64
	for _, value := range returns {
		mean += value
	}
	mean /= float64(len(returns))
	var variance float64
	for _, value := range returns {
		delta := value - mean
		variance += delta * delta
	}
	return math.Sqrt(variance / float64(len(returns)-1)), true
}

func rsiValue(bars []Bar, n int) (float64, bool) {
	if n <= 0 || len(bars) < n+1 {
		return 0, false
	}
	start := len(bars) - n - 1
	var gains, losses float64
	count := 0
	for i := start + 1; i < len(bars); i++ {
		diff := bars[i].Close - bars[i-1].Close
		if diff > 0 {
			gains += diff
		} else {
			losses -= diff
		}
		count++
	}
	if count == 0 || losses == 0 {
		if gains == 0 {
			return 50.0, true
		}
		return 100.0, true
	}
	avgGain := gains / float64(count)
	avgLoss := losses / float64(count)
	rs := avgGain / avgLoss
	return 100 - 100/(1+rs), true
}

// returnOverBars 返回 close/close[-(n+1)]-1。n=1 时与 return1 语义一致。
func returnOverBars(bars []Bar, n int) (float64, bool) {
	if n <= 0 || len(bars) < n+1 {
		return 0, false
	}
	base := bars[len(bars)-1-n].Close
	if base <= 0 {
		return 0, false
	}
	return bars[len(bars)-1].Close/base - 1, true
}

// biasValue 乖离率 = (close - MA_n) / MA_n。
func biasValue(bars []Bar, n int) (float64, bool) {
	ma, ok := smaClose(bars, n)
	if !ok || ma <= 0 {
		return 0, false
	}
	return (bars[len(bars)-1].Close - ma) / ma, true
}

// kdjValues 计算 KDJ(9,3,3)。RSV 用最近 9 根（含当日）的 (close-low9)/(high9-low9)*100；
// K/D 用 SMA 平滑，种子 K=D=50。需要至少 9 根。
func kdjValues(bars []Bar) (float64, float64, bool) {
	const n = 9
	if len(bars) < n {
		return 0, 0, false
	}
	k, d := 50.0, 50.0
	for i := n - 1; i < len(bars); i++ {
		window := bars[i-n+1 : i+1]
		hi, lo := window[0].High, window[0].Low
		for _, b := range window[1:] {
			if b.High > hi {
				hi = b.High
			}
			if b.Low < lo {
				lo = b.Low
			}
		}
		rng := hi - lo
		var rsv float64
		if rng > 0 {
			rsv = (bars[i].Close - lo) / rng * 100
		}
		k = 2.0/3*k + 1.0/3*rsv
		d = 2.0/3*d + 1.0/3*k
	}
	return k, d, true
}

// bollBands3 计算 BOLL(20,2)。返回 (upper, mid, lower)。mid = MA20(close)，
// sd 用总体标准差（除以 n，非 n-1，与通达信口径一致）。需要至少 20 根。
func bollBands3(bars []Bar) (float64, float64, float64, bool) {
	const n = 20
	if len(bars) < n {
		return 0, 0, 0, false
	}
	window := bars[len(bars)-n:]
	mean := 0.0
	for _, b := range window {
		mean += b.Close
	}
	mean /= float64(n)
	variance := 0.0
	for _, b := range window {
		delta := b.Close - mean
		variance += delta * delta
	}
	sd := math.Sqrt(variance / float64(n))
	return mean + 2*sd, mean, mean - 2*sd, true
}

// cciValue CCI(n)：(TP - MA(TP,n)) / (0.015 * MD)，TP=(H+L+C)/3，MD 为平均绝对偏差。
func cciValue(bars []Bar, n int) (float64, bool) {
	if n <= 0 || len(bars) < n {
		return 0, false
	}
	window := bars[len(bars)-n:]
	tp := make([]float64, n)
	mean := 0.0
	for i, b := range window {
		tp[i] = (b.High + b.Low + b.Close) / 3
		mean += tp[i]
	}
	mean /= float64(n)
	md := 0.0
	for _, v := range tp {
		md += math.Abs(v - mean)
	}
	md /= float64(n)
	if md == 0 {
		return 0, true
	}
	return (tp[n-1] - mean) / (0.015 * md), true
}

// williamsR 威廉指标 %R(n) = (HH_n - close) / (HH_n - LL_n) * -100。
// HH/LL 取最近 n 根（含当日）的最高/最低。需要至少 n 根且区间非零。
func williamsR(bars []Bar, n int) (float64, bool) {
	if n <= 0 || len(bars) < n {
		return 0, false
	}
	window := bars[len(bars)-n:]
	hi, lo := window[0].High, window[0].Low
	for _, b := range window[1:] {
		if b.High > hi {
			hi = b.High
		}
		if b.Low < lo {
			lo = b.Low
		}
	}
	rng := hi - lo
	if rng <= 0 {
		return 0, false
	}
	return (hi - bars[len(bars)-1].Close) / rng * -100, true
}

// trueRange 单根真实波幅：max(H-L, |H-prevClose|, |L-prevClose|)。
// 首根（无前收）退化为 H-L。
func trueRange(bars []Bar, i int) float64 {
	b := bars[i]
	hl := b.High - b.Low
	if i == 0 {
		return hl
	}
	prev := bars[i-1].Close
	return math.Max(hl, math.Max(math.Abs(b.High-prev), math.Abs(b.Low-prev)))
}

// averageTrueRange ATR(n)：最近 n 根 trueRange 的简单均值。
func averageTrueRange(bars []Bar, n int) (float64, bool) {
	if n <= 0 || len(bars) < n {
		return 0, false
	}
	sum := 0.0
	for i := len(bars) - n; i < len(bars); i++ {
		sum += trueRange(bars, i)
	}
	return sum / float64(n), true
}

// atrPercent ATR 占收盘价比例 = ATR_n / close。
func atrPercent(bars []Bar, n int) (float64, bool) {
	atr, ok := averageTrueRange(bars, n)
	if !ok {
		return 0, false
	}
	close := bars[len(bars)-1].Close
	if close <= 0 {
		return 0, false
	}
	return atr / close, true
}

// volumeRatio 量比 = 当日成交量 / 前 n 日均量。
func volumeRatio(bars []Bar, n int) (float64, bool) {
	if n <= 0 || len(bars) < n+1 {
		return 0, false
	}
	var sum float64
	for i := len(bars) - n - 1; i < len(bars)-1; i++ {
		sum += bars[i].Volume
	}
	avg := sum / float64(n)
	if avg <= 0 {
		return 0, false
	}
	return bars[len(bars)-1].Volume / avg, true
}

// onBalanceVolume OBV(n)：最近 n 根按涨跌累加的成交量净额。
func onBalanceVolume(bars []Bar, n int) (float64, bool) {
	if n <= 0 || len(bars) < n+1 {
		return 0, false
	}
	obv := 0.0
	for i := len(bars) - n; i < len(bars); i++ {
		switch {
		case bars[i].Close > bars[i-1].Close:
			obv += bars[i].Volume
		case bars[i].Close < bars[i-1].Close:
			obv -= bars[i].Volume
		}
	}
	return obv, true
}

// amihudIlliquidity 非流动性因子 mean(|ret|/amount)，按 1e9 缩放便于阈值设定。
// 使用最近 n 根（每日 |close/prevClose-1|/amount 的均值）。
func amihudIlliquidity(bars []Bar, n int) (float64, bool) {
	if n <= 0 || len(bars) < n+1 {
		return 0, false
	}
	var sum float64
	count := 0
	for i := len(bars) - n; i < len(bars); i++ {
		prev := bars[i-1].Close
		if prev <= 0 || bars[i].Amount <= 0 {
			continue
		}
		sum += math.Abs(bars[i].Close/prev-1) / bars[i].Amount
		count++
	}
	if count == 0 {
		return 0, false
	}
	return sum / float64(count) * 1e9, true
}

// amplitude 振幅 = mean((H-L)/prevClose) over last n bars。
func amplitude(bars []Bar, n int) (float64, bool) {
	if n <= 0 || len(bars) < n+1 {
		return 0, false
	}
	var sum float64
	for i := len(bars) - n; i < len(bars); i++ {
		prev := bars[i-1].Close
		if prev <= 0 {
			return 0, false
		}
		sum += (bars[i].High - bars[i].Low) / prev
	}
	return sum / float64(n), true
}

// closePosition 收盘位置 = (close-low)/(high-low)。H==L 时 fail closed。
func closePosition(bars []Bar) (float64, bool) {
	last := bars[len(bars)-1]
	rng := last.High - last.Low
	if rng <= 0 {
		return 0, false
	}
	return (last.Close - last.Low) / rng, true
}

// shadowRatio 上/下影线占前收比例。up=true 返回上影 (H-max(O,C))/prevClose，
// 否则下影 (min(O,C)-L)/prevClose。需要前一根收盘。
func shadowRatio(bars []Bar, up bool) (float64, bool) {
	if len(bars) < 2 {
		return 0, false
	}
	last := bars[len(bars)-1]
	prev := bars[len(bars)-2].Close
	if prev <= 0 {
		return 0, false
	}
	var body, shadow float64
	if up {
		body = math.Max(last.Open, last.Close)
		shadow = last.High - body
	} else {
		body = math.Min(last.Open, last.Close)
		shadow = body - last.Low
	}
	if shadow < 0 {
		shadow = 0
	}
	return shadow / prev, true
}

// offExtreme 距离前 n 日极值的百分比 = close/prevExtreme - 1。
// 复用 previousCloseExtreme（不含当日，避免前视）。
func offExtreme(bars []Bar, n int, fromHigh bool) (float64, bool) {
	extreme, ok := previousCloseExtreme(bars, n, fromHigh)
	if !ok || extreme <= 0 {
		return 0, false
	}
	return bars[len(bars)-1].Close/extreme - 1, true
}

// upStreak 连涨天数：从最后一根往前数连续 close 上涨的根数。
func upStreak(bars []Bar) (float64, bool) {
	if len(bars) < 2 {
		return 0, false
	}
	streak := 0
	for i := len(bars) - 1; i > 0; i-- {
		if bars[i].Close > bars[i-1].Close {
			streak++
		} else {
			break
		}
	}
	return float64(streak), true
}

// upDaysRatio 最近 n 根中上涨的占比 = 上涨根数 / n。
func upDaysRatio(bars []Bar, n int) (float64, bool) {
	if n <= 0 || len(bars) < n+1 {
		return 0, false
	}
	up := 0
	for i := len(bars) - n; i < len(bars); i++ {
		if bars[i].Close > bars[i-1].Close {
			up++
		}
	}
	return float64(up) / float64(n), true
}

// ---------------------------------------------------------------------------
// 指标目录
//
// 目录是前端指标下拉与表单校验的唯一来源，必须与 ComputeBuiltinIndicator
// 实际支持的集合保持一致：出现在目录里的名字一定要能被真实日线算出来，
// 算不出来的名字一律不进目录——否则用户会填出永远不触发的规则。
// ---------------------------------------------------------------------------

// 指标分组。分组只影响前端展示顺序与折叠，不参与求值。
const (
	groupPriceVolume = "价格量能"
	groupMovingAvg   = "均线"
	groupMomentum    = "动量"
	groupChannel     = "通道"
	groupVolatility  = "波动"
	groupVolumePrice = "量价"
	groupPosition    = "位置"
)

// IndicatorDoc 是一个内建指标的说明：名字、中文标签、分组，以及它是否需要参数。
type IndicatorDoc struct {
	Name  string // 规范名，如 "ma20"、"rsi14"、"macd_hist"
	Label string // 中文标签，如 "20 日均线"、"RSI(14)"
	Group string // 分组：价格量能 / 均线 / 动量 / 通道 / 波动 / 量价 / 位置
	Param bool   // 是否带周期参数（ma20 的 20、rsi14 的 14）
}

// indicatorFamily 描述一族带周期参数的内建指标：前缀 + 常用周期。
type indicatorFamily struct {
	prefix        string // 指标名前缀，如 "ma"
	defaultPeriod int    // 用户没写周期时采用的常用周期
	minPeriod     int    // 允许的最小周期（volatility 至少 2 根才有定义）
}

// builtinFixedIndicators 是不带周期参数的内建指标，顺序固定（可选清单按它输出）。
var builtinFixedIndicators = []string{
	"open", "high", "low", "close", "volume", "amount",
	"macd_dif", "macd_dea", "macd_hist",
	"kdj_k", "kdj_d", "kdj_j",
	"boll_mid", "boll_upper", "boll_lower",
	"closepos", "upshadow", "downshadow", "upstreak",
	"return1", "gap_pct",
}

// builtinFixedIndicatorSet 是 builtinFixedIndicators 的成员集合。
var builtinFixedIndicatorSet = func() map[string]bool {
	m := make(map[string]bool, len(builtinFixedIndicators))
	for _, name := range builtinFixedIndicators {
		m[name] = true
	}
	return m
}()

// builtinIndicatorAliases 是 ComputeBuiltinIndicator 额外接受的旧别名。
// 它们不进目录（下拉只给规范名），但用户输入别名时要规范到规范名，
// 否则同一个含义会出现两个不同的方法内容哈希。
var builtinIndicatorAliases = map[string]string{
	"dif":  "macd_dif",
	"dea":  "macd_dea",
	"macd": "macd_hist",
}

// indicatorFamilies 描述带周期参数的指标族。顺序有讲究：
// atrp 必须排在 atr 前面，否则 "atrp14" 会被 atr 前缀吞掉。
// 定名指标（return1 等）先由 builtinFixedIndicators 判定，不会被 ret 族误认。
var indicatorFamilies = []indicatorFamily{
	{prefix: "ma", defaultPeriod: 20, minPeriod: 1},
	{prefix: "ema", defaultPeriod: 20, minPeriod: 1},
	{prefix: "rsi", defaultPeriod: 14, minPeriod: 1},
	{prefix: "bias", defaultPeriod: 20, minPeriod: 1},
	{prefix: "ret", defaultPeriod: 5, minPeriod: 1},
	{prefix: "updays", defaultPeriod: 20, minPeriod: 1},
	{prefix: "prevhigh", defaultPeriod: 20, minPeriod: 1},
	{prefix: "prevlow", defaultPeriod: 20, minPeriod: 1},
	{prefix: "volma", defaultPeriod: 20, minPeriod: 1},
	{prefix: "volratio", defaultPeriod: 5, minPeriod: 1},
	{prefix: "volatility", defaultPeriod: 20, minPeriod: 2},
	{prefix: "obv", defaultPeriod: 20, minPeriod: 1},
	{prefix: "amihud", defaultPeriod: 20, minPeriod: 1},
	{prefix: "amplitude", defaultPeriod: 20, minPeriod: 1},
	{prefix: "offhigh", defaultPeriod: 20, minPeriod: 1},
	{prefix: "offlow", defaultPeriod: 20, minPeriod: 1},
	{prefix: "cci", defaultPeriod: 14, minPeriod: 1},
	{prefix: "willr", defaultPeriod: 14, minPeriod: 1},
	{prefix: "atrp", defaultPeriod: 14, minPeriod: 1},
	{prefix: "atr", defaultPeriod: 14, minPeriod: 1},
}

// builtinIndicatorCatalog 是内建指标目录，顺序稳定（前端按此顺序渲染）。
// 带周期参数的族只列出常用周期作为示例项，实际可用任意合法周期。
var builtinIndicatorCatalog = []IndicatorDoc{
	// 价格量能
	{Name: "open", Label: "开盘价", Group: groupPriceVolume},
	{Name: "high", Label: "最高价", Group: groupPriceVolume},
	{Name: "low", Label: "最低价", Group: groupPriceVolume},
	{Name: "close", Label: "收盘价", Group: groupPriceVolume},
	{Name: "volume", Label: "成交量", Group: groupPriceVolume},
	{Name: "amount", Label: "成交额", Group: groupPriceVolume},

	// 均线
	{Name: "ma5", Label: "5 日均线", Group: groupMovingAvg, Param: true},
	{Name: "ma10", Label: "10 日均线", Group: groupMovingAvg, Param: true},
	{Name: "ma20", Label: "20 日均线", Group: groupMovingAvg, Param: true},
	{Name: "ma60", Label: "60 日均线", Group: groupMovingAvg, Param: true},
	{Name: "ma120", Label: "120 日均线", Group: groupMovingAvg, Param: true},
	{Name: "ma250", Label: "250 日均线", Group: groupMovingAvg, Param: true},
	{Name: "ema5", Label: "EMA(5)", Group: groupMovingAvg, Param: true},
	{Name: "ema10", Label: "EMA(10)", Group: groupMovingAvg, Param: true},
	{Name: "ema20", Label: "EMA(20)", Group: groupMovingAvg, Param: true},
	{Name: "ema60", Label: "EMA(60)", Group: groupMovingAvg, Param: true},

	// 动量
	{Name: "rsi6", Label: "RSI(6)", Group: groupMomentum, Param: true},
	{Name: "rsi14", Label: "RSI(14)", Group: groupMomentum, Param: true},
	{Name: "rsi24", Label: "RSI(24)", Group: groupMomentum, Param: true},
	{Name: "macd_dif", Label: "MACD DIF", Group: groupMomentum},
	{Name: "macd_dea", Label: "MACD DEA", Group: groupMomentum},
	{Name: "macd_hist", Label: "MACD 柱", Group: groupMomentum},
	{Name: "kdj_k", Label: "KDJ K 值", Group: groupMomentum},
	{Name: "kdj_d", Label: "KDJ D 值", Group: groupMomentum},
	{Name: "kdj_j", Label: "KDJ J 值", Group: groupMomentum},
	{Name: "bias6", Label: "6 日乖离率", Group: groupMomentum, Param: true},
	{Name: "bias20", Label: "20 日乖离率", Group: groupMomentum, Param: true},
	{Name: "ret5", Label: "5 日收益率", Group: groupMomentum, Param: true},
	{Name: "ret20", Label: "20 日收益率", Group: groupMomentum, Param: true},
	{Name: "return1", Label: "单日收益率", Group: groupMomentum},
	{Name: "updays5", Label: "5 日上涨占比", Group: groupMomentum, Param: true},
	{Name: "updays20", Label: "20 日上涨占比", Group: groupMomentum, Param: true},
	{Name: "upstreak", Label: "连涨天数", Group: groupMomentum},

	// 通道
	{Name: "boll_mid", Label: "BOLL 中轨", Group: groupChannel},
	{Name: "boll_upper", Label: "BOLL 上轨", Group: groupChannel},
	{Name: "boll_lower", Label: "BOLL 下轨", Group: groupChannel},

	// 波动
	{Name: "volatility20", Label: "20 日波动率", Group: groupVolatility, Param: true},
	{Name: "atr14", Label: "ATR(14)", Group: groupVolatility, Param: true},
	{Name: "atrp14", Label: "ATR 占价比率(14)", Group: groupVolatility, Param: true},
	{Name: "amplitude20", Label: "20 日振幅", Group: groupVolatility, Param: true},

	// 量价
	{Name: "volma5", Label: "5 日均量", Group: groupVolumePrice, Param: true},
	{Name: "volma20", Label: "20 日均量", Group: groupVolumePrice, Param: true},
	{Name: "volratio5", Label: "量比(5)", Group: groupVolumePrice, Param: true},
	{Name: "obv20", Label: "OBV(20)", Group: groupVolumePrice, Param: true},
	{Name: "amihud20", Label: "AMIHUD 非流动性(20)", Group: groupVolumePrice, Param: true},

	// 位置
	{Name: "closepos", Label: "收盘位置", Group: groupPosition},
	{Name: "upshadow", Label: "上影线占比", Group: groupPosition},
	{Name: "downshadow", Label: "下影线占比", Group: groupPosition},
	{Name: "gap_pct", Label: "跳空幅度", Group: groupPosition},
	{Name: "offhigh20", Label: "距 20 日高点", Group: groupPosition, Param: true},
	{Name: "offlow20", Label: "距 20 日低点", Group: groupPosition, Param: true},
	{Name: "prevhigh20", Label: "前 20 日最高收盘", Group: groupPosition, Param: true},
	{Name: "prevlow20", Label: "前 20 日最低收盘", Group: groupPosition, Param: true},
	{Name: "cci14", Label: "CCI(14)", Group: groupPosition, Param: true},
	{Name: "willr14", Label: "威廉 %R(14)", Group: groupPosition, Param: true},
}

// BuiltinIndicators 返回全部内建指标的目录，顺序稳定。
// 每次返回新切片，调用方可以自由改写而不会污染包内状态。
func BuiltinIndicators() []IndicatorDoc {
	out := make([]IndicatorDoc, len(builtinIndicatorCatalog))
	copy(out, builtinIndicatorCatalog)
	return out
}

// IsBuiltinIndicator 判断名字是否是受支持的内建指标（忽略大小写与空白）。
//
// 判定与 ComputeBuiltinIndicator 保持一致：周期非法（例如 ma0、volatility1）
// 一律不算受支持，避免前端给出算不出值的选项。
//
// 注意：编译器内部的 isBuiltinIndicator 只用来判断"是不是外部特征依赖"，
// 判定更宽松，两者的差异是有意的——对外暴露的必须是真实可算的集合。
func IsBuiltinIndicator(name string) bool {
	normalized := normalizeIndicatorInput(name)
	if normalized == "" {
		return false
	}
	if builtinFixedIndicatorSet[normalized] {
		return true
	}
	if _, ok := builtinIndicatorAliases[normalized]; ok {
		return true
	}
	family, ok := matchIndicatorFamily(normalized)
	if !ok {
		return false
	}
	period, err := strconv.Atoi(normalized[len(family.prefix):])
	if err != nil {
		return false
	}
	return period >= family.minPeriod
}

// IndicatorNeedsParam 判断这个指标是否必须带周期参数。
// 定名指标（close、macd_hist、boll_upper…）返回 false。
func IndicatorNeedsParam(name string) bool {
	normalized := normalizeIndicatorInput(name)
	if normalized == "" {
		return false
	}
	if builtinFixedIndicatorSet[normalized] {
		return false
	}
	if _, ok := builtinIndicatorAliases[normalized]; ok {
		return false
	}
	_, ok := matchIndicatorFamily(normalized)
	return ok
}

// NormalizeIndicatorName 把用户输入的指标名规范成目录里的名字。
// 例如 "MA20" → "ma20"、"RSI" → "rsi14"（未带周期的 RSI 取常用默认值 14）、
// "MACD" → "macd_hist"。无法识别的返回空字符串。
//
// 刻意不猜的输入：KDJ、BOLL 这类不带线的名字在多条线之间有歧义，
// 返回空字符串让调用方显式拒绝，而不是替用户挑一条。
func NormalizeIndicatorName(name string) string {
	normalized := normalizeIndicatorInput(name)
	if normalized == "" {
		return ""
	}
	if canonical, ok := builtinIndicatorAliases[normalized]; ok {
		return canonical
	}
	if builtinFixedIndicatorSet[normalized] {
		return normalized
	}
	family, ok := matchIndicatorFamily(normalized)
	if !ok {
		return ""
	}
	suffix := normalized[len(family.prefix):]
	if suffix == "" {
		return family.prefix + strconv.Itoa(family.defaultPeriod)
	}
	period, err := strconv.Atoi(suffix)
	if err != nil || period < family.minPeriod {
		return ""
	}
	return normalized
}

// normalizeIndicatorInput 统一输入形态：去空白、转小写。
func normalizeIndicatorInput(name string) string {
	return strings.ToLower(strings.Join(strings.Fields(name), ""))
}

// matchIndicatorFamily 返回名字所属的指标族。定名指标先于指标族判定，
// 否则 "return1" 会被 "ret" 族当成周期 1 之外的非法后缀。
func matchIndicatorFamily(name string) (indicatorFamily, bool) {
	for _, family := range indicatorFamilies {
		if strings.HasPrefix(name, family.prefix) {
			return family, true
		}
	}
	return indicatorFamily{}, false
}

// supportedIndicatorHints 返回给用户看的可选指标清单（族名 + 定名指标）。
func supportedIndicatorHints() string {
	parts := make([]string, 0, len(builtinFixedIndicators)+len(indicatorFamilies))
	parts = append(parts, builtinFixedIndicators...)
	for _, family := range indicatorFamilies {
		parts = append(parts, family.prefix+"{n}")
	}
	return strings.Join(parts, ", ")
}
