package tdx

import "time"

var chinaLoc = time.FixedZone("CST", 8*3600)

func marketNow() time.Time {
	return time.Now().In(chinaLoc)
}

func isWeekday(t time.Time) bool {
	d := t.Weekday()
	return d != time.Saturday && d != time.Sunday
}

// MarketOpenMinutes is the minute the market opens at, 09:15 China time:
// the call auction starts then. A quote taken before it is the close of the
// previous session, never a bar of the day that is about to start.
const MarketOpenMinutes = 9*60 + 15

// MarketMinutes is the clock of t on the China market: the minutes since
// midnight there, wherever the machine is.
func MarketMinutes(t time.Time) int {
	t = t.In(chinaLoc)
	return t.Hour()*60 + t.Minute()
}

// IsDuringTradingWindow reports whether t is inside the window the desktop
// keeps watched codes fresh in: 09:15–15:15 on weekdays, China time —
// from before the open call auction through both sessions and the close,
// lunch break included. The clock is read in China time wherever the
// machine is, as every other market predicate here reads it.
func IsDuringTradingWindow(t time.Time) bool {
	t = t.In(chinaLoc)
	if !isWeekday(t) {
		return false
	}
	mins := t.Hour()*60 + t.Minute()
	return mins >= MarketOpenMinutes && mins <= 15*60+15
}

// MarketDate is the trading date of t on the China clock (YYYY-MM-DD): the
// date the bar written now would carry.
func MarketDate(t time.Time) string {
	return t.In(chinaLoc).Format("2006-01-02")
}

func isAfterMarketClose(t time.Time) bool {
	if !isWeekday(t) {
		return false
	}
	return t.Hour()*60+t.Minute() >= 900
}

func prevWeekday(t time.Time) time.Time {
	t = t.AddDate(0, 0, -1)
	for t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
		t = t.AddDate(0, 0, -1)
	}
	return t
}

func lastCompleteTradingDate(now time.Time) string {
	if isAfterMarketClose(now) {
		return now.Format("20060102")
	}
	return prevWeekday(now).Format("20060102")
}

func isDailyKline(ktype uint8) bool {
	return ktype == 4 || ktype == 9
}
