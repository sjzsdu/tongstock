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

// openPoolForm opens the dialog the page adds and edits a pool in.
func openPoolForm(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if err := tt.Click("新建 / 编辑股票池"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
}

// TestThePoolPageSavesInTheBackgroundWithASnapshotOfTheForm types a pool,
// saves it while the write is held open, and checks that the page stays
// usable: the save keeps the values it was started with, and the list is
// refreshed when it ends.
func TestThePoolPageSavesInTheBackgroundWithASnapshotOfTheForm(t *testing.T) {
	svc := &fakePoolWrite{page: samplePage(), started: make(chan PoolInput, 1), release: make(chan struct{})}
	tt := ui.NewTester(func() { PoolPage(svc)("") }, 1280, 800)
	settle(tt)

	openPoolForm(t, tt)
	if err := tt.Focus("ID"); err != nil {
		t.Fatal(err)
	}
	tt.Type("pool-1")
	if err := tt.Focus("名称"); err != nil {
		t.Fatal(err)
	}
	tt.Type("核心持仓")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}

	select {
	case in := <-svc.started:
		if in.ID != "pool-1" || in.Name != "核心持仓" {
			t.Fatalf("the save got %+v", in)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the save never reached the service")
	}

	// The form is still editable, and the buttons are off while it writes.
	if err := tt.Focus("名称"); err != nil {
		t.Fatal(err)
	}
	tt.Type("改")
	tt.Frame()
	for _, label := range []string{"保存", "删除"} {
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
	if len(saved) != 1 || saved[0].ID != "pool-1" || saved[0].Name != "核心持仓" {
		t.Fatalf("the saves got %+v, want the values the form had at submit", saved)
	}
	if !tt.HasText("已保存股票池 pool-1（核心持仓）") {
		t.Fatalf("the page does not report the save; texts %q", tt.Texts())
	}
	if svc.reads() <= before {
		t.Fatalf("the list was not refreshed: %d reads before, %d after", before, svc.reads())
	}
	if info, ok := tt.AccessNamed("保存"); !ok || info.Disabled {
		t.Fatalf("the button stays disabled after the save (found=%v disabled=%v)", ok, info.Disabled)
	}
}

// TestThePoolPageAsksBeforeItDeletes checks the confirmation: cancel writes
// nothing, and the confirmation names the ID it will delete.
func TestThePoolPageAsksBeforeItDeletes(t *testing.T) {
	svc := &fakePoolWrite{page: samplePage()}
	tt := ui.NewTester(func() { PoolPage(svc)("") }, 1280, 800)
	settle(tt)

	openPoolForm(t, tt)
	if err := tt.Focus("ID"); err != nil {
		t.Fatal(err)
	}
	tt.Type("pool-1")
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("删除后不可恢复") {
		t.Fatalf("the page deletes without asking; texts %q", tt.Texts())
	}
	if got := svc.deletedIDs(); len(got) != 0 {
		t.Fatalf("the page deleted %v before the answer", got)
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if got := svc.deletedIDs(); len(got) != 0 {
		t.Fatalf("the page deleted %v after a cancel", got)
	}
	if tt.HasText("删除后不可恢复") {
		t.Fatalf("the confirmation stays after a cancel; texts %q", tt.Texts())
	}
}

// TestThePoolPageDeletesAfterTheConfirmation writes the pool the
// confirmation named and refreshes the list.
func TestThePoolPageDeletesAfterTheConfirmation(t *testing.T) {
	svc := &fakePoolWrite{page: samplePage()}
	tt := ui.NewTester(func() { PoolPage(svc)("") }, 1280, 800)
	settle(tt)

	openPoolForm(t, tt)
	if err := tt.Focus("ID"); err != nil {
		t.Fatal(err)
	}
	tt.Type("pool-1")
	before := svc.reads()
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if err := tt.Click("确认"); err != nil {
		t.Fatal(err)
	}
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
}

// TestThePoolPageScrollsAtNarrowHeight checks that the header stays put and
// the body scrolls at 960x640, so the form and the table are reachable.
func TestThePoolPageScrollsAtNarrowHeight(t *testing.T) {
	page := samplePage()
	for len(page.Rows) < 24 {
		page.Rows = append(page.Rows, page.Rows[len(page.Rows)%2])
	}
	svc := &fakePoolWrite{page: page}
	tt := ui.NewTester(func() { PoolPage(svc)("") }, 960, 640)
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

// TestThePoolPageSaysItNeedsAnIDToDelete is the guard of the delete: the
// confirmation does not open for an empty ID.
func TestThePoolPageSaysItNeedsAnIDToDelete(t *testing.T) {
	svc := &fakePoolWrite{page: samplePage()}
	tt := ui.NewTester(func() { PoolPage(svc)("") }, 1280, 800)
	settle(tt)

	openPoolForm(t, tt)
	if err := tt.Click("删除"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("删除后不可恢复") {
		t.Fatalf("the page asks to delete nothing; texts %q", tt.Texts())
	}
	if !tt.HasText("请先填写要删除的股票池 ID") {
		t.Fatalf("the page does not say why nothing happens; texts %q", tt.Texts())
	}
}
