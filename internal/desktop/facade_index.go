package desktop

// 首页的指数行情：按固定清单读取主要指数的日线，算出最新点位与涨跌幅。
// 数据来自通达信指数日线（含上涨/下跌家数），结果缓存在本地 cache 表里，
// 断网时回退到上次缓存，页面只负责展示。

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sjzsdu/tongstock/pkg/tdx/protocol"
)

// MarketIndexDef is one index the home page follows.
type MarketIndexDef struct {
	Code string
	Name string
}

// marketIndexDefs are the main indices of the A-share market, in the order
// the home page shows them.
var marketIndexDefs = []MarketIndexDef{
	{Code: "000001", Name: "上证指数"},
	{Code: "399001", Name: "深证成指"},
	{Code: "399006", Name: "创业板指"},
	{Code: "000688", Name: "科创50"},
	{Code: "000300", Name: "沪深300"},
	{Code: "000905", Name: "中证500"},
	{Code: "000016", Name: "上证50"},
	{Code: "000852", Name: "中证1000"},
}

// MarketIndexQuote is the latest quote of one index.
type MarketIndexQuote struct {
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	Date      string  `json:"date"`
	Open      float64 `json:"open"`
	High      float64 `json:"high"`
	Low       float64 `json:"low"`
	Close     float64 `json:"close"`
	PrevClose float64 `json:"prev_close"`
	Change    float64 `json:"change"`
	ChangePct float64 `json:"change_pct"`
	Volume    float64 `json:"volume"`
	Amount    float64 `json:"amount"`
	UpCount   int     `json:"up_count"`
	DownCount int     `json:"down_count"`
}

// IndexBoard is what the home page reads: the quotes of the main indices.
type IndexBoard struct {
	Indices   []MarketIndexQuote `json:"indices"`
	DataDate  string             `json:"data_date"`
	UpdatedAt string             `json:"updated_at"`
	Stale     bool               `json:"stale"`
	Note      string             `json:"note"`
}

// IndexBarPoint is one daily bar of an index, with its rise/fall counts.
type IndexBarPoint struct {
	Date      string  `json:"date"`
	Open      float64 `json:"open"`
	High      float64 `json:"high"`
	Low       float64 `json:"low"`
	Close     float64 `json:"close"`
	ChangePct float64 `json:"change_pct"`
	Volume    float64 `json:"volume"`
	Amount    float64 `json:"amount"`
	UpCount   int     `json:"up_count"`
	DownCount int     `json:"down_count"`
}

// IndexDetail is the read model of one index's detail page: its latest
// quote, its daily bars and the same bars as a chart series.
type IndexDetail struct {
	Quote   MarketIndexQuote `json:"quote"`
	History []IndexBarPoint  `json:"history"`
	Series  KlineSeries      `json:"-"`
	Stale   bool             `json:"stale"`
	Note    string           `json:"note"`
}

// IndexService is what the home page and the index detail page read.
type IndexService interface {
	MarketIndices(ctx context.Context) (IndexBoard, error)
	IndexDetail(ctx context.Context, code string) (IndexDetail, error)
}

const (
	// indexCacheBucket is the cache bucket of the index bars, one row per
	// index code.
	indexCacheBucket = "market_index"
	// indexCacheTTL is how long cached bars stay fresh before the next read
	// asks the upstream again.
	indexCacheTTL = 5 * time.Minute
	// indexBarsLimit is how many daily bars are kept: enough for the detail
	// page's chart and the latest quote alike.
	indexBarsLimit = 260
	// indexFetchWorkers bounds how many indices are fetched at once.
	indexFetchWorkers = 4
)

// indexCacheEntry is one row of the index cache: when it was fetched and
// the bars it holds.
type indexCacheEntry struct {
	FetchedAt int64                `json:"fetched_at"`
	Bars      []*protocol.IndexBar `json:"bars"`
}

// normalizeIndexCode strips a market prefix (sh/sz) and checks that the
// code is six digits.
func normalizeIndexCode(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	if len(code) == 8 && (strings.HasPrefix(code, "sh") || strings.HasPrefix(code, "sz") || strings.HasPrefix(code, "bj")) {
		code = code[2:]
	}
	if len(code) != 6 {
		return ""
	}
	for _, ch := range code {
		if ch < '0' || ch > '9' {
			return ""
		}
	}
	return code
}

// indexDefOf names one index code; an unknown code keeps the code as name.
func indexDefOf(code string) MarketIndexDef {
	for _, def := range marketIndexDefs {
		if def.Code == code {
			return def
		}
	}
	return MarketIndexDef{Code: code, Name: code}
}

// readIndexCache reads the cached bars of one index, false when there are
// none or the row cannot be read.
func (f *Facade) readIndexCache(code string) (indexCacheEntry, bool) {
	if f == nil || f.engine == nil || f.engine.Storage == nil {
		return indexCacheEntry{}, false
	}
	var raw []byte
	err := f.engine.Storage.DB().QueryRow(
		`SELECT value FROM cache WHERE bucket = ? AND key = ?`,
		indexCacheBucket, code,
	).Scan(&raw)
	if err != nil || len(raw) == 0 {
		return indexCacheEntry{}, false
	}
	var entry indexCacheEntry
	if err := json.Unmarshal(raw, &entry); err != nil {
		return indexCacheEntry{}, false
	}
	return entry, true
}

// writeIndexCache stores the bars of one index in the cache table. It is
// best effort: a failed write leaves the in-memory read path as it was.
func (f *Facade) writeIndexCache(code string, entry indexCacheEntry) {
	if f == nil || f.engine == nil || f.engine.Storage == nil {
		return
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return
	}
	now := time.Now().Unix()
	_, _ = f.engine.Storage.DB().Exec(
		`INSERT INTO cache (bucket, key, value, created_at, expires_at) VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(bucket, key) DO UPDATE SET value = excluded.value, created_at = excluded.created_at, expires_at = excluded.expires_at`,
		indexCacheBucket, code, raw, now, now+int64(indexCacheTTL.Seconds()),
	)
}

// sortIndexBars returns the valid bars in ascending date order, without
// touching the cached slice.
func sortIndexBars(bars []*protocol.IndexBar) []*protocol.IndexBar {
	out := make([]*protocol.IndexBar, 0, len(bars))
	for _, b := range bars {
		if b == nil || b.Time.IsZero() || b.Close <= 0 {
			continue
		}
		out = append(out, b)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time.Before(out[j].Time) })
	return out
}

// indexBars returns the daily bars of one index, newest request count bars.
// A fresh cache answers without the network; when the upstream fails or the
// app runs offline, the last cached bars are served and marked stale.
func (f *Facade) indexBars(ctx context.Context, code string, count int) ([]*protocol.IndexBar, time.Time, bool, error) {
	cached, hasCache := f.readIndexCache(code)
	cacheTime := time.Time{}
	if hasCache {
		cacheTime = time.Unix(cached.FetchedAt, 0)
	}
	fresh := hasCache && !cacheTime.IsZero() && time.Since(cacheTime) < indexCacheTTL
	if hasCache && (fresh || f.offline) {
		return sortIndexBars(cached.Bars), cacheTime, !fresh, nil
	}
	up, err := f.upstream()
	if err != nil {
		if hasCache {
			return sortIndexBars(cached.Bars), cacheTime, true, nil
		}
		return nil, time.Time{}, false, err
	}
	fetched, err := up.GetIndexBarsContext(ctx, code, 9, 0, uint16(count))
	if err != nil {
		if hasCache {
			return sortIndexBars(cached.Bars), cacheTime, true, nil
		}
		return nil, time.Time{}, false, err
	}
	sorted := sortIndexBars(fetched)
	now := time.Now()
	if len(sorted) > 0 {
		f.writeIndexCache(code, indexCacheEntry{FetchedAt: now.Unix(), Bars: sorted})
	}
	return sorted, now, false, nil
}

// indexQuoteOf makes the latest quote of one index from its daily bars.
func indexQuoteOf(def MarketIndexDef, bars []*protocol.IndexBar) MarketIndexQuote {
	q := MarketIndexQuote{Code: def.Code, Name: def.Name}
	if len(bars) == 0 {
		return q
	}
	last := bars[len(bars)-1]
	q.Date = last.Time.Format(dateLayout)
	q.Open, q.High, q.Low, q.Close = last.Open, last.High, last.Low, last.Close
	// 指数日线的成交量单位是百手、成交额单位是百元，这里统一换算成
	// 页面展示用的手与元。
	q.Volume, q.Amount = last.Volume*100, last.Amount*100
	q.UpCount, q.DownCount = int(last.UpCount), int(last.DownCount)
	if len(bars) >= 2 {
		q.PrevClose = bars[len(bars)-2].Close
	}
	if q.PrevClose <= 0 {
		q.PrevClose = last.Open
	}
	if q.PrevClose > 0 {
		q.Change = q.Close - q.PrevClose
		q.ChangePct = q.Change / q.PrevClose * 100
	}
	return q
}

// indexUpdatedLabel writes when the bars were fetched the way the home page
// shows it: the clock when it was today, the date and the clock otherwise.
func indexUpdatedLabel(at time.Time) string {
	if at.IsZero() {
		return ""
	}
	if at.Format(dateLayout) == time.Now().Format(dateLayout) {
		return at.Format("15:04")
	}
	return at.Format("01-02 15:04")
}

// MarketIndices reads the latest quotes of the main indices, in the order
// of marketIndexDefs. One index that cannot be read is left out; when none
// can be read the board carries a note instead of an error, so the home page
// still shows its other sections.
func (f *Facade) MarketIndices(ctx context.Context) (IndexBoard, error) {
	type result struct {
		def     MarketIndexDef
		bars    []*protocol.IndexBar
		fetched time.Time
		stale   bool
		err     error
	}
	results := make([]result, len(marketIndexDefs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, indexFetchWorkers)
	for i, def := range marketIndexDefs {
		wg.Add(1)
		go func(i int, def MarketIndexDef) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			bars, fetched, stale, err := f.indexBars(ctx, def.Code, indexBarsLimit)
			results[i] = result{def: def, bars: bars, fetched: fetched, stale: stale, err: err}
		}(i, def)
	}
	wg.Wait()

	board := IndexBoard{}
	var newestFetch time.Time
	var firstErr error
	for _, r := range results {
		if r.err != nil {
			if firstErr == nil {
				firstErr = r.err
			}
			continue
		}
		q := indexQuoteOf(r.def, r.bars)
		if q.Date == "" {
			continue
		}
		board.Indices = append(board.Indices, q)
		if q.Date > board.DataDate {
			board.DataDate = q.Date
		}
		if r.stale {
			board.Stale = true
		}
		if r.fetched.After(newestFetch) {
			newestFetch = r.fetched
		}
	}
	board.UpdatedAt = indexUpdatedLabel(newestFetch)
	switch {
	case len(board.Indices) == 0 && firstErr != nil:
		board.Note = "暂时无法获取指数行情（" + firstErr.Error() + "）；联网后点右上角「刷新数据」重试。"
	case len(board.Indices) == 0:
		board.Note = "暂时没有指数行情数据。"
	case board.Stale:
		board.Note = "显示的是上次缓存的指数行情；联网后刷新可更新。"
	}
	return board, nil
}

// IndexDetail reads one index: its latest quote, its daily history and the
// chart series of the same bars.
func (f *Facade) IndexDetail(ctx context.Context, code string) (IndexDetail, error) {
	code = normalizeIndexCode(code)
	if code == "" {
		return IndexDetail{}, fmt.Errorf("指数代码应为 6 位数字")
	}
	def := indexDefOf(code)
	bars, fetched, stale, err := f.indexBars(ctx, code, indexBarsLimit)
	if err != nil {
		return IndexDetail{}, fmt.Errorf("读取指数 %s 行情失败：%w", def.Name, err)
	}
	if len(bars) == 0 {
		return IndexDetail{}, fmt.Errorf("没有找到指数 %s 的行情数据", def.Name)
	}
	detail := IndexDetail{Quote: indexQuoteOf(def, bars), Stale: stale}
	series := KlineSeries{Code: code, Period: "day", Freshness: "fresh", DataDate: detail.Quote.Date}
	prev := 0.0
	for _, b := range bars {
		date := b.Time.Format(dateLayout)
		pct := 0.0
		if prev > 0 {
			pct = (b.Close - prev) / prev * 100
		}
		detail.History = append(detail.History, IndexBarPoint{
			Date: date, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close,
			ChangePct: pct, Volume: b.Volume * 100, Amount: b.Amount * 100,
			UpCount: int(b.UpCount), DownCount: int(b.DownCount),
		})
		series.Points = append(series.Points, KlinePoint{
			Time: date, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: b.Volume * 100,
		})
		prev = b.Close
	}
	computeChartIndicators(&series, code)
	detail.Series = series
	if stale {
		detail.Note = "显示的是上次缓存的指数行情（更新于 " + fetched.Format("2006-01-02 15:04") + "）；联网后刷新可更新。"
	}
	return detail, nil
}
