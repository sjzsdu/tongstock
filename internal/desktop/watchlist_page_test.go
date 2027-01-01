package desktop

import (
	"context"
	"fmt"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// asyncWatchlist is a writable watchlist service whose writes can be held
// open, so that the tests can see what the page does while a write is in
// progress. It is safe to use from the page's worker goroutine.
type asyncWatchlist struct {
	*fakePages
	mu        sync.Mutex
	added     []watchlist.WatchlistStock
	removed   []string
	notes     map[string]string
	groups    map[string]string
	groupList []string
	newGroups []string
	renamed   [][2]string
	deleted   []string
	pageCalls int
	gate      chan struct{}
	started   chan struct{}
	writes    chan struct{}
}

func newAsyncWatchlist(page PageData) *asyncWatchlist {
	return &asyncWatchlist{
		fakePages: &fakePages{page: page},
		notes:     map[string]string{},
		groups:    map[string]string{},
		// The fallback group is always there, as the store keeps it.
		groupList: []string{"default"},
		writes:    make(chan struct{}, 16),
	}
}

func (f *asyncWatchlist) Page(ctx context.Context, id string) (PageData, error) {
	f.mu.Lock()
	f.pageCalls++
	groups := append([]string(nil), f.groupList...)
	f.mu.Unlock()
	page, err := f.fakePages.Page(ctx, id)
	if err != nil {
		return page, err
	}
	page.Groups = groups
	return page, nil
}

func (f *asyncWatchlist) AddWatchlist(code, name, group, note string) (watchlist.WatchlistStock, error) {
	stock := watchlist.WatchlistStock{Code: code, Name: name, Group: group, Note: note}
	f.mu.Lock()
	f.added = append(f.added, stock)
	f.mu.Unlock()
	if f.started != nil {
		select {
		case f.started <- struct{}{}:
		default:
		}
	}
	if f.gate != nil {
		<-f.gate
	}
	f.writes <- struct{}{}
	return stock, nil
}

func (f *asyncWatchlist) RemoveWatchlist(code string) error {
	f.mu.Lock()
	f.removed = append(f.removed, code)
	f.mu.Unlock()
	f.writes <- struct{}{}
	return nil
}

func (f *asyncWatchlist) UpdateWatchlistNote(code, note string) error {
	if f.started != nil {
		select {
		case f.started <- struct{}{}:
		default:
		}
	}
	if f.gate != nil {
		<-f.gate
	}
	f.mu.Lock()
	f.notes[code] = note
	f.mu.Unlock()
	f.writes <- struct{}{}
	return nil
}

func (f *asyncWatchlist) UpdateWatchlistGroup(code, group string) error {
	f.mu.Lock()
	f.groups[code] = group
	f.mu.Unlock()
	f.writes <- struct{}{}
	return nil
}

func (f *asyncWatchlist) AddWatchlistGroup(name string) error {
	f.mu.Lock()
	f.groupList = append(f.groupList, name)
	f.newGroups = append(f.newGroups, name)
	f.mu.Unlock()
	f.writes <- struct{}{}
	return nil
}

func (f *asyncWatchlist) RenameWatchlistGroup(oldName, newName string) error {
	f.mu.Lock()
	f.renamed = append(f.renamed, [2]string{oldName, newName})
	for i, g := range f.groupList {
		if g == oldName {
			f.groupList[i] = newName
		}
	}
	f.mu.Unlock()
	f.writes <- struct{}{}
	return nil
}

func (f *asyncWatchlist) DeleteWatchlistGroup(name string) (int, error) {
	f.mu.Lock()
	f.deleted = append(f.deleted, name)
	moved := 0
	for _, row := range f.fakePages.page.Rows {
		if row.Cells["group"] == name {
			moved++
		}
	}
	kept := f.groupList[:0]
	for _, g := range f.groupList {
		if g != name {
			kept = append(kept, g)
		}
	}
	f.groupList = kept
	f.mu.Unlock()
	f.writes <- struct{}{}
	return moved, nil
}

// groupOps is what the page asked of the service's groups: the names it
// created, the renames it made in order, and the names it deleted.
func (f *asyncWatchlist) groupOps() (created []string, renamed [][2]string, deleted []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.newGroups...),
		append([][2]string(nil), f.renamed...),
		append([]string(nil), f.deleted...)
}

func (f *asyncWatchlist) counts() (added, removed, pages int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.added), len(f.removed), f.pageCalls
}

func (f *asyncWatchlist) removedCodes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.removed...)
}

// watchlistRowsForFilter holds two rows of one group and one of another:
// the two chosen rows can be hidden by the filter.
func watchlistRowsForFilter() PageData {
	return PageData{
		Title: "自选股",
		Columns: []PageColumn{
			{"code", "代码"}, {"name", "名称"}, {"group", "分组"}, {"note", "备注"}, {"price", "现价"}, {"op", "操作"},
		},
		Rows: []PageRow{
			{Cells: map[string]string{"code": "600519", "name": "贵州茅台", "group": "核心", "note": "", "price": "1688.50"}},
			{Cells: map[string]string{"code": "000001", "name": "平安银行", "group": "核心", "note": "", "price": "—"}},
			{Cells: map[string]string{"code": "300750", "name": "宁德时代", "group": "成长", "note": "", "price": "200.00"}},
		},
	}
}

// waitForWrite waits for one write to finish and for its Post to reach
// the window thread. A few frames are enough; a long settle would let a
// toast expire before the test can see it.
func waitForWrite(t *testing.T, svc *asyncWatchlist, tt *ui.Tester) {
	t.Helper()
	select {
	case <-svc.writes:
	case <-time.After(2 * time.Second):
		t.Fatal("the write did not finish")
	}
	for i := 0; i < 8; i++ {
		runtime.Gosched()
		tt.Frame()
	}
}

// TestFilteredWatchlistRowsAreStillRemoved checks that a row chosen before
// the filter hides it is still in the removal: the count on the button and
// the codes sent to the service must agree.
func TestFilteredWatchlistRowsAreStillRemoved(t *testing.T) {
	svc := newAsyncWatchlist(watchlistRowsForFilter())
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("600519"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	tt.HoldModifiers(ui.Cmd)
	if err := tt.Click("000001"); err != nil {
		t.Fatal(err)
	}
	tt.HoldModifiers(0)
	settle(tt)
	if !tt.HasText("移除选中 (2)") {
		t.Fatalf("the two rows were not chosen; texts %q", tt.Texts())
	}
	if !tt.HasText("已选中 2 只") {
		t.Fatalf("the page does not count the selection without a filter; texts %q", tt.Texts())
	}

	// The group filter hides the chosen rows; the selection stays intact.
	if err := tt.Click("分组筛选"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("成长"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("贵州茅台") || !tt.HasText("移除选中 (2)") {
		t.Fatalf("the group filter lost the chosen rows; texts %q", tt.Texts())
	}
	if !tt.HasText("已选中 2 只（其中 2 只被当前筛选隐藏）") {
		t.Fatalf("the page does not count the hidden selection; texts %q", tt.Texts())
	}

	if err := tt.Focus("搜索"); err != nil {
		t.Fatal(err)
	}
	tt.Type("300750")
	settle(tt)
	if tt.HasText("贵州茅台") {
		t.Fatalf("the filter did not hide the chosen row; texts %q", tt.Texts())
	}
	if !tt.HasText("移除选中 (2)") {
		t.Fatalf("the filter lost the chosen rows; texts %q", tt.Texts())
	}

	if err := tt.Click("移除选中 (2)"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("其中 2 只被当前筛选隐藏") {
		t.Fatalf("the confirmation does not count the hidden rows; texts %q", tt.Texts())
	}
	if err := tt.Click("确认"); err != nil {
		t.Fatal(err)
	}
	waitForWrite(t, svc, tt)

	codes := svc.removedCodes()
	if len(codes) != 2 || codes[0] != "000001" || codes[1] != "600519" {
		t.Fatalf("the page removed %q, want both chosen codes", codes)
	}
	if !tt.HasText("移除选中 (0)") {
		t.Fatalf("the selection was not cleared; texts %q", tt.Texts())
	}
	_, _, pages := svc.counts()
	if pages < 2 {
		t.Errorf("the page called Page %d times, want an initial read and a refresh", pages)
	}
}

// TestWatchlistWritesReleaseTheirButtons checks that a write holds the
// file lock off the window thread and that the button comes back when the
// write is over.
func TestWatchlistWritesReleaseTheirButtons(t *testing.T) {
	svc := newAsyncWatchlist(watchlistRowsForFilter())
	svc.gate = make(chan struct{})
	svc.started = make(chan struct{}, 1)
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("添加自选股"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Focus("股票代码"); err != nil {
		t.Fatal(err)
	}
	tt.Type("600519")
	if err := tt.Click("添加"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-svc.started:
	case <-time.After(2 * time.Second):
		t.Fatal("the add never reached the service")
	}
	settle(tt)

	// The button is disabled while the write holds the lock; even if a
	// click reaches the handler, it must not start a second write.
	_ = tt.Click("添加")
	settle(tt)
	if added, _, _ := svc.counts(); added != 1 {
		t.Fatalf("the page started %d adds while one was in flight", added)
	}

	close(svc.gate)
	waitForWrite(t, svc, tt)
	if !tt.HasText("已添加 600519") {
		t.Fatalf("the page did not report the add; texts %q", tt.Texts())
	}

	// The form folds away after a successful add. Reopening it and
	// adding again proves the button is live once more.
	if err := tt.Click("添加自选股"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Focus("股票代码"); err != nil {
		t.Fatal(err)
	}
	tt.Type("000001")
	if err := tt.Click("添加"); err != nil {
		t.Fatal(err)
	}
	waitForWrite(t, svc, tt)
	if added, _, _ := svc.counts(); added != 2 {
		t.Fatalf("the page started %d adds, want 2 after the first write ended", added)
	}
}

// TestWatchlistEditSnapshotsItsInputs checks that the note and the group
// are read on the window thread before the write starts: typing again
// while the write holds the lock must not change what is saved.
func TestWatchlistEditSnapshotsItsInputs(t *testing.T) {
	svc := newAsyncWatchlist(watchlistRowsForFilter())
	svc.gate = make(chan struct{})
	svc.started = make(chan struct{}, 1)
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("600519"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText(watchlistEditHint) {
		t.Fatalf("the edit dialog opens with the row, before the user asks; texts %q", tt.Texts())
	}
	if err := tt.Click("编辑 600519"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText(watchlistEditHint) {
		t.Fatalf("the edit dialog does not open for the row; texts %q", tt.Texts())
	}
	if err := tt.Focus("编辑备注"); err != nil {
		t.Fatal(err)
	}
	tt.Type("原备注")
	// The group is chosen from the list of groups rather than typed:
	// the select offers the groups the page holds.
	if err := tt.Click("编辑分组"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("成长"); err != nil {
		t.Fatalf("the select does not offer the groups of the page: %v", err)
	}
	settle(tt)
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-svc.started:
	case <-time.After(2 * time.Second):
		t.Fatal("the note write never reached the service")
	}
	settle(tt)
	if info, ok := tt.AccessNamed("保存"); !ok || !info.Disabled {
		t.Fatalf("the save button is not disabled while the write runs (found=%v disabled=%v)", ok, info.Disabled)
	}

	if err := tt.Focus("编辑备注"); err != nil {
		t.Fatal(err)
	}
	tt.Type("覆盖")
	settle(tt)
	close(svc.gate)
	waitForWrite(t, svc, tt)
	waitForWrite(t, svc, tt) // the note and the group are two writes

	svc.mu.Lock()
	note := svc.notes["600519"]
	group := svc.groups["600519"]
	svc.mu.Unlock()
	if note != "原备注" || group != "成长" {
		t.Errorf("the page saved %q / %q, want the snapshot 原备注 / the chosen 成长", note, group)
	}
	if !tt.HasText("已更新 600519") {
		t.Fatalf("the page did not report the edit; texts %q", tt.Texts())
	}
}

// TestWatchlistRowEditNeedsNoSelection checks that the edit of a row is
// opened from its own button regardless of the selection, and that a
// cancelled edit leaves nothing behind.
func TestWatchlistRowEditNeedsNoSelection(t *testing.T) {
	svc := newAsyncWatchlist(watchlistRowsForFilter())
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 1280, 800)
	settle(tt)

	if _, ok := tt.AccessNamed("编辑选中行"); ok {
		t.Fatal("the toolbar still offers a second edit besides the row's button")
	}
	if err := tt.Click("编辑 600519"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText(watchlistEditHint) {
		t.Fatalf("the edit dialog does not open; texts %q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText(watchlistEditHint) {
		t.Fatalf("cancel left the edit dialog open; texts %q", tt.Texts())
	}
	if !tt.HasText("未选中行") {
		t.Fatalf("editing a row chose it; texts %q", tt.Texts())
	}

	if err := tt.Click("600519"); err != nil {
		t.Fatal(err)
	}
	tt.HoldModifiers(ui.Cmd)
	if err := tt.Click("000001"); err != nil {
		t.Fatal(err)
	}
	tt.HoldModifiers(0)
	settle(tt)
	if err := tt.Click("编辑 300750"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText(watchlistEditHint) {
		t.Fatalf("the row edit is blocked when two other rows are chosen; texts %q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("清除选择"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("未选中行") {
		t.Fatalf("the clear button did not clear the selection; texts %q", tt.Texts())
	}
}

// TestWatchlistPageScrollsAndOpensItsEditorAtNarrowHeight checks that the
// header stays put and the body scrolls at 960x640, and that the dialog a
// row is edited in opens inside the window wherever the body sits.
func TestWatchlistPageScrollsAndOpensItsEditorAtNarrowHeight(t *testing.T) {
	svc := newAsyncWatchlist(watchlistRowsToScroll())
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 960, 640)
	settle(tt)

	if err := tt.Click("600500"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("编辑 600500"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	save, ok := tt.Find("保存")
	if !ok || save.Y+save.H <= 0 || save.Y >= 640 {
		t.Fatalf("the editor save button is not reachable in the window: %v (found=%v)", save, ok)
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	headerBefore, ok := tt.Find("自选股")
	if !ok {
		t.Fatal("the header is not on the page")
	}
	cardBefore, ok := tt.Find("筛选与操作")
	if !ok {
		t.Fatal("the filter card is not on the page")
	}
	tt.Scroll(ui.Point{X: 480, Y: 320}, 0, 800)
	settle(tt)
	headerAfter, ok := tt.Find("自选股")
	if !ok || headerAfter != headerBefore {
		t.Fatalf("the header scrolled with the body: before %v after %v (found=%v)", headerBefore, headerAfter, ok)
	}
	cardAfter, ok := tt.Find("筛选与操作")
	if !ok || cardAfter.Y >= cardBefore.Y {
		t.Fatalf("the body did not scroll: card before %v after %v (found=%v)", cardBefore, cardAfter, ok)
	}
}

// watchlistRowsToScroll is a watchlist long enough that the body of the
// page has more room to take than the window gives it.
func watchlistRowsToScroll() PageData {
	rows := make([]PageRow, 0, 40)
	for i := 0; i < 40; i++ {
		code := fmt.Sprintf("6005%02d", i)
		rows = append(rows, PageRow{Cells: map[string]string{
			"code": code, "name": "股票" + strconv.Itoa(i), "group": "核心",
			"note": "", "price": "10.00",
		}})
	}
	return PageData{
		Title: "自选股",
		Columns: []PageColumn{
			{"code", "代码"}, {"name", "名称"}, {"group", "分组"}, {"note", "备注"}, {"price", "现价"}, {"op", "操作"},
		},
		Rows: rows,
	}
}

// TestTheWatchlistAddsInADialog checks that adding a stock happens in a
// dialog over the page: the words that say what the fields take are in
// the dialog and nowhere else, the list behind it takes no click, and a
// cancel adds nothing.
func TestTheWatchlistAddsInADialog(t *testing.T) {
	svc := newAsyncWatchlist(watchlistRowsForFilter())
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 1280, 800)
	settle(tt)

	if tt.HasText(watchlistAddHint) {
		t.Fatalf("the page states what the add form takes before it opens; texts %q", tt.Texts())
	}
	if err := tt.Click("添加自选股"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText(watchlistAddHint) {
		t.Fatalf("the add dialog does not say what its fields take; texts %q", tt.Texts())
	}

	// The dialog is modal: a row of the list under its backdrop takes
	// no click, so the choice of a row stays where it was.
	if err := tt.Click("600519"); err == nil {
		settle(tt)
	}
	if !tt.HasText("未选中行") {
		t.Fatalf("the list took a click while the add dialog showed; texts %q", tt.Texts())
	}

	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText(watchlistAddHint) {
		t.Fatalf("cancel left the add dialog open; texts %q", tt.Texts())
	}
	if added, _, _ := svc.counts(); added != 0 {
		t.Fatalf("the page added %d stocks without the user adding one", added)
	}
}

// TestTheSelectionHintShowsOnTheHelpMark checks that the words which only
// explain how the table is used are not written on the page: they show
// when the pointer rests on the "?" of the filter card.
func TestTheSelectionHintShowsOnTheHelpMark(t *testing.T) {
	svc := newAsyncWatchlist(watchlistRowsForFilter())
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 1280, 800)
	settle(tt)

	if tt.HasText(watchlistSelectHint) {
		t.Fatalf("the page states its selection hint outright; texts %q", tt.Texts())
	}
	if err := tt.Hover("!"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	settle(tt)
	if !tt.HasText(watchlistSelectHint) {
		t.Fatalf("the help mark does not show the hint; texts %q", tt.Texts())
	}
}

// TestTheWatchlistAddTakesACodeAndAChosenGroup checks the add dialog: it
// asks for no name, which the securities master gives the stock, and the
// group is chosen from the list of groups rather than typed.
func TestTheWatchlistAddTakesACodeAndAChosenGroup(t *testing.T) {
	svc := newAsyncWatchlist(watchlistRowsForFilter())
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("添加自选股"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if _, ok := tt.AccessNamed("名称输入"); ok {
		t.Fatal("the add dialog asks for a name the securities master already knows")
	}
	if err := tt.Click("分组选择"); err != nil {
		t.Fatalf("the group of the add dialog is not a select: %v", err)
	}
	settle(tt)
	if err := tt.Click("成长"); err != nil {
		t.Fatalf("the select does not offer the groups of the page: %v", err)
	}
	settle(tt)
	if err := tt.Focus("股票代码"); err != nil {
		t.Fatal(err)
	}
	tt.Type("600519")
	if err := tt.Click("添加"); err != nil {
		t.Fatal(err)
	}
	waitForWrite(t, svc, tt)

	svc.mu.Lock()
	added := append([]watchlist.WatchlistStock(nil), svc.added...)
	svc.mu.Unlock()
	if len(added) != 1 || added[0].Code != "600519" || added[0].Group != "成长" || added[0].Name != "" {
		t.Fatalf("the page sent %+v, want the typed code in the chosen group and no name", added)
	}
}

// TestTheGroupListFiltersTheTable checks that the group filter of the page
// is what the rows are filtered by: a group hides the rows that are not in
// it, and 全部 takes the filter off again.
func TestTheGroupListFiltersTheTable(t *testing.T) {
	svc := newAsyncWatchlist(watchlistRowsForFilter())
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("分组筛选"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("成长"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("贵州茅台") || !tt.HasText("宁德时代") {
		t.Fatalf("the filter does not hide the other groups; texts %q", tt.Texts())
	}
	if err := tt.Click("分组筛选"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("全部"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("贵州茅台") {
		t.Fatalf("全部 does not take the filter off; texts %q", tt.Texts())
	}
}

// TestWatchlistRowActionsEditAndDelete checks the operation column: each
// row carries its own edit and delete buttons, so neither needs a selection
// first, and the delete asks before it removes the stock.
func TestWatchlistRowActionsEditAndDelete(t *testing.T) {
	svc := newAsyncWatchlist(watchlistRowsForFilter())
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("编辑 000001"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText(watchlistEditHint) || !tt.HasText("未选中行") {
		t.Fatalf("the row edit opened without a selection, or the dialog is missing; texts %q", tt.Texts())
	}
	if err := tt.Focus("编辑备注"); err != nil {
		t.Fatal(err)
	}
	tt.Type("新备注")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	waitForWrite(t, svc, tt)
	waitForWrite(t, svc, tt) // the note and the group are two writes
	svc.mu.Lock()
	note, group := svc.notes["000001"], svc.groups["000001"]
	svc.mu.Unlock()
	if note != "新备注" || group != "核心" {
		t.Fatalf("the row edit saved %q / %q, want 新备注 / 核心", note, group)
	}

	if err := tt.Click("删除 300750"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("将 300750 从自选股中移除") {
		t.Fatalf("the row delete did not name the stock; texts %q", tt.Texts())
	}
	if err := tt.Click("确认移除"); err != nil {
		t.Fatal(err)
	}
	waitForWrite(t, svc, tt)
	if codes := svc.removedCodes(); len(codes) != 1 || codes[0] != "300750" {
		t.Fatalf("the page removed %q, want [300750]", codes)
	}
	if !tt.HasText("已移除 300750") {
		t.Fatalf("the page did not report the removal; texts %q", tt.Texts())
	}
}

// TestWatchlistStockCellsOpenTheDetailPage checks that a click on the code
// or the name of a row opens that stock's detail page, while a Cmd-click
// only chooses the row for a batch action.
func TestWatchlistStockCellsOpenTheDetailPage(t *testing.T) {
	svc := newAsyncWatchlist(watchlistRowsForFilter())
	var routes []string
	navigate := func(path string) { routes = append(routes, path) }
	tt := ui.NewTester(func() { WatchlistPageWithNavigate(svc, navigate)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("600519"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("平安银行"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(routes) != 2 || routes[0] != "/stock/600519" || routes[1] != "/stock/000001" {
		t.Fatalf("the stock cells went to %q, want the two detail routes", routes)
	}

	tt.HoldModifiers(ui.Cmd)
	if err := tt.Click("300750"); err != nil {
		t.Fatal(err)
	}
	tt.HoldModifiers(0)
	settle(tt)
	if len(routes) != 2 {
		t.Fatalf("a Cmd-click also opened a detail page: %q", routes)
	}
	if !tt.HasText("已选中 2 只") {
		t.Fatalf("the Cmd-click did not add the row to the selection; texts %q", tt.Texts())
	}
}

// TestTheGroupDialogFiltersTheTable checks that choosing a group in the
// management dialog filters the table and closes the dialog again.
func TestTheGroupDialogFiltersTheTable(t *testing.T) {
	svc := newAsyncWatchlist(watchlistRowsForFilter())
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("管理分组 (3)"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("成长"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText(watchlistGroupHint) {
		t.Fatalf("choosing a group left the dialog open; texts %q", tt.Texts())
	}
	if tt.HasText("贵州茅台") || !tt.HasText("宁德时代") {
		t.Fatalf("the chosen group did not filter the table; texts %q", tt.Texts())
	}
	if err := tt.Click("分组筛选"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("全部"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("贵州茅台") {
		t.Fatalf("全部 did not take the filter off; texts %q", tt.Texts())
	}
}

// TestTheWatchlistGroupsAreAnEditableList checks the group dialog: a group
// is created in it, renamed in place, and deleted after a confirmation that
// counts the stocks going with it. The fallback group is on the list and is
// not edited away.
func TestTheWatchlistGroupsAreAnEditableList(t *testing.T) {
	svc := newAsyncWatchlist(watchlistRowsForFilter())
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 1280, 800)
	settle(tt)

	if tt.HasText(watchlistGroupHint) {
		t.Fatalf("the group dialog opens before the user asks; texts %q", tt.Texts())
	}
	if err := tt.Click("管理分组 (3)"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("默认分组") || !tt.HasText("3 个分组") || !tt.HasText(watchlistGroupHint) {
		t.Fatalf("the dialog does not hold the fallback group with the groups of the rows; texts %q", tt.Texts())
	}

	// A group is built in the dialog, before any stock is in it.
	if err := tt.Focus("新建分组"); err != nil {
		t.Fatal(err)
	}
	tt.Type("长线")
	if err := tt.Click("新建"); err != nil {
		t.Fatal(err)
	}
	waitForWrite(t, svc, tt)
	created, _, _ := svc.groupOps()
	if len(created) != 1 || created[0] != "长线" {
		t.Fatalf("the page asked to create %v, want [长线]", created)
	}
	if !tt.HasText("已新建分组 长线") || !tt.HasText("4 个分组") {
		t.Fatalf("the new group is not in the dialog; texts %q", tt.Texts())
	}

	// The rename opens in the row of the group, holding its name.
	if err := tt.Click("重命名分组 长线"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Focus("重命名分组"); err != nil {
		t.Fatal(err)
	}
	tt.Type("观察")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	waitForWrite(t, svc, tt)
	_, renamed, _ := svc.groupOps()
	if len(renamed) != 1 || renamed[0][0] != "长线" || renamed[0][1] != "长线观察" {
		t.Fatalf("the page asked to rename %v, want [长线 长线观察]", renamed)
	}
	if !tt.HasText("已重命名为 长线观察") {
		t.Fatalf("the page does not report the rename; texts %q", tt.Texts())
	}

	// Deleting an empty group says so before it goes.
	if err := tt.Click("删除分组 长线观察"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("还没有自选股在这个分组里") {
		t.Fatalf("the confirmation does not count the stocks of an empty group; texts %q", tt.Texts())
	}
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err)
	}
	waitForWrite(t, svc, tt)
	_, _, deleted := svc.groupOps()
	if len(deleted) != 1 || deleted[0] != "长线观察" {
		t.Fatalf("the page asked to delete %v, want [长线观察]", deleted)
	}
	if !tt.HasText("已删除分组 长线观察") {
		t.Fatalf("the page does not report the delete; texts %q", tt.Texts())
	}

	// Deleting a group with stocks in it counts them first, and the
	// toast says where they went. The dialog closed for the confirmation,
	// so it is opened again.
	if err := tt.Click("管理分组 (3)"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("删除分组 核心"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("中有 2 只自选股") {
		t.Fatalf("the confirmation does not count the stocks of the group; texts %q", tt.Texts())
	}
	if err := tt.Click("确认删除"); err != nil {
		t.Fatal(err)
	}
	waitForWrite(t, svc, tt)
	if !tt.HasText("已删除分组 核心，2 只自选股移入 default") {
		t.Fatalf("the page does not say what the delete did; texts %q", tt.Texts())
	}
}

// watchlistRowsForViews holds stocks with the figures a card shows: the
// price and the move, the secondary figures, the date and a note.
func watchlistRowsForViews() PageData {
	return PageData{
		Title: "自选股",
		Columns: []PageColumn{
			{"code", "代码"}, {"name", "名称"}, {"group", "分组"},
			{"price", "现价"}, {"change", "涨跌幅"},
			{"amount", "成交额（万元）"}, {"cap", "流通市值（亿元）"},
			{"added", "加入时间"}, {"note", "备注"}, {"op", "操作"},
		},
		Rows: []PageRow{
			{Cells: map[string]string{
				"code": "600519", "name": "贵州茅台", "group": "核心",
				"price": "1688.50", "change": "+1.25%",
				"amount": "12345.60", "cap": "21000.50",
				"added": "2026-12-01", "note": "长线观察",
			}},
			{Cells: map[string]string{
				"code": "000001", "name": "平安银行", "group": "成长",
				"price": "11.20", "change": "-0.80%",
				"amount": "3456.78", "cap": "2100.00",
				"added": "2026-12-02", "note": "",
			}},
		},
	}
}

// TestTheWatchlistSwitchesBetweenTableAndCardViews checks the 视图切换:
// the table is the default, the card view shows the same rows with their
// figures and notes, and switching back restores the table.
func TestTheWatchlistSwitchesBetweenTableAndCardViews(t *testing.T) {
	svc := newAsyncWatchlist(watchlistRowsForViews())
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 1280, 800)
	settle(tt)

	if !tt.HasText("共 2 行") || tt.HasText("备注：长线观察") {
		t.Fatalf("the page did not open in the table view; texts %q", tt.Texts())
	}
	if err := tt.Click("卡片"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("共 2 只") || !tt.HasText("备注：长线观察") || !tt.HasText("成交额 12345.60 万元 · 流通市值 21000.50 亿元") {
		t.Fatalf("the card view is missing a stock's figures or note; texts %q", tt.Texts())
	}
	if tt.HasText("共 2 行") {
		t.Fatalf("the table is still shown in the card view; texts %q", tt.Texts())
	}

	// The card's selection feeds the same batch removal as the table's.
	if err := tt.Click("选择 600519"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("已选中 1 只") || !tt.HasText("移除选中 (1)") {
		t.Fatalf("the card did not add the stock to the selection; texts %q", tt.Texts())
	}

	// Editing and deleting stay on each card, without a selection first.
	if err := tt.Click("编辑 000001"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText(watchlistEditHint) {
		t.Fatalf("the card's edit button did not open the editor; texts %q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("删除 000001"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("将 000001 从自选股中移除") {
		t.Fatalf("the card's delete button did not ask first; texts %q", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if err := tt.Click("表格"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("共 2 行") || tt.HasText("备注：长线观察") {
		t.Fatalf("switching back did not restore the table; texts %q", tt.Texts())
	}
	if !tt.HasText("已选中 1 只") {
		t.Fatalf("switching views lost the selection; texts %q", tt.Texts())
	}
}

// TestTheWatchlistCardsFollowTheFilterAndOpenTheStock checks that the card
// view obeys the group filter and that a click on a card's name opens the
// stock's detail page.
func TestTheWatchlistCardsFollowTheFilterAndOpenTheStock(t *testing.T) {
	svc := newAsyncWatchlist(watchlistRowsForViews())
	var routes []string
	navigate := func(path string) { routes = append(routes, path) }
	tt := ui.NewTester(func() { WatchlistPageWithNavigate(svc, navigate)("") }, 1280, 800)
	settle(tt)
	if err := tt.Click("卡片"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	if err := tt.Click("分组筛选"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("成长"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("贵州茅台") || !tt.HasText("平安银行") {
		t.Fatalf("the group filter did not apply to the cards; texts %q", tt.Texts())
	}
	if err := tt.Click("分组筛选"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("全部"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("贵州茅台"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(routes) != 1 || routes[0] != "/stock/600519" {
		t.Fatalf("the card name went to %q, want [/stock/600519]", routes)
	}
}
