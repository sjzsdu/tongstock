package desktop

import (
	"context"
	"runtime"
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
		writes:    make(chan struct{}, 16),
	}
}

func (f *asyncWatchlist) Page(ctx context.Context, id string) (PageData, error) {
	f.mu.Lock()
	f.pageCalls++
	f.mu.Unlock()
	return f.fakePages.Page(ctx, id)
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
			{"code", "代码"}, {"name", "名称"}, {"group", "分组"}, {"note", "备注"}, {"price", "现价"},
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

	// The group chip hides the chosen rows; the selection stays intact.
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
	if !tt.HasText("编辑选中行") {
		t.Fatalf("the editor does not show for one chosen row; texts %q", tt.Texts())
	}
	if err := tt.Focus("编辑备注"); err != nil {
		t.Fatal(err)
	}
	tt.Type("原备注")
	if err := tt.Focus("编辑分组"); err != nil {
		t.Fatal(err)
	}
	tt.Type("新分组")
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
	if note != "原备注" || group != "核心新分组" {
		t.Errorf("the page saved %q / %q, want the snapshot 原备注 / 核心新分组", note, group)
	}
	if !tt.HasText("已更新 600519") {
		t.Fatalf("the page did not report the edit; texts %q", tt.Texts())
	}
}

// TestWatchlistEditAreaNeedsExactlyOneRow checks that the editor shows for
// exactly one chosen row and goes away when the selection is cleared or
// holds another count.
func TestWatchlistEditAreaNeedsExactlyOneRow(t *testing.T) {
	svc := newAsyncWatchlist(watchlistRowsForFilter())
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 1280, 800)
	settle(tt)

	if tt.HasText("编辑选中行") {
		t.Fatalf("the editor shows without a selection; texts %q", tt.Texts())
	}
	if err := tt.Click("600519"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("编辑选中行") {
		t.Fatalf("the editor does not show for one chosen row; texts %q", tt.Texts())
	}
	if err := tt.Focus("编辑备注"); err != nil {
		t.Fatal(err)
	}

	tt.HoldModifiers(ui.Cmd)
	if err := tt.Click("000001"); err != nil {
		t.Fatal(err)
	}
	tt.HoldModifiers(0)
	settle(tt)
	if tt.HasText("编辑选中行") {
		t.Fatalf("the editor stays for two chosen rows; texts %q", tt.Texts())
	}
	if err := tt.Click("清除选择"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("未选中行") {
		t.Fatalf("the clear button did not clear the selection; texts %q", tt.Texts())
	}

	if err := tt.Click("600519"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("编辑选中行") {
		t.Fatalf("cancel did not close the editor; texts %q", tt.Texts())
	}
}

// TestWatchlistPageScrollsToTheEditorAtNarrowHeight checks that the header
// stays put and the body scrolls at 960x640, so the editor is reachable.
func TestWatchlistPageScrollsToTheEditorAtNarrowHeight(t *testing.T) {
	svc := newAsyncWatchlist(watchlistRowsForFilter())
	tt := ui.NewTester(func() { WatchlistPage(svc)("") }, 960, 640)
	settle(tt)

	if err := tt.Click("600519"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	headerBefore, ok := tt.Find("自选股")
	if !ok {
		t.Fatal("the header is not on the page")
	}
	editorBefore, ok := tt.Find("编辑选中行")
	if !ok {
		t.Fatal("the editor is not on the page")
	}
	tt.Scroll(ui.Point{X: 480, Y: 320}, 0, 800)
	settle(tt)
	headerAfter, ok := tt.Find("自选股")
	if !ok || headerAfter != headerBefore {
		t.Fatalf("the header scrolled with the body: before %v after %v (found=%v)", headerBefore, headerAfter, ok)
	}
	editorAfter, ok := tt.Find("编辑选中行")
	if !ok || editorAfter.Y >= editorBefore.Y {
		t.Fatalf("the body did not scroll: editor before %v after %v (found=%v)", editorBefore, editorAfter, ok)
	}
	if editorAfter.Y+editorAfter.H <= 0 || editorAfter.Y >= 640 {
		t.Fatalf("the editor is not reachable in the window: %v", editorAfter)
	}
	save, ok := tt.Find("保存")
	if !ok || save.Y+save.H <= 0 || save.Y >= 640 {
		t.Fatalf("the editor save button is not reachable in the window: %v (found=%v)", save, ok)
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
	if err := tt.Hover("?"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	settle(tt)
	if !tt.HasText(watchlistSelectHint) {
		t.Fatalf("the help mark does not show the hint; texts %q", tt.Texts())
	}
}
