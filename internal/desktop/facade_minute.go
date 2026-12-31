package desktop

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/pkg/tdx/protocol"
)

// The 分时 read: the minute line of a stock. The line of today is the
// live one while the market is open; when there is none — before the
// open, after the close, on a holiday — the last trading day that has
// one is read instead, and the view says which day it shows.

// minuteLookbackDays is how many weekdays the read looks back for a
// trading day with a line. A weekend costs two of them and a holiday
// one, so a week of candidates covers every common gap.
const minuteLookbackDays = 10

// MinutePoint is one minute of the line: the price at the end of the
// minute and the volume traded in it.
type MinutePoint struct {
	Time   string  `json:"time"`
	Price  float64 `json:"price"`
	Volume int64   `json:"volume"`
}

// MinuteView is the read model of the 分时 tab: the minute line of one
// day, the day it belongs to, and the average price of the day at every
// minute of it.
//
// The average price is the money traded over the shares traded since the
// open: it is read here, once, so that the chart only draws it.
type MinuteView struct {
	Code     string        `json:"code"`
	Date     string        `json:"date"`
	Points   []MinutePoint `json:"points"`
	AvgPrice []float64     `json:"avg_price"`
	// Realtime says the line is today's live one; when it is not, the
	// line is the last trading day that has one.
	Realtime bool `json:"realtime"`
	// Note says where the line comes from, when that is not obvious.
	Note string `json:"note"`
}

// Minute reads the minute line of one stock: today's live line when
// there is one, and the last trading day's line otherwise.
//
// The fallback walks the weekdays back and asks each of them for its
// line: a holiday has none and is skipped in turn, so the holiday
// calendar is not needed. The day the line belongs to is in the view,
// so a line of an earlier day is never read as today's.
func (f *Facade) Minute(code string) (MinuteView, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return MinuteView{}, fmt.Errorf("请输入股票代码")
	}
	up, err := f.upstream()
	if err != nil {
		return MinuteView{}, fmt.Errorf("离线模式无法读取分时（通达信不可用）：%w", err)
	}
	// The live line of today.
	if resp, err := up.GetMinute(code); err == nil && resp != nil && len(resp.List) > 0 {
		return minuteViewOf(code, time.Now().Format(dateLayout), resp.List, true, ""), nil
	}
	// Not today: the last trading day that has a line.
	candidates := minuteCandidateDays(time.Now())
	for i, day := range candidates {
		if i == 0 {
			continue // today was asked already
		}
		resp, err := up.GetHistoryMinute(day.Format("20060102"), code)
		if err != nil || resp == nil || len(resp.List) == 0 {
			continue
		}
		date := day.Format(dateLayout)
		return minuteViewOf(code, date, resp.List, false,
			fmt.Sprintf("今日暂无分时数据，显示最近交易日 %s 的分时", date)), nil
	}
	return MinuteView{}, fmt.Errorf("没有分时数据：%s 最近 %d 个交易日都没有分时",
		code, len(candidates))
}

// minuteCandidateDays are the days the read tries, newest first: today
// and the weekdays before it. The weekends are left out, and a holiday
// is skipped by the read itself, because a holiday has no line.
func minuteCandidateDays(now time.Time) []time.Time {
	out := make([]time.Time, 0, minuteLookbackDays)
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for len(out) < minuteLookbackDays {
		if day.Weekday() != time.Saturday && day.Weekday() != time.Sunday {
			out = append(out, day)
		}
		day = day.AddDate(0, 0, -1)
	}
	return out
}

// minuteViewOf turns the minute list of the upstream into the read
// model: the points of the line, and the average price of the day at
// each of them.
func minuteViewOf(code, date string, list []protocol.PriceNumber, realtime bool, note string) MinuteView {
	view := MinuteView{Code: code, Date: date, Realtime: realtime, Note: note}
	amount, volume := 0.0, 0.0
	for _, item := range list {
		shares := math.Abs(float64(item.Number))
		view.Points = append(view.Points, MinutePoint{
			Time: item.Time, Price: item.Price, Volume: int64(shares),
		})
		amount += item.Price * shares
		volume += shares
		if volume > 0 {
			view.AvgPrice = append(view.AvgPrice, amount/volume)
		} else {
			view.AvgPrice = append(view.AvgPrice, item.Price)
		}
	}
	return view
}
