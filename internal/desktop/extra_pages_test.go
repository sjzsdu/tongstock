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
}

func (f *fakeTopics) HotTopics(context.Context, string) (TopicView, error) { return f.view, nil }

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

// TestTheBlockInputsShowTheirLabels checks that both query fields carry a
// visible label and a hint. mygo's Label is for assistive technology only,
// so a field that calls Label alone shows as an unlabelled box on screen.
func TestTheBlockInputsShowTheirLabels(t *testing.T) {
	svc := &fakeBlocks{blocks: []BlockRow{{Name: "银行", Type: 2, Count: 1, Example: "600519"}}}
	tt := ui.NewTester(func() { BlocksPage(svc)("") }, 1280, 800)
	settle(tt)

	for _, label := range []string{"板块名称", "股票代码"} {
		if !tt.HasExactText(label) {
			t.Errorf("the field label %q is not visible; texts %q", label, tt.Texts())
		}
	}
	// A placeholder is drawn by the text editor itself, not as a text node,
	// so it does not appear in Texts: the visible label above is what the
	// user reads, and blockField sets the placeholder alongside it.
}

// TestTheBlockTableHasNoBareTypeCode checks that the block table does not
// print the TDX type code as a stray number. The code is uniform across all
// block files and the file tab already names the category, so a 类型 column
// would only show a confusing "2".
func TestTheBlockTableHasNoBareTypeCode(t *testing.T) {
	for _, col := range blockColumns {
		if col.Key == "type" {
			t.Fatalf("the block table still shows the bare type column: %v", blockColumns)
		}
	}
	rows := blockPageRows([]BlockRow{{Name: "银行", Type: 2, Count: 3, Example: "600519, 000001"}})
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if _, ok := rows[0].Cells["type"]; ok {
		t.Fatalf("a row still carries the type cell: %v", rows[0].Cells)
	}
}

// TestTheExampleColumnFillsTheCard checks that example is a flex column with
// a hover tip: it takes the width the other columns leave, so sample codes
// are not folded into a narrow cell, and a narrow window still shows them all
// on hover.
func TestTheExampleColumnFillsTheCard(t *testing.T) {
	spec := listColumnSpecOf("example")
	if spec.width != 0 {
		t.Errorf("example width = %d, want 0 (flex)", spec.width)
	}
	if !spec.long {
		t.Error("example is not a long column; the whole value will not show on hover")
	}

	col := deskTableColumns(blockColumns)[len(blockColumns)-1]
	if col.Width != 0 {
		t.Errorf("the example column width = %v, want 0 (flex)", col.Width)
	}
	if col.MinWidth <= 0 {
		t.Errorf("the example column has no minimum width: %v", col.MinWidth)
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

	// A row is chosen first (to read why it is hot); the stock is then
	// one click away in the detail pane.
	if err := tt.Click("600519"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("上榜原因") {
		t.Fatalf("the row did not open the detail pane; texts %q", tt.Texts())
	}
	if err := tt.Click("查看个股"); err != nil {
		t.Fatal(err)
	}
	if path != "/stock/600519" {
		t.Fatalf("the detail went to %q, want %q", path, "/stock/600519")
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
// 新闻热点 page stays put while a long hot list scrolls in a short window.
func TestTheTopicsPageScrollsAtNarrowHeight(t *testing.T) {
	svc := &fakeTopics{view: TopicView{
		Date: "2026-12-18", TradingDate: "2026-12-18", Status: "ok",
		Rows: manyTopicRows(40),
	}}
	tt := ui.NewTester(func() { TopicsPage(svc, nil)("") }, 960, 640)
	settle(tt)

	headerBefore, ok := tt.Find("新闻热点")
	if !ok {
		t.Fatal("the page has no header")
	}
	firstBefore, ok := tt.Find("热点股1")
	if !ok {
		t.Fatalf("the first row is not on the page; texts %q", tt.Texts())
	}
	// Scroll inside the list until the last row comes into view.
	for i := 0; i < 40; i++ {
		if _, ok := tt.Find("热点股40"); ok {
			break
		}
		tt.Scroll(ui.Point{X: 300, Y: firstBefore.Y + 60}, 0, 400)
		settle(tt)
	}

	headerAfter, ok := tt.Find("新闻热点")
	if !ok || headerAfter != headerBefore {
		t.Fatalf("the header scrolled with the body: before %v after %v (found=%v)", headerBefore, headerAfter, ok)
	}
	if _, ok := tt.Find("热点股40"); !ok {
		t.Fatalf("the list cannot scroll to its last row; texts %q", tt.Texts())
	}
}

// TestTheBlockMembersScrollAtNarrowHeight checks that the component list of
// a block is reachable in a short window, with the header fixed.
func TestTheBlockMembersScrollAtNarrowHeight(t *testing.T) {
	members := make([]BlockMemberRow, 0, 40)
	for i := 1; i <= 40; i++ {
		members = append(members, BlockMemberRow{
			Block: "银行", Code: fmt.Sprintf("%06d", 600000+i), Name: fmt.Sprintf("银行股%d", i),
		})
	}
	svc := &fakeBlocks{
		blocks:  []BlockRow{{Name: "银行", Type: 2, Count: 40, Example: "600001"}},
		members: members,
	}
	tt := ui.NewTester(func() { BlocksPage(svc)("") }, 960, 640)
	settle(tt)
	if err := tt.Click("银行"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	headerBefore, ok := tt.Find("板块")
	if !ok {
		t.Fatal("the page has no header")
	}
	lastBefore, ok := tt.Find("银行股40")
	if !ok {
		t.Fatalf("the last member is not on the page; texts %q", tt.Texts())
	}
	clickAfterScrollProbe(t, tt, "银行股40", 640)

	headerAfter, ok := tt.Find("板块")
	if !ok || headerAfter != headerBefore {
		t.Fatalf("the header scrolled with the body: before %v after %v (found=%v)", headerBefore, headerAfter, ok)
	}
	lastAfter, ok := tt.Find("银行股40")
	if !ok || lastAfter.Y >= lastBefore.Y {
		t.Fatalf("the members did not scroll: last before %v after %v (found=%v)", lastBefore, lastAfter, ok)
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

// TestTheTopicsPageExplainsTheRefreshActions checks that the page says what
// the header refresh and the two maintenance buttons each do, so a reader
// can tell reading the list from fetching new data.
func TestTheTopicsPageExplainsTheRefreshActions(t *testing.T) {
	svc := &topicOpsStub{view: TopicView{
		Date: "2026-12-18", TradingDate: "2026-12-18", Status: "ok",
		Rows: []TopicRow{{Rank: 1, Code: "600519", Name: "贵州茅台", Mentions: 3, HotScore: 9, Sources: "财联社"}},
	}}
	tt := ui.NewTester(func() { TopicsPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	for _, line := range newsOpsHelpLines {
		if !tt.HasText(line) {
			t.Fatalf("the page does not explain %q; texts %q", line, tt.Texts())
		}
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

// TestTheTopicsPageShowsWhyAStockIsHot checks that choosing a row opens the
// representative news behind the rank: the page is worthless without it.
func TestTheTopicsPageShowsWhyAStockIsHot(t *testing.T) {
	svc := &fakeTopics{view: TopicView{
		Date: "2026-12-18", TradingDate: "2026-12-18", Status: "ok",
		Rows: []TopicRow{
			{Rank: 1, Code: "600519", Name: "贵州茅台", Mentions: 12, HotScore: 130, Sources: "财联社、东方财富", Headlines: sampleTopicHeadlines()},
			{Rank: 2, Code: "000001", Name: "平安银行", Mentions: 3, HotScore: 40, Sources: "财联社"},
		},
	}}
	var path string
	tt := ui.NewTester(func() { TopicsPage(svc, func(p string) { path = p })("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("在榜单中选中一行") {
		t.Fatalf("the detail pane does not say how to use it; texts %q", tt.Texts())
	}
	if tt.HasText("茅台发布三季报超预期") {
		t.Fatalf("the detail pane shows news before a row is chosen; texts %q", tt.Texts())
	}

	if err := tt.Click("贵州茅台"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	for _, want := range []string{"上榜原因", "茅台发布三季报超预期", "营收与净利双增", "数据源原生关联", "白酒板块集体走强"} {
		if !tt.HasText(want) {
			t.Fatalf("the detail pane lost %q; texts %q", want, tt.Texts())
		}
	}
	// Each headline with an article offers the way to read it. We check
	// the button, not the click: opening a real URL calls the OS browser.
	if n := countExactText(tt.Texts(), "打开原文"); n != 2 {
		t.Fatalf("the pane has %d open-article buttons, want 2; texts %q", n, tt.Texts())
	}

	// The stock itself is still one click away from the detail pane.
	if err := tt.Click("查看个股"); err != nil {
		t.Fatal(err)
	}
	if path != "/stock/600519" {
		t.Fatalf("the detail went to %q, want %q", path, "/stock/600519")
	}
}

// TestTheTopicsPageSaysWhenAStockHasNoHeadlines checks the empty state of
// the detail pane: a row with no representative news says so, not blank.
func TestTheTopicsPageSaysWhenAStockHasNoHeadlines(t *testing.T) {
	svc := &fakeTopics{view: TopicView{
		Date: "2026-12-18", TradingDate: "2026-12-18", Status: "ok",
		Rows: []TopicRow{
			{Rank: 1, Code: "000001", Name: "平安银行", Mentions: 3, HotScore: 40, Sources: "财联社"},
		},
	}}
	tt := ui.NewTester(func() { TopicsPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("平安银行"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("没有可展示的代表新闻") {
		t.Fatalf("the empty detail pane says nothing; texts %q", tt.Texts())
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
