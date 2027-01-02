package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// scorePage is a read model whose rows carry a number and a date, so that
// the table has a column of each kind to sort by.
func scorePage() PageData {
	return PageData{
		Title:   "得分",
		Columns: []PageColumn{{"code", "代码"}, {"score", "得分"}, {"date", "日期"}},
		Rows: []PageRow{
			{Cells: map[string]string{"code": "AAA", "score": "100", "date": "2026-12-03"}},
			{Cells: map[string]string{"code": "BBB", "score": "9", "date": "2026-01-15"}},
			{Cells: map[string]string{"code": "CCC", "score": "10", "date": "2026-06-20"}},
		},
	}
}

// TestTheTableSortsByANumberColumn clicks the header of a number column:
// the rows follow the numbers, not the text — 9 comes before 10, which the
// text would put after 100.
func TestTheTableSortsByANumberColumn(t *testing.T) {
	svc := &fakePages{page: scorePage()}
	tt := ui.NewTester(listPageView(ListPage(svc, PageMethods, nil)), 1280, 800)
	settle(tt)

	if err := tt.Click("得分"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	assertRowsAreInOrder(t, tt, "BBB", "CCC", "AAA")

	// Another click reverses the order.
	if err := tt.Click("得分"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	assertRowsAreInOrder(t, tt, "AAA", "CCC", "BBB")
}

// TestTheTableSortsByADateColumn clicks the header of a date column: the
// rows follow the days.
func TestTheTableSortsByADateColumn(t *testing.T) {
	svc := &fakePages{page: scorePage()}
	tt := ui.NewTester(listPageView(ListPage(svc, PageMethods, nil)), 1280, 800)
	settle(tt)

	if err := tt.Click("日期"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	assertRowsAreInOrder(t, tt, "BBB", "CCC", "AAA")
}

// TestANumberThatIsNotThereSortsLast checks the rule the columns of
// numbers and of dates follow: what is not a number or a date comes after
// what is.
func TestANumberThatIsNotThereSortsLast(t *testing.T) {
	if got := compareNumber("—", "10"); got <= 0 {
		t.Errorf("compareNumber(%q, %q) = %d, want the dash after the number", "—", "10", got)
	}
	if got := compareDate("—", "2026-12-03"); got <= 0 {
		t.Errorf("compareDate(%q, %q) = %d, want the dash after the date", "—", "2026-12-03", got)
	}
	if got := compareNumber("-1.5%", "2.25%"); got >= 0 {
		t.Errorf("compareNumber(%q, %q) = %d, want the fall before the rise", "-1.5%", "2.25%", got)
	}
}

// TestTheTableSortsTheDatesAsDays checks that the dates of a column
// compare as days and not as the text they are written in.
func TestTheTableSortsTheDatesAsDays(t *testing.T) {
	if got := compareDate("2026-01-15", "2026-12-03"); got >= 0 {
		t.Errorf("compareDate(%q, %q) = %d, want the earlier day first", "2026-01-15", "2026-12-03", got)
	}
	if got := compareDate("2026-12-03 09:30", "2026-12-03"); got <= 0 {
		t.Errorf("compareDate(%q, %q) = %d, want the minute after the day", "2026-12-03 09:30", "2026-12-03", got)
	}
}

// TestTheReviewColumnsTakeTheColourOfTheirDirection checks that every move
// against the added price — the latest change, the highest gain, the largest
// drawdown and the forward-day columns — is written in 涨红跌绿, while the
// prices and the code keep the neutral face.
func TestTheReviewColumnsTakeTheColourOfTheirDirection(t *testing.T) {
	for _, key := range []string{"latest_pct", "maxgain", "maxdd", "d1", "d3", "d20"} {
		if !isDirectionColumn(key) {
			t.Errorf("isDirectionColumn(%q) = false, want the column coloured by its direction", key)
		}
	}
	for _, key := range []string{"code", "name", "added_price", "latest", "op"} {
		if isDirectionColumn(key) {
			t.Errorf("isDirectionColumn(%q) = true, want a neutral column", key)
		}
	}
}

// TestTheFlatChangeIsNeutral checks that a value that did not move is not
// painted as a rise: the number decides the direction, not the sign in
// front of it.
func TestTheFlatChangeIsNeutral(t *testing.T) {
	cases := map[string]string{
		"+0.00%": "flat", "-0.00%": "flat", "0": "flat",
		"—": "flat", "": "flat",
		"+1.23%": "up", "1.2万": "up", "-1.23%": "down",
	}
	for value, want := range cases {
		got := deskChangeColor(value)
		switch want {
		case "flat":
			if got != shell.PriceFlat {
				t.Errorf("deskChangeColor(%q) = %v, want the neutral colour", value, got)
			}
		case "up":
			if got != shell.PriceUp {
				t.Errorf("deskChangeColor(%q) = %v, want the rise colour", value, got)
			}
		case "down":
			if got != shell.PriceDown {
				t.Errorf("deskChangeColor(%q) = %v, want the fall colour", value, got)
			}
		}
	}
}

// TestTheTableSortsWanByItsValue checks that a number written with a 万
// suffix sorts as the value it names, not as the digits before the suffix.
func TestTheTableSortsWanByItsValue(t *testing.T) {
	if got := compareNumber("1.2万", "9000"); got <= 0 {
		t.Errorf("compareNumber(1.2万, 9000) = %d, want 12000 after 9000", got)
	}
	if got := compareNumber("1.2亿", "1.2万"); got <= 0 {
		t.Errorf("compareNumber(1.2亿, 1.2万) = %d, want the 亿 after the 万", got)
	}

	page := PageData{
		Title:   "涨跌",
		Columns: []PageColumn{{"code", "代码"}, {"change", "涨跌幅"}},
		Rows: []PageRow{
			{Cells: map[string]string{"code": "AAA", "change": "9000"}},
			{Cells: map[string]string{"code": "BBB", "change": "1.2万"}},
			{Cells: map[string]string{"code": "CCC", "change": "5000"}},
		},
	}
	tt := ui.NewTester(listPageView(ListPage(&fakePages{page: page}, PageMethods, nil)), 1280, 800)
	settle(tt)
	if err := tt.Click("涨跌幅"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	assertRowsAreInOrder(t, tt, "CCC", "AAA", "BBB")
}

// TestTheTableKeepsTheNarrowColumnHidden checks that the column the page
// hides in a narrow window is gone, and that the rows stay.
func TestTheTableKeepsTheNarrowColumnHidden(t *testing.T) {
	page := PageData{
		Title:   "自选股",
		Columns: []PageColumn{{"code", "代码"}, {"name", "名称"}, {"added", "加入时间"}},
		Rows: []PageRow{
			{Cells: map[string]string{"code": "600519", "name": "贵州茅台", "added": "2026-12-01"}},
		},
	}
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

// TestTheTableCountsItsRows checks the line under the table.
func TestTheTableCountsItsRows(t *testing.T) {
	svc := &fakePages{page: scorePage()}
	tt := ui.NewTester(listPageView(ListPage(svc, PageMethods, nil)), 1280, 800)
	settle(tt)

	if !tt.HasText("共 3 行") {
		t.Fatalf("the table does not count its rows; texts %q", tt.Texts())
	}
}

// TestTheTableShowsItsEmptyState checks what the table shows when the
// read model has no rows.
func TestTheTableShowsItsEmptyState(t *testing.T) {
	svc := &fakePages{page: PageData{
		Title:   "自选股",
		Columns: []PageColumn{{"code", "代码"}},
		Note:    "自选股为空。",
	}}
	tt := ui.NewTester(listPageView(ListPage(svc, PageWatchlist, nil)), 1280, 800)
	settle(tt)

	if !tt.HasText("没有数据") || !tt.HasText("自选股为空。") {
		t.Fatalf("the empty state is missing; texts %q", tt.Texts())
	}
	if tt.HasText("共 0 行") {
		t.Log("the table counts its empty rows as well")
	}
}

// TestTheStockShortNameColumnIsNarrow checks that the 名称 / 简称 column of
// a stock table is sized for a four-Hanzi short name, while a 名称 column
// of methods, pools or tasks keeps the wider shared width.
func TestTheStockShortNameColumnIsNarrow(t *testing.T) {
	stockTables := []struct {
		pageID string
		cols   []PageColumn
	}{
		{PageWatchlist, watchlistColumns},
		{PageHistory, historyColumns},
		{PageUniverse, universeColumns},
		{PageBlocksMembers, blockMemberColumns},
		{PagePoolMembers, poolMemberColumns},
		{PageSelection, signalScreenColumns},
		{"review", []PageColumn{{"code", "代码"}, {"name", "名称"}, {"note", "来源 / 备注"}}},
		{"", []PageColumn{{"code", "代码"}, {"name", "名称"}, {"qty", "数量"}}},
	}
	for _, tc := range stockTables {
		for _, col := range deskTableColumns(tc.pageID, tc.cols) {
			if col.ID != "name" {
				continue
			}
			if col.Width != stockNameColumnWidth {
				t.Errorf("page %q: name column width = %v, want %d", tc.pageID, col.Width, stockNameColumnWidth)
			}
		}
	}

	longTables := [][]PageColumn{
		methodColumns,
		methodExperimentColumns,
		{{"id", "ID"}, {"name", "名称"}, {"desc", "描述"}},
		blockListColumns,
	}
	for _, cols := range longTables {
		for _, col := range deskTableColumns(PageMethods, cols) {
			if col.ID != "name" {
				continue
			}
			if col.Width != float32(listColumnSpecs["name"].width) {
				t.Errorf("long name column width = %v, want %d", col.Width, listColumnSpecs["name"].width)
			}
		}
	}
}

// assertRowsAreInOrder checks that the values show one under the other, in
// the order the page gives them.
func assertRowsAreInOrder(t *testing.T, tt *ui.Tester, values ...string) {
	t.Helper()
	prev := float32(-1)
	for _, value := range values {
		rect, ok := tt.Find(value)
		if !ok {
			t.Fatalf("the table does not show %q; texts %q", value, tt.Texts())
		}
		if rect.Y < prev {
			t.Fatalf("the row %q is above the one before it", value)
		}
		prev = rect.Y
	}
}
