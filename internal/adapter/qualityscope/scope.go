// Package qualityscope feeds the quality gates with the real market data that
// the local database holds.
//
// The gates themselves live in internal/quality: they know what a healthy bar
// series looks like. This package knows where the bars are: the daily bars in
// the kline table, the trading days the market actually had, and the days a
// stock was suspended. The desktop's quick verification and the CLI's
// `quality verify` read their input from here, so that a gate always runs
// against real data instead of an empty input.
package qualityscope

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/quality"
)

// DayKType is the ktype of the daily bars: pkg/tdx ParseKlineType("day").
const DayKType = 9

// dateLayout is how the kline table writes a trading day.
const dateLayout = "20060102"

// Options bounds one collection.
type Options struct {
	// MaxCodes caps how many stocks are read. Zero means no cap.
	MaxCodes int
	// LookbackDays is the size of the checked window, in trading days.
	LookbackDays int
	// PriorityCodes are read first: the stocks the user watches.
	PriorityCodes []string
}

// Scope is the real data one quality run is checked against.
type Scope struct {
	// KlineData maps a code to its daily bars, oldest first.
	KlineData map[string][]quality.KlineRecord
	// ExpectedDays maps a code to the trading days it should have bars for.
	ExpectedDays map[string][]time.Time
	// Codes are the checked codes, in the order they were read.
	Codes []string
	// LatestDate is the newest trading day the database holds.
	LatestDate string
	// StartDate is the first day of the checked window.
	StartDate string
	// TotalCodes is how many stocks have bars on the latest day.
	TotalCodes int
	// CalendarDays is how many trading days the window covers.
	CalendarDays int
	// ThinDays are the days of the window on which only a part of the
	// market traded: the whole market was short of data that day.
	ThinDays []string
	// StaleCodes maps a stock whose bars stop early to how many trading
	// days it is behind.
	StaleCodes map[string]int
}

// Empty says whether the database holds no daily bars at all.
func (s *Scope) Empty() bool {
	return s == nil || s.TotalCodes == 0
}

// Collect reads the real market data of the local database: the trading days
// of the window, the stocks that are up to date, their daily bars and the
// trading days each of them should have.
func Collect(ctx context.Context, db *sql.DB, opts Options) (*Scope, error) {
	if db == nil {
		return nil, fmt.Errorf("质量门输入：数据库未就绪")
	}
	if opts.LookbackDays <= 0 {
		opts.LookbackDays = 60
	}
	scope := &Scope{
		KlineData:    map[string][]quality.KlineRecord{},
		ExpectedDays: map[string][]time.Time{},
	}
	days, thin, err := marketDays(ctx, db, opts.LookbackDays)
	if err != nil {
		return nil, err
	}
	if len(days) == 0 {
		return scope, nil
	}
	scope.ThinDays = thin
	scope.StartDate = days[0].Format(dateLayout)
	scope.LatestDate = days[len(days)-1].Format(dateLayout)
	scope.CalendarDays = len(days)

	upToDate, err := codesOnDay(ctx, db, scope.LatestDate)
	if err != nil {
		return nil, err
	}
	scope.TotalCodes = len(upToDate)
	// The stocks whose bars stop before the latest day are the ones a
	// broken sync leaves behind, so they are checked first.
	stale, err := staleCodes(ctx, db, scope.LatestDate)
	if err != nil {
		return nil, err
	}
	scope.StaleCodes = map[string]int{}
	for code, lastDate := range stale {
		scope.StaleCodes[code] = tradingDaysBehind(days, lastDate)
	}
	codes := pickCodes(upToDate, stale, opts)
	scope.Codes = codes

	bars, err := readBars(ctx, db, codes, scope.StartDate, scope.LatestDate)
	if err != nil {
		return nil, err
	}
	scope.KlineData = bars

	suspended, err := suspendedDays(ctx, db)
	if err != nil {
		return nil, err
	}
	for _, code := range codes {
		records := bars[code]
		if len(records) == 0 {
			continue
		}
		first := records[0].Date
		expected := make([]time.Time, 0, len(days))
		for _, day := range days {
			// A stock that listed inside the window is not expected to
			// have the days before its first bar.
			if day.Before(first) {
				continue
			}
			// A suspended day is not a missing day.
			if suspended[code][day.Format(dateLayout)] {
				continue
			}
			expected = append(expected, day)
		}
		scope.ExpectedDays[code] = expected
	}
	return scope, nil
}

// marketDays returns the trading days of the window.
//
// The days come from the bars themselves rather than from the workday table:
// the workday table is only refreshed when the TDX client starts, so it can
// lag behind the data that is already in the database. A day on which only a
// handful of stocks traded is not a trading day of the market and is left out.
func marketDays(ctx context.Context, db *sql.DB, lookback int) ([]time.Time, []string, error) {
	lower := time.Now().AddDate(0, 0, -(lookback*2 + 30)).Format(dateLayout)
	rows, err := db.QueryContext(ctx,
		`SELECT date, COUNT(*) FROM kline WHERE ktype = ? AND date >= ? GROUP BY date ORDER BY date ASC`,
		DayKType, lower)
	if err != nil {
		return nil, nil, fmt.Errorf("读取交易日历: %w", err)
	}
	defer rows.Close()

	type dayCount struct {
		date  string
		count int
	}
	var counted []dayCount
	highest := 0
	for rows.Next() {
		var day dayCount
		if err := rows.Scan(&day.date, &day.count); err != nil {
			return nil, nil, fmt.Errorf("读取交易日历: %w", err)
		}
		if day.count > highest {
			highest = day.count
		}
		counted = append(counted, day)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, fmt.Errorf("读取交易日历: %w", err)
	}
	if highest == 0 {
		return nil, nil, nil
	}

	days := make([]time.Time, 0, len(counted))
	var thin []string
	for _, day := range counted {
		// Half of the busiest day is the market: below that the day was
		// not traded by the market, only by a few stocks. Such a day is a
		// gap of the market itself and is reported as one.
		if day.count*2 < highest {
			thin = append(thin, day.date)
			continue
		}
		parsed, err := time.ParseInLocation(dateLayout, day.date, time.Local)
		if err != nil {
			continue
		}
		days = append(days, parsed)
	}
	if len(days) > lookback {
		days = days[len(days)-lookback:]
	}
	return days, thin, nil
}

// tradingDaysBehind counts the trading days of the window that are newer
// than the last bar of a stock: how many days it is behind the market.
func tradingDaysBehind(days []time.Time, lastDate string) int {
	last, err := time.ParseInLocation(dateLayout, lastDate, time.Local)
	if err != nil {
		return 0
	}
	behind := 0
	for _, day := range days {
		if day.After(last) {
			behind++
		}
	}
	return behind
}

// codesOnDay returns the stocks that have bars on that day.
func codesOnDay(ctx context.Context, db *sql.DB, day string) ([]string, error) {
	rows, err := db.QueryContext(ctx,
		`SELECT code FROM kline WHERE ktype = ? AND date = ? ORDER BY code`,
		DayKType, day)
	if err != nil {
		return nil, fmt.Errorf("读取股票列表: %w", err)
	}
	defer rows.Close()
	var codes []string
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return nil, fmt.Errorf("读取股票列表: %w", err)
		}
		codes = append(codes, code)
	}
	return codes, rows.Err()
}

// staleCodes are the stocks whose last synced day is before the latest day:
// the ones a broken sync leaves behind. They are read from the sync state,
// which is one row per stock.
func staleCodes(ctx context.Context, db *sql.DB, latest string) (map[string]string, error) {
	// Only the stocks of the securities master count: a stock that is not
	// in it any more does not trade, so it has no bars and no problem.
	rows, err := db.QueryContext(ctx,
		`SELECT k.code, k.last_date FROM kline_sync_state k JOIN stockinfo s ON s.code = k.code `+
			`WHERE k.ktype = ? AND k.last_date <> '' AND k.last_date < ? ORDER BY k.code`,
		DayKType, latest)
	if err != nil {
		// An old database has no sync state; the sample is then only the
		// stocks that are up to date.
		return nil, nil
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var code, lastDate string
		if err := rows.Scan(&code, &lastDate); err != nil {
			return nil, fmt.Errorf("读取同步状态: %w", err)
		}
		out[code] = lastDate
	}
	return out, rows.Err()
}

// pickCodes picks the stocks to check: the ones the user watches first, then
// the ones whose bars stop early, then an even spread over the rest of the
// market, so that the sample is not one corner of the market.
func pickCodes(upToDate []string, stale map[string]string, opts Options) []string {
	if opts.MaxCodes <= 0 {
		all := append([]string{}, upToDate...)
		for code := range stale {
			all = append(all, code)
		}
		return all
	}
	present := make(map[string]bool, len(upToDate))
	for _, code := range upToDate {
		present[code] = true
	}
	chosen := make([]string, 0, opts.MaxCodes)
	taken := make(map[string]bool, opts.MaxCodes)
	add := func(code string) {
		if len(chosen) >= opts.MaxCodes || taken[code] {
			return
		}
		chosen = append(chosen, code)
		taken[code] = true
	}
	for _, code := range opts.PriorityCodes {
		add(code)
	}
	staleCodes := make([]string, 0, len(stale))
	for code := range stale {
		staleCodes = append(staleCodes, code)
	}
	sort.Strings(staleCodes)
	for _, code := range staleCodes {
		add(code)
	}
	rest := make([]string, 0, len(upToDate))
	for _, code := range upToDate {
		if !taken[code] {
			rest = append(rest, code)
		}
	}
	remaining := opts.MaxCodes - len(chosen)
	if remaining > 0 && len(rest) > 0 {
		step := len(rest) / remaining
		if step < 1 {
			step = 1
		}
		for i := 0; i < len(rest) && len(chosen) < opts.MaxCodes; i += step {
			chosen = append(chosen, rest[i])
			taken[rest[i]] = true
		}
	}
	for _, code := range rest {
		if len(chosen) >= opts.MaxCodes {
			break
		}
		if !taken[code] {
			chosen = append(chosen, code)
			taken[code] = true
		}
	}
	return chosen
}

// readBars reads the daily bars of the given codes. The values come from the
// kline_latest view, so that a corrected bar is checked as it is read today.
func readBars(ctx context.Context, db *sql.DB, codes []string, start, end string) (map[string][]quality.KlineRecord, error) {
	bars := make(map[string][]quality.KlineRecord, len(codes))
	if len(codes) == 0 {
		return bars, nil
	}
	// SQLite limits the number of bound variables, so the codes are read in
	// batches.
	const batch = 400
	for begin := 0; begin < len(codes); begin += batch {
		limit := begin + batch
		if limit > len(codes) {
			limit = len(codes)
		}
		part := codes[begin:limit]
		args := make([]any, 0, len(part)+3)
		args = append(args, DayKType, start, end)
		placeholders := make([]string, len(part))
		for i, code := range part {
			placeholders[i] = "?"
			args = append(args, code)
		}
		query := `SELECT code, date, open, high, low, close, volume, amount FROM kline_latest ` +
			`WHERE ktype = ? AND date >= ? AND date <= ? AND code IN (` +
			strings.Join(placeholders, ",") + `) ORDER BY code, date`
		rows, err := db.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("读取日线数据: %w", err)
		}
		for rows.Next() {
			var code, date string
			var record quality.KlineRecord
			if err := rows.Scan(&code, &date,
				&record.Open, &record.High, &record.Low, &record.Close,
				&record.Volume, &record.Amount); err != nil {
				rows.Close()
				return nil, fmt.Errorf("读取日线数据: %w", err)
			}
			day, err := time.ParseInLocation(dateLayout, date, time.Local)
			if err != nil {
				continue
			}
			record.Date = day
			bars[code] = append(bars[code], record)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, fmt.Errorf("读取日线数据: %w", err)
		}
		rows.Close()
	}
	return bars, nil
}

// suspendedDays returns the days each stock was suspended or halted, so that
// a suspension is not counted as a missing trading day.
func suspendedDays(ctx context.Context, db *sql.DB) (map[string]map[string]bool, error) {
	out := map[string]map[string]bool{}
	rows, err := db.QueryContext(ctx,
		`SELECT code, effective_from, effective_to FROM security_status_history WHERE status IN ('suspended','halted')`)
	if err != nil {
		// The table may not exist in an old database; the missing days are
		// then reported as they are.
		return out, nil
	}
	defer rows.Close()
	for rows.Next() {
		var code, from, to string
		if err := rows.Scan(&code, &from, &to); err != nil {
			return nil, fmt.Errorf("读取停牌记录: %w", err)
		}
		start, err := time.ParseInLocation("2006-01-02", from, time.Local)
		if err != nil {
			continue
		}
		end := start
		if to != "" {
			parsed, err := time.ParseInLocation("2006-01-02", to, time.Local)
			if err != nil {
				continue
			}
			end = parsed
		}
		if out[code] == nil {
			out[code] = map[string]bool{}
		}
		for day := start; !day.After(end); day = day.AddDate(0, 0, 1) {
			out[code][day.Format(dateLayout)] = true
		}
	}
	return out, rows.Err()
}
