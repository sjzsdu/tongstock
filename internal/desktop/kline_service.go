package desktop

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/app/stockdata"
	"github.com/sjzsdu/tongstock/pkg/param"
	"github.com/sjzsdu/tongstock/pkg/ta"
)

// KlinePoint is one daily bar for the native K-line chart.
type KlinePoint struct {
	Time   string
	Open   float64
	High   float64
	Low    float64
	Close  float64
	Volume float64
}

// KlineSeries carries the daily bars plus the freshness metadata so the chart
// can show the data date and an explicit degraded/offline reason.
//
// The indicators the chart draws ride along with the bars, computed once
// where the bars are read (computeChartIndicators): the view draws them
// and works nothing out.
type KlineSeries struct {
	Code      string
	Points    []KlinePoint
	DataDate  string
	Freshness string
	Reason    string

	// Period is the period these bars are from, and Offline says they
	// were read offline, which the read model serves for the day period
	// only (「离线仅日 K」).
	Period  string
	Offline bool
	// Indicators says the series below were computed with the bars.
	Indicators bool
	// MA5, MA10 and MA20 are the moving averages of the closes, DIF, DEA
	// and MACD the MACD, K, D and J the KDJ, and VolMA5 and VolMA10 the
	// moving averages of the volume. Each is as long as Points, zero
	// until it has enough bars behind it.
	MA5, MA10, MA20 []float64
	DIF, DEA, MACD  []float64
	K, D, J         []float64
	VolMA5, VolMA10 []float64
}

// DailyKlines reads daily bars through the unified stockdata service, the
// exact same read path the CLI uses, so freshness/watermark/diagnostics match.
//
// The bar of today is on the series when the market has one: the read model
// closes a day only after the close, so while the market is open the series
// would stop at yesterday.
func (f *Facade) DailyKlines(ctx context.Context, code string) (KlineSeries, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return KlineSeries{}, fmt.Errorf("请输入股票代码")
	}
	result, err := f.engine.StockData.Query(ctx, stockdata.DataRequest{
		Spec: stockdata.DayKlineSpec(code), Mode: f.mode,
	})
	if err != nil {
		return KlineSeries{}, err
	}
	out := KlineSeries{
		Code: code, Period: "day", Offline: f.offline,
		Freshness: result.Metadata.Freshness, Reason: result.Metadata.Reason,
	}
	for _, k := range result.Klines {
		if k == nil {
			continue
		}
		out.Points = append(out.Points, KlinePoint{
			Time: k.Time.Format(dateLayout), Open: k.Open, High: k.High,
			Low: k.Low, Close: k.Close, Volume: k.Volume,
		})
	}
	if len(out.Points) > 0 {
		out.DataDate = out.Points[len(out.Points)-1].Time
	}
	// The bar of today goes on before the indicators, which are then
	// computed over the day as the market has it now.
	f.putLiveBar(ctx, code, &out)
	computeChartIndicators(&out, code)
	return out, nil
}

// chartPeriodTypes maps the period chips of the K-line page to the TDX ktype.
// 日K is read from the shared read model; the rest are upstream-only, because
// the SQLite read model stores day precision (same split as `kline --type`).
var chartPeriodTypes = map[string]uint8{
	"day": 9, "week": 5, "month": 6,
	"60m": 3, "30m": 2, "15m": 1, "5m": 0, "1m": 7,
}

// upstreamKlineLimit caps what an intraday/aggregate period brings into the
// window: the upstream returns the full history, and a phone-sized chart of
// 60,000 five-minute bars is unreadable.
const upstreamKlineLimit = 800

// Klines reads the bars of one period for the K-line page and its own window.
// Daily bars go through the unified read model so freshness/watermark and the
// offline mode match the CLI; the other periods come straight from the
// upstream, the same way `tongstock kline --type week` does.
func (f *Facade) Klines(ctx context.Context, code, period string) (KlineSeries, error) {
	period = strings.ToLower(strings.TrimSpace(period))
	if period == "" || period == "day" {
		return f.DailyKlines(ctx, code)
	}
	ktype, ok := chartPeriodTypes[period]
	if !ok {
		return KlineSeries{}, fmt.Errorf("不支持的周期 %q", period)
	}
	code = strings.TrimSpace(code)
	if code == "" {
		return KlineSeries{}, fmt.Errorf("请输入股票代码")
	}
	if f.offline {
		return KlineSeries{}, fmt.Errorf("离线模式只提供日K，%s 需要联网", periodLabel(period))
	}
	items, err := f.engine.Data.FetchKlineAll(code, ktype)
	if err != nil {
		return KlineSeries{}, err
	}
	sort.SliceStable(items, func(i, j int) bool {
		if items[i] == nil || items[j] == nil {
			return false
		}
		return items[i].Time.Before(items[j].Time)
	})
	out := KlineSeries{Code: code, Period: period, Freshness: "fresh", Reason: "direct_upstream"}
	// Only the intraday kinds carry a meaningful time; weekly and monthly bars
	// would print the same 15:00 on every tick.
	layout := dateLayout
	switch ktype {
	case 0, 1, 2, 3, 7:
		layout = dateTimeLayout
	}
	for _, k := range items {
		if k == nil {
			continue
		}
		out.Points = append(out.Points, KlinePoint{
			Time: k.Time.Format(layout), Open: k.Open, High: k.High,
			Low: k.Low, Close: k.Close, Volume: k.Volume,
		})
	}
	if n := len(out.Points); n > upstreamKlineLimit {
		out.Points = out.Points[n-upstreamKlineLimit:]
	}
	if len(out.Points) > 0 {
		out.DataDate = out.Points[len(out.Points)-1].Time
	}
	computeChartIndicators(&out, code)
	return out, nil
}

// klineSeriesService is a service that reads the bars of a period together
// with the indicators the chart draws. ChartService does not ask for it:
// any service gives the bars, and one that computes indicators (the
// facade) gives them with them.
type klineSeriesService interface {
	KlineChartSeries(ctx context.Context, code, period string) (KlineSeries, error)
}

// KlineChartSeries reads the bars of one period with the indicators the
// K-line chart draws: MA5, MA10, MA20, DIF, DEA, MACD, K, D and J and the
// moving averages of the volume, computed once here with pkg/ta and the
// parameters this stock's category asks for (pkg/param). The chart draws
// them and computes nothing.
func (f *Facade) KlineChartSeries(ctx context.Context, code, period string) (KlineSeries, error) {
	series, err := f.Klines(ctx, code, period)
	if err != nil {
		return KlineSeries{}, err
	}
	computeChartIndicators(&series, code)
	return series, nil
}

// klineSeriesFor reads the bars the chart draws, with the indicators of a
// service that computes them. The view never computes an indicator: a
// service that has none gives bars the chart draws the candles and the
// volume of, and nothing else.
func klineSeriesFor(ctx context.Context, svc ChartService, code, period string) (KlineSeries, error) {
	if with, ok := svc.(klineSeriesService); ok {
		return with.KlineChartSeries(ctx, code, period)
	}
	series, err := svc.Klines(ctx, code, period)
	if err != nil {
		return KlineSeries{}, err
	}
	if series.Period == "" {
		series.Period = period
	}
	return series, nil
}

// computeChartIndicators fills in the indicator series of the bars: the
// moving averages the chart draws over the candles, the MACD and the KDJ
// with the parameters of this stock's category, and the moving averages
// of the volume. It is the read that computes them, once; a series that
// already has them is left as it is.
func computeChartIndicators(series *KlineSeries, code string) {
	if series.Indicators || len(series.Points) == 0 {
		return
	}
	inputs := klineInputs(series.Points)
	series.MA5 = ta.SMA(inputs, 5)
	series.MA10 = ta.SMA(inputs, 10)
	series.MA20 = ta.SMA(inputs, 20)
	_ = param.AutoInit()
	cfg := param.Resolve(code, param.DetectCategory(code))
	if cfg != nil && cfg.MACD != nil {
		if macd := ta.CalcMACD(inputs, cfg.MACD.Fast, cfg.MACD.Slow, cfg.MACD.Signal); macd != nil {
			series.DIF, series.DEA, series.MACD = macd.DIF, macd.DEA, macd.Hist
		}
	}
	if cfg != nil && cfg.KDJ != nil {
		if kdj := ta.CalcKDJ(inputs, cfg.KDJ.N, cfg.KDJ.M1, cfg.KDJ.M2); kdj != nil {
			series.K, series.D, series.J = kdj.K, kdj.D, kdj.J
		}
	}
	series.VolMA5 = volumeMA(inputs, 5)
	series.VolMA10 = volumeMA(inputs, 10)
	series.Indicators = true
}

// klineInputs is the bars as pkg/ta reads them. A bar's time is parsed
// the way it was written: the day layout for the day and aggregate
// periods, the one with the clock for the intraday ones.
func klineInputs(points []KlinePoint) []ta.KlineInput {
	inputs := make([]ta.KlineInput, len(points))
	for i, p := range points {
		t, err := time.Parse(dateLayout, p.Time)
		if err != nil {
			t, _ = time.Parse(dateTimeLayout, p.Time)
		}
		inputs[i] = ta.KlineInput{
			Time: t, Open: p.Open, High: p.High, Low: p.Low,
			Close: p.Close, Volume: p.Volume,
		}
	}
	return inputs
}

// volumeMA is the moving average of the volumes over n bars, zero until
// it has them behind it, as ta.SMA is of the closes.
func volumeMA(inputs []ta.KlineInput, n int) []float64 {
	result := make([]float64, len(inputs))
	if n <= 0 || len(inputs) < n {
		return result
	}
	sum := 0.0
	for i := 0; i < n-1; i++ {
		sum += inputs[i].Volume
	}
	for i := n - 1; i < len(inputs); i++ {
		sum += inputs[i].Volume
		if i >= n {
			sum -= inputs[i-n].Volume
		}
		result[i] = sum / float64(n)
	}
	return result
}
