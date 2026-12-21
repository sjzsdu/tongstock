package desktop

import (
	"errors"
	"testing"
	"time"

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

func TestTheHeaderLinesUpWithTheRows(t *testing.T) {
	svc := &fakePages{page: samplePage()}
	tt := ui.NewTester(listPageView(ListPage(svc, PageMethods, nil)), 1280, 800)
	settle(tt)

	assertColumnsLineUp(t, tt, [][2]string{{"ID", "m1"}, {"名称", "均线突破"}, {"状态", "verified"}})
}

func TestTheHeaderKeepsItsColumnsInANarrowWindow(t *testing.T) {
	page := watchlistPage()
	page.Columns = []PageColumn{{"code", "代码"}, {"name", "名称"}, {"added", "加入时间"}}
	page.Rows = []PageRow{{Cells: map[string]string{"code": "600519", "name": "贵州茅台", "added": "2026-12-01"}}}
	svc := &fakePages{page: page}

	tt := ui.NewTester(listPageView(ListPage(svc, PageWatchlist, nil)), shell.NarrowWidth-40, 800)
	settle(tt)

	if tt.HasText("加入时间") {
		t.Fatalf("the narrow window keeps the 加入时间 column; texts %q", tt.Texts())
	}
	assertColumnsLineUp(t, tt, [][2]string{{"代码", "600519"}, {"名称", "贵州茅台"}})
}

func TestALongNameShowsItsWholeValueOnHover(t *testing.T) {
	long := "均线突破与放量回踩组合的极长方法名称，用于验证表格截断后悬停显示全文"
	page := samplePage()
	page.Rows[0].Cells["name"] = long
	svc := &fakePages{page: page}
	tt := ui.NewTester(listPageView(ListPage(svc, PageMethods, nil)), 1280, 800)
	settle(tt)

	if got := countText(tt.Texts(), long); got != 1 {
		t.Fatalf("the page shows the long name %d times before the hover, want 1", got)
	}
	if err := tt.Hover(long); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	settle(tt)

	if got := countText(tt.Texts(), long); got != 2 {
		t.Fatalf("the hover shows the long name %d times, want the cell and its tooltip", got)
	}
}

// assertColumnsLineUp checks that every header label and the value under
// it belong to the same column: the value lies in the band of the header
// and under it, which is what keeps a table readable (WAN-453).
func assertColumnsLineUp(t *testing.T, tt *ui.Tester, pairs [][2]string) {
	t.Helper()
	for _, pair := range pairs {
		header, ok := tt.Find(pair[0])
		if !ok {
			t.Fatalf("the header does not show %q; texts %q", pair[0], tt.Texts())
		}
		cell, ok := tt.Find(pair[1])
		if !ok {
			t.Fatalf("the rows do not show %q; texts %q", pair[1], tt.Texts())
		}
		if cell.X < header.X || cell.X > header.X+header.W {
			t.Errorf("the %q value starts at %.1f, outside its column %.1f..%.1f", pair[0], cell.X, header.X, header.X+header.W)
		}
		if cell.Y < header.Y {
			t.Errorf("the %q value is above its header", pair[0])
		}
	}
}

// countText counts the texts that are want, whole.
func countText(texts []string, want string) int {
	n := 0
	for _, s := range texts {
		if s == want {
			n++
		}
	}
	return n
}

func TestTheListPageShowsTheColumnsTheRows(t *testing.T) {
	svc := &fakePages{page: samplePage()}
	tt := ui.NewTester(listPageView(ListPage(svc, PageMethods, nil)), 1280, 800)
	settle(tt)

	for _, want := range []string{
		"我的选股方法",
		"ID", "名称", "状态", "均线突破", "verified", "放量回踩",
	} {
		if !tt.HasText(want) {
			t.Errorf("the page does not show %q; texts %q", want, tt.Texts())
		}
	}
	// The date and status of the data belong to the shell's top bar now,
	// once for every page, and so does the refresh of it: the head of a
	// page says them no more, and the rows follow the shell's data on
	// their own.
	if tt.HasText("数据日期") || tt.HasText("状态 succeeded") || tt.HasText("刷新") {
		t.Errorf("the page still shows the data date, the status or a refresh button; texts %q", tt.Texts())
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

func TestARowOfTheMethodsPageGoesToTheDetailRouteOfItsID(t *testing.T) {
	svc := &fakePages{page: samplePage()}
	var path string
	tt := ui.NewTester(listPageView(ListPage(svc, PageMethods, func(p string) { path = p })), 1280, 800)
	settle(tt)

	// The cell that names the stock is the one that opens it: the ID of
	// the method.
	if err := tt.Click("m1"); err != nil {
		t.Fatal(err)
	}
	if path != "/stock/m1" {
		t.Fatalf("the row went to %q, want %q", path, "/stock/m1")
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
