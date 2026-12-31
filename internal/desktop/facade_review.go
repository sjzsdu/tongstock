package desktop

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/dailyreview"
	"github.com/sjzsdu/tongstock/internal/selection"
	"github.com/sjzsdu/tongstock/pkg/tdx"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// ReviewView is what the 每日复盘 page shows for one trading day.
type ReviewView struct {
	Date     string
	Today    string
	Horizons []int
	Dates    []dailyreview.Record
	Rows     []dailyreview.Row
	Summary  dailyreview.Summary
	DataDate string
	Note     string
}

// ReviewImportResult says what one import of the day's selection candidates did.
type ReviewImportResult struct {
	Date     string
	Imported int
	Skipped  int
	Missing  int
	Message  string
}

// reviewDate resolves the record date: empty means the newest trading day of
// the local daily K-lines, falling back to today when there is no bar.
func (f *Facade) reviewDefaultDate(ctx context.Context) string {
	var raw sql.NullString
	if err := f.engine.Storage.DB().QueryRowContext(ctx, `SELECT MAX(date) FROM kline WHERE ktype = 9`).Scan(&raw); err == nil && raw.Valid {
		day := strings.ReplaceAll(strings.TrimSpace(raw.String), "-", "")
		if len(day) == 8 {
			return day[:4] + "-" + day[4:6] + "-" + day[6:]
		}
	}
	return time.Now().Format(dateLayout)
}

func (f *Facade) reviewResolveDate(ctx context.Context, raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return f.reviewDefaultDate(ctx), nil
	}
	return dailyreview.NormalizeDate(raw)
}

// reviewBarDate turns a stored kline date into YYYY-MM-DD, "" when unusable.
func reviewBarDate(raw string) string {
	day := strings.ReplaceAll(strings.TrimSpace(raw), "-", "")
	if len(day) != 8 {
		return ""
	}
	return day[:4] + "-" + day[4:6] + "-" + day[6:]
}

// reviewCloseOnOrBefore is the latest daily close at or before the date.
func (f *Facade) reviewCloseOnOrBefore(ctx context.Context, code, date string) (float64, error) {
	key := strings.ReplaceAll(date, "-", "")
	var close float64
	err := f.engine.Storage.DB().QueryRowContext(ctx, `
		SELECT close FROM kline_latest
		WHERE code = ? AND ktype = 9 AND REPLACE(date,'-','') <= ? AND close > 0
		ORDER BY REPLACE(date,'-','') DESC LIMIT 1`, code, key).Scan(&close)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return close, err
}

// reviewBarsFrom reads the daily bars from the record date on: the record
// day's own bar gives the latest price and the day's extremes, the bars after
// it give the forward returns.
func (f *Facade) reviewBarsFrom(ctx context.Context, code, date string) ([]dailyreview.Bar, error) {
	key := strings.ReplaceAll(date, "-", "")
	rows, err := f.engine.Storage.DB().QueryContext(ctx, `
		SELECT date, open, high, low, close FROM kline_latest
		WHERE code = ? AND ktype = 9 AND REPLACE(date,'-','') >= ?
		ORDER BY REPLACE(date,'-','')`, code, key)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []dailyreview.Bar
	for rows.Next() {
		var rawDate string
		var bar dailyreview.Bar
		if err := rows.Scan(&rawDate, &bar.Open, &bar.High, &bar.Low, &bar.Close); err != nil {
			return nil, err
		}
		d := reviewBarDate(rawDate)
		if d == "" || bar.Close <= 0 || bar.High <= 0 || bar.Low <= 0 {
			continue
		}
		bar.Date = d
		out = append(out, bar)
	}
	return out, rows.Err()
}

// reviewLiveQuote reads today's quote from the snapshot the live pages refresh,
// falling back to the securities master. It is only used when the quote was
// written today and the daily K-line has no bar of today yet, so a record shows
// the live price instead of the close of an older day.
func (f *Facade) reviewLiveQuote(ctx context.Context, code, today string) (dailyreview.Bar, bool) {
	if record, ok := f.cachedQuotes(ctx, []string{code})[code]; ok && record.Quote != nil && record.Quote.Price > 0 &&
		!record.AsOf.IsZero() && tdx.MarketDate(record.AsOf) == today {
		quote := record.Quote
		return newReviewLiveBar(today, quote.Open, quote.High, quote.Low, quote.Price), true
	}
	if f.stockinfo == nil {
		return dailyreview.Bar{}, false
	}
	info, err := f.stockinfo.GetByCode(code)
	if err != nil || info == nil || info.Price <= 0 || info.UpdatedAt <= 0 {
		return dailyreview.Bar{}, false
	}
	if tdx.MarketDate(time.Unix(info.UpdatedAt, 0)) != today {
		return dailyreview.Bar{}, false
	}
	return newReviewLiveBar(today, info.Open, info.High, info.Low, info.Price), true
}

func newReviewLiveBar(today string, open, high, low, close float64) dailyreview.Bar {
	bar := dailyreview.Bar{Date: today, Open: open, High: high, Low: low, Close: close}
	if bar.Open <= 0 {
		bar.Open = bar.Close
	}
	if bar.High <= 0 {
		bar.High = bar.Close
	}
	if bar.Low <= 0 {
		bar.Low = bar.Close
	}
	return bar
}

// ReviewRecord reads one trading day's record and computes its forward
// figures and summary from the local daily K-lines. An empty date means the
// newest trading day.
func (f *Facade) ReviewRecord(ctx context.Context, date string) (ReviewView, error) {
	defaultDate := f.reviewDefaultDate(ctx)
	resolved, err := f.reviewResolveDate(ctx, date)
	if err != nil {
		return ReviewView{}, err
	}
	horizons, err := f.reviews.Horizons(ctx)
	if err != nil {
		return ReviewView{}, fmt.Errorf("读取统计天数失败: %w", err)
	}
	dates, err := f.reviews.List(ctx)
	if err != nil {
		return ReviewView{}, fmt.Errorf("读取复盘记录失败: %w", err)
	}
	stocks, err := f.reviews.Get(ctx, resolved)
	if err != nil {
		return ReviewView{}, fmt.Errorf("读取复盘记录失败: %w", err)
	}
	today := tdx.MarketDate(time.Now())
	barsByCode := make(map[string][]dailyreview.Bar, len(stocks))
	liveByCode := make(map[string]dailyreview.Bar, len(stocks))
	for _, stock := range stocks {
		bars, err := f.reviewBarsFrom(ctx, stock.Code, resolved)
		if err != nil {
			return ReviewView{}, fmt.Errorf("读取 %s 的日K线失败: %w", stock.Code, err)
		}
		barsByCode[stock.Code] = bars
		if quote, ok := f.reviewLiveQuote(ctx, stock.Code, today); ok {
			liveByCode[stock.Code] = quote
		}
	}
	eval := dailyreview.Evaluate(stocks, barsByCode, liveByCode, horizons)
	view := ReviewView{
		Date: resolved, Today: defaultDate, Horizons: eval.Horizons, Dates: dates,
		Rows: eval.Rows, Summary: eval.Summary, DataDate: resolved,
	}
	forwarded := 0
	for _, row := range eval.Rows {
		if row.ForwardDays > 0 {
			forwarded++
		}
	}
	switch {
	case len(stocks) == 0:
		view.Note = "该交易日还没有股票。点「添加股票」手动加入，或点「导入当天选股候选」从当天的选股结果导入。"
	case forwarded == 0:
		view.Note = "还没有后续行情：最新价、最新涨跌和最高涨幅/最大回撤取最新行情（盘中为实时价），第 1 日等后续统计要等下一个交易日的日K线。"
	case forwarded < len(eval.Rows):
		view.Note = fmt.Sprintf("有 %d 只还没有后续行情（等待新的日K线）。", len(eval.Rows)-forwarded)
	}
	return view, nil
}

// RefreshReviewQuotes refreshes the quotes of the stocks in the open record.
// The next ReviewRecord read takes those figures from the shared quote snapshot.
func (f *Facade) RefreshReviewQuotes(ctx context.Context, date string) (QuotesRefresh, error) {
	resolved, err := f.reviewResolveDate(ctx, date)
	if err != nil {
		return QuotesRefresh{}, err
	}
	stocks, err := f.reviews.Get(ctx, resolved)
	if err != nil {
		return QuotesRefresh{}, fmt.Errorf("读取复盘记录失败: %w", err)
	}
	codes := make([]string, 0, len(stocks))
	for _, stock := range stocks {
		if code, err := normalizeStockCode(stock.Code); err == nil {
			codes = append(codes, code)
		}
	}
	return f.refreshQuotes(ctx, codes)
}

// AddReviewStock adds a stock to a trading day's record with the price it
// was added at and an optional note or source. A price of 0 takes the close
// of the record day (or the last close before it) from the local daily
// K-lines; the current price of the securities master is only used when the
// record is the newest trading day.
func (f *Facade) AddReviewStock(ctx context.Context, date, code string, price float64, note string) (dailyreview.Stock, error) {
	resolved, err := f.reviewResolveDate(ctx, date)
	if err != nil {
		return dailyreview.Stock{}, err
	}
	normalized, err := f.resolveWatchlistCode(code)
	if err != nil {
		return dailyreview.Stock{}, err
	}
	addedPrice := price
	if addedPrice <= 0 {
		if p, err := f.reviewCloseOnOrBefore(ctx, normalized, resolved); err == nil {
			addedPrice = p
		}
	}
	if addedPrice <= 0 && resolved == f.reviewDefaultDate(ctx) {
		if f.stockinfo != nil {
			if info, err := f.stockinfo.GetByCode(normalized); err == nil && info != nil && info.Price > 0 {
				addedPrice = info.Price
			}
		}
	}
	if addedPrice <= 0 {
		return dailyreview.Stock{}, fmt.Errorf("无法确定 %s 在 %s 的加入价：本地日K线里没有收盘价，请手动填写加入价", normalized, resolved)
	}
	stock := dailyreview.Stock{
		Date: resolved, Code: normalized, Name: f.nameOf(normalized),
		AddedPrice: addedPrice, Source: dailyreview.SourceManual,
		Note: strings.TrimSpace(note),
	}
	var out dailyreview.Stock
	var added bool
	err = f.withWriteLock(ctx, func() error {
		var addErr error
		out, added, addErr = f.reviews.AddStock(ctx, resolved, stock)
		return addErr
	})
	if err != nil {
		return dailyreview.Stock{}, fmt.Errorf("写入复盘记录失败: %w", err)
	}
	if !added {
		return out, fmt.Errorf("%s 已在 %s 的复盘记录中（加入价 %.2f）", normalized, resolved, out.AddedPrice)
	}
	return out, nil
}

// RemoveReviewStock removes a stock from a trading day's record.
func (f *Facade) RemoveReviewStock(ctx context.Context, date, code string) error {
	resolved, err := f.reviewResolveDate(ctx, date)
	if err != nil {
		return err
	}
	normalized, err := normalizeStockCode(code)
	if err != nil {
		return err
	}
	err = f.withWriteLock(ctx, func() error {
		return f.reviews.RemoveStock(ctx, resolved, normalized)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%s 不在 %s 的复盘记录中", normalized, resolved)
	}
	if err != nil {
		return fmt.Errorf("移除复盘股票失败: %w", err)
	}
	return nil
}

// ImportReviewCandidates imports the candidates of the day's selection runs
// into the trading day's record. A stock already in the record is skipped, a
// stock without any price to use is counted as missing.
func (f *Facade) ImportReviewCandidates(ctx context.Context, date string) (ReviewImportResult, error) {
	resolved, err := f.reviewResolveDate(ctx, date)
	if err != nil {
		return ReviewImportResult{}, err
	}
	runs, err := f.selectionRepo.List(ctx, resolved, "", 100)
	if err != nil {
		return ReviewImportResult{}, fmt.Errorf("读取选股结果失败: %w", err)
	}
	if len(runs) == 0 {
		return ReviewImportResult{Date: resolved, Message: fmt.Sprintf("%s 还没有选股运行，先到「信号筛选」运行选股", resolved)}, nil
	}
	candidates := make([]selection.Candidate, 0)
	candidateNotes := map[string]string{}
	seen := map[string]bool{}
	for _, run := range runs {
		if run == nil {
			continue
		}
		for _, c := range run.Candidates {
			if strings.TrimSpace(c.Code) == "" || seen[c.Code] {
				continue
			}
			seen[c.Code] = true
			names := make([]string, 0, len(c.Triggers))
			for _, trigger := range c.Triggers {
				names = append(names, trigger.MethodName)
			}
			candidateNotes[c.Code] = reviewSelectionNote(names)
			candidates = append(candidates, c)
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].Rank < candidates[j].Rank })
	result := ReviewImportResult{Date: resolved}
	defaultDate := f.reviewDefaultDate(ctx)
	err = f.withWriteLock(ctx, func() error {
		for _, c := range candidates {
			code, normErr := normalizeStockCode(c.Code)
			if normErr != nil {
				continue
			}
			price, _ := f.reviewCloseOnOrBefore(ctx, code, resolved)
			if price <= 0 && c.ReferencePrice != nil && c.ReferencePrice.Close > 0 {
				price = c.ReferencePrice.Close
			}
			if price <= 0 && resolved == defaultDate && f.stockinfo != nil {
				if info, err := f.stockinfo.GetByCode(code); err == nil && info != nil && info.Price > 0 {
					price = info.Price
				}
			}
			if price <= 0 {
				result.Missing++
				continue
			}
			_, added, addErr := f.reviews.AddStock(ctx, resolved, dailyreview.Stock{
				Date: resolved, Code: code, Name: f.nameOf(code),
				AddedPrice: price, Source: dailyreview.SourceSelection,
				Note: candidateNotes[c.Code],
			})
			if addErr != nil {
				return addErr
			}
			if added {
				result.Imported++
			} else {
				result.Skipped++
			}
		}
		return nil
	})
	if err != nil {
		return ReviewImportResult{}, fmt.Errorf("导入选股候选失败: %w", err)
	}
	switch {
	case len(candidates) == 0:
		result.Message = fmt.Sprintf("%s 的选股运行没有候选", resolved)
	case result.Imported == 0 && result.Skipped == 0 && result.Missing > 0:
		result.Message = fmt.Sprintf("没有导入：%d 只候选缺少加入价（本地日K线没有 %s 及之前的收盘价）", result.Missing, resolved)
	default:
		result.Message = fmt.Sprintf("已导入 %d 只", result.Imported)
		if result.Skipped > 0 {
			result.Message += fmt.Sprintf("，%d 只已在记录中", result.Skipped)
		}
		if result.Missing > 0 {
			result.Message += fmt.Sprintf("，%d 只缺少加入价", result.Missing)
		}
	}
	return result, nil
}

// ScreenAddResult says what one one-click add from 信号筛选 did.
type ScreenAddResult struct {
	Date             string
	ReviewAdded      int
	ReviewSkipped    int
	ReviewMissing    int
	WatchlistAdded   int
	WatchlistSkipped int
	Message          string
}

// reviewSelectionNote is the automatic note of a stock imported from a
// selection run: the methods that triggered it, when the run names them.
func reviewSelectionNote(methodNames []string) string {
	seen := map[string]bool{}
	names := make([]string, 0, len(methodNames))
	for _, raw := range methodNames {
		name := strings.TrimSpace(raw)
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	if len(names) == 0 {
		return "选股导入"
	}
	return "选股导入：" + strings.Join(names, "、")
}

// AddHitsToReview adds the codes returned by a signal screen to the newest
// trading day's 每日复盘 record. The note is the source the screen gives them
// (for example 按代码筛选：金叉（日线）); an empty note falls back to 信号筛选.
// A code already in the review is skipped without changing its note or added
// price; a code without a usable price is counted as missing. Nothing is
// fabricated.
func (f *Facade) AddHitsToReview(ctx context.Context, codes []string, note string) (ScreenAddResult, error) {
	resolved := f.reviewDefaultDate(ctx)
	result := ScreenAddResult{Date: resolved}
	note = strings.TrimSpace(note)
	if note == "" {
		note = "信号筛选"
	}
	seen := make(map[string]bool, len(codes))
	unique := make([]string, 0, len(codes))
	for _, raw := range codes {
		code, err := normalizeStockCode(raw)
		if err != nil || seen[code] {
			continue
		}
		seen[code] = true
		unique = append(unique, code)
	}
	if len(unique) == 0 {
		result.Message = "没有可添加的命中代码"
		return result, nil
	}
	err := f.withWriteLock(ctx, func() error {
		for _, code := range unique {
			price, _ := f.reviewCloseOnOrBefore(ctx, code, resolved)
			if price <= 0 && f.stockinfo != nil {
				if info, err := f.stockinfo.GetByCode(code); err == nil && info != nil && info.Price > 0 {
					price = info.Price
				}
			}
			if price <= 0 {
				result.ReviewMissing++
				continue
			}
			_, added, addErr := f.reviews.AddStock(ctx, resolved, dailyreview.Stock{
				Date: resolved, Code: code, Name: f.nameOf(code),
				AddedPrice: price, Source: dailyreview.SourceSelection, Note: note,
			})
			if addErr != nil {
				return addErr
			}
			if added {
				result.ReviewAdded++
			} else {
				result.ReviewSkipped++
			}
		}
		return nil
	})
	if err != nil {
		return ScreenAddResult{}, fmt.Errorf("添加到复盘失败: %w", err)
	}
	parts := []string{
		fmt.Sprintf("已加入 %s 复盘 %d 只", resolved, result.ReviewAdded),
	}
	if result.ReviewSkipped > 0 {
		parts = append(parts, fmt.Sprintf("复盘已有 %d 只", result.ReviewSkipped))
	}
	if result.ReviewMissing > 0 {
		parts = append(parts, fmt.Sprintf("%d 只缺少加入价，未加入复盘", result.ReviewMissing))
	}
	result.Message = strings.Join(parts, "，")
	return result, nil
}

// AddHitsToWatchlist adds the codes returned by a signal screen to 自选股.
// The note is the source the screen gives them (for example 按代码筛选：金叉（日线）);
// an empty note falls back to 信号筛选. A code already in the watchlist is
// skipped without changing its group or note. Nothing is fabricated.
func (f *Facade) AddHitsToWatchlist(ctx context.Context, codes []string, note string) (ScreenAddResult, error) {
	resolved := f.reviewDefaultDate(ctx)
	result := ScreenAddResult{Date: resolved}
	note = strings.TrimSpace(note)
	if note == "" {
		note = "信号筛选"
	}
	seen := make(map[string]bool, len(codes))
	unique := make([]string, 0, len(codes))
	for _, raw := range codes {
		code, err := normalizeStockCode(raw)
		if err != nil || seen[code] {
			continue
		}
		seen[code] = true
		unique = append(unique, code)
	}
	if len(unique) == 0 {
		result.Message = "没有可添加的命中代码"
		return result, nil
	}
	err := f.withWriteLock(ctx, func() error {
		for _, code := range unique {
			exists, err := f.watchlist.Exists(code)
			if err != nil {
				return err
			}
			if exists {
				result.WatchlistSkipped++
				continue
			}
			if err := f.watchlist.Upsert(watchlist.WatchlistStock{
				Code: code, Name: f.nameOf(code), Group: "default", Note: note,
			}); err != nil {
				return err
			}
			result.WatchlistAdded++
		}
		return nil
	})
	if err != nil {
		return ScreenAddResult{}, fmt.Errorf("添加到自选失败: %w", err)
	}
	parts := []string{
		fmt.Sprintf("已加入自选 %d 只", result.WatchlistAdded),
	}
	if result.WatchlistSkipped > 0 {
		parts = append(parts, fmt.Sprintf("自选已有 %d 只", result.WatchlistSkipped))
	}
	result.Message = strings.Join(parts, "，")
	return result, nil
}

// SetReviewHorizons changes the forward days the records are computed with.
func (f *Facade) SetReviewHorizons(ctx context.Context, spec string) error {
	horizons, err := dailyreview.ParseHorizons(spec)
	if err != nil {
		return err
	}
	if err := f.withWriteLock(ctx, func() error {
		return f.reviews.SetHorizons(ctx, horizons)
	}); err != nil {
		return fmt.Errorf("保存统计天数失败: %w", err)
	}
	return nil
}
