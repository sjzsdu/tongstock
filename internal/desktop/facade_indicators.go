package desktop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/pkg/param"
	"github.com/sjzsdu/tongstock/pkg/signal"
	"github.com/sjzsdu/tongstock/pkg/ta"
)

// IndicatorRow is one bar with its indicators and the signals dated on it.
type IndicatorRow struct {
	Date    string  `json:"date"`
	Close   float64 `json:"close"`
	MA5     float64 `json:"ma5"`
	MA10    float64 `json:"ma10"`
	MA20    float64 `json:"ma20"`
	MA60    float64 `json:"ma60"`
	DIF     float64 `json:"dif"`
	DEA     float64 `json:"dea"`
	MACD    float64 `json:"macd"`
	K       float64 `json:"k"`
	D       float64 `json:"d"`
	J       float64 `json:"j"`
	RSI6    float64 `json:"rsi6"`
	RSI12   float64 `json:"rsi12"`
	Signals string  `json:"signals"`
}

// IndicatorView is the indicator table of one stock.
type IndicatorView struct {
	Code     string         `json:"code"`
	Period   string         `json:"period"`
	DataDate string         `json:"data_date"`
	Rows     []IndicatorRow `json:"rows"`
	Note     string         `json:"note"`
}

// indicatorRows is how many bars the indicator table keeps, the CLI's
// default count.
const indicatorRows = 120

// Indicators computes the indicators of one stock over its most recent bars.
// Daily bars go through the unified read model; the other periods come from
// the upstream, exactly as `kline --type` does.
func (f *Facade) Indicators(ctx context.Context, code, period string) (IndicatorView, error) {
	period = strings.ToLower(strings.TrimSpace(period))
	if period == "" {
		period = "day"
	}
	series, err := f.Klines(ctx, code, period)
	if err != nil {
		return IndicatorView{}, err
	}
	points := series.Points
	if len(points) > 250 {
		points = points[len(points)-250:]
	}
	inputs := make([]ta.KlineInput, 0, len(points))
	for _, p := range points {
		t, err := time.Parse(dateLayout, p.Time)
		if err != nil {
			t, _ = time.Parse(dateTimeLayout, p.Time)
		}
		inputs = append(inputs, ta.KlineInput{
			Time: t, Open: p.Open, High: p.High, Low: p.Low, Close: p.Close, Volume: p.Volume,
		})
	}
	out := IndicatorView{Code: series.Code, Period: period, DataDate: series.DataDate}
	if len(inputs) == 0 {
		out.Note = "没有可用于计算的 K 线。"
		return out, nil
	}
	_ = param.AutoInit()
	cfg := param.Resolve(series.Code, param.DetectCategory(series.Code))
	result := ta.Calculate(inputs, cfg)
	signals := signal.Detect(series.Code, inputs, result, nil)

	start := 0
	if len(inputs) > indicatorRows {
		start = len(inputs) - indicatorRows
	}
	for i := start; i < len(inputs); i++ {
		row := IndicatorRow{
			Date: inputs[i].Time.Format(dateLayout), Close: inputs[i].Close,
			MA5: at(result.MA["5"], i), MA10: at(result.MA["10"], i), MA20: at(result.MA["20"], i),
			MA60: at(result.MA["60"], i), RSI6: at(result.RSI["6"], i), RSI12: at(result.RSI["12"], i),
		}
		if result.MACD != nil {
			row.DIF, row.DEA, row.MACD = at(result.MACD.DIF, i), at(result.MACD.DEA, i), at(result.MACD.Hist, i)
		}
		if result.KDJ != nil {
			row.K, row.D, row.J = at(result.KDJ.K, i), at(result.KDJ.D, i), at(result.KDJ.J, i)
		}
		var labels []string
		for _, sig := range signals {
			if sig.Date.Equal(inputs[i].Time) {
				labels = append(labels, sig.Indicator+string(sig.Type))
			}
		}
		row.Signals = strings.Join(labels, ", ")
		out.Rows = append(out.Rows, row)
	}
	return out, nil
}

// at reads one value of an indicator series, 0 when the series is shorter.
func at(series []float64, i int) float64 {
	if i < 0 || i >= len(series) {
		return 0
	}
	return series[i]
}

// ScreenRow is one stock of the signal screen.
type ScreenRow struct {
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	PrevClose float64 `json:"prev_close"`
	Date      string  `json:"date"`
	Close     float64 `json:"close"`
	MA5       float64 `json:"ma5"`
	MA10      float64 `json:"ma10"`
	MA20      float64 `json:"ma20"`
	DIF       float64 `json:"dif"`
	K         float64 `json:"k"`
	J         float64 `json:"j"`
	Signals   string  `json:"signals"`
	Err       string  `json:"err,omitempty"`
}

// signalScreenKinds are the signal filters the screen accepts: the generic
// ones it always had, plus the common ones that name the indicator they
// come from, so that a cross or an extreme can be told apart by source.
var signalScreenKinds = []string{
	"golden_cross", "macd_golden_cross", "kdj_golden_cross", "ma_golden_cross",
	"death_cross", "macd_death_cross", "kdj_death_cross", "ma_death_cross",
	"overbought", "rsi_overbought", "kdj_overbought",
	"oversold", "rsi_oversold", "kdj_oversold",
	"break_upper", "break_lower", "bull_align", "bear_align",
}

// SignalKinds lists the screen filters.
func SignalKinds() []string {
	out := []string{""}
	out = append(out, signalScreenKinds...)
	return out
}

// knownSignalKind reports whether the screen accepts the signal filter.
func knownSignalKind(kind string) bool {
	for _, k := range signalScreenKinds {
		if k == kind {
			return true
		}
	}
	return false
}

// signalMatches reports whether the latest bar of a stock carries the
// signal named by the filter. The generic filters match any source, the
// specific ones match the indicator that produced the signal.
func signalMatches(kind, signals string) bool {
	switch kind {
	case "golden_cross":
		return strings.Contains(signals, "金叉")
	case "macd_golden_cross":
		return strings.Contains(signals, "MACD金叉")
	case "kdj_golden_cross":
		return strings.Contains(signals, "KDJ金叉")
	case "ma_golden_cross":
		return strings.Contains(signals, "金叉") && strings.Contains(signals, "MA")
	case "death_cross":
		return strings.Contains(signals, "死叉")
	case "macd_death_cross":
		return strings.Contains(signals, "MACD死叉")
	case "kdj_death_cross":
		return strings.Contains(signals, "KDJ死叉")
	case "ma_death_cross":
		return strings.Contains(signals, "死叉") && strings.Contains(signals, "MA")
	case "overbought":
		return strings.Contains(signals, "超买")
	case "rsi_overbought":
		return strings.Contains(signals, "超买") && strings.Contains(signals, "RSI")
	case "kdj_overbought":
		return strings.Contains(signals, "超买") && strings.Contains(signals, "KDJ")
	case "oversold":
		return strings.Contains(signals, "超卖")
	case "rsi_oversold":
		return strings.Contains(signals, "超卖") && strings.Contains(signals, "RSI")
	case "kdj_oversold":
		return strings.Contains(signals, "超卖") && strings.Contains(signals, "KDJ")
	case "break_upper":
		return strings.Contains(signals, "突破上轨")
	case "break_lower":
		return strings.Contains(signals, "跌破下轨")
	case "bull_align":
		return strings.Contains(signals, "多头排列")
	case "bear_align":
		return strings.Contains(signals, "空头排列")
	}
	return false
}

// Screen computes the indicators of the given codes and keeps those whose
// latest bar carries the requested signal (all when signal is empty).
func (f *Facade) Screen(ctx context.Context, codes []string, period, kind string) ([]ScreenRow, error) {
	period = strings.ToLower(strings.TrimSpace(period))
	if period == "" {
		period = "day"
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind != "" && !knownSignalKind(kind) {
		return nil, fmt.Errorf("未知的信号类型 %q", kind)
	}
	out := make([]ScreenRow, 0, len(codes))
	for _, code := range codes {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		view, err := f.Indicators(ctx, code, period)
		row := ScreenRow{Code: code, Name: f.nameOf(code)}
		if err != nil {
			row.Err = err.Error()
			out = append(out, row)
			continue
		}
		if len(view.Rows) == 0 {
			row.Err = "没有 K 线"
			out = append(out, row)
			continue
		}
		last := view.Rows[len(view.Rows)-1]
		row.Date, row.Close, row.MA5, row.MA10, row.MA20 = last.Date, last.Close, last.MA5, last.MA10, last.MA20
		if len(view.Rows) >= 2 {
			row.PrevClose = view.Rows[len(view.Rows)-2].Close
		}
		row.DIF, row.K, row.J, row.Signals = last.DIF, last.K, last.J, last.Signals
		// 信号只看最新一根 K 线：日期与收盘价都是这一根的，信号也必须
		// 出现在同一根上，否则「金叉」会放进三个月前金叉过的股票。
		if kind != "" && !signalMatches(kind, last.Signals) {
			continue
		}
		out = append(out, row)
	}
	return out, nil
}

// ScreenMulti computes the indicators of the given codes for several
// signals at once and keeps the stocks whose latest bar satisfies every one
// of them. No signal keeps every stock, one signal keeps the hits of that
// signal.
//
// The rows come in the order of the codes, and the signals a row carries
// are the ones that matched it. A signal that cannot be read fails the
// whole screen, and the error names it.
func (f *Facade) ScreenMulti(ctx context.Context, codes []string, period string, kinds []string) ([]ScreenRow, error) {
	unique := uniqueSignalKinds(kinds)
	switch len(unique) {
	case 0:
		return f.Screen(ctx, codes, period, "")
	case 1:
		return f.Screen(ctx, codes, period, unique[0])
	}
	return screenMulti(codes, unique, func(kind string) ([]ScreenRow, error) {
		return f.Screen(ctx, codes, period, kind)
	})
}

// screenMulti keeps the stocks that every signal hit: the hits of each
// signal, in the order of the codes. A signal that cannot be read fails
// the whole screen, and the error names it.
func screenMulti(codes []string, kinds []string, screen func(kind string) ([]ScreenRow, error)) ([]ScreenRow, error) {
	sets := make([][]ScreenRow, 0, len(kinds))
	for _, kind := range kinds {
		rows, err := screen(kind)
		if err != nil {
			return nil, fmt.Errorf("信号 %q 筛选失败: %w", kind, err)
		}
		sets = append(sets, rows)
	}
	return intersectScreenRows(codes, sets), nil
}

// uniqueSignalKinds are the signals of a multi-signal screen: the ones the
// user picked, in that order and without repeats.
func uniqueSignalKinds(kinds []string) []string {
	out := make([]string, 0, len(kinds))
	seen := make(map[string]bool, len(kinds))
	for _, kind := range kinds {
		k := strings.ToLower(strings.TrimSpace(kind))
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	return out
}

// intersectScreenRows keeps the codes that every set of rows has, in the
// order of the codes the user gave.
func intersectScreenRows(codes []string, sets [][]ScreenRow) []ScreenRow {
	if len(sets) == 0 {
		return nil
	}
	byCode := make([]map[string]ScreenRow, len(sets))
	for i, set := range sets {
		rows := make(map[string]ScreenRow, len(set))
		for _, row := range set {
			rows[row.Code] = row
		}
		byCode[i] = rows
	}
	out := make([]ScreenRow, 0, len(codes))
	for _, code := range codes {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		matched := make([]ScreenRow, 0, len(sets))
		for i := range sets {
			row, ok := byCode[i][code]
			if !ok {
				matched = nil
				break
			}
			matched = append(matched, row)
		}
		if len(matched) != len(sets) {
			continue
		}
		row := matched[0]
		row.Signals = strings.Join(screenSignalLabels(matched), ", ")
		out = append(out, row)
	}
	return out
}

// screenSignalLabels are the signals of the rows of one stock, without
// repeats: the labels the sets of rows carry for it.
func screenSignalLabels(rows []ScreenRow) []string {
	seen := make(map[string]bool)
	var out []string
	for _, row := range rows {
		for _, label := range strings.Split(row.Signals, ",") {
			label = strings.TrimSpace(label)
			if label == "" || seen[label] {
				continue
			}
			seen[label] = true
			out = append(out, label)
		}
	}
	return out
}
