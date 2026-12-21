package tdx

import (
	"testing"
	"time"
)

// TestIsDuringTradingWindow checks the window the desktop keeps watched
// codes fresh in: 09:15–15:15 on weekdays, read in China time wherever
// the machine's own clock points.
func TestIsDuringTradingWindow(t *testing.T) {
	cases := []struct {
		name string
		when time.Time
		want bool
	}{
		{"盘前集合竞价", time.Date(2026, 12, 18, 9, 15, 0, 0, chinaLoc), true},
		{"开盘", time.Date(2026, 12, 18, 9, 30, 0, 0, chinaLoc), true},
		{"午休", time.Date(2026, 12, 18, 12, 0, 0, 0, chinaLoc), true},
		{"收盘", time.Date(2026, 12, 18, 15, 0, 0, 0, chinaLoc), true},
		{"窗口末尾", time.Date(2026, 12, 18, 15, 15, 0, 0, chinaLoc), true},
		{"开盘前一分钟", time.Date(2026, 12, 18, 9, 14, 0, 0, chinaLoc), false},
		{"窗口之后", time.Date(2026, 12, 18, 15, 16, 0, 0, chinaLoc), false},
		{"深夜", time.Date(2026, 12, 18, 2, 0, 0, 0, chinaLoc), false},
		{"周六", time.Date(2026, 12, 19, 10, 0, 0, 0, chinaLoc), false},
		{"周日", time.Date(2026, 12, 20, 10, 0, 0, 0, chinaLoc), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsDuringTradingWindow(tc.when); got != tc.want {
				t.Fatalf("IsDuringTradingWindow(%v) = %v, want %v", tc.when, got, tc.want)
			}
		})
	}
}

// TestIsDuringTradingWindowReadsChinaTime checks that a machine on another
// clock still lands inside the window: ten o'clock in London on a weekday
// is nineteen o'clock in China, so it is not.
func TestIsDuringTradingWindowReadsChinaTime(t *testing.T) {
	london, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Skipf("no tzdata: %v", err)
	}
	when := time.Date(2026, 12, 18, 10, 0, 0, 0, london)
	if IsDuringTradingWindow(when) {
		t.Fatalf("IsDuringTradingWindow(%v) = true; the China clock behind it reads 18:00", when)
	}
	morning := time.Date(2026, 12, 18, 1, 30, 0, 0, london)
	if !IsDuringTradingWindow(morning) {
		t.Fatalf("IsDuringTradingWindow(%v) = false; the China clock behind it reads 09:30", morning)
	}
}
