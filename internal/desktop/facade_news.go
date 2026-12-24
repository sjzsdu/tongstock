package desktop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/pkg/newsfeed"
	"github.com/sjzsdu/tongstock/pkg/newsfeed/sources"
)

// newsService is the news application service, shared with the background
// news sync when it is running.
func (f *Facade) newsService() (*newsfeed.Service, error) {
	if f.background != nil && f.background.News != nil {
		return f.background.News, nil
	}
	f.newsOnce.Do(func() {
		store, err := newsfeed.NewStoreWithStorage(f.engine.Storage)
		if err != nil {
			f.newsErr = fmt.Errorf("初始化资讯存储失败: %w", err)
			return
		}
		svc, err := newsfeed.NewService(store, sources.NewAllSources(), newsfeed.NewDBDirectory(f.engine.Storage.DB()))
		if err != nil {
			f.newsErr = fmt.Errorf("初始化资讯服务失败: %w", err)
			return
		}
		f.newsSvc = svc
	})
	if f.newsErr != nil {
		return nil, f.newsErr
	}
	return f.newsSvc, nil
}

// newsMode maps the desktop's always-online read mode to the news
// consistency contract.
func (f *Facade) newsMode() newsfeed.ConsistencyMode {
	if f.offline {
		return newsfeed.NewsCacheOnly
	}
	return newsfeed.NewsRequireFresh
}

// NewsRow is one item of the news list of a stock.
type NewsRow struct {
	Time    string `json:"time"`
	Source  string `json:"source"`
	Type    string `json:"type"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	URL     string `json:"url"`
	Match   string `json:"match"`
}

// NewsView is the result of `tongstock news query <code>`.
type NewsView struct {
	Code      string    `json:"code"`
	Status    string    `json:"status"`
	Message   string    `json:"message"`
	WeakCount int       `json:"weak_count"`
	Rows      []NewsRow `json:"rows"`
}

// StockNews reads the latest news of one stock.
func (f *Facade) StockNews(ctx context.Context, code string) (NewsView, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return NewsView{}, fmt.Errorf("请输入股票代码")
	}
	svc, err := f.newsService()
	if err != nil {
		return NewsView{}, err
	}
	result, err := svc.StockNews(ctx, newsfeed.StockNewsRequest{
		Code: code, Mode: f.newsMode(), Limit: 30, IncludeMentions: false,
	})
	if err != nil {
		if f.offline {
			return NewsView{}, fmt.Errorf("离线模式资讯只可使用本地缓存：%w", err)
		}
		return NewsView{}, fmt.Errorf("读取个股资讯失败: %w", err)
	}
	out := NewsView{Code: code, Status: result.Status, Message: result.Message, WeakCount: result.WeakCount}
	for _, item := range result.Items {
		match := ""
		if len(item.StockRefs) > 0 {
			switch item.StockRefs[0].MatchType {
			case newsfeed.MatchNative:
				match = "原生"
			case newsfeed.MatchCodeHit:
				match = "代码命中"
			case newsfeed.MatchNameHit:
				match = "名称命中"
			}
		}
		out.Rows = append(out.Rows, NewsRow{
			Time: item.PublishTime.Format(dateTimeLayout), Source: string(item.Source),
			Type: string(item.NewsType), Title: item.Title, Summary: item.Summary,
			URL: item.URL, Match: match,
		})
	}
	if len(out.Rows) == 0 && out.Message == "" {
		out.Message = "没有可用的资讯。"
	}
	return out, nil
}

// TopicHeadline is one representative news item that put a stock on the
// hot list: why the stock is hot, with the original article to read.
type TopicHeadline struct {
	Time    string `json:"time"`
	Source  string `json:"source"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	URL     string `json:"url"`
	Match   string `json:"match"`
}

// TopicRow is one stock of the hot list of a day. Headlines carry the
// evidence behind the rank, so the desktop can show why the stock is hot.
type TopicRow struct {
	Rank      int             `json:"rank"`
	Code      string          `json:"code"`
	Name      string          `json:"name"`
	Mentions  int             `json:"mentions"`
	HotScore  int             `json:"hot_score"`
	Sources   string          `json:"sources"`
	Headlines []TopicHeadline `json:"headlines"`
}

// TopicView is the result of `tongstock topic [date]`.
type TopicView struct {
	Date        string     `json:"date"`
	TradingDate string     `json:"trading_date"`
	Fallback    bool       `json:"fallback"`
	Status      string     `json:"status"`
	Message     string     `json:"message"`
	SyncedCount int        `json:"synced_count"`
	Rows        []TopicRow `json:"rows"`
}

// HotTopics aggregates the news of a day into the hot stocks of the day.
func (f *Facade) HotTopics(ctx context.Context, date string) (TopicView, error) {
	svc, err := f.newsService()
	if err != nil {
		return TopicView{}, err
	}
	date = strings.TrimSpace(date)
	if date != "" {
		if _, err := time.Parse(dateLayout, date); err != nil {
			return TopicView{}, fmt.Errorf("日期格式应为 YYYY-MM-DD: %q", date)
		}
	}
	result, err := svc.HotStockTopics(ctx, newsfeed.HotTopicsRequest{
		Date: date, Top: 20, Mode: f.newsMode(),
	})
	if err != nil {
		return TopicView{}, fmt.Errorf("读取热门股票失败: %w", err)
	}
	out := TopicView{
		Date: result.Date, TradingDate: result.TradingDate, Fallback: result.Fallback,
		Status: result.Status, Message: result.Message, SyncedCount: result.SyncedCount,
	}
	for i, item := range result.Items {
		row := TopicRow{
			Rank: i + 1, Code: item.Code, Name: item.Name,
			Mentions: item.Mentions, HotScore: item.HotScore,
			Sources: strings.Join(item.Sources, "、"),
		}
		for _, h := range item.Headlines {
			row.Headlines = append(row.Headlines, TopicHeadline{
				Time:    h.PublishTime.Format(dateTimeLayout),
				Source:  string(h.Source),
				Title:   h.Title,
				Summary: h.Summary,
				URL:     h.URL,
				Match:   h.MatchReason,
			})
		}
		out.Rows = append(out.Rows, row)
	}
	if len(out.Rows) == 0 && out.Message == "" {
		out.Message = "该日期没有可用的资讯。"
	}
	return out, nil
}

// FeedRow is one item of the global media stream: what every outlet said
// recently, regardless of whether it mentioned a stock.
type FeedRow struct {
	Time    string   `json:"time"`
	Source  string   `json:"source"`
	Type    string   `json:"type"`
	Title   string   `json:"title"`
	Summary string   `json:"summary"`
	Hot     int      `json:"hot"`
	Stocks  []string `json:"stocks"` // related stock codes, clickable into a stock
	// StockNames maps a related code to its short name; empty when the local
	// securities master has no name for it.
	StockNames map[string]string `json:"stock_names,omitempty"`
	URL        string            `json:"url"`
}

// NewsFeedQuery selects one page of the media stream. Page is 1-based and
// "load more" asks for the next one; the facade returns the accumulated rows.
type NewsFeedQuery struct {
	SortBy string `json:"sort_by"` // hot | time
	Source string `json:"source"`  // empty means all outlets
	Page   int    `json:"page"`
}

// NewsFeedView is the accumulated media stream plus paging state.
type NewsFeedView struct {
	Rows    []FeedRow `json:"rows"`
	Total   int       `json:"total"`
	HasMore bool      `json:"has_more"`
}

// NewsPageView is everything the 新闻热点 page needs in one load. Keeping the
// stream and the hot list in one read model means entering the page prepares
// the data once: the hot-list query syncs when stale, then the stream reads
// the freshly written store.
type NewsPageView struct {
	Feed      NewsFeedView `json:"feed"`
	Topics    TopicView    `json:"topics"`
	Sources   []string     `json:"sources"`
	UpdatedAt string       `json:"updated_at"`
	Status    string       `json:"status"`
	Message   string       `json:"message"`
}

// feedPageSize is how many news items each "load more" step adds.
const feedPageSize = 30

// NewsPage reads the media stream and the hot stock list together. Entering
// the page calls this once: the hot-list query refreshes stale data, so the
// stream that follows reads a ready store with no manual fetch needed.
func (f *Facade) NewsPage(ctx context.Context, q NewsFeedQuery) (NewsPageView, error) {
	// The news service must be there before the page reads anything:
	// without it the stream below has no store to read from.
	if _, err := f.newsService(); err != nil {
		return NewsPageView{}, err
	}
	// The hot-list query carries the freshness sync; do it first so the
	// stream below reads whatever that sync just wrote.
	topics, err := f.HotTopics(ctx, "")
	if err != nil {
		return NewsPageView{}, err
	}
	store, err := newsfeed.NewStoreWithStorage(f.engine.Storage)
	if err != nil {
		return NewsPageView{}, fmt.Errorf("初始化资讯流失败: %w", err)
	}
	page := q.Page
	if page < 1 {
		page = 1
	}
	sortBy := q.SortBy
	if sortBy != "hot" {
		sortBy = "time"
	}
	// Return rows 1..page*size so a "load more" request replaces the list
	// with its accumulated prefix instead of only the next slice.
	filter := newsfeed.FeedFilter{SortBy: sortBy, PageSize: feedPageSize * page, PageNum: 1}
	if src := strings.TrimSpace(q.Source); src != "" {
		filter.Sources = []newsfeed.SourceType{newsfeed.SourceType(src)}
	}
	result, err := store.FilterNews(ctx, filter)
	if err != nil {
		return NewsPageView{}, fmt.Errorf("读取资讯流失败: %w", err)
	}
	out := NewsPageView{Topics: topics, Status: topics.Status, Message: topics.Message}
	names := f.stockNames()
	for _, item := range result.Items {
		row := FeedRow{
			Time: item.PublishTime.Format(dateTimeLayout), Source: string(item.Source),
			Type: string(item.NewsType), Title: item.Title, Summary: item.Summary,
			Hot: item.HotScore, Stocks: append([]string(nil), item.RelatedStocks...), URL: item.URL,
		}
		for _, code := range row.Stocks {
			if name := names[code]; name != "" {
				if row.StockNames == nil {
					row.StockNames = map[string]string{}
				}
				row.StockNames[code] = name
			}
		}
		out.Feed.Rows = append(out.Feed.Rows, row)
	}
	out.Feed.Total = result.Total
	out.Feed.HasMore = len(out.Feed.Rows) < result.Total
	if len(result.Items) > 0 {
		out.UpdatedAt = result.Items[0].PublishTime.Format(dateTimeLayout)
	}
	seen := make(map[string]bool)
	for _, src := range sources.NewAllSources() {
		if src == nil {
			continue
		}
		name := string(src.Name())
		if name != "" && !seen[name] {
			seen[name] = true
			out.Sources = append(out.Sources, name)
		}
	}
	if len(out.Feed.Rows) == 0 && out.Message == "" {
		out.Message = "还没有资讯，展开「数据管理」抓取一次。"
	}
	return out, nil
}

// FetchNews syncs the global news feed now, the CLI's `news fetch`.
func (f *Facade) FetchNews(ctx context.Context) (ActionResult, error) {
	svc, err := f.newsService()
	if err != nil {
		return ActionResult{}, err
	}
	var n int
	var degraded []newsfeed.SourceDegradation
	if err := f.withWriteLock(ctx, func() error {
		n, degraded = svc.GlobalSync(ctx)
		return nil
	}); err != nil {
		return ActionResult{}, fmt.Errorf("抓取资讯失败: %w", err)
	}
	detail := ""
	if len(degraded) > 0 {
		parts := make([]string, 0, len(degraded))
		for _, d := range degraded {
			parts = append(parts, string(d.Source)+"："+d.Error)
		}
		detail = "降级数据源：" + strings.Join(parts, "；")
	}
	return ActionResult{
		Title:   "资讯抓取完成",
		Summary: fmt.Sprintf("本次抓取入库 %d 条", n),
		Detail:  detail,
	}, nil
}

// ReindexNews rebuilds the news → stock associations with the current
// entity rules, the CLI's `news reindex`.
func (f *Facade) ReindexNews(ctx context.Context) (ActionResult, error) {
	svc, err := f.newsService()
	if err != nil {
		return ActionResult{}, err
	}
	var changed, pruned int
	if err := f.withWriteLock(ctx, func() error {
		var inner error
		changed, pruned, inner = svc.RebuildRefs(ctx)
		return inner
	}); err != nil {
		return ActionResult{}, fmt.Errorf("重建关联失败: %w", err)
	}
	return ActionResult{
		Title:   "关联重建完成",
		Summary: fmt.Sprintf("修改 %d 条新闻，清理 %d 条孤儿关联", changed, pruned),
	}, nil
}
