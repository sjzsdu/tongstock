package desktop

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/pkg/stockpool"
)

// fakePoolWrite is the pool service of the writable page: it records both
// writes with the input the page handed it, and can hold a save open so a
// test can look at the page while it runs.
type fakePoolWrite struct {
	mu        sync.Mutex
	page      PageData
	pageCalls int
	detils    map[string]PoolDetail
	saves     []PoolInput
	deletes   []string

	started chan PoolInput
	release chan struct{}
}

func (f *fakePoolWrite) Page(context.Context, string) (PageData, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.pageCalls++
	return f.page, nil
}

func (f *fakePoolWrite) PoolDetail(id string) (PoolDetail, error) {
	if d, ok := f.detils[id]; ok {
		return d, nil
	}
	return poolSampleDetail(), nil
}

func (f *fakePoolWrite) SavePool(in PoolInput) (stockpool.StockPool, error) {
	f.mu.Lock()
	f.saves = append(f.saves, in)
	f.mu.Unlock()
	if f.started != nil {
		f.started <- in
	}
	if f.release != nil {
		<-f.release
	}
	id := in.ID
	if id == "" {
		id = "pool-new"
	}
	return stockpool.StockPool{ID: id, Name: in.Name}, nil
}

func (f *fakePoolWrite) DeletePool(id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deletes = append(f.deletes, id)
	return nil
}

func (f *fakePoolWrite) SearchBlocks(query string) ([]BlockChoice, error) {
	return nil, nil
}

func (f *fakePoolWrite) savedInputs() []PoolInput {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]PoolInput(nil), f.saves...)
}

func (f *fakePoolWrite) deletedIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.deletes...)
}

func (f *fakePoolWrite) reads() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.pageCalls
}

// poolSamplePage is the 股票池 read model with one pool that holds one
// condition: 流通市值 大于 100 亿元.
func poolSamplePage() PageData {
	return PageData{
		Title: "股票池",
		Columns: []PageColumn{
			{"id", "ID"}, {"name", "名称"}, {"desc", "描述"},
			{"filters", "条件数"}, {"updated", "更新时间"},
		},
		Rows: []PageRow{
			{Cells: map[string]string{
				"id": "pool-1", "name": "核心持仓", "desc": "蓝筹",
				"filters": "1", "updated": "2026-12-20",
				"filtersJSON": `[{"field":"marketCap","operator":"gt","value":100}]`,
			}},
		},
	}
}

// poolSampleDetail is the detail view of the sample pool: two stocks of the
// local master match its condition.
func poolSampleDetail() PoolDetail {
	return PoolDetail{
		ID: "pool-1", Name: "核心持仓", Description: "蓝筹",
		UpdatedAt:   time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC),
		FiltersJSON: `[{"field":"marketCap","operator":"gt","value":100}]`,
		Count:       2, LiuCap: 1800, Up: 1, Down: 1, AvgChange: 0.5,
		Members: []PoolMember{
			{Code: "600519", Name: "贵州茅台", Exchange: "sh", Price: 1500, ChangePct: 1.5, TurnoverRate: 0.85, MarketCap: 1500},
			{Code: "000001", Name: "平安银行", Exchange: "sz", Price: 11.2, ChangePct: -0.5, TurnoverRate: 1.2, MarketCap: 300},
		},
	}
}

// openPoolForm opens the dialog a new pool is made in.
func openPoolForm(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("新建股票池"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
}

// typeInto focuses one field of the pool dialog and types into it.
func typeInto(t *testing.T, tt *ui.Tester, label, value string) {
	t.Helper()
	if err := tt.Focus(label); err != nil {
		t.Fatalf("the form has no %q field: %v", label, err)
	}
	tt.Type(value)
}

// clickLabeled clicks one labeled control of the page.
func clickLabeled(t *testing.T, tt *ui.Tester, label string) {
	t.Helper()
	if err := tt.Click(label); err != nil {
		t.Fatalf("no %q to click: %v", label, err)
	}
	settle(tt)
}

// TestThePoolPageSavesInTheBackgroundWithASnapshotOfTheForm types a pool,
// saves it while the write is held open, and checks that the page stays
// usable: the save keeps the values it was started with, the dialog closes
// when it lands and the list is refreshed.
func TestThePoolPageSavesInTheBackgroundWithASnapshotOfTheForm(t *testing.T) {
	svc := &fakePoolWrite{page: poolSamplePage(), started: make(chan PoolInput, 1), release: make(chan struct{})}
	tt := ui.NewTester(func() { PoolPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	openPoolForm(t, tt)
	typeInto(t, tt, "股票池名称", "核心持仓")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}

	select {
	case in := <-svc.started:
		if in.ID != "" || in.Name != "核心持仓" {
			t.Fatalf("the save got %+v", in)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the save never reached the service")
	}

	// The form is still editable, and the buttons are off while it writes.
	typeInto(t, tt, "股票池名称", "改")
	tt.Frame()
	for _, label := range []string{"保存", "取消"} {
		info, ok := tt.AccessNamed(label)
		if !ok {
			t.Fatalf("the form has no %q button; texts %q", label, tt.Texts())
		}
		if !info.Disabled {
			t.Errorf("%q is enabled while the save runs", label)
		}
	}

	before := svc.reads()
	close(svc.release)
	settle(tt)

	saved := svc.savedInputs()
	if len(saved) != 1 || saved[0].ID != "" || saved[0].Name != "核心持仓" {
		t.Fatalf("the saves got %+v, want the values the form had at submit", saved)
	}
	if !tt.HasText("已保存股票池 pool-new（核心持仓）") {
		t.Fatalf("the page does not report the save; texts %q", tt.Texts())
	}
	if svc.reads() <= before {
		t.Fatalf("the list was not refreshed: %d reads before, %d after", before, svc.reads())
	}
	if _, ok := tt.AccessNamed("保存"); ok {
		t.Fatalf("the dialog stays open after the save; texts %q", tt.Texts())
	}
}

// TestThePoolPageBuildsConditionsFromTheEditor checks the condition editor:
// each row is a field, a relation and a value, and saving turns them into
// the filter JSON the pool stores.
func TestThePoolPageBuildsConditionsFromTheEditor(t *testing.T) {
	svc := &fakePoolWrite{page: poolSamplePage()}
	tt := ui.NewTester(func() { PoolPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	openPoolForm(t, tt)
	typeInto(t, tt, "股票池名称", "小盘低价")

	// First row: the default 流通市值 大于, with the value typed in.
	clickLabeled(t, tt, "添加条件")
	typeInto(t, tt, "条件数值 1", "100")

	// Second row: 交易所, with 北交所 turned off.
	clickLabeled(t, tt, "添加条件")
	clickLabeled(t, tt, "条件字段 2")
	clickLabeled(t, tt, "交易所")
	clickLabeled(t, tt, "北交所")

	// Third row: 排除 ST.
	clickLabeled(t, tt, "添加条件")
	clickLabeled(t, tt, "条件字段 3")
	clickLabeled(t, tt, "排除 ST")

	if !tt.HasText("条件：流通市值 > 100 亿元 且 交易所属于 上海、深圳 且 排除 ST 股票") {
		t.Fatalf("the conditions are not read back in Chinese; texts %q", tt.Texts())
	}
	clickLabeled(t, tt, "保存")
	settle(tt)

	saved := svc.savedInputs()
	if len(saved) != 1 {
		t.Fatalf("the page saved %d pools, want 1", len(saved))
	}
	want := `[{"field":"marketCap","operator":"gt","value":100},{"field":"exchange","operator":"in","value":["sh","sz"]},{"field":"excludeST","operator":"eq","value":true}]`
	if saved[0].Filters != want {
		t.Fatalf("the pool saved the filters %s, want %s", saved[0].Filters, want)
	}
}

// TestThePoolPageEditsThePoolOfTheChosenRow opens a pool by a click on its
// row, then 编辑股票池: the dialog shows the pool with its conditions loaded,
// and a save writes the same ID back.
func TestThePoolPageEditsThePoolOfTheChosenRow(t *testing.T) {
	svc := &fakePoolWrite{page: poolSamplePage()}
	tt := ui.NewTester(func() { PoolPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	clickLabeled(t, tt, "核心持仓")
	clickLabeled(t, tt, "编辑股票池")
	if !tt.HasText("正在编辑股票池 pool-1") {
		t.Fatalf("the dialog does not say which pool it edits; texts %q", tt.Texts())
	}
	info, ok := tt.AccessNamed("股票池名称")
	if !ok || info.Value != "核心持仓" {
		t.Fatalf("the name field is %+v (found=%v), want 核心持仓", info, ok)
	}
	if !tt.HasText("条件：流通市值 > 100 亿元") {
		t.Fatalf("the saved condition is not in the editor; texts %q", tt.Texts())
	}
	clickLabeled(t, tt, "保存")
	settle(tt)

	saved := svc.savedInputs()
	if len(saved) != 1 || saved[0].ID != "pool-1" || saved[0].Name != "核心持仓" {
		t.Fatalf("the save got %+v, want the pool pool-1", saved)
	}
	if saved[0].Filters != `[{"field":"marketCap","operator":"gt","value":100}]` {
		t.Fatalf("the save wrote the filters %s", saved[0].Filters)
	}
}

// TestThePoolPageEditsARangeCondition checks that choosing 介于 asks for a
// lower and an upper bound and saves them as one range.
func TestThePoolPageEditsARangeCondition(t *testing.T) {
	svc := &fakePoolWrite{page: poolSamplePage()}
	tt := ui.NewTester(func() { PoolPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	openPoolForm(t, tt)
	typeInto(t, tt, "股票池名称", "价格区间")
	clickLabeled(t, tt, "添加条件")
	clickLabeled(t, tt, "条件字段 1")
	clickLabeled(t, tt, "价格（元）")
	clickLabeled(t, tt, "条件关系 1")
	clickLabeled(t, tt, "介于")
	typeInto(t, tt, "条件数值 1", "10")
	typeInto(t, tt, "条件上限 1", "50")
	if !tt.HasText("条件：价格 介于 10~50 元") {
		t.Fatalf("the range is not read back; texts %q", tt.Texts())
	}
	clickLabeled(t, tt, "保存")
	settle(tt)

	saved := svc.savedInputs()
	if len(saved) != 1 || saved[0].Filters != `[{"field":"price","operator":"between","value":[10,50]}]` {
		t.Fatalf("the save got %+v, want the price range", saved)
	}
}

// TestThePoolPageSaysWhatAConditionNeeds checks that a condition without a
// value is refused before anything is written, with the row it means.
func TestThePoolPageSaysWhatAConditionNeeds(t *testing.T) {
	svc := &fakePoolWrite{page: poolSamplePage()}
	tt := ui.NewTester(func() { PoolPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	openPoolForm(t, tt)
	typeInto(t, tt, "股票池名称", "空条件")
	clickLabeled(t, tt, "添加条件")
	clickLabeled(t, tt, "保存")

	if !tt.HasText("第 1 个条件（流通市值）请填写数字") {
		t.Fatalf("the form does not say what the condition needs; texts %q", tt.Texts())
	}
	if got := svc.savedInputs(); len(got) != 0 {
		t.Fatalf("the page saved %+v without a condition value", got)
	}
}

// TestThePoolPageAsksBeforeItDeletes checks the confirmation: cancel writes
// nothing, and the confirmation names the pool it will delete.
func TestThePoolPageAsksBeforeItDeletes(t *testing.T) {
	svc := &fakePoolWrite{page: poolSamplePage()}
	tt := ui.NewTester(func() { PoolPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	clickLabeled(t, tt, "核心持仓")
	clickLabeled(t, tt, "删除股票池")
	if !tt.HasText("删除后不可恢复") || !tt.HasText("pool-1") {
		t.Fatalf("the page deletes without asking or without naming the pool; texts %q", tt.Texts())
	}
	if got := svc.deletedIDs(); len(got) != 0 {
		t.Fatalf("the page deleted %v before the answer", got)
	}
	clickLabeled(t, tt, "取消")
	if got := svc.deletedIDs(); len(got) != 0 {
		t.Fatalf("the page deleted %v after a cancel", got)
	}
	if tt.HasText("删除后不可恢复") {
		t.Fatalf("the confirmation stays after a cancel; texts %q", tt.Texts())
	}
}

// TestThePoolPageDeletesAfterTheConfirmation writes the pool the
// confirmation named, closes the dialog and refreshes the list.
func TestThePoolPageDeletesAfterTheConfirmation(t *testing.T) {
	svc := &fakePoolWrite{page: poolSamplePage()}
	tt := ui.NewTester(func() { PoolPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	clickLabeled(t, tt, "核心持仓")
	before := svc.reads()
	clickLabeled(t, tt, "删除股票池")
	clickLabeled(t, tt, "确认")
	settle(tt)

	if got := svc.deletedIDs(); len(got) != 1 || got[0] != "pool-1" {
		t.Fatalf("the page deleted %v, want pool-1", got)
	}
	if !tt.HasText("已删除股票池 pool-1") {
		t.Fatalf("the page does not report the delete; texts %q", tt.Texts())
	}
	if svc.reads() <= before {
		t.Fatalf("the list was not refreshed after the delete: %d reads", svc.reads())
	}
	if _, ok := tt.AccessNamed("保存"); ok {
		t.Fatalf("the dialog stays open after the delete; texts %q", tt.Texts())
	}
}

// TestThePoolPageShowsTheDetailAndOpensTheStockOfAMember clicks a pool row to
// open its detail: the conditions are read back in Chinese, the members carry
// their quotes, back returns to the list and a member opens its stock page.
func TestThePoolPageShowsTheDetailAndOpensTheStockOfAMember(t *testing.T) {
	svc := &fakePoolWrite{page: poolSamplePage()}
	var routes []string
	tt := ui.NewTester(func() {
		PoolPage(svc, func(path string) { routes = append(routes, path) })("")
	}, 1280, 800)
	settle(tt)

	clickLabeled(t, tt, "核心持仓")
	for _, want := range []string{
		"条件：流通市值 > 100 亿元", "成分股 2 只",
		"600519", "贵州茅台", "1500.00", "+1.50%", "0.85%",
		"000001", "平安银行", "-0.50%", "更新时间", "2026-12-20",
		"返回股票池", "编辑股票池", "删除股票池",
	} {
		if !tt.HasText(want) {
			t.Errorf("the detail does not show %q; texts %q", want, tt.Texts())
		}
	}
	if tt.HasText("新建股票池") {
		t.Fatalf("the list stays visible in the detail; texts %q", tt.Texts())
	}

	clickLabeled(t, tt, "贵州茅台")
	if len(routes) != 1 || routes[0] != "/stock/600519" {
		t.Fatalf("a member went to %v, want /stock/600519", routes)
	}

	clickLabeled(t, tt, "返回股票池")
	if !tt.HasText("新建股票池") || tt.HasText("返回股票池") {
		t.Fatalf("返回股票池 does not return to the list; texts %q", tt.Texts())
	}
}

// TestThePoolPageHidesDeleteOnANewPool checks that a pool that is not saved
// yet cannot be deleted: the dialog offers no delete button.
func TestThePoolPageHidesDeleteOnANewPool(t *testing.T) {
	svc := &fakePoolWrite{page: poolSamplePage()}
	tt := ui.NewTester(func() { PoolPage(svc, nil)("") }, 1280, 800)
	settle(tt)

	openPoolForm(t, tt)
	if _, ok := tt.AccessNamed("删除股票池"); ok {
		t.Fatalf("a new pool offers a delete; texts %q", tt.Texts())
	}
}

// TestThePoolPageScrollsAtNarrowHeight checks that the header stays put and
// the body scrolls at 960x640, so the form and the table are reachable.
func TestThePoolPageScrollsAtNarrowHeight(t *testing.T) {
	page := poolSamplePage()
	for len(page.Rows) < 24 {
		page.Rows = append(page.Rows, page.Rows[0])
	}
	svc := &fakePoolWrite{page: page}
	tt := ui.NewTester(func() { PoolPage(svc, nil)("") }, 960, 640)
	settle(tt)

	headerBefore, ok := tt.Find("股票池")
	if !ok {
		t.Fatal("the header is not on the page")
	}
	tableBefore, ok := tt.Find("共 24 行")
	if !ok {
		t.Fatal("the table count is not on the page")
	}
	tt.Scroll(ui.Point{X: 480, Y: 320}, 0, 800)
	settle(tt)
	headerAfter, ok := tt.Find("股票池")
	if !ok || headerAfter != headerBefore {
		t.Fatalf("the header scrolled with the body: before %v after %v (found=%v)", headerBefore, headerAfter, ok)
	}
	tableAfter, ok := tt.Find("共 24 行")
	if !ok || tableAfter.Y >= tableBefore.Y {
		t.Fatalf("the body did not scroll: table before %v after %v (found=%v)", tableBefore, tableAfter, ok)
	}
	if tableAfter.Y+tableAfter.H <= 0 || tableAfter.Y >= 640 {
		t.Fatalf("the table is not reachable in the window: %v", tableAfter)
	}
}
