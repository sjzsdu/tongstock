package desktop

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// fakeWatchlist records what the writable watchlist page sends, and returns
// the list the page renders.
type fakeWatchlist struct {
	*fakePages
	added   []watchlist.WatchlistStock
	removed []string
	notes   map[string]string
	groups  map[string]string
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

// fakeBlocks is the board service of the 板块 page: it holds the blocks and
// the members, and says which of them the page asked for.
type fakeBlocks struct {
	blocks  []BlockRow
	members []BlockMemberRow
	owned   []BlockMemberRow
	asked   []string
}

func (f *fakeBlocks) Blocks(string) ([]BlockRow, error) { return f.blocks, nil }

func (f *fakeBlocks) BlockMembers(_ string, query string) ([]BlockMemberRow, error) {
	f.asked = append(f.asked, query)
	return f.members, nil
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

// fakeUniverse is the securities master of the 证券主数据 page.
type fakeUniverse struct {
	view UniverseView
}

func (f *fakeUniverse) Universe(string) (UniverseView, error) { return f.view, nil }

// fakeTopics is the news service of the 新闻热点 page.
type fakeTopics struct {
	view TopicView
}

func (f *fakeTopics) HotTopics(context.Context, string) (TopicView, error) { return f.view, nil }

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
	if err := tt.Focus("代码"); err != nil {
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
// members, without asking for them first.
func TestABlockRowOpensItsMembers(t *testing.T) {
	svc := &fakeBlocks{
		blocks:  []BlockRow{{Name: "银行", Type: 2, Count: 1, Example: "600519"}},
		members: []BlockMemberRow{{Block: "银行", Code: "600519", Name: "贵州茅台"}},
	}
	tt := ui.NewTester(func() { BlocksPage(svc)("") }, 1280, 800)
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
		blocks:  []BlockRow{{Name: "银行", Type: 2, Count: 1, Example: "600519"}},
		members: []BlockMemberRow{{Block: "银行", Code: "600519", Name: "贵州茅台"}},
	}
	tt := ui.NewTester(func() { BlocksPage(svc)("") }, 1280, 800)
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

	if !tt.HasText("共 3 只，当前显示 3 行") {
		t.Fatalf("the page does not count the master; texts %q", tt.Texts())
	}
	if err := tt.Click("sh"); err != nil {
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
	view := UniverseView{Total: 1234}
	if got := universeMetaText(view, "", 500); got != "共 1234 只，当前显示前 500 行" {
		t.Errorf("universeMetaText = %q", got)
	}
	if got := universeMetaText(view, "sh", 200); got != "共 1234 只，sh，当前显示 200 行" {
		t.Errorf("universeMetaText = %q", got)
	}
}

// TestTheTopicsPageSortsByTheMentions checks the table of the 新闻热点
// page: the mentions are numbers, and the rows follow them.
func TestTheTopicsPageSortsByTheMentions(t *testing.T) {
	svc := &fakeTopics{view: TopicView{
		Date: "2026-12-18", TradingDate: "2026-12-18", Status: "ok",
		Rows: []TopicRow{
			{Rank: 1, Code: "600519", Name: "贵州茅台", Mentions: 100, HotScore: 9},
			{Rank: 2, Code: "000001", Name: "平安银行", Mentions: 9, HotScore: 100},
			{Rank: 3, Code: "600036", Name: "招商银行", Mentions: 10, HotScore: 50},
		},
	}}
	var path string
	tt := ui.NewTester(func() { TopicsPage(svc, func(p string) { path = p })("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("留空为今天") {
		t.Fatalf("the page does not say what an empty date means; texts %q", tt.Texts())
	}
	if err := tt.Click("提及"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	assertRowsAreInOrder(t, tt, "000001", "600036", "600519")

	if err := tt.Click("600519"); err != nil {
		t.Fatal(err)
	}
	if path != "/stock/600519" {
		t.Fatalf("the row went to %q, want %q", path, "/stock/600519")
	}
}

// watchlistPageWithNotes is the 自选股 read model with the columns the
// inline edit needs.
func watchlistPageWithNotes() PageData {
	return PageData{
		Title: "自选股",
		Columns: []PageColumn{
			{"code", "代码"}, {"name", "名称"}, {"group", "分组"}, {"note", "备注"},
		},
		Rows: []PageRow{
			{Cells: map[string]string{"code": "600519", "name": "贵州茅台", "group": "核心", "note": "旧备注"}},
			{Cells: map[string]string{"code": "000001", "name": "平安银行", "group": "观察", "note": ""}},
		},
	}
}

// TestTheWatchlistPageEditsTheNoteOfTheRowItShows checks the inline edit:
// the note of the row becomes an input, and the page writes it through the
// facade.
func TestTheWatchlistPageEditsTheNoteOfTheRowItShows(t *testing.T) {
	svc := newFakeWatchlist()
	svc.page = watchlistPageWithNotes()
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("600519"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("编辑选中行"); err != nil {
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
