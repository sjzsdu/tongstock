package desktop

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui/chart"
	"github.com/sjzsdu/tongstock/internal/app/stockdata"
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
type KlineSeries struct {
	Code      string
	Points    []KlinePoint
	DataDate  string
	Freshness string
	Reason    string
}

// DailyKlines reads daily bars through the unified stockdata service, the
// exact same read path the CLI uses, so freshness/watermark/diagnostics match.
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
		Code: code, Freshness: result.Metadata.Freshness, Reason: result.Metadata.Reason,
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
	out := KlineSeries{Code: code, Freshness: "fresh", Reason: "direct_upstream"}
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
	return out, nil
}

// klineScale builds the y scale shared by the axis ticks and the candle
// painter so both agree on the visible price range.
func klineScale(s KlineSeries) chart.Linear {
	values := make([]float64, 0, len(s.Points)*2)
	for _, p := range s.Points {
		values = append(values, p.Low, p.High)
	}
	lo, hi := chart.Extent(values...)
	if lo == hi {
		lo, hi = lo-1, hi+1
	}
	return chart.NewLinear(lo, hi).Nice(5)
}
