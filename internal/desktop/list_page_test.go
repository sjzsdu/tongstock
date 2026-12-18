package desktop

import (
	"context"
	"errors"
	"runtime"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// listPageView is the view of a list page of the shell: the page of the
// shell is built without the code of a route.
func listPageView(page shell.Page) func() { return func() { page("") } }

func selectionPageData() PageData {
	return PageData{
		Title:    "信号筛选 / 选股结果",
		Columns:  []PageColumn{{"rank", "排名"}, {"code", "代码"}, {"action", "动作"}, {"score", "得分"}},
		DataDate: "2026-12-17",
		Status:   "succeeded",
		Rows: []PageRow{
			{Cells: map[string]string{"rank": "1", "code": "600519", "action": "buy", "score": "86.5"}},
			{Cells: map[string]string{"rank": "2", "code": "000001", "action": "watch", "score": "72.0"}},
		},
	}
}

func TestTheListPageShowsTheColumnsTheRowsAndTheDataDate(t *testing.T) {
	svc := &fakePages{page: samplePage()}
	tt := ui.NewTester(listPageView(ListPage(svc, PageMethods, nil)), 1280, 800)
	settle(tt)

	for _, want := range []string{
		"我的选股方法", "数据日期 2026-12-16", "刷新",
		"ID", "名称", "状态", "均线突破", "verified", "放量回踩",
	} {
		if !tt.HasText(want) {
			t.Errorf("the page does not show %q; texts %q", want, tt.Texts())
		}
	}
}

func TestTheListPageShowsTheDataStatusBesideTheDataDate(t *testing.T) {
	svc := &fakePages{page: selectionPageData()}
	tt := ui.NewTester(listPageView(ListPage(svc, PageSelection, nil)), 1280, 800)
	settle(tt)

	if !tt.HasText("数据日期 2026-12-17 · 状态 succeeded") {
		t.Fatalf("the page does not show the status; texts %q", tt.Texts())
	}
}

func TestTheListPageShowsTheEmptyNote(t *testing.T) {
	svc := &fakePages{page: PageData{
		Title:   "自选股",
		Columns: []PageColumn{{"code", "代码"}},
		Note:    "自选股为空。可在 CLI 中执行 `tongstock watchlist add` 添加。",
	}}
	tt := ui.NewTester(listPageView(ListPage(svc, PageWatchlist, nil)), 1280, 800)
	settle(tt)

	if !tt.HasText("自选股为空。可在 CLI 中执行 `tongstock watchlist add` 添加。") {
		t.Fatalf("the empty note is missing; texts %q", tt.Texts())
	}
}

func TestTheListPageShowsTheErrorWithARetry(t *testing.T) {
	svc := &fakePages{pageErr: errors.New("读取方法列表失败：内核不可用")}
	tt := ui.NewTester(listPageView(ListPage(svc, PageMethods, nil)), 1280, 800)
	settle(tt)

	if !tt.HasText("读取方法列表失败：内核不可用") {
		t.Fatalf("the error state is missing; texts %q", tt.Texts())
	}
	if !tt.HasText("重试") {
		t.Fatalf("the retry button is missing; texts %q", tt.Texts())
	}
}

// blockedPages holds the read of a page back until the test releases it,
// so the loading state can be seen before the data arrives.
type blockedPages struct {
	release chan struct{}
	page    PageData
}

func (f *blockedPages) Page(context.Context, string) (PageData, error) {
	<-f.release
	return f.page, nil
}

// skeletonRows counts the rows of the table skeleton in the access tree:
// the skeleton names its rows by role, so the structure is visible to
// assistive technology and to the test.
func skeletonRows(tt *ui.Tester) int {
	n := 0
	for _, node := range tt.Access().Nodes {
		if node.Role == ui.RoleRow {
			n++
		}
	}
	return n
}

func TestTheListPageShowsTheTableSkeletonWhileLoading(t *testing.T) {
	blocked := &blockedPages{release: make(chan struct{}), page: samplePage()}
	tt := ui.NewTester(listPageView(ListPage(blocked, PageMethods, nil)), 1280, 800)

	// A few frames before the read returns: the skeleton of the table
	// shows — a header row above four gray rows — not the data.
	for i := 0; i < 5; i++ {
		runtime.Gosched()
		tt.Frame()
	}
	if !tt.HasText("正在加载…") {
		t.Fatalf("the loading state is missing; texts %q", tt.Texts())
	}
	if got := skeletonRows(tt); got != 5 {
		t.Fatalf("the skeleton has %d rows, want 5 (header + 4)", got)
	}
	if tt.HasText("均线突破") {
		t.Fatalf("the rows show before the read returns; texts %q", tt.Texts())
	}

	close(blocked.release)
	settle(tt)
	if !tt.HasText("均线突破") {
		t.Fatalf("the rows are missing after the read returns; texts %q", tt.Texts())
	}
	if tt.HasText("正在加载…") {
		t.Fatalf("the skeleton stays after the read returns; texts %q", tt.Texts())
	}
	if got := skeletonRows(tt); got != 0 {
		t.Fatalf("the skeleton stays after the read returns: %d rows", got)
	}
}

func TestTheListPageHidesTheNarrowColumnOfAWatchlist(t *testing.T) {
	page := watchlistPage()
	page.Columns = []PageColumn{{"code", "代码"}, {"name", "名称"}, {"added", "加入时间"}}
	page.Rows = []PageRow{{Cells: map[string]string{"code": "600519", "name": "贵州茅台", "added": "2026-12-01"}}}
	svc := &fakePages{page: page}

	tt := ui.NewTester(listPageView(ListPage(svc, PageWatchlist, nil)), 1280, 800)
	settle(tt)
	if !tt.HasText("加入时间") {
		t.Fatalf("the wide window hides no column; texts %q", tt.Texts())
	}

	tt.Resize(shell.NarrowWidth-40, 800)
	settle(tt)
	if tt.HasText("加入时间") {
		t.Fatalf("the narrow window keeps the 加入时间 column; texts %q", tt.Texts())
	}
	if !tt.HasText("贵州茅台") {
		t.Fatalf("the narrow window lost the rows; texts %q", tt.Texts())
	}
}

func TestNarrowHiddenColumnsFollowTheStateMatrix(t *testing.T) {
	cases := []struct {
		pageID string
		want   string
	}{
		{PageMethods, "updated"},
		{PageParadigms, "updated"},
		{PageSelection, "date"},
		{PageWatchlist, "added"},
		{PageBlocks, "desc"},
	}
	for _, c := range cases {
		if got := narrowHiddenColumn(c.pageID); got != c.want {
			t.Errorf("narrowHiddenColumn(%q) = %q, want %q", c.pageID, got, c.want)
		}
	}
}

func TestARowOfTheSelectionPageGoesToTheDetailPageOfTheStock(t *testing.T) {
	svc := &fakePages{page: selectionPageData()}
	var path string
	tt := ui.NewTester(listPageView(ListPage(svc, PageSelection, func(p string) { path = p })), 1280, 800)
	settle(tt)

	if err := tt.Click("600519"); err != nil {
		t.Fatal(err)
	}
	if path != "/stock/600519" {
		t.Fatalf("the row went to %q, want %q", path, "/stock/600519")
	}
}

func TestAMethodRowDoesNotDrillDown(t *testing.T) {
	svc := &fakePages{page: samplePage()}
	var path string
	tt := ui.NewTester(listPageView(ListPage(svc, PageMethods, func(p string) { path = p })), 1280, 800)
	settle(tt)

	// A method has no stock behind it: until a method-detail route
	// exists, its row does not drill into the detail page of a stock.
	// The click may land on the plain text of a cell, but no row takes
	// it, so no route follows.
	if err := tt.Click("均线突破"); err != nil {
		t.Fatal(err)
	}
	if path != "" {
		t.Fatalf("the method row went to %q, want no drill-down", path)
	}
}

func TestTheWatchlistRowsOfTheShellGoToTheDetailPage(t *testing.T) {
	svc := &fakeShellService{stock: sampleStock(), pages: &fakePages{page: watchlistPage()}}
	sh := shell.New(shell.Options{})
	MountShellPages(sh, svc, &fakeOpener{})
	MountListPages(sh, svc)
	tt := ui.NewTester(sh.View(), 1280, 800)
	settle(tt)

	sh.Navigate(shell.RouteWatchlist)
	settle(tt)
	if tt.HasText("页面内容尚未接入。") {
		t.Fatalf("the placeholder is still there; texts %q", tt.Texts())
	}

	if err := tt.Click("600519"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := sh.Router().Path(); got != "/stock/600519" {
		t.Fatalf("the row went to %q, want %q", got, "/stock/600519")
	}
	if !tt.HasText("贵州茅台") {
		t.Fatalf("the detail page did not show; texts %q", tt.Texts())
	}
}
