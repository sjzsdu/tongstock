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
	Code    string  `json:"code"`
	Date    string  `json:"date"`
	Close   float64 `json:"close"`
	MA5     float64 `json:"ma5"`
	MA10    float64 `json:"ma10"`
	MA20    float64 `json:"ma20"`
	DIF     float64 `json:"dif"`
	K       float64 `json:"k"`
	J       float64 `json:"j"`
	Signals string  `json:"signals"`
	Err     string  `json:"err,omitempty"`
}

// signalKinds are the signal filters the screen accepts, the CLI's names.
var signalKinds = map[string]signal.SignalType{
	"golden_cross": signal.SignalGoldenCross,
	"death_cross":  signal.SignalDeathCross,
	"overbought":   signal.SignalOverbought,
	"oversold":     signal.SignalOversold,
}

// SignalKinds lists the screen filters.
func SignalKinds() []string {
	return []string{"", "golden_cross", "death_cross", "overbought", "oversold"}
}

// Screen computes the indicators of the given codes and keeps those whose
// latest bar carries the requested signal (all when signal is empty).
func (f *Facade) Screen(ctx context.Context, codes []string, period, kind string) ([]ScreenRow, error) {
	period = strings.ToLower(strings.TrimSpace(period))
	if period == "" {
		period = "day"
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	var want signal.SignalType
	if kind != "" {
		t, ok := signalKinds[kind]
		if !ok {
			return nil, fmt.Errorf("未知的信号类型 %q", kind)
		}
		want = t
	}
	out := make([]ScreenRow, 0, len(codes))
	for _, code := range codes {
		code = strings.TrimSpace(code)
		if code == "" {
			continue
		}
		view, err := f.Indicators(ctx, code, period)
		row := ScreenRow{Code: code}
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
		row.DIF, row.K, row.J, row.Signals = last.DIF, last.K, last.J, last.Signals
		if want != "" {
			found := false
			for _, r := range view.Rows {
				if strings.Contains(r.Signals, string(want)) {
					found = true
					row.Signals = r.Signals
					break
				}
			}
			if !found {
				continue
			}
		}
		out = append(out, row)
	}
	return out, nil
}
