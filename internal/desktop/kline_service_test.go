package desktop

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/sjzsdu/tongstock/pkg/param"
)

// The read that gives bars to the chart computes the indicators the
// chart draws over them, once: the moving averages, the MACD, the KDJ
// and the moving averages of the volume, each as long as the bars and
// zero until it has enough of them behind it.
func TestTheChartReadComputesTheIndicatorsTheChartDraws(t *testing.T) {
	const n = 60
	series := chartBars(n)
	series.Indicators = false
	series.MA5, series.MA10, series.MA20 = nil, nil, nil
	series.DIF, series.DEA, series.MACD = nil, nil, nil
	series.K, series.D, series.J = nil, nil, nil
	series.VolMA5, series.VolMA10 = nil, nil

	computeChartIndicators(&series, "600519")

	if !series.Indicators {
		t.Error("指标算过后应记下已算")
	}
	if len(series.MA5) != n || len(series.MA10) != n || len(series.MA20) != n {
		t.Fatalf("均线应和 K 线一样长：MA5 %d、MA10 %d、MA20 %d，want %d",
			len(series.MA5), len(series.MA10), len(series.MA20), n)
	}
	if series.MA5[3] != 0 || series.MA10[8] != 0 || series.MA20[18] != 0 {
		t.Error("均线在有足够 K 线之前应是 0")
	}
	if series.MA5[4] == 0 || series.MA10[9] == 0 || series.MA20[19] == 0 {
		t.Error("有了足够的 K 线后均线该有值")
	}
	if want := meanClose(series.Points, n-5, n); math.Abs(series.MA5[n-1]-want) > 1e-9 {
		t.Errorf("MA5 应是最后 5 根收盘价的均值 %.4f，实际 %.4f", want, series.MA5[n-1])
	}

	if len(series.VolMA5) != n || len(series.VolMA10) != n {
		t.Fatalf("均量应和 K 线一样长：MA5 %d、MA10 %d，want %d",
			len(series.VolMA5), len(series.VolMA10), n)
	}
	if series.VolMA5[4] == 0 || series.VolMA10[9] == 0 {
		t.Error("有了足够的 K 线后均量该有值")
	}
	if want := meanVolume(series.Points, n-5, n); math.Abs(series.VolMA5[n-1]-want) > 1e-9 {
		t.Errorf("5日均量应是最后 5 根成交量的均值 %.4f，实际 %.4f", want, series.VolMA5[n-1])
	}

	// The MACD and the KDJ come from this stock's parameters, which say
	// how far back they need.
	cfg := param.Resolve("600519", param.DetectCategory("600519"))
	if cfg == nil {
		t.Fatal("读不到指标的参数")
	}
	if cfg.MACD != nil && n >= cfg.MACD.Slow+cfg.MACD.Signal {
		if len(series.DIF) != n || len(series.DEA) != n || len(series.MACD) != n {
			t.Fatalf("MACD 应和 K 线一样长：DIF %d、DEA %d、MACD %d，want %d",
				len(series.DIF), len(series.DEA), len(series.MACD), n)
		}
		if series.DIF[n-1] == 0 && series.DIF[n-2] == 0 {
			t.Error("最后一段 K 线的 DIF 该有值")
		}
	}
	if cfg.KDJ != nil && n >= cfg.KDJ.N {
		if len(series.K) != n || len(series.D) != n || len(series.J) != n {
			t.Fatalf("KDJ 应和 K 线一样长：K %d、D %d、J %d，want %d",
				len(series.K), len(series.D), len(series.J), n)
		}
		if series.K[n-1] == 0 {
			t.Error("最后一根 K 线的 K 值该有值")
		}
	}
}

// A series that already has its indicators is left as it is: the read
// that gave it them and the one after it must not disagree.
func TestTheChartReadLeavesIndicatorsItAlreadyHas(t *testing.T) {
	series := chartBars(60)
	series.MA5 = []float64{42}

	computeChartIndicators(&series, "600519")

	if len(series.MA5) != 1 || series.MA5[0] != 42 {
		t.Errorf("已有指标的 K 线被重算了：MA5 %v", series.MA5)
	}
}

// There is nothing to compute over no bars, and the read says so by
// leaving the indicators out.
func TestTheChartReadOfNoBarsComputesNothing(t *testing.T) {
	var series KlineSeries

	computeChartIndicators(&series, "600519")

	if series.Indicators {
		t.Error("没有 K 线时不该说指标已算")
	}
	if len(series.MA5) != 0 || len(series.MACD) != 0 {
		t.Errorf("没有 K 线时不该有指标：MA5 %d、MACD %d", len(series.MA5), len(series.MACD))
	}
}

// The offline read serves the day period only, and says so: 「离线仅日 K」
// on the chart comes from here, and another period fails instead of
// pretending to be a day's bars.
func TestTheOfflineReadServesTheDayPeriodOnly(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedOneStock)
	facade.offline = true
	ctx := context.Background()

	day, err := facade.Klines(ctx, "000001", "day")
	if err != nil {
		t.Fatalf("离线读日 K 不应失败：%v", err)
	}
	if !day.Offline {
		t.Error("离线读的日 K 应标出离线，图表才说得出「离线仅日 K」")
	}
	if day.Period != "day" {
		t.Errorf("日 K 的周期应是 day，实际 %q", day.Period)
	}
	if !day.Indicators {
		t.Error("日 K 的指标应和 K 线一起算好")
	}

	week, err := facade.Klines(ctx, "000001", "week")
	if err == nil {
		t.Fatal("离线读周 K 应失败，而不是给出别的周期的 K 线")
	}
	if !strings.Contains(err.Error(), "离线") {
		t.Errorf("失败应说清是离线的关系，实际 %v", err)
	}
	if week.Period != "" {
		t.Errorf("失败时不该带上周期，实际 %q", week.Period)
	}
}

// A period the reader does not know says so rather than reading the
// day bars under another name.
func TestTheChartReadOfAnUnknownPeriodSaysSo(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedOneStock)

	if _, err := facade.Klines(context.Background(), "000001", "2h"); err == nil {
		t.Fatal("不认识的周期应失败")
	} else if !strings.Contains(err.Error(), "不支持的周期") {
		t.Errorf("失败应说清周期不支持，实际 %v", err)
	}
}

// The read gives the bars to the chart: a service that computes the
// indicators is asked for them, and one that does not gives bars the
// chart draws the candles and the volume of, with the period filled in
// as the page asked for it.
func TestTheChartReadTakesTheServiceThatComputesTheIndicators(t *testing.T) {
	ctx := context.Background()
	plain := &plainBars{series: KlineSeries{Code: "600519"}}

	got, err := klineSeriesFor(ctx, plain, "600519", "week")
	if err != nil {
		t.Fatal(err)
	}
	if got.Period != "week" {
		t.Errorf("K 线的周期应是页面要的 week，实际 %q", got.Period)
	}
	if got.Indicators {
		t.Error("没有算指标的服务不该说指标已算")
	}

	both := &withIndicators{series: KlineSeries{Code: "600519"}}
	got, err = klineSeriesFor(ctx, both, "600519", "week")
	if err != nil {
		t.Fatal(err)
	}
	if both.asked != 1 || both.reads != 0 {
		t.Errorf("应问一次算指标的读取（%d 次），而不是再读一次 K 线（%d 次）", both.asked, both.reads)
	}
	if !got.Indicators || got.Period != "week" {
		t.Errorf("指标读取应给出带指标、周期为 week 的 K 线，实际 Indicators=%v Period=%q",
			got.Indicators, got.Period)
	}
}

// volumeMA is the mean of the volumes over n bars, zero until there are
// that many behind it.
func TestVolumeMAOfWhatItHasBehindIt(t *testing.T) {
	inputs := klineInputs(chartBars(10).Points)

	got := volumeMA(inputs, 5)
	if len(got) != 10 {
		t.Fatalf("均量应和 K 线一样长，实际 %d", len(got))
	}
	for i := 0; i < 4; i++ {
		if got[i] != 0 {
			t.Errorf("第 %d 根还没有 5 根在后面，均量应是 0，实际 %v", i, got[i])
		}
	}
	if want := meanVolume(chartBars(10).Points, 0, 5); math.Abs(got[4]-want) > 1e-9 {
		t.Errorf("第 5 根的均量应是 %.4f，实际 %.4f", want, got[4])
	}
	if want := meanVolume(chartBars(10).Points, 5, 10); math.Abs(got[9]-want) > 1e-9 {
		t.Errorf("最后一根的均量应是 %.4f，实际 %.4f", want, got[9])
	}

	for _, n := range []int{0, -1, 11, 100} {
		if got := volumeMA(inputs, n); len(got) != 10 || anyNonZero(got) {
			t.Errorf("volumeMA(inputs, %d) 应全是 0，实际 %v", n, got)
		}
	}
	if got := volumeMA(nil, 5); len(got) != 0 {
		t.Errorf("没有 K 线时均量应是空的，实际 %v", got)
	}
}

// meanClose is the mean of the closes from start to end.
func meanClose(points []KlinePoint, start, end int) float64 {
	sum := 0.0
	for _, p := range points[start:end] {
		sum += p.Close
	}
	return sum / float64(end-start)
}

// meanVolume is the mean of the volumes from start to end.
func meanVolume(points []KlinePoint, start, end int) float64 {
	sum := 0.0
	for _, p := range points[start:end] {
		sum += p.Volume
	}
	return sum / float64(end-start)
}

// anyNonZero reports whether any of values is not zero.
func anyNonZero(values []float64) bool {
	for _, v := range values {
		if v != 0 {
			return true
		}
	}
	return false
}

// plainBars is a service that gives the bars without the indicators the
// chart draws, as the fake pages of the other tests do.
type plainBars struct {
	series  KlineSeries
	periods []string
}

func (s *plainBars) Klines(_ context.Context, _ string, period string) (KlineSeries, error) {
	s.periods = append(s.periods, period)
	return s.series, nil
}

// withIndicators is a service that reads the bars with their
// indicators, as the facade does.
type withIndicators struct {
	plainBars
	asked int
	reads int
}

func (s *withIndicators) KlineChartSeries(_ context.Context, _ string, period string) (KlineSeries, error) {
	s.asked++
	series := s.series
	series.Period = period
	series.Indicators = true
	return series, nil
}

func (s *withIndicators) Klines(ctx context.Context, code, period string) (KlineSeries, error) {
	s.reads++
	return s.plainBars.Klines(ctx, code, period)
}
