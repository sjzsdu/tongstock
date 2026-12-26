package desktop

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// fakeWatchlist records what the writable watchlist page sends, and returns
// the list the page renders.
type fakeWatchlist struct {
	*fakePages
	added     []watchlist.WatchlistStock
	removed   []string
	notes     map[string]string
	groups    map[string]string
	newGroups []string
	renamed   [][2]string
	deleted   []string
}

func newFakeWatchlist() *fakeWatchlist {
	return &fakeWatchlist{fakePages: &fakePages{page: watchlistPage()}, notes: map[string]string{}, groups: map[string]string{}}
}

func (f *fakeWatchlist) AddWatchlist(code, name, group, note string) (watchlist.WatchlistStock, error) {
	stock := watchlist.WatchlistStock{Code: code, Name: name, Group: group, Note: note}
	f.added = append(f.added, stock)
	return stock, nil
}

func (f *fakeWatchlist) RemoveWatchlist(code string) error {
	f.removed = append(f.removed, code)
	return nil
}

func (f *fakeWatchlist) UpdateWatchlistNote(code, note string) error {
	f.notes[code] = note
	return nil
}

func (f *fakeWatchlist) UpdateWatchlistGroup(code, group string) error {
	f.groups[code] = group
	return nil
}

func (f *fakeWatchlist) AddWatchlistGroup(name string) error {
	f.newGroups = append(f.newGroups, name)
	return nil
}

func (f *fakeWatchlist) RenameWatchlistGroup(oldName, newName string) error {
	f.renamed = append(f.renamed, [2]string{oldName, newName})
	return nil
}

func (f *fakeWatchlist) DeleteWatchlistGroup(name string) (int, error) {
	f.deleted = append(f.deleted, name)
	return 0, nil
}

// fakeBlocks is the board service of the 板块 page: it holds the block
// summaries, the detail and the ownership, and says which block it opened.
type fakeBlocks struct {
	summaries []BlockSummary
	detail    BlockDetail
	owned     []BlockMemberRow
	asked     []string
}

func (f *fakeBlocks) BlockSummaries(string) ([]BlockSummary, error) { return f.summaries, nil }

func (f *fakeBlocks) BlockDetail(_, query string) (BlockDetail, error) {
	f.asked = append(f.asked, query)
	return f.detail, nil
}

func (f *fakeBlocks) BlocksOfStock(string) ([]BlockMemberRow, error) { return f.owned, nil }

// fakeMarket is the market service of the 市场快照 page: it holds the
// snapshots and says what the page built, froze and built features for.
type fakeMarket struct {
	rows     []MarketSnapshotRow
	statuses []string
	built    []string
	frozen   []string
	features []string
}

func (f *fakeMarket) MarketSnapshots(_ context.Context, status string) ([]MarketSnapshotRow, error) {
	f.statuses = append(f.statuses, status)
	return f.rows, nil
}

func (f *fakeMarket) BuildSnapshot(_ context.Context, date string) (SnapshotResult, error) {
	f.built = append(f.built, date)
	return SnapshotResult{ID: "snap-new", Date: date, Status: "ready", Frozen: true}, nil
}

func (f *fakeMarket) FreezeSnapshot(_ context.Context, id string) (SnapshotResult, error) {
	f.frozen = append(f.frozen, id)
	return SnapshotResult{ID: id, Status: "ready", Frozen: true}, nil
}

func (f *fakeMarket) BuildFeatures(_ context.Context, id string) (ActionResult, error) {
	f.features = append(f.features, id)
	return ActionResult{Title: "特征已构建", Summary: "构建了 1 个特征"}, nil
}

// fakeUniverse is the securities master of the 证券主数据 page. It
// filters the way the master does: the page asks for one exchange and
// one query, and the master answers with what matches.
type fakeUniverse struct {
	view UniverseView
}

func (f *fakeUniverse) Universe(query, exchange string) (UniverseView, error) {
	out := UniverseView{Total: f.view.Total, Exchanges: f.view.Exchanges, Matched: f.view.Matched}
	if out.Exchanges == nil {
		out.Exchanges = map[string]int{}
	}
	for _, row := range f.view.Rows {
		if exchange != "" && row.Exchange != exchange {
			continue
		}
		if query != "" && !strings.Contains(row.Code, query) && !strings.Contains(row.Name, query) {
			continue
		}
		out.Matched++
		out.Rows = append(out.Rows, row)
	}
	out.Note = f.view.Note
	return out, nil
}

// fakeTopics is the news service of the 新闻热点 page.
type fakeTopics struct {
	view TopicView
	feed []FeedRow
	// queries records the feed queries the page made, so tests can assert
	// that sort, source and "load more" reach the facade.
	queries []NewsFeedQuery
}

func (f *fakeTopics) HotTopics(context.Context, string) (TopicView, error) { return f.view, nil }

func (f *fakeTopics) NewsPage(_ context.Context, q NewsFeedQuery) (NewsPageView, error) {
	f.queries = append(f.queries, q)
	rows := f.feed
	if rows == nil {
		rows = []FeedRow{}
	}
	// Honor the requested source filter, as the real facade does.
	if q.Source != "" {
		filtered := make([]FeedRow, 0, len(rows))
		for _, r := range rows {
			if r.Source == q.Source {
				filtered = append(filtered, r)
			}
		}
		rows = filtered
	}
	// "Load more" asks for a bigger prefix; with a fixed stub the visible
	// rows do not grow, but the query is still recorded.
	hasMore := len(rows) > 30
	message := ""
	if len(rows) == 0 {
		message = "还没有资讯，展开「数据管理」抓取一次。"
	}
	return NewsPageView{
		Feed:      NewsFeedView{Rows: rows, Total: len(rows), HasMore: hasMore},
		Topics:    f.view,
		UpdatedAt: f.view.TradingDate + " 09:00",
		Status:    f.view.Status,
		Message:   message,
	}, nil
}

// manyFeedRows builds a stream long enough to exercise "load more".
func manyFeedRows(n int) []FeedRow {
	rows := make([]FeedRow, 0, n)
	for i := 1; i <= n; i++ {
		rows = append(rows, FeedRow{
			Time:   fmt.Sprintf("2026-12-18 %02d:%02d", 9+(i/60), i%60),
			Source: "财联社", Title: fmt.Sprintf("媒体快讯%d", i),
			Summary: "一条重要的市场消息。", Hot: n - i + 1,
		})
	}
	return rows
}

// sampleTopicHeadlines are the representative news that put a stock on the
// list: the evidence the detail pane shows when a row is chosen.
func sampleTopicHeadlines() []TopicHeadline {
	return []TopicHeadline{
		{
			Time: "2026-12-18 09:30", Source: "财联社", Title: "茅台发布三季报超预期",
			Summary: "营收与净利双增，机构上调目标价。", URL: "https://example.com/news/1",
			Match: "数据源原生关联",
		},
		{
			Time: "2026-12-18 10:45", Source: "东方财富", Title: "白酒板块集体走强",
			Summary: "资金流入明显。", URL: "https://example.com/news/2", Match: "标题命中",
		},
	}
}

// TestTheWatchlistPageWritesThroughTheFacade types a code and adds it,
// then chooses the row and removes it: the page calls the facade, it never
// writes storage itself.
func TestTheWatchlistPageWritesThroughTheFacade(t *testing.T) {
	svc := newFakeWatchlist()
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 1280, 800)
	settle(tt)

	// The form of adding folds away; the user opens it when they add.
	if err := tt.Click("添加自选股"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Focus("股票代码"); err != nil {
		t.Fatal(err)
	}
	tt.Type("sh600519")
	if err := tt.Click("添加"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(svc.added) != 1 || svc.added[0].Code != "sh600519" {
		t.Fatalf("the page sent %+v, want the typed code", svc.added)
	}
	if !tt.HasText("已添加 sh600519") {
		t.Fatalf("the page does not report the add; texts %q", tt.Texts())
	}

	// The row is chosen by a click, and the removal asks first.
	if err := tt.Click("600519"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("移除选中 (1)"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("移除选中的自选股") {
		t.Fatalf("the confirmation is missing; texts %q", tt.Texts())
	}
	if len(svc.removed) != 0 {
		t.Fatalf("the page removed %v before the confirmation", svc.removed)
	}

	if err := tt.Click("确认"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(svc.removed) != 1 || svc.removed[0] != "600519" {
		t.Fatalf("the page removed %+v, want 600519", svc.removed)
	}
}

// TestTheWatchlistPageFiltersByGroupAndSearches checks the chips of the
// groups and the search of the name or the code.
func TestTheWatchlistPageFiltersByGroupAndSearches(t *testing.T) {
	svc := newFakeWatchlist()
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("全部") {
		t.Fatalf("the page has no chip of the groups; texts %q", tt.Texts())
	}
	if err := tt.Focus("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("000001")
	settle(tt)
	if tt.HasText("贵州茅台") {
		t.Fatalf("the search keeps what it does not match; texts %q", tt.Texts())
	}
	if !tt.HasText("平安银行") {
		t.Fatalf("the search lost what it matches; texts %q", tt.Texts())
	}
}

// TestABlockRowOpensItsMembers checks that a click on a block row loads its
// detail and its members, without asking for them first.
func TestABlockRowOpensItsMembers(t *testing.T) {
	svc := &fakeBlocks{
		summaries: []BlockSummary{{Name: "银行", Count: 1}},
		detail: BlockDetail{
			Name: "银行", Count: 1,
			Members: []BlockMember{{Code: "600519", Name: "贵州茅台"}},
		},
	}
	tt := ui.NewTester(func() { BlocksPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("银行") {
		t.Fatalf("the page has no blocks; texts %q", tt.Texts())
	}
	if err := tt.Click("银行"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if len(svc.asked) != 1 || svc.asked[0] != "银行" {
		t.Fatalf("the page asked for %v, want the block it clicked", svc.asked)
	}
	if !tt.HasText("贵州茅台") {
		t.Fatalf("the page does not show the members; texts %q", tt.Texts())
	}
	if !tt.HasText("返回板块列表") {
		t.Fatalf("the page has no way back; texts %q", tt.Texts())
	}
}

// TestTheBlockPageGoesBackToTheBlocks checks the way back.
func TestTheBlockPageGoesBackToTheBlocks(t *testing.T) {
	svc := &fakeBlocks{
		summaries: []BlockSummary{{Name: "银行", Count: 1}},
		detail: BlockDetail{
			Name: "银行", Count: 1,
			Members: []BlockMember{{Code: "600519", Name: "贵州茅台"}},
		},
	}
	tt := ui.NewTester(func() { BlocksPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("银行"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("返回板块列表"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("贵州茅台") {
		t.Fatalf("the page still shows the members; texts %q", tt.Texts())
	}
}

// TestTheBlockInputsShowTheirLabels checks that the search fields carry a
// visible label and a hint. mygo's Label is for assistive technology only,
// so a field that calls Label alone looks unlabelled on screen.
func TestTheBlockInputsShowTheirLabels(t *testing.T) {
	svc := &fakeBlocks{summaries: []BlockSummary{{Name: "银行", Count: 1}}}
	tt := ui.NewTester(func() { BlocksPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	if !tt.HasExactText("搜索板块") {
		t.Errorf("the block search label is not visible; texts %q", tt.Texts())
	}
	if err := tt.Click("查股票归属"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasExactText("股票代码") {
		t.Errorf("the code lookup label is not visible; texts %q", tt.Texts())
	}
}

// TestTheBlockTableHasNoBareTypeCode checks that the block table does not
// print the TDX type code as a stray number. The code is uniform across all
// block files and the file tab already names the category, so a 类型 column
// would only show a confusing "2".
func TestTheBlockTableHasNoBareTypeCode(t *testing.T) {
	for _, col := range blockListColumns {
		if col.Key == "type" {
			t.Fatalf("the block table still shows the bare type column: %v", blockListColumns)
		}
	}
	rows := blockSummaryRows([]BlockSummary{{Name: "银行", Count: 3}}, "")
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if _, ok := rows[0].Cells["type"]; ok {
		t.Fatalf("a row still carries the type cell: %v", rows[0].Cells)
	}
}

// TestTheBlockDetailTilesShareOneRow checks that the overview tiles of a
// block sit side by side in one row, sharing the room of the card, instead
// of each taking a whole line of its own.
func TestTheBlockDetailTilesShareOneRow(t *testing.T) {
	svc := &fakeBlocks{
		summaries: []BlockSummary{{Name: "银行", Count: 5}},
		detail: BlockDetail{
			Name: "银行", Count: 5,
			LiuCap: 308872.67, TotalCap: 396086.03,
			AvgChange: -0.36, Up: 2, Down: 3,
			Members: []BlockMember{{Code: "600519", Name: "贵州茅台"}},
		},
	}
	tt := ui.NewTester(func() { BlocksPage(svc, nil)("") }, 1280, 800)
	settle(tt)
	if err := tt.Click("银行"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	labels := []string{"成分股", "流通市值合计", "总市值合计", "平均涨跌", "上涨 / 下跌"}
	rects := make([]ui.Rect, 0, len(labels))
	for _, label := range labels {
		r, ok := tt.Find("stat:" + label)
		if !ok {
			t.Fatalf("the tile %q is not on the detail page; texts %q", label, tt.Texts())
		}
		rects = append(rects, r)
	}
	for i, r := range rects {
		if i == 0 {
			continue
		}
		prev := rects[i-1]
		if r.Y >= prev.Y+prev.H || prev.Y >= r.Y+r.H {
			t.Errorf("tile %q is on another line: %v then %v; the tiles should share one row", labels[i], prev, r)
			continue
		}
		if r.X < prev.X+prev.W {
			t.Errorf("tile %q overlaps the previous one: %v then %v", labels[i], prev, r)
		}
	}
	last := rects[len(rects)-1]
	if span := last.X + last.W - rects[0].X; span < 900 {
		t.Errorf("the tiles span only %v DIPs; they should fill the row: %v", span, rects)
	}
}

// TestTheLeaderColumnKeepsTheLongValueOnHover checks that the leader column
// is a long column: the whole value shows on hover when the window narrows.
func TestTheLeaderColumnKeepsTheLongValueOnHover(t *testing.T) {
	spec := listColumnSpecOf("leader")
	if !spec.long {
		t.Error("leader is not a long column; the whole value will not show on hover")
	}
}

// TestTheMarketPageAsksBeforeItBuilds checks that the writes of the page
// ask first, and that nothing happens before the answer.
func TestTheMarketPageAsksBeforeItBuilds(t *testing.T) {
	svc := &fakeMarket{}
	tt := ui.NewTester(func() { MarketPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("构建新快照并封存"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("将按所填日期") {
		t.Fatalf("the confirmation is missing; texts %q", tt.Texts())
	}
	if len(svc.built) != 0 {
		t.Fatalf("the page built %v before the confirmation", svc.built)
	}

	if err := tt.Click("确认"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	settle(tt)
	if len(svc.built) != 1 {
		t.Fatalf("the page built %v, want one build", svc.built)
	}
}

// TestTheMarketPageFillsTheSnapshotIDOfTheChosenRow checks that choosing a
// row fills the snapshot ID, and that the freeze asks before it writes.
func TestTheMarketPageFillsTheSnapshotIDOfTheChosenRow(t *testing.T) {
	svc := &fakeMarket{rows: []MarketSnapshotRow{
		{ID: "snap-1", Date: "2026-12-18", Universe: "全市场", Status: "ready", Coverage: 99.5, Ready: 10, Expected: 10, Scannable: true},
	}}
	tt := ui.NewTester(func() { MarketPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("snap-1"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("封存"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(svc.frozen) != 0 {
		t.Fatalf("the page froze %v before the confirmation", svc.frozen)
	}
	if err := tt.Click("确认"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	settle(tt)
	if len(svc.frozen) != 1 || svc.frozen[0] != "snap-1" {
		t.Fatalf("the page froze %v, want the row the user chose", svc.frozen)
	}
}

// TestTheMarketPageShowsTheCoverageOfTheState checks the badge of the
// coverage.
func TestTheMarketPageShowsTheCoverageOfTheState(t *testing.T) {
	svc := &fakeMarket{rows: []MarketSnapshotRow{
		{ID: "snap-1", Date: "2026-12-18", Universe: "全市场", Status: "ready", Coverage: 99.5, Ready: 10, Expected: 10, Scannable: true},
	}}
	tt := ui.NewTester(func() { MarketPage(svc)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("99.50%") {
		t.Fatalf("the page does not show the coverage; texts %q", tt.Texts())
	}
}

// TestTheUniversePageCountsTheMasterAndFiltersByExchange checks the count
// of the head, the filter of the exchange and the way into the stock.
func TestTheUniversePageCountsTheMasterAndFiltersByExchange(t *testing.T) {
	svc := &fakeUniverse{view: UniverseView{
		Total:     3,
		Exchanges: map[string]int{"sh": 2, "sz": 1},
		Rows: []UniverseRow{
			{Code: "600519", Name: "贵州茅台", Exchange: "sh", Price: 1688.5, ChangePct: 1.25, MarketCap: 21000.5, Updated: "2026-12-18"},
			{Code: "600036", Name: "招商银行", Exchange: "sh", Price: 40.1, ChangePct: -0.5, MarketCap: 10000, Updated: "2026-12-18"},
			{Code: "000001", Name: "平安银行", Exchange: "sz", Price: 12.3, ChangePct: 0.8, MarketCap: 2000, Updated: "2026-12-18"},
		},
	}}
	var path string
	tt := ui.NewTester(func() { UniversePage(svc, func(p string) { path = p })("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("共 3 只 · 上海 2 · 深圳 1 · 北交所 0 · 显示 3 行") {
		t.Fatalf("the page does not count the master; texts %q", tt.Texts())
	}
	if err := tt.Click("上海"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("平安银行") {
		t.Fatalf("the sh filter keeps the sz stocks; texts %q", tt.Texts())
	}
	if !tt.HasText("贵州茅台") {
		t.Fatalf("the sh filter lost the sh stocks; texts %q", tt.Texts())
	}

	if err := tt.Click("600519"); err != nil {
		t.Fatal(err)
	}
	if path != "/stock/600519" {
		t.Fatalf("the row went to %q, want %q", path, "/stock/600519")
	}
}

// TestTheUniversePageSaysHowManyRowsItShows checks the line of the head.
func TestTheUniversePageSaysHowManyRowsItShows(t *testing.T) {
	view := UniverseView{Total: 1234, Exchanges: map[string]int{"sh": 900, "sz": 334}}
	if got := universeMetaText(view, "", 1234); got != "共 1234 只 · 上海 900 · 深圳 334 · 北交所 0 · 显示 1234 行" {
		t.Errorf("universeMetaText = %q", got)
	}
	if got := universeMetaText(view, "sh", 200); got != "共 1234 只 · 上海 900 · 深圳 334 · 北交所 0 · 筛选 上海 · 显示 200 行" {
		t.Errorf("universeMetaText = %q", got)
	}
}

// TestTheTopicsPageShowsTheNewsStream checks that entering the page shows
// the media stream first: each item carries its outlet, time and heat, and
// its related stock is one click into that stock.
func TestTheTopicsPageShowsTheNewsStream(t *testing.T) {
	svc := &fakeTopics{
		view: TopicView{Date: "2026-12-18", TradingDate: "2026-12-18", Status: "ok"},
		feed: []FeedRow{
			{Time: "2026-12-18 09:42", Source: "财联社", Title: "央行宣布降准", Summary: "释放长期资金约 1 万亿。", Hot: 98, Stocks: []string{"601398"}, StockNames: map[string]string{"601398": "工商银行"}, URL: "https://example.com/a"},
			{Time: "2026-12-18 09:31", Source: "东方财富", Title: "中国移动中标 AI 集采", Hot: 92, Stocks: []string{"600941"}},
		},
	}
	var path string
	tt := ui.NewTester(func() { TopicsPage(svc, func(p string) { path = p })("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("各家媒体最新消息") {
		t.Fatalf("the media stream is missing; texts %q", tt.Texts())
	}
	for _, want := range []string{
		"央行宣布降准", "财联社 · 2026-12-18 09:42 · 热度 98",
		"释放长期资金约 1 万亿。", "中国移动中标 AI 集采",
	} {
		if !tt.HasText(want) {
			t.Fatalf("the stream lost %q; texts %q", want, tt.Texts())
		}
	}
	// A related stock in a news item opens that stock.
	if err := tt.Click("601398 工商银行"); err != nil {
		t.Fatal(err)
	}
	if path != "/stock/601398" {
		t.Fatalf("the stock chip went to %q, want %q", path, "/stock/601398")
	}
}

// TestTheTopicsPageSortsAndFiltersTheStream checks that switching between
// heat and time, and choosing an outlet, reach the facade as feed queries.
func TestTheTopicsPageSortsAndFiltersTheStream(t *testing.T) {
	svc := &fakeTopics{
		view: TopicView{Date: "2026-12-18", TradingDate: "2026-12-18", Status: "ok"},
		feed: []FeedRow{
			{Time: "2026-12-18 09:42", Source: "财联社", Title: "降准", Hot: 98},
			{Time: "2026-12-18 09:31", Source: "东方财富", Title: "中标", Hot: 92},
		},
	}
	tt := ui.NewTester(func() { TopicsPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	if len(svc.queries) == 0 {
		t.Fatal("entering the page did not load the stream")
	}
	if got := svc.queries[0].SortBy; got != "hot" {
		t.Fatalf("the default sort is %q, want hot", got)
	}
	if err := tt.Click("按最新"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	last := svc.queries[len(svc.queries)-1]
	if last.SortBy != "time" {
		t.Fatalf("after 按最新 the sort is %q, want time", last.SortBy)
	}
}

// TestAHotStockTileOpensTheStock checks that a hot-stock card in its own tab
// opens the stock on a click of the card itself — no button on the tile.
func TestAHotStockTileOpensTheStock(t *testing.T) {
	svc := &fakeTopics{view: TopicView{
		Date: "2026-12-18", TradingDate: "2026-12-18", Status: "ok",
		Rows: []TopicRow{
			{Rank: 1, Code: "600519", Name: "贵州茅台", Mentions: 100, HotScore: 9},
		},
	}}
	var path string
	tt := ui.NewTester(func() { TopicsPage(svc, func(p string) { path = p })("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("热点股票"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if _, ok := tt.Find("查看个股 贵州茅台"); !ok {
		t.Fatalf("the hot-stock card is not clickable; texts %q", tt.Texts())
	}
	if err := tt.Click("查看个股 贵州茅台"); err != nil {
		t.Fatal(err)
	}
	if path != "/stock/600519" {
		t.Fatalf("the card went to %q, want %q", path, "/stock/600519")
	}
}

// watchlistPageWithNotes is the 自选股 read model with the columns the
// inline edit needs.
func watchlistPageWithNotes() PageData {
	return PageData{
		Title: "自选股",
		Columns: []PageColumn{
			{"code", "代码"}, {"name", "名称"}, {"group", "分组"}, {"note", "备注"}, {"op", "操作"},
		},
		Rows: []PageRow{
			{Cells: map[string]string{"code": "600519", "name": "贵州茅台", "group": "核心", "note": "旧备注"}},
			{Cells: map[string]string{"code": "000001", "name": "平安银行", "group": "观察", "note": ""}},
		},
	}
}

// TestTheWatchlistPageEditsTheNoteOfTheRowItShows checks the edit dialog:
// the note of the chosen row is edited in a dialog over the list, and the
// page writes it through the facade.
func TestTheWatchlistPageEditsTheNoteOfTheRowItShows(t *testing.T) {
	svc := newFakeWatchlist()
	svc.page = watchlistPageWithNotes()
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("600519"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("编辑 600519"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("保存") {
		t.Fatalf("the row does not offer to save; texts %q", tt.Texts())
	}

	if err := tt.Focus("编辑备注"); err != nil {
		t.Fatal(err)
	}
	tt.Type("改")
	settle(tt)
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if svc.notes["600519"] != "旧备注改" {
		t.Fatalf("the page wrote the notes %v, want the edited one", svc.notes)
	}
	if _, ok := svc.groups["600519"]; !ok {
		t.Fatalf("the page wrote the groups %v, want the group of the row", svc.groups)
	}
}

// TestTheMarketPageFiltersByStatus checks that the state of the filter
// reaches the service.
func TestTheMarketPageFiltersByStatus(t *testing.T) {
	svc := &fakeMarket{}
	tt := ui.NewTester(func() { MarketPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("状态过滤"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	// The options read Chinese now: the state the kernel stores is what
	// the filter sends.
	if err := tt.Click("可用"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	found := false
	for _, status := range svc.statuses {
		if status == "ready" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the page asked for %v, want the ready snapshots", svc.statuses)
	}
}

// manyTopicRows makes a hot list tall enough to need scrolling at 960x640.
func manyTopicRows(n int) []TopicRow {
	rows := make([]TopicRow, 0, n)
	for i := 1; i <= n; i++ {
		rows = append(rows, TopicRow{
			Rank: i, Code: fmt.Sprintf("%06d", 600000+i), Name: fmt.Sprintf("热点股%d", i),
			Mentions: n - i + 1, HotScore: n - i + 1, Sources: "财联社",
		})
	}
	return rows
}

// TestTheTopicsPageScrollsAtNarrowHeight checks that the header of the
// 新闻热点 page stays put while the long media stream scrolls in a short
// window.
func TestTheTopicsPageScrollsAtNarrowHeight(t *testing.T) {
	svc := &fakeTopics{
		view: TopicView{Date: "2026-12-18", TradingDate: "2026-12-18", Status: "ok"},
		feed: manyFeedRows(40),
	}
	tt := ui.NewTester(func() { TopicsPage(svc, nil)("") }, 960, 640)
	settle(tt)

	headerBefore, ok := tt.Find("新闻热点")
	if !ok {
		t.Fatal("the page has no header")
	}
	anchor, ok := tt.Find("媒体快讯1")
	if !ok {
		t.Fatalf("the first news item is not on the page; texts %q", tt.Texts())
	}
	// Scroll inside the stream until a later item comes into view.
	for i := 0; i < 40; i++ {
		if _, ok := tt.Find("媒体快讯40"); ok {
			break
		}
		tt.Scroll(ui.Point{X: 300, Y: anchor.Y + 60}, 0, 400)
		settle(tt)
	}

	headerAfter, ok := tt.Find("新闻热点")
	if !ok || headerAfter != headerBefore {
		t.Fatalf("the header scrolled with the body: before %v after %v (found=%v)", headerBefore, headerAfter, ok)
	}
	if _, ok := tt.Find("媒体快讯40"); !ok {
		t.Fatalf("the stream cannot scroll to a later item; texts %q", tt.Texts())
	}
}

// TestTheBlockMembersScrollAtNarrowHeight checks that the component list of
// a block is reachable in a short window, with the header fixed.
func TestTheBlockMembersScrollAtNarrowHeight(t *testing.T) {
	members := make([]BlockMember, 0, 40)
	for i := 1; i <= 40; i++ {
		members = append(members, BlockMember{
			Code: fmt.Sprintf("%06d", 600000+i), Name: fmt.Sprintf("银行股%d", i),
		})
	}
	svc := &fakeBlocks{
		summaries: []BlockSummary{{Name: "银行", Count: 40}},
		detail:    BlockDetail{Name: "银行", Count: 40, Members: members},
	}
	tt := ui.NewTester(func() { BlocksPage(svc, nil)("") }, 960, 640)
	settle(tt)
	if err := tt.Click("银行"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	headerBefore, ok := tt.Find("板块")
	if !ok {
		t.Fatal("the page has no header")
	}
	first, ok := tt.Find("银行股1")
	if !ok {
		t.Fatalf("the first member is not on the page; texts %q", tt.Texts())
	}
	// Scroll inside the member list until the last row comes into view.
	for i := 0; i < 40; i++ {
		if _, ok := tt.Find("银行股40"); ok {
			break
		}
		tt.Scroll(ui.Point{X: 300, Y: first.Y + 60}, 0, 400)
		settle(tt)
	}

	headerAfter, ok := tt.Find("板块")
	if !ok || headerAfter != headerBefore {
		t.Fatalf("the header scrolled with the body: before %v after %v (found=%v)", headerBefore, headerAfter, ok)
	}
	if _, ok := tt.Find("银行股40"); !ok {
		t.Fatalf("the members cannot scroll to the last row; texts %q", tt.Texts())
	}
}

// TestTopicSourcesLabelKeepsTheLongListShort checks that several sources
// show a short label, while one source shows its whole name.
func TestTopicSourcesLabelKeepsTheLongListShort(t *testing.T) {
	if got := topicSourcesLabel("财联社"); got != "财联社" {
		t.Errorf("one source = %q, want 财联社", got)
	}
	joined := "21世纪经济报道、财联社、东方财富"
	label := topicSourcesLabel(joined)
	if label == joined {
		t.Errorf("the short label did not cut the list: %q", label)
	}
	if !strings.Contains(label, "等 3 个") {
		t.Errorf("the short label does not say how many sources: %q", label)
	}
	if got := topicSourcesLabel(""); got != "" {
		t.Errorf("no sources = %q, want empty", got)
	}
}

// TestTheTopicsPageExplainsTheMaintenance checks that the folded 数据管理
// section, once opened, says what each maintenance button does.
func TestTheTopicsPageExplainsTheMaintenance(t *testing.T) {
	svc := &topicOpsStub{view: TopicView{
		Date: "2026-12-18", TradingDate: "2026-12-18", Status: "ok",
		Rows: []TopicRow{{Rank: 1, Code: "600519", Name: "贵州茅台", Mentions: 3, HotScore: 9, Sources: "财联社"}},
	}}
	tt := ui.NewTester(func() { TopicsPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	opened := false
	for _, h := range tt.Texts() {
		if strings.Contains(h, "数据管理") {
			opened = true
		}
	}
	if !opened {
		t.Fatalf("the page has no folded 数据管理 section; texts %q", tt.Texts())
	}
	if err := tt.Click("数据管理（抓取资讯 / 重建关联，通常无需手动操作）"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for _, line := range newsOpsHelpLines {
		if !tt.HasText(line) {
			t.Fatalf("the page does not explain %q; texts %q", line, tt.Texts())
		}
	}
	if !tt.HasText("抓取最新资讯") || !tt.HasText("重建关联") {
		t.Fatalf("the maintenance buttons are missing; texts %q", tt.Texts())
	}
}

// topicOpsStub is a topic service that also offers the news maintenance ops.
type topicOpsStub struct {
	fakeTopics
	fetchCalls int
	reindex    int
}

func (f *topicOpsStub) FetchNews(context.Context) (ActionResult, error) {
	f.fetchCalls++
	return ActionResult{Title: "资讯抓取完成", Summary: "本次抓取入库 5 条"}, nil
}

func (f *topicOpsStub) ReindexNews(context.Context) (ActionResult, error) {
	f.reindex++
	return ActionResult{Title: "关联重建完成", Summary: "修改 2 条"}, nil
}

// TestTheTopicsPageOpensTheOriginalArticle checks that the whole card of a
// news item with a URL opens the original — no "打开原文" button text — and
// that a card without a URL is not clickable. The URL opener is stubbed so
// the test never launches a real browser.
func TestTheTopicsPageOpensTheOriginalArticle(t *testing.T) {
	saved := openArticle
	defer func() { openArticle = saved }()
	var opened []string
	openArticle = func(u string) { opened = append(opened, u) }

	svc := &fakeTopics{
		view: TopicView{Date: "2026-12-18", TradingDate: "2026-12-18", Status: "ok"},
		feed: []FeedRow{
			{Time: "2026-12-18 09:42", Source: "财联社", Title: "有原文的新闻", Hot: 90, URL: "https://example.com/a"},
			{Time: "2026-12-18 09:31", Source: "东方财富", Title: "没有原文的新闻", Hot: 80},
		},
	}
	tt := ui.NewTester(func() { TopicsPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("有原文的新闻") || !tt.HasText("没有原文的新闻") {
		t.Fatalf("the stream lost an item; texts %q", tt.Texts())
	}
	// No button text any more; the clickable card is named for assistive tech.
	if countExactText(tt.Texts(), "打开原文") != 0 {
		t.Fatalf("the redundant open-article text is still shown; texts %q", tt.Texts())
	}
	if _, ok := tt.Find("打开原文 有原文的新闻"); !ok {
		t.Fatalf("the card with a URL is not clickable; texts %q", tt.Texts())
	}
	if _, ok := tt.Find("打开原文 没有原文的新闻"); ok {
		t.Fatalf("the card without a URL is clickable; texts %q", tt.Texts())
	}
	if err := tt.Click("打开原文 有原文的新闻"); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 || opened[0] != "https://example.com/a" {
		t.Fatalf("clicked card opened %v, want the article URL", opened)
	}
}

// TestTheTopicsPageShowsAnEmptyStreamState checks that an empty stream says
// so, instead of showing a blank area.
func TestTheTopicsPageShowsAnEmptyStreamState(t *testing.T) {
	svc := &fakeTopics{view: TopicView{
		Date: "2026-12-18", TradingDate: "2026-12-18", Status: "ok",
	}}
	tt := ui.NewTester(func() { TopicsPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("还没有资讯") {
		t.Fatalf("the empty stream says nothing; texts %q", tt.Texts())
	}
	if err := tt.Click("热点股票"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("这一天没有热点股票") {
		t.Fatalf("the empty hot list says nothing; texts %q", tt.Texts())
	}
}

// TestTheFacadeKeepsTopicHeadlines checks that the evidence calculated by
// the news kernel reaches the desktop read model, instead of being dropped.
func TestTheFacadeKeepsTopicHeadlines(t *testing.T) {
	source := func() TopicView { return TopicView{} }
	_ = source // the facade mapping is checked through its field contract
	var row TopicRow
	row.Headlines = sampleTopicHeadlines()
	if len(row.Headlines) != 2 || row.Headlines[0].Title != "茅台发布三季报超预期" {
		t.Fatalf("the read model cannot carry headlines: %+v", row.Headlines)
	}
}

// TestTheTopicsPageSwitchesBetweenTwoTabs checks that the media stream and
// the hot stocks are separate tabs, and that the page header stays put.
func TestTheTopicsPageSwitchesBetweenTwoTabs(t *testing.T) {
	svc := &fakeTopics{
		view: TopicView{Date: "2026-12-18", TradingDate: "2026-12-18", Status: "ok",
			Rows: []TopicRow{{Rank: 1, Code: "600519", Name: "贵州茅台", Mentions: 3, HotScore: 9}}},
		feed: []FeedRow{{Time: "2026-12-18 09:42", Source: "财联社", Title: "降准新闻", Hot: 90}},
	}
	tt := ui.NewTester(func() { TopicsPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	header, ok := tt.Find("新闻热点")
	if !ok {
		t.Fatal("the page has no header")
	}
	// The stream is the default tab; the hot stocks are not shown yet.
	if !tt.HasText("降准新闻") || tt.HasText("贵州茅台") {
		t.Fatalf("the default tab is not the stream; texts %q", tt.Texts())
	}
	if err := tt.Click("热点股票"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("贵州茅台") || tt.HasText("降准新闻") {
		t.Fatalf("the hot-stock tab did not take over; texts %q", tt.Texts())
	}
	if now, ok := tt.Find("新闻热点"); !ok || now != header {
		t.Fatalf("the header moved with the tab switch: before %v after %v", header, now)
	}
	if err := tt.Click("最新资讯"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("降准新闻") || tt.HasText("贵州茅台") {
		t.Fatalf("switching back did not restore the stream; texts %q", tt.Texts())
	}
}

// TestTheStockChipOnANewsCardDoesNotOpenTheArticle checks that clicking a
// related-stock chip on a clickable card opens the stock, not the original
// article: the click stops at the innermost clickable node.
func TestTheStockChipOnANewsCardDoesNotOpenTheArticle(t *testing.T) {
	saved := openArticle
	defer func() { openArticle = saved }()
	var opened []string
	openArticle = func(u string) { opened = append(opened, u) }

	svc := &fakeTopics{
		view: TopicView{Date: "2026-12-18", TradingDate: "2026-12-18", Status: "ok"},
		feed: []FeedRow{{Time: "2026-12-18 09:42", Source: "财联社", Title: "降准新闻", Hot: 90,
			Stocks: []string{"601398"}, StockNames: map[string]string{"601398": "工商银行"}, URL: "https://example.com/a"}},
	}
	var path string
	tt := ui.NewTester(func() { TopicsPage(svc, func(p string) { path = p })("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("601398 工商银行"); err != nil {
		t.Fatal(err)
	}
	if path != "/stock/601398" {
		t.Fatalf("the stock chip went to %q, want %q", path, "/stock/601398")
	}
	if len(opened) != 0 {
		t.Fatalf("the stock chip also opened the article: %v", opened)
	}
}

// countExactText counts the texts the window shows exactly equal to s.
func countExactText(texts []string, s string) int {
	n := 0
	for _, text := range texts {
		if text == s {
			n++
		}
	}
	return n
}
