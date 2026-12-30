// Package dailyreview keeps one record per trading day. A record holds the
// stocks the user chose (manual or imported from the day's selection run)
// with the price they were added at, and computes how they moved afterwards
// from the daily K-line bars.
package dailyreview

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

// DefaultHorizons is the default forward window of a record, in trading days.
const DefaultHorizons = "1,3,5,10,20"

// SourceManual marks a stock the user added by hand.
const SourceManual = "manual"

// SourceSelection marks a stock imported from the day's selection run.
const SourceSelection = "selection"

// Record is one trading day's review record.
type Record struct {
	Date       string `json:"date"`
	StockCount int    `json:"stock_count"`
	UpdatedAt  int64  `json:"updated_at,omitempty"`
}

// Stock is one stock of a record, with the price it was added at.
type Stock struct {
	Date       string  `json:"date"`
	Code       string  `json:"code"`
	Name       string  `json:"name"`
	AddedPrice float64 `json:"added_price"`
	Source     string  `json:"source"`
	// Note 是用户填写的备注或来源；选股导入、信号筛选等路径会自动填写。
	Note    string    `json:"note,omitempty"`
	AddedAt time.Time `json:"added_at"`
}

// Bar is one daily K-line bar used for the forward calculation.
type Bar struct {
	Date  string
	Open  float64
	High  float64
	Low   float64
	Close float64
}

// Row is one stock of a record with its forward figures. A figure is nil
// when the data does not exist yet (no bar from the record day on, or not
// enough later bars for that horizon).
type Row struct {
	Stock
	LatestPrice  *float64
	LatestReturn *float64
	// TodayReturn is the change of the latest bar against the bar before
	// it: how the stock moved on its most recent trading day. It is nil
	// when there is no earlier bar to compare with.
	TodayReturn    *float64
	TodayPct       *float64
	TodayChange    *float64
	TodayChangePct *float64
	DailyReturn    *float64
	DailyChange    *float64
	DailyPct       *float64
	DayReturn      *float64
	DayChange      *float64
	Returns        map[int]*float64
	MaxGain        *float64
	MaxDrawdown    *float64
	ForwardDays    int
}

// HorizonStat is the statistic of one forward window.
type HorizonStat struct {
	Horizon   int
	Samples   int
	Up        int
	AvgReturn *float64
	WinRate   *float64
}

// Quality grades of one record's stock selection.
const (
	GradeExcellent = "优"
	GradeGood      = "良"
	GradeFair      = "一般"
	GradePoor      = "差"
)

// Quality is the score of one record's stock selection, from 0 to 100. It
// uses the latest available return of every stock that has forward data:
// win rate carries 40 points, average return 30 points and average max
// drawdown 30 points.
type Quality struct {
	Score          float64  `json:"score"`
	Grade          string   `json:"grade"`
	WinRate        *float64 `json:"win_rate,omitempty"`
	AvgReturn      *float64 `json:"avg_return,omitempty"`
	AvgMaxDrawdown *float64 `json:"avg_max_drawdown,omitempty"`
}

// Summary is the statistics of one record.
type Summary struct {
	Count int
	// WithData counts the stocks that have a daily bar from the record day on.
	WithData       int
	Up             int
	Down           int
	Flat           int
	AvgLatest      *float64
	AvgMaxGain     *float64
	AvgMaxDrawdown *float64
	Horizons       []HorizonStat
	// Quality is nil when no stock has forward data to score.
	Quality *Quality
}

// Evaluation is the computed result of one record.
type Evaluation struct {
	Date     string
	Horizons []int
	Rows     []Row
	Summary  Summary
}

// ParseHorizons reads a comma or space separated list of forward days into
// sorted unique positive integers.
func ParseHorizons(spec string) ([]int, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, fmt.Errorf("统计天数不能为空")
	}
	fields := strings.FieldsFunc(spec, func(r rune) bool {
		return r == ',' || r == '，' || r == '、' || r == ' ' || r == '\t'
	})
	seen := map[int]bool{}
	out := make([]int, 0, len(fields))
	for _, field := range fields {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		field = strings.TrimSuffix(field, "日")
		n, err := strconv.Atoi(field)
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("无法识别的天数 %q（示例：1,3,5,10,20）", field)
		}
		if n > 250 {
			return nil, fmt.Errorf("天数 %d 太大（最多 250 个交易日）", n)
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("统计天数不能为空")
	}
	if len(out) > 8 {
		return nil, fmt.Errorf("最多设置 8 个统计天数")
	}
	sort.Ints(out)
	return out, nil
}

// FormatHorizons writes a horizon list in the stored form.
func FormatHorizons(horizons []int) string {
	parts := make([]string, 0, len(horizons))
	for _, h := range horizons {
		parts = append(parts, strconv.Itoa(h))
	}
	return strings.Join(parts, ",")
}

// NormalizeDate accepts YYYY-MM-DD or YYYYMMDD and returns YYYY-MM-DD.
func NormalizeDate(raw string) (string, error) {
	day := strings.TrimSpace(raw)
	if day == "" {
		return "", fmt.Errorf("日期为空")
	}
	for _, layout := range []string{"2006-01-02", "20060102"} {
		if t, err := time.Parse(layout, day); err == nil {
			return t.Format("2006-01-02"), nil
		}
	}
	return "", fmt.Errorf("无法识别的日期 %q（示例：2026-12-23）", raw)
}

// Evaluate computes the forward figures of every stock and the summary of
// the record. barsByCode holds daily bars sorted by date from the record day
// on; live holds today's quote of a stock the daily bars do not have yet (the
// market is still open, or today's close is not downloaded), dated today. The
// added price is the base. The horizon returns only use daily bars strictly
// after the record day, the latest price uses every bar from the record day on
// plus the live quote, and the extremes (max gain / max drawdown) only use bars
// strictly after the record day, so the record day's own intraday high/low do
// not count. When no later bar exists yet the extreme is zero (the entry
// price itself), so a record opened today shows its live price with a zero
// extreme instead of an intraday wick.
func Evaluate(stocks []Stock, barsByCode map[string][]Bar, live map[string]Bar, horizons []int) Evaluation {
	hs := append([]int(nil), horizons...)
	sort.Ints(hs)
	out := Evaluation{Horizons: hs, Rows: make([]Row, 0, len(stocks))}
	sum := Summary{Horizons: make([]HorizonStat, len(hs))}
	for i, h := range hs {
		sum.Horizons[i] = HorizonStat{Horizon: h}
	}
	var latestSum, gainSum, ddSum float64
	var latestN, gainN, ddN int
	// quality only counts the stocks that already have a forward bar.
	var qLatestSum, qDDSum float64
	var qUp, qN int
	for _, stock := range stocks {
		row := Row{Stock: stock, Returns: mapping(hs)}
		daily := barsByCode[stock.Code]
		forward := make([]Bar, 0, len(daily))
		for _, bar := range daily {
			if bar.Date > stock.Date {
				forward = append(forward, bar)
			}
		}
		row.ForwardDays = len(forward)
		bars := daily
		if quote, ok := live[stock.Code]; ok && (len(daily) == 0 || quote.Date > daily[len(daily)-1].Date) {
			bars = append(append([]Bar(nil), daily...), quote)
		}
		base := stock.AddedPrice
		if base > 0 && len(bars) > 0 {
			for _, h := range hs {
				if h <= len(forward) {
					v := pct(forward[h-1].Close, base)
					row.Returns[h] = &v
					stat := &sum.Horizons[indexOf(hs, h)]
					stat.Samples++
					if v > 0 {
						stat.Up++
					}
				}
			}
			last := pct(bars[len(bars)-1].Close, base)
			row.LatestPrice = ptr(bars[len(bars)-1].Close)
			row.LatestReturn = &last
			// 今日涨跌：最新一根 K 线相对前一根 K 线的涨跌幅。
			if len(bars) >= 2 {
				prevClose := bars[len(bars)-2].Close
				if prevClose > 0 {
					today := pct(bars[len(bars)-1].Close, prevClose)
					row.TodayReturn = &today
					row.TodayPct = &today
					row.TodayChange = &today
					row.TodayChangePct = &today
					row.DailyReturn = &today
					row.DailyChange = &today
					row.DailyPct = &today
					row.DayReturn = &today
					row.DayChange = &today
				}
			}
			// Extremes only count bars strictly after the record day: the
			// record day's own intraday high/low happened before the entry
			// price (the added price is the record day's close), so they must
			// not count as post-entry extremes. When there is no later bar
			// (a record opened on the newest trading day) the extreme is the
			// entry price itself (zero movement). The live quote counts only
			// when it is itself a later trading day.
			postEntry := append([]Bar(nil), forward...)
			if quote, ok := live[stock.Code]; ok && quote.Date > stock.Date {
				hasQuoteDate := false
				for _, b := range daily {
					if b.Date == quote.Date {
						hasQuoteDate = true
						break
					}
				}
				if !hasQuoteDate {
					postEntry = append(postEntry, quote)
				}
			}
			// When there is no later bar (a record opened on the newest
			// trading day), the only observed price is the entry price
			// itself, so the extreme is zero movement rather than the
			// record day's intraday high/low.
			var high, low float64
			hasExtreme := false
			if len(postEntry) > 0 {
				high, low = postEntry[0].High, postEntry[0].Low
				hasExtreme = true
				for _, bar := range postEntry[1:] {
					if bar.High > high {
						high = bar.High
					}
					if bar.Low < low {
						low = bar.Low
					}
				}
			} else {
				c := bars[len(bars)-1].Close
				high, low = c, c
				hasExtreme = true
			}
			if hasExtreme {
				gain := pct(high, base)
				dd := pct(low, base)
				row.MaxGain = &gain
				row.MaxDrawdown = &dd
				gainSum += gain
				gainN++
				ddSum += dd
				ddN++
			}
			sum.WithData++
			switch {
			case last > 0:
				sum.Up++
			case last < 0:
				sum.Down++
			default:
				sum.Flat++
			}
			latestSum += last
			latestN++
			if row.ForwardDays > 0 {
				if last > 0 {
					qUp++
				}
				qLatestSum += last
				qDDSum += *row.MaxDrawdown
				qN++
			}
		}
		out.Rows = append(out.Rows, row)
	}
	sum.Count = len(out.Rows)
	if latestN > 0 {
		sum.AvgLatest = ptr(latestSum / float64(latestN))
	}
	if gainN > 0 {
		sum.AvgMaxGain = ptr(gainSum / float64(gainN))
	}
	if ddN > 0 {
		sum.AvgMaxDrawdown = ptr(ddSum / float64(ddN))
	}
	for i := range sum.Horizons {
		stat := &sum.Horizons[i]
		if stat.Samples == 0 {
			continue
		}
		var total float64
		for _, row := range out.Rows {
			if v := row.Returns[stat.Horizon]; v != nil {
				total += *v
			}
		}
		stat.AvgReturn = ptr(total / float64(stat.Samples))
		stat.WinRate = ptr(float64(stat.Up) / float64(stat.Samples) * 100)
	}
	// The quality grades the move after the record day, so a record added on
	// the newest trading day is only graded once its first forward bar exists.
	if qN > 0 {
		winRate := float64(qUp) / float64(qN) * 100
		avgReturn := qLatestSum / float64(qN)
		avgDD := qDDSum / float64(qN)
		clampedReturn := math.Max(-10, math.Min(10, avgReturn))
		ddAbs := math.Max(0, math.Min(20, -avgDD))
		score := winRate*0.4 + (clampedReturn+10)/20*30 + 30*(1-ddAbs/20)
		sum.Quality = &Quality{
			Score: score, Grade: qualityGrade(score),
			WinRate: ptr(winRate), AvgReturn: ptr(avgReturn), AvgMaxDrawdown: ptr(avgDD),
		}
	}
	out.Summary = sum
	return out
}

func qualityGrade(score float64) string {
	switch {
	case score >= 75:
		return GradeExcellent
	case score >= 60:
		return GradeGood
	case score >= 45:
		return GradeFair
	default:
		return GradePoor
	}
}

func mapping(hs []int) map[int]*float64 {
	out := make(map[int]*float64, len(hs))
	for _, h := range hs {
		out[h] = nil
	}
	return out
}

func indexOf(hs []int, h int) int {
	for i, v := range hs {
		if v == h {
			return i
		}
	}
	return len(hs) - 1
}

func pct(price, base float64) float64 {
	return (price - base) / base * 100
}

func ptr(v float64) *float64 { return &v }
